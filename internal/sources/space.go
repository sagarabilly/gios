package sources

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"gios/internal/egress"
	"gios/internal/model"
	"gios/internal/store"
)

const swpc = "https://services.swpc.noaa.gov/"

// GScale converts a Kp index to NOAA's geomagnetic storm scale.
// Kp comes in thirds: 5.67 is "6 minus" and counts as a 6. Only "9 minus"
// stays one step below the top.
func GScale(kp float64) int {
	switch {
	case kp >= 8.9:
		return 5
	case kp >= 7.6:
		return 4
	case kp >= 6.6:
		return 3
	case kp >= 5.6:
		return 2
	case kp >= 4.6:
		return 1
	}
	return 0
}

// StormEpisodes finds spells of storm-level geomagnetic activity (Kp 5 or
// more) in a three-hourly Kp record.
func StormEpisodes(src string, pts []store.Point) []*model.Event {
	var out []*model.Event
	var cur *model.Event
	for _, p := range pts {
		if p.V < 4.5 {
			continue
		}
		if cur == nil || p.T-cur.T1 > 6*3600 {
			cur = &model.Event{ID: fmt.Sprintf("kp:%d", p.T/10800), Src: src, Kind: model.Space, T0: p.T, Unit: "Kp",
				URL: "https://www.swpc.noaa.gov/products/planetary-k-index", Props: map[string]any{"sub": "geomag"}}
			out = append(out, cur)
		}
		cur.T1 = p.T + 3*3600
		cur.Upd = cur.T1
		if p.V > cur.Mag {
			cur.Mag = round(p.V, 2)
			cur.Title = fmt.Sprintf("Geomagnetic storm, G%d", GScale(p.V))
		}
	}
	return out
}

func fetchKp(ctx context.Context, env *Env) (*Result, error) {
	var rows []struct {
		T  string  `json:"time_tag"`
		Kp float64 `json:"Kp"`
	}
	ok, err := fetchJSON(ctx, env, swpc+"products/noaa-planetary-k-index.json", &rows)
	if err != nil || !ok {
		return &Result{Same: !ok}, err
	}
	res := &Result{Count: len(rows)}
	var pts []store.Point
	for _, r := range rows {
		if t := unix(r.T); t > 0 {
			pts = append(pts, store.Point{T: t, V: r.Kp})
			res.Samples = append(res.Samples, model.Sample{Series: "kp", T: t, V: r.Kp})
		}
	}
	res.Events = StormEpisodes("swpc", pts)
	now := env.Now().Unix()
	for _, e := range res.Events {
		e.Open = now-e.T1 < 3*3600
	}

	var fc []struct {
		T        string  `json:"time_tag"`
		Kp       float64 `json:"kp"`
		Observed string  `json:"observed"`
	}
	if ok, err := fetchJSON(ctx, env, swpc+"products/noaa-planetary-k-index-forecast.json", &fc); err == nil && ok {
		var ahead []store.Point
		for _, f := range fc {
			if t := unix(f.T); t > now-3*3600 && f.Observed != "observed" {
				ahead = append(ahead, store.Point{T: t, V: f.Kp})
			}
		}
		if b, err := json.Marshal(ahead); err == nil {
			res.Blobs = map[string]Blob{"kp-forecast": {Type: "application/json", Data: b, At: now}}
		}
	}
	var dst []struct {
		T   string  `json:"time_tag"`
		Dst float64 `json:"dst"`
	}
	if ok, err := fetchJSON(ctx, env, swpc+"products/kyoto-dst.json", &dst); err == nil && ok {
		for _, d := range dst {
			res.Samples = append(res.Samples, model.Sample{Series: "dst", T: unix(d.T), V: d.Dst})
		}
	}
	return res, nil
}

const kpWeek = 6 * 86400 // the stretch NOAA's own file always covers

// kpHistory loads a year of the definitive Kp index from GFZ Potsdam.
//
// Potsdam and NOAA work out Kp from different stations and often differ by a
// third or two. NOAA's storm scale is the one GIOS shows, so the past week is
// left to NOAA and the two never mix.
func kpHistory(ctx context.Context, env *Env) (*Result, error) {
	now := env.Now().UTC()
	r, err := env.HTTP.Get(ctx, egress.Req{Fresh: true, URL: fmt.Sprintf("https://kp.gfz.de/app/json/?start=%s&end=%s&index=Kp",
		now.AddDate(-1, 0, 0).Format("2006-01-02T15:04:05Z"), now.Format("2006-01-02T15:04:05Z"))})
	if err != nil {
		return nil, err
	}
	var d struct {
		Kp       []float64
		Datetime []string
	}
	if err := json.Unmarshal(r.Body, &d); err != nil || len(d.Kp) != len(d.Datetime) {
		return nil, fmt.Errorf("unexpected format")
	}
	res := &Result{Count: len(d.Kp)}
	var pts []store.Point
	recent := now.Unix() - kpWeek
	for i, k := range d.Kp {
		t := unix(d.Datetime[i])
		if k < 0 || t == 0 || t >= recent {
			continue
		}
		pts = append(pts, store.Point{T: t, V: k})
		res.Samples = append(res.Samples, model.Sample{Series: "kp", T: t, V: k})
	}
	res.Events = StormEpisodes("gfz", pts)
	return res, nil
}

// gap decides between a source's short file and its long one. The long one is
// needed on the first launch and after the computer was asleep. It is read at
// most every six hours, because a satellite can fall silent too, and then no
// file would help.
type gap struct{ filled time.Time }

func (g *gap) open(ctx context.Context, env *Env, series string, short time.Duration) bool {
	now := env.Now()
	if now.Sub(g.filled) < 6*time.Hour {
		return false
	}
	p, err := env.Store.Series(ctx, series, now.Unix()-7*86400, now.Unix())
	return err == nil && (len(p) < 7*288*85/100 || now.Unix()-p[len(p)-1].T > int64(short/time.Second))
}

// newSolarWind reads the L1 monitors about an hour upstream of Earth. NOAA's
// file of the past hour is 2 KB, its file of the past week 300.
func newSolarWind() func(context.Context, *Env) (*Result, error) {
	var g gap
	return func(ctx context.Context, env *Env) (*Result, error) {
		file, long := "propagated-solar-wind-1-hour.json", g.open(ctx, env, "sw.speed", 50*time.Minute)
		if long {
			file = "propagated-solar-wind.json"
		}
		r, err := env.get(ctx, swpc+"products/geospace/"+file)
		if err != nil {
			return nil, err
		}
		if r.NotModified {
			return &Result{Same: true}, nil
		}
		res := &Result{Samples: parseWind(r.Body)}
		if res.Count = len(res.Samples); res.Count == 0 {
			return nil, errors.New("unexpected format")
		}
		if long {
			g.filled = env.Now()
		}
		return res, nil
	}
}

// parseWind reads rows of values under one heading row, stamped with the time
// they were measured at L1. One reading in five minutes is kept.
func parseWind(b []byte) []model.Sample {
	var rows [][]any
	if json.Unmarshal(b, &rows) != nil || len(rows) < 2 {
		return nil
	}
	series := map[int]string{}
	for i, h := range rows[0] {
		for name, to := range map[string]string{"speed": "sw.speed", "density": "sw.density", "bt": "sw.bt", "bz": "sw.bz"} {
			if h == name {
				series[i] = to
			}
		}
	}
	var out []model.Sample
	for _, r := range rows[1:] {
		ts, _ := r[0].(string)
		t := unix(ts)
		if t == 0 || t%300 != 0 {
			continue
		}
		for i, name := range series {
			if i < len(r) {
				if v, ok := r[i].(float64); ok {
					out = append(out, model.Sample{Series: name, T: t, V: v})
				}
			}
		}
	}
	return out
}

// FlareClass names an X-ray flux in W/m2: 3.2e-6 becomes C3.2.
func FlareClass(flux float64) string {
	for _, c := range []struct {
		n string
		f float64
	}{{"X", 1e-4}, {"M", 1e-5}, {"C", 1e-6}, {"B", 1e-7}} {
		if flux >= c.f {
			return fmt.Sprintf("%s%.1f", c.n, flux/c.f)
		}
	}
	return fmt.Sprintf("A%.1f", flux/1e-8)
}

// newXray reads the GOES X-ray and proton monitors: six hours at a time, or a
// week on the first run after a gap.
func newXray() func(context.Context, *Env) (*Result, error) {
	var g gap
	return func(ctx context.Context, env *Env) (*Result, error) {
		span, long := "6-hour", g.open(ctx, env, "xray", 5*time.Hour)
		if long {
			span = "7-day"
		}
		res, err := fetchXray(ctx, env, span)
		if err == nil && long {
			g.filled = env.Now()
		}
		return res, err
	}
}

func fetchXray(ctx context.Context, env *Env, span string) (*Result, error) {
	res := &Result{}
	var rows []struct {
		T      string  `json:"time_tag"`
		Flux   float64 `json:"flux"`
		Energy string  `json:"energy"`
	}
	ok, err := fetchJSON(ctx, env, swpc+"json/goes/primary/xrays-"+span+".json", &rows)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if t := unix(r.T); r.Energy == "0.1-0.8nm" && r.Flux > 0 && t%300 == 0 {
			res.Samples = append(res.Samples, model.Sample{Series: "xray", T: t, V: r.Flux})
		}
	}
	var protons []struct {
		T      string  `json:"time_tag"`
		Flux   float64 `json:"flux"`
		Energy string  `json:"energy"`
	}
	if ok, err := fetchJSON(ctx, env, swpc+"json/goes/primary/integral-protons-"+span+".json", &protons); err == nil && ok {
		for _, r := range protons {
			if r.Energy == ">=10 MeV" {
				res.Samples = append(res.Samples, model.Sample{Series: "proton", T: unix(r.T), V: r.Flux})
			}
		}
	}
	var flares []struct {
		Begin string  `json:"begin_time"`
		Max   string  `json:"max_time"`
		End   string  `json:"end_time"`
		Class string  `json:"max_class"`
		Flux  float64 `json:"max_xrlong"`
	}
	if ok, err := fetchJSON(ctx, env, swpc+"json/goes/primary/xray-flares-7-day.json", &flares); err == nil && ok {
		for _, f := range flares {
			t0, t1 := unix(f.Begin), unix(f.End)
			if t0 == 0 || f.Flux < 5e-6 { // below C5 is background flicker
				continue
			}
			res.Events = append(res.Events, &model.Event{
				ID: fmt.Sprintf("flare:%d", t0/60), Src: "swpc", Kind: model.Space, Title: "Solar flare, class " + f.Class, T0: t0, T1: max(t0, t1), Upd: max(t0, t1),
				Mag: f.Flux, Unit: "W/m2", URL: "https://www.swpc.noaa.gov/products/goes-x-ray-flux", Props: map[string]any{"sub": "flare", "class": f.Class},
			})
		}
	}
	res.Same, res.Count = !ok, len(rows)
	return res, nil
}

// fetchSolarContext gathers the slower products: NOAA scales, bulletins,
// sunspot regions, radio flux and the aurora forecast.
func fetchSolarContext(ctx context.Context, env *Env) (*Result, error) {
	now := env.Now().Unix()
	out := map[string]any{}
	grab := func(key, path string, shape func(json.RawMessage) any) error {
		r, err := env.HTTP.Get(ctx, egress.Req{URL: swpc + path, Fresh: true})
		if err != nil {
			return err
		}
		out[key] = shape(r.Body)
		return nil
	}
	asIs := func(b json.RawMessage) any { return b }
	if err := grab("scales", "products/noaa-scales.json", asIs); err != nil {
		return nil, err
	}
	_ = grab("f107", "products/summary/10cm-flux.json", asIs)
	_ = grab("alerts", "products/alerts.json", func(b json.RawMessage) any {
		var rows []struct {
			ID   string `json:"product_id"`
			At   string `json:"issue_datetime"`
			Text string `json:"message"`
		}
		if json.Unmarshal(b, &rows) != nil {
			return []any{}
		}
		type alert struct {
			T    int64  `json:"t"`
			Head string `json:"head"`
			Body string `json:"body"`
		}
		var list []alert
		for _, a := range rows[:min(12, len(rows))] {
			head := ""
			for _, l := range strings.Split(strings.ReplaceAll(a.Text, "\r", ""), "\n") {
				for _, p := range []string{"ALERT:", "WARNING:", "WATCH:", "SUMMARY:", "EXTENDED WARNING:", "CONTINUED ALERT:", "CANCEL WARNING:"} {
					if strings.HasPrefix(l, p) {
						head = l
					}
				}
			}
			if head != "" {
				list = append(list, alert{unix(strings.SplitN(a.At, ".", 2)[0]), plain(head, 140), plain(a.Text, 700)})
			}
		}
		return list
	})
	_ = grab("regions", "json/solar_regions.json", func(b json.RawMessage) any {
		var rows []struct {
			Date  string   `json:"observed_date"`
			N     int      `json:"region"`
			Lat   *float64 `json:"latitude"`
			Lon   *float64 `json:"longitude"`
			Area  *float64 `json:"area"`
			Spots *int     `json:"number_spots"`
			Mag   *string  `json:"mag_class"`
			M     *float64 `json:"m_flare_probability"`
			X     *float64 `json:"x_flare_probability"`
		}
		if json.Unmarshal(b, &rows) != nil {
			return []any{}
		}
		latest := ""
		for _, r := range rows {
			if r.Date > latest && r.Area != nil {
				latest = r.Date
			}
		}
		list := []any{}
		for _, r := range rows {
			if r.Date == latest && r.Area != nil && r.Lat != nil && r.Lon != nil {
				list = append(list, r)
			}
		}
		return list
	})
	res := &Result{Count: len(out), Blobs: map[string]Blob{}}
	b, err := json.Marshal(out)
	if err != nil {
		return nil, err
	}
	res.Blobs["solar"] = Blob{Type: "application/json", Data: b, At: now}

	var ova struct {
		Obs    string       `json:"Observation Time"`
		Coords [][3]float64 `json:"coordinates"`
	}
	if r, err := env.HTTP.Get(ctx, egress.Req{URL: swpc + "json/ovation_aurora_latest.json", Fresh: true}); err == nil && json.Unmarshal(r.Body, &ova) == nil && len(ova.Coords) >= 65160 {
		grid := make([]byte, 360*181) // row 0 is 90 N, column 0 is Greenwich
		for _, c := range ova.Coords {
			row, col := 90-int(c[1]), int(c[0])%360
			if row >= 0 && row < 181 && col >= 0 {
				grid[row*360+col] = byte(max(0, min(100, c[2])))
			}
		}
		res.Blobs["aurora"] = Blob{Type: "application/octet-stream", Data: grid, At: unix(ova.Obs)}
	}
	return res, nil
}

// ---------------------------------------------------------------- NASA DONKI

var donkiID = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}):\d{2}-([A-Z]+)-\d+$`)

var donkiName = map[string]string{
	"IPS": "Interplanetary shock at Earth", "HSS": "High-speed solar wind stream", "CME": "Coronal mass ejection", "FLR": "Solar flare",
	"MPC": "Magnetopause crossing", "SEP": "Solar energetic particles", "RBE": "Radiation belt enhancement",
}

// ParseDONKI reads geomagnetic storms from NASA's space weather database.
// Its analysts record which solar event each storm belongs to, and GIOS keeps
// those statements as attributed links.
func ParseDONKI(b []byte, _ *Env) (*Result, error) {
	var rows []struct {
		ID string `json:"gstID"`
		T  string `json:"startTime"`
		Kp []struct {
			V float64 `json:"kpIndex"`
			T string  `json:"observedTime"`
		} `json:"allKpIndex"`
		Link   string `json:"link"`
		Linked []struct {
			ActivityID string `json:"activityID"`
		} `json:"linkedEvents"`
	}
	if err := json.Unmarshal(b, &rows); err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	var out []*model.Event
	for _, g := range rows {
		t := unix(g.T)
		if t == 0 {
			continue
		}
		e := &model.Event{ID: "donki:" + g.ID, Src: "donki", Kind: model.Space, T0: t, T1: t + 3*3600, Upd: t, Unit: "Kp", URL: safeURL(g.Link), Props: map[string]any{"sub": "geomag"}}
		for _, k := range g.Kp {
			e.Mag = math.Max(e.Mag, k.V)
			e.T1 = max(e.T1, unix(k.T))
		}
		e.Title = fmt.Sprintf("Geomagnetic storm, G%d", GScale(e.Mag))
		var linked []string
		for _, l := range g.Linked {
			m := donkiID.FindStringSubmatch(l.ActivityID)
			if m == nil || donkiName[m[2]] == "" || m[2] == "MPC" { // a magnetopause crossing is part of the storm itself
				continue
			}
			lt := unix(m[1])
			id := "donki:" + l.ActivityID
			linked = append(linked, id)
			out = append(out, &model.Event{ID: id, Src: "donki", Kind: model.Space, Title: donkiName[m[2]], T0: lt, T1: lt, Upd: lt,
				URL: "https://kauai.ccmc.gsfc.nasa.gov/DONKI/", Props: map[string]any{"sub": strings.ToLower(m[2])}})
		}
		if linked != nil {
			e.Props["linked"] = linked
		}
		out = append(out, e)
	}
	return eventsResult(out), nil
}

// fetchDONKI asks for geomagnetic storms and for recent coronal mass ejections.
// NASA's shared key sometimes allows a single request in hours, so the question
// that has waited longer goes first, and the other one follows when it can.
func fetchDONKI(ctx context.Context, env *Env) (*Result, error) {
	now := env.Now().UTC()
	get := func(kind string, days int) ([]byte, error) {
		r, err := env.HTTP.Get(ctx, egress.Req{Fresh: true, URL: fmt.Sprintf("https://api.nasa.gov/DONKI/%s?startDate=%s&endDate=%s&api_key=%s",
			kind, now.AddDate(0, 0, -days).Format(time.DateOnly), now.Format(time.DateOnly), env.nasa())})
		if r != nil && r.Status == http.StatusNotFound { // how DONKI says "nothing in that period"
			return []byte("[]"), nil
		}
		if err != nil {
			return nil, err
		}
		return r.Body, nil
	}
	res := &Result{}
	storms := func() error {
		b, err := get("GST", 60)
		if err != nil {
			return err
		}
		r, err := ParseDONKI(b, env)
		if err != nil {
			return err
		}
		res.Events, res.Count = r.Events, r.Count
		return env.Store.SetKV("donki.storms", now.Unix(), []byte("{}")) // only the time matters
	}
	ejections := func() error {
		b, err := get("CME", 7)
		if err != nil {
			return err
		}
		var rows []struct {
			T        string `json:"startTime"`
			Source   string `json:"sourceLocation"`
			Analyses []struct {
				Best  bool     `json:"isMostAccurate"`
				Speed *float64 `json:"speed"`
				Lon   *float64 `json:"longitude"`
				Half  *float64 `json:"halfAngle"`
				Enlil []struct {
					Arrival *string `json:"estimatedShockArrivalTime"`
				} `json:"enlilList"`
			} `json:"cmeAnalyses"`
		}
		type cme struct {
			T       int64    `json:"t"`
			Source  string   `json:"source"`
			Speed   *float64 `json:"speed"`
			Lon     *float64 `json:"lon"`
			Half    *float64 `json:"half"`
			Arrival int64    `json:"arrival,omitempty"`
		}
		list := []cme{}
		if json.Unmarshal(b, &rows) == nil {
			for _, r := range rows {
				for _, a := range r.Analyses {
					if !a.Best {
						continue
					}
					c := cme{T: unix(r.T), Source: r.Source, Speed: a.Speed, Lon: a.Lon, Half: a.Half}
					for _, e := range a.Enlil {
						if e.Arrival != nil {
							c.Arrival = unix(*e.Arrival)
						}
					}
					list = append(list, c)
					break
				}
			}
		}
		j, err := json.Marshal(list)
		res.Blobs = map[string]Blob{"cme": {Type: "application/json", Data: j, At: now.Unix()}}
		return err
	}
	_, a, _ := env.Store.GetKV("donki.storms")
	_, b, _ := env.Store.GetKV("blob:cme") // where the hub keeps it
	first, second := storms, ejections
	if b < a {
		first, second = ejections, storms
	}
	if err := first(); err != nil {
		return nil, err
	}
	if second() != nil {
		res.Retry = time.Hour
	}
	return res, nil
}

// ---------------------------------------------------------------- NASA JPL

type jplTable struct {
	Fields []string
	Data   [][]any
}

func (t jplTable) rows() []map[string]string {
	out := make([]map[string]string, 0, len(t.Data))
	for _, d := range t.Data {
		m := map[string]string{}
		for i, f := range t.Fields {
			if i < len(d) && d[i] != nil {
				m[f] = fmt.Sprint(d[i])
			}
		}
		out = append(out, m)
	}
	return out
}

const auPerLD = 0.002569

// ParseCAD reads close approaches; anything inside the Moon's orbit is an event.
func ParseCAD(b []byte, env *Env) (*Result, error) {
	var t jplTable
	if err := json.Unmarshal(b, &t); err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	type pass struct {
		Name string  `json:"name"`
		T    int64   `json:"t"`
		LD   float64 `json:"ld"`
		KmS  float64 `json:"kms"`
		Size float64 `json:"m"`
	}
	list := []pass{}
	var ev []*model.Event
	for _, r := range t.rows() {
		when, err := time.Parse("2006-Jan-02 15:04", r["cd"])
		if err != nil {
			continue
		}
		h := num(r["h"])
		// Diameter from brightness, assuming a typical albedo of 0.14.
		p := pass{Name: r["des"], T: when.Unix(), LD: round(num(r["dist"])/auPerLD, 2), KmS: round(num(r["v_rel"]), 1)}
		if !math.IsNaN(h) {
			p.Size = round(1329e3/math.Sqrt(0.14)*math.Pow(10, -h/5), 0)
		}
		list = append(list, p)
		if p.LD < 1 && p.T <= env.Now().Unix() {
			ev = append(ev, &model.Event{ID: "cad:" + r["des"] + ":" + r["cd"], Src: "cad", Kind: model.Object, Title: fmt.Sprintf("Asteroid %s inside lunar distance", p.Name),
				Note: fmt.Sprintf("Passed at %.2f lunar distances, about %.0f m across", p.LD, p.Size), T0: p.T, T1: p.T, Upd: p.T, Mag: p.LD, Unit: "LD",
				URL: "https://cneos.jpl.nasa.gov/ca/", Props: map[string]any{"sub": "approach"}})
		}
	}
	j, err := json.Marshal(list)
	return &Result{Events: ev, Count: len(list), Blobs: map[string]Blob{"neo": {Type: "application/json", Data: j, At: env.Now().Unix()}}}, err
}

// ParseFireballs reads atmospheric impacts seen by US government sensors.
func ParseFireballs(b []byte, env *Env) (*Result, error) {
	var t jplTable
	if err := json.Unmarshal(b, &t); err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	var out []*model.Event
	for _, r := range t.rows() {
		at, lat, lon, kt := unix(r["date"]), num(r["lat"]), num(r["lon"]), num(r["impact-e"])
		if r["lat-dir"] == "S" {
			lat = -lat
		}
		if r["lon-dir"] == "W" {
			lon = -lon
		}
		if at == 0 || !validPoint(lat, lon) {
			continue
		}
		e := locate(env, &model.Event{ID: fmt.Sprintf("bolide:%d", at), Src: "fireball", Kind: model.Object, T0: at, T1: at, Upd: at, Geo: true, Lat: lat, Lon: lon,
			Mag: kt, Unit: "kt", URL: "https://cneos.jpl.nasa.gov/fireballs/", Props: map[string]any{"sub": "bolide"}}, 300)
		where := "over the open ocean"
		if c := env.Geo.ByISO3(e.ISO3); c != nil {
			where = "near " + c.Name
		}
		e.Title = fmt.Sprintf("Fireball of %.2g kilotons %s", kt, where) // "kt" means knots everywhere else
		out = append(out, e)
	}
	return eventsResult(out), nil
}

// ---------------------------------------------------------------- CelesTrak

type gp struct {
	Name  string  `json:"OBJECT_NAME"`
	COSP  string  `json:"OBJECT_ID"`
	Epoch string  `json:"EPOCH"`
	MM    float64 `json:"MEAN_MOTION"`
	Ecc   float64 `json:"ECCENTRICITY"`
	Inc   float64 `json:"INCLINATION"`
	RAAN  float64 `json:"RA_OF_ASC_NODE"`
	ArgP  float64 `json:"ARG_OF_PERICENTER"`
	MA    float64 `json:"MEAN_ANOMALY"`
	Eph   int     `json:"EPHEMERIS_TYPE"`
	Class string  `json:"CLASSIFICATION_TYPE"`
	ID    int     `json:"NORAD_CAT_ID"`
	Set   int     `json:"ELEMENT_SET_NO"`
	Rev   int     `json:"REV_AT_EPOCH"`
	B     float64 `json:"BSTAR"`
	N1    float64 `json:"MEAN_MOTION_DOT"`
	N2    float64 `json:"MEAN_MOTION_DDOT"`
	Group string  `json:"group"`
}

func fetchSatellites(ctx context.Context, env *Env) (*Result, error) {
	var all []gp
	seen := map[int]bool{}
	for _, g := range []string{"stations", "weather", "resource", "science", "gps-ops", "visual"} {
		r, err := env.HTTP.Get(ctx, egress.Req{URL: "https://celestrak.org/NORAD/elements/gp.php?FORMAT=json&GROUP=" + g, Fresh: true})
		if err != nil {
			return nil, err
		}
		var list []gp
		if err := json.Unmarshal(r.Body, &list); err != nil {
			return nil, fmt.Errorf("unexpected format: %w", err)
		}
		for _, s := range list {
			if !seen[s.ID] {
				seen[s.ID] = true
				s.Group = g
				all = append(all, s)
			}
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].ID < all[j].ID })
	b, err := json.Marshal(all)
	return &Result{Count: len(all), Blobs: map[string]Blob{"satellites": {Type: "application/json", Data: b, At: env.Now().Unix()}}}, err
}
