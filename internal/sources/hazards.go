package sources

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"gios/internal/egress"
	"gios/internal/geo"
	"gios/internal/model"
)

// ---------------------------------------------------------------- NASA EONET

var eonetKind = map[string]model.Kind{
	"wildfires": model.Fire, "severeStorms": model.Storm, "volcanoes": model.Volcano, "floods": model.Flood, "drought": model.Drought,
}

// ParseEONET reads NASA's curated natural event tracker.
func ParseEONET(b []byte, env *Env) (*Result, error) {
	var doc struct {
		Events []struct {
			ID         string
			Title      string
			Closed     *string
			Categories []struct{ ID string }
			Sources    []struct{ ID, URL string }
			Geometry   []struct {
				MagnitudeValue *float64
				MagnitudeUnit  *string
				Date           string
				Type           string
				Coordinates    json.RawMessage
			}
		}
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	var out []*model.Event
	for _, v := range doc.Events {
		if len(v.Categories) == 0 || len(v.Geometry) == 0 {
			continue
		}
		kind, ok := eonetKind[v.Categories[0].ID]
		if !ok || strings.HasPrefix(v.Title, "Prescribed Fire") {
			continue
		}
		e := &model.Event{ID: "eonet:" + v.ID, Src: "eonet", Kind: kind, Title: plain(v.Title, 120), Geo: true, Open: v.Closed == nil, Props: map[string]any{}}
		at := int64(0) // when the size kept so far was measured
		for _, g := range v.Geometry {
			var xy []float64
			t := unix(g.Date)
			if g.Type != "Point" || json.Unmarshal(g.Coordinates, &xy) != nil || len(xy) < 2 || t == 0 {
				continue
			}
			p := model.TrackPoint{T: t, Lat: round(xy[1], 3), Lon: round(xy[0], 3)}
			if g.MagnitudeValue != nil && g.MagnitudeUnit != nil {
				switch m, unit := *g.MagnitudeValue, *g.MagnitudeUnit; {
				case unit == "kts":
					p.Wind, e.Mag, e.Unit = m, math.Max(e.Mag, m), unit
				case t >= at:
					e.Mag, e.Unit, at = m, unit, t
				}
			}
			e.Track = append(e.Track, p)
		}
		if len(e.Track) == 0 {
			continue
		}
		sort.Slice(e.Track, func(i, j int) bool { return e.Track[i].T < e.Track[j].T })
		last := e.Track[len(e.Track)-1]
		e.T0, e.T1, e.Upd, e.Lat, e.Lon = e.Track[0].T, last.T, last.T, last.Lat, last.Lon
		if v.Closed != nil {
			e.T1 = max(e.T1, unix(*v.Closed))
		} else {
			e.Now = last.Wind
		}
		if e.Unit == "acres" { // metric everywhere
			e.Mag, e.Unit = round(e.Mag*0.40469, 0), "ha"
			e.Radius = math.Sqrt(e.Mag / 100 / math.Pi)
		}
		if len(v.Sources) > 0 {
			e.URL = safeURL(v.Sources[0].URL)
			e.Props["via"] = v.Sources[0].ID
		}
		if kind != model.Storm {
			e.Track = nil
		}
		if in, ok := strings.CutPrefix(e.Title, "Wildfire in "); ok && kind == model.Fire {
			if strings.Contains(in, ", ") {
				e.Note = "The source names " + strings.TrimRight(in, " 0123456789") + "."
			}
			nameFire(env, locate(env, e, 300), "Wildfire")
		}
		locate(env, e, 300)
		out = append(out, e)
	}
	return eventsResult(out), nil
}

func eonetHistory(ctx context.Context, env *Env) (*Result, error) {
	r, err := env.HTTP.Get(ctx, egress.Req{URL: "https://eonet.gsfc.nasa.gov/api/v3/events?status=all&days=365", Timeout: 100 * time.Second})
	if err != nil {
		return nil, err
	}
	if r.NotModified {
		return &Result{Same: true}, nil
	}
	return ParseEONET(r.Body, env)
}

// ---------------------------------------------------------------- GDACS

var gdacsKind = map[string]model.Kind{
	"EQ": model.Quake, "TC": model.Storm, "FL": model.Flood, "VO": model.Volcano, "DR": model.Drought, "WF": model.Fire,
}

// ParseGDACS reads the Global Disaster Alert and Coordination System list.
func ParseGDACS(b []byte, env *Env) (*Result, error) {
	var doc struct {
		Features []struct {
			Geometry struct {
				Coordinates []float64
			}
			Properties struct {
				EventType  string
				EventID    int
				Name       string
				AlertLevel string
				AlertScore float64
				IsCurrent  string
				Country    string
				ISO3       string
				FromDate   string
				ToDate     string
				Modified   string `json:"datemodified"`
				URL        struct{ Report string }
				Severity   struct {
					Value float64 `json:"severity"`
					Text  string  `json:"severitytext"`
					Unit  string  `json:"severityunit"`
				} `json:"severitydata"`
			}
		}
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	var out []*model.Event
	for _, f := range doc.Features {
		p := f.Properties
		kind, ok := gdacsKind[p.EventType]
		if !ok || len(f.Geometry.Coordinates) < 2 {
			continue
		}
		e := &model.Event{
			ID: fmt.Sprintf("gdacs:%s%d", p.EventType, p.EventID), Src: "gdacs", Kind: kind, Title: plain(p.Name, 140), Place: plain(p.Country, 90),
			T0: unix(p.FromDate), T1: unix(p.ToDate), Upd: unix(p.Modified), Open: p.IsCurrent == "true",
			Geo: true, Lat: round(f.Geometry.Coordinates[1], 4), Lon: round(f.Geometry.Coordinates[0], 4), URL: safeURL(p.URL.Report),
			Props: map[string]any{"alert": strings.ToLower(p.AlertLevel)},
		}
		if len(p.ISO3) == 3 {
			e.ISO3 = p.ISO3
		}
		if e.T0 == 0 || !validPoint(e.Lat, e.Lon) {
			continue
		}
		switch kind {
		case model.Quake:
			e.Mag, e.Unit, e.Open = p.Severity.Value, "M", false
			e.Title = quakeTitle(e.Mag, strings.TrimPrefix(e.Title, "Earthquake in "))
			e.T1 = e.T0
		case model.Storm:
			e.Mag, e.Unit = round(p.Severity.Value/1.852, 0), "kts"
		case model.Fire:
			e.Mag, e.Unit = round(p.Severity.Value, 0), "ha"
			e.Radius = math.Sqrt(e.Mag / 100 / math.Pi)
		case model.Drought:
			e.Radius = 600
		}
		if t := plain(p.Severity.Text, 160); t != "" && !strings.HasPrefix(t, "Magnitude 0") {
			e.Note = t
		}
		if locate(env, e, 300); kind == model.Fire {
			nameFire(env, e, "Wildfire")
		}
		out = append(out, e)
	}
	return eventsResult(out), nil
}

func fetchGDACS(types string, days, pages int, levels string) func(context.Context, *Env) (*Result, error) {
	return func(ctx context.Context, env *Env) (*Result, error) {
		now := env.Now().UTC()
		all := &Result{}
		for page := 1; page <= pages; page++ {
			url := fmt.Sprintf("https://www.gdacs.org/gdacsapi/api/events/geteventlist/SEARCH?eventlist=%s&fromdate=%s&todate=%s&alertlevel=%s&pagesize=100&pagenumber=%d",
				types, now.AddDate(0, 0, -days).Format(time.DateOnly), now.AddDate(0, 0, 1).Format(time.DateOnly), levels, page)
			r, err := env.HTTP.Get(ctx, egress.Req{URL: url, Fresh: true})
			if err != nil {
				if page > 1 { // asking past the last page is answered with an error
					break
				}
				return nil, err
			}
			p, err := ParseGDACS(r.Body, env)
			if err != nil {
				return nil, err
			}
			all.Events = append(all.Events, p.Events...)
			if len(p.Events) < 95 {
				break
			}
		}
		all.Count = len(all.Events)
		return all, nil
	}
}

// ---------------------------------------------------------------- volcanoes

var (
	gvpTitle = regexp.MustCompile(`^(.+?) \((.+?)\) - Report for .+? - (.+)$`)
	gvpID    = regexp.MustCompile(`vn_(\d+)`)
	aviation = regexp.MustCompile(`(?i)aviation colou?r code[^.]*?\b(red|orange|yellow|green)\b`)
)

// ParseGVP reads the Smithsonian / USGS weekly volcanic activity report.
func ParseGVP(b []byte, env *Env) (*Result, error) {
	items, err := parseFeed(b)
	if err != nil {
		return nil, err
	}
	var out []*model.Event
	for _, it := range items {
		m := gvpTitle.FindStringSubmatch(strings.TrimSpace(string(it.Title)))
		id := gvpID.FindStringSubmatch(it.GUID + it.Link)
		xy := strings.Fields(it.Point)
		t := it.when()
		if m == nil || id == nil || len(xy) != 2 || t == 0 {
			continue
		}
		e := &model.Event{
			ID: "gvp:" + id[1], Src: "gvp", Kind: model.Volcano, Title: fmt.Sprintf("%s volcano, %s", m[1], m[2]), Place: m[2], Note: plain(it.Desc, 420),
			T0: t - 7*86400, T1: t, Upd: t, Open: true, Geo: true, Lat: num(xy[0]), Lon: num(xy[1]),
			URL: "https://volcano.si.edu/volcano.cfm?vn=" + id[1], Props: map[string]any{"activity": sentence(m[3]), "volcano": geo.Fold(m[1])},
		}
		if !strings.Contains(strings.ToLower(m[3]), "new") {
			e.Props["onset"] = "unknown" // it was already erupting when this report was written
		}
		if c := aviation.FindAllStringSubmatch(it.Desc, -1); c != nil {
			e.Props["color"] = strings.ToLower(c[len(c)-1][1])
		}
		out = append(out, locate(env, e, 300))
	}
	return eventsResult(out), nil
}

// ParseHANS reads the alert status of every US-monitored volcano.
func ParseHANS(b []byte, env *Env) (*Result, error) {
	var list []struct {
		VName, VNum, AlertLevel, ColorCode, Region string
		NoticeSynopsis                             *string
		VURL                                       string `json:"vUrl"`
		AlertDate                                  string `json:"alertDate"`
		Lat, Long                                  float64
	}
	if err := json.Unmarshal(b, &list); err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	now := env.Now().Unix()
	var out []*model.Event
	for _, v := range list {
		color := strings.ToLower(v.ColorCode)
		if color != "yellow" && color != "orange" && color != "red" {
			continue
		}
		e := &model.Event{
			ID: "hans:" + v.VNum, Src: "hans", Kind: model.Volcano, Title: v.VName + " volcano, United States", Place: v.Region,
			T0: now, T1: now, Upd: now, Open: true, Geo: true, Lat: v.Lat, Lon: v.Long, URL: safeURL(v.VURL),
			Props: map[string]any{"color": color, "alertLevel": sentence(v.AlertLevel), "volcano": geo.Fold(v.VName)},
		}
		if t := unix(v.AlertDate); t > 0 {
			e.T0 = t
		} else {
			e.Props["onset"] = "unknown"
		}
		if v.NoticeSynopsis != nil {
			e.Note = plain(*v.NoticeSynopsis, 420)
		}
		out = append(out, locate(env, e, 300))
	}
	return &Result{Events: out, Count: len(list)}, nil
}

// ---------------------------------------------------------------- NHC

// ParseNHC reads the US National Hurricane Center's active storm list.
func ParseNHC(b []byte, env *Env) (*Result, error) {
	var doc struct {
		ActiveStorms []struct {
			ID             string
			Name           string
			Classification string
			Intensity      string
			Pressure       string
			Latitude       float64 `json:"latitudeNumeric"`
			Longitude      float64 `json:"longitudeNumeric"`
			LastUpdate     string
		}
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	class := map[string]string{"HU": "Hurricane", "MH": "Major hurricane", "TS": "Tropical storm", "TD": "Tropical depression", "STS": "Subtropical storm", "PTC": "Potential cyclone"}
	var out []*model.Event
	for _, s := range doc.ActiveStorms {
		t := unix(s.LastUpdate)
		if t == 0 || !validPoint(s.Latitude, s.Longitude) {
			continue
		}
		c := class[s.Classification]
		if c == "" {
			c = "Storm"
		}
		wind := numOr(s.Intensity, 0)
		out = append(out, locate(env, &model.Event{
			ID: "nhc:" + s.ID, Src: "nhc", Kind: model.Storm, Title: c + " " + s.Name, T0: t, T1: t, Upd: t, Open: true, Geo: true,
			Lat: s.Latitude, Lon: s.Longitude, Mag: wind, Now: wind, Unit: "kts", URL: "https://www.nhc.noaa.gov/",
			Track: []model.TrackPoint{{T: t, Lat: s.Latitude, Lon: s.Longitude, Wind: wind}},
			Props: map[string]any{"pressure": numOr(s.Pressure, 0)},
		}, 300))
	}
	return eventsResult(out), nil
}

// ---------------------------------------------------------------- NASA FIRMS

// Hotspot is one satellite thermal detection.
type Hotspot struct {
	Lat, Lon, FRP float64
	T             int64
	Sure          bool
}

// ParseFIRMS streams the active fire CSV. Low-confidence pixels, mostly sun
// glint, are dropped.
func ParseFIRMS(r io.Reader) ([]Hotspot, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<16), 1<<20)
	if !sc.Scan() {
		return nil, fmt.Errorf("unexpected format: empty file")
	}
	col := map[string]int{}
	for i, h := range strings.Split(strings.TrimSpace(sc.Text()), ",") {
		col[h] = i
	}
	for _, k := range []string{"latitude", "longitude", "acq_date", "acq_time", "confidence", "frp"} {
		if _, ok := col[k]; !ok {
			return nil, fmt.Errorf("unexpected format: no %s column", k)
		}
	}
	out := make([]Hotspot, 0, 1<<16)
	for sc.Scan() {
		f := strings.Split(sc.Text(), ",")
		if len(f) < len(col) {
			continue
		}
		conf := f[col["confidence"]]
		if conf == "low" || conf == "l" {
			continue
		}
		hhmm := f[col["acq_time"]]
		for len(hhmm) < 4 {
			hhmm = "0" + hhmm
		}
		t := unix(f[col["acq_date"]] + "T" + hhmm[:2] + ":" + hhmm[2:4] + "Z")
		h := Hotspot{Lat: num(f[col["latitude"]]), Lon: num(f[col["longitude"]]), FRP: numOr(f[col["frp"]], 0), T: t, Sure: conf == "high" || conf == "h"}
		if t > 0 && validPoint(h.Lat, h.Lon) {
			out = append(out, h)
		}
	}
	return out, sc.Err()
}

type fireCell struct {
	n             int
	frp, lat, lon float64 // lat and lon are weighted by radiative power
	peak          float64
	t0, t1        int64
	parent        [2]int
	south, north  float64
	west, east    float64
	pass          map[int64]float64 // megawatts by acquisition time
}

// brightest returns the power seen in the strongest single overpass. Adding
// passes together would count the same flames several times a day.
func brightest(pass map[int64]float64) float64 {
	times := make([]int64, 0, len(pass))
	for t := range pass {
		times = append(times, t)
	}
	slices.Sort(times)
	var best, sum float64
	for i, t := range times {
		if i > 0 && t-times[i-1] > 600 {
			sum = 0
		}
		sum += pass[t]
		best = math.Max(best, sum)
	}
	return best
}

const fireCellDeg = 0.1 // about 11 km

// ClusterFires groups neighbouring detections into fire events. static holds
// cells that burn almost every day, which are gas flares, steelworks and
// lava lakes rather than wildfires.
func ClusterFires(spots []Hotspot, static map[[2]int]bool) []*model.Event {
	cells := map[[2]int]*fireCell{}
	for _, h := range spots {
		k := [2]int{int(math.Floor(h.Lat / fireCellDeg)), int(math.Floor(h.Lon / fireCellDeg))}
		if static[k] {
			continue
		}
		c := cells[k]
		if c == nil {
			c = &fireCell{t0: h.T, t1: h.T, parent: k, south: h.Lat, north: h.Lat, west: h.Lon, east: h.Lon, pass: map[int64]float64{}}
			cells[k] = c
		}
		w := math.Max(h.FRP, 0.1)
		c.n++
		c.frp += w
		c.lat += h.Lat * w
		c.lon += h.Lon * w
		c.peak = math.Max(c.peak, h.FRP)
		c.pass[h.T] += h.FRP
		c.t0, c.t1 = min(c.t0, h.T), max(c.t1, h.T)
		c.south, c.north = math.Min(c.south, h.Lat), math.Max(c.north, h.Lat)
		c.west, c.east = math.Min(c.west, h.Lon), math.Max(c.east, h.Lon)
	}
	// Union-find over cells that touch and both hold a real concentration.
	// Without the density gate, savanna burning season chains half a continent
	// into one "fire".
	dense := func(c *fireCell) bool { return c != nil && (c.n >= 3 || c.frp >= 40) }
	var find func(k [2]int) [2]int
	find = func(k [2]int) [2]int {
		c := cells[k]
		if c.parent != k {
			c.parent = find(c.parent)
		}
		return c.parent
	}
	size := map[[2]int]int{}
	keys := make([][2]int, 0, len(cells))
	for k, c := range cells {
		if dense(c) {
			keys = append(keys, k)
			size[k] = 1
		}
	}
	sort.Slice(keys, func(i, j int) bool { // strongest first, so big fires seed their cluster
		a, b := cells[keys[i]], cells[keys[j]]
		if a.frp != b.frp {
			return a.frp > b.frp
		}
		return keys[i][0]*10000+keys[i][1] < keys[j][0]*10000+keys[j][1]
	})
	const maxCells = 12 // about 35 km across
	for _, k := range keys {
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				n := [2]int{k[0] + dy, k[1] + dx}
				if !dense(cells[n]) {
					continue
				}
				a, b := find(k), find(n)
				if a != b && size[a]+size[b] <= maxCells {
					if cells[b].frp > cells[a].frp {
						a, b = b, a
					}
					cells[b].parent = a
					size[a] += size[b]
				}
			}
		}
	}
	groups := map[[2]int][]*fireCell{}
	for _, k := range keys {
		r := find(k)
		groups[r] = append(groups[r], cells[k])
	}
	var out []*model.Event
	for root, g := range groups {
		var n int
		var frp, lat, lon, peak float64
		t0, t1 := g[0].t0, g[0].t1
		box := [4]float64{g[0].south, g[0].west, g[0].north, g[0].east}
		pass := map[int64]float64{}
		for _, c := range g {
			for t, mw := range c.pass {
				pass[t] += mw
			}
			n += c.n
			frp += c.frp
			lat += c.lat
			lon += c.lon
			peak = math.Max(peak, c.peak)
			t0, t1 = min(t0, c.t0), max(t1, c.t1)
			box = [4]float64{math.Min(box[0], c.south), math.Min(box[1], c.west), math.Max(box[2], c.north), math.Max(box[3], c.east)}
		}
		if frp < 250 && n < 40 {
			continue
		}
		out = append(out, &model.Event{
			ID: fmt.Sprintf("firms:%d:%d:%d", t0/86400, root[0], root[1]), Src: "firms", Kind: model.Fire, T0: t0, T1: t1, Upd: t1, Open: true, Geo: true,
			Lat: round(lat/frp, 3), Lon: round(lon/frp, 3), Radius: round(math.Max(2, geo.Km(box[0], box[1], box[2], box[3])/2), 1),
			Mag: round(brightest(pass), 0), Unit: "MW", URL: "https://firms.modaps.eosdis.nasa.gov/map/",
			Props: map[string]any{"detections": n, "peak": round(peak, 0)},
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Mag > out[j].Mag })
	return out
}

// StaticHeat finds cells detected on at least six of the last seven days.
func StaticHeat(spots []Hotspot) map[[2]int]bool {
	days := map[[2]int]map[int64]bool{}
	for _, h := range spots {
		k := [2]int{int(math.Floor(h.Lat / fireCellDeg)), int(math.Floor(h.Lon / fireCellDeg))}
		if days[k] == nil {
			days[k] = map[int64]bool{}
		}
		days[k][h.T/86400] = true
	}
	out := map[[2]int]bool{}
	for k, d := range days {
		if len(d) >= 6 {
			out[k] = true
		}
	}
	return out
}

// packFires encodes detections for the globe: 12 bytes each, little endian
// (float32 lat, float32 lon, uint16 megawatts x10, uint8 age in hours, flags).
func packFires(spots []Hotspot, now int64) []byte {
	b := make([]byte, 0, len(spots)*12)
	for _, h := range spots {
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(float32(h.Lat)))
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(float32(h.Lon)))
		b = binary.LittleEndian.AppendUint16(b, uint16(math.Min(65535, h.FRP*10)))
		var flags byte
		if h.Sure {
			flags = 1
		}
		b = append(b, byte(max(0, min(255, (now-h.T)/3600))), flags)
	}
	return b
}

// nameFire says where a fire burns. The sources name most fires by the country
// alone, which is little help in Brazil, and some by the country next to it.
func nameFire(env *Env, e *model.Event, what string) {
	c := env.Geo.ByISO3(e.ISO3)
	if c == nil {
		return
	}
	e.Place, e.Title = c.Name, what+" in "+c.Name
	if at, km := env.Geo.NearestSpot(e.Lat, e.Lon, c.ISO3); km < 1000 {
		e.Place = at.From(e.Lat, e.Lon, km) + ", " + c.Name
		e.Title = what + ", " + e.Place
	}
}

// Renew brings an event that an older version stored up to date, or tells that
// it should be left behind. A fire gets the name it would have today.
func Renew(env *Env, e *model.Event) (keep bool) {
	switch {
	case e.Src == "gdelt":
		return renewNews(env, e)
	case e.Src == "firms" && e.Kind == model.Fire:
		nameFire(env, e, "Fire cluster")
	case strings.HasPrefix(e.Title, "Wildfire in ") && e.Kind == model.Fire && e.Geo:
		nameFire(env, e, "Wildfire")
	}
	return true
}

func finishFires(env *Env, events []*model.Event) []*model.Event {
	if len(events) > 400 {
		events = events[:400] // strongest first; the globe still shows every pixel
	}
	for _, e := range events {
		e.Title, e.Place = "Fire cluster, open water", "open water"
		nameFire(env, locate(env, e, 40), "Fire cluster")
	}
	return events
}

const firmsBase = "https://firms.modaps.eosdis.nasa.gov/data/active_fire/noaa-20-viirs-c2/csv/J1_VIIRS_C2_Global_"

// newFIRMS keeps the static heat mask between fetches of the daily file.
func newFIRMS() (daily, weekly func(context.Context, *Env) (*Result, error)) {
	var again atomic.Bool // the mask changed, so read the daily file afresh
	loadMask := func(env *Env) map[[2]int]bool {
		mask := map[[2]int]bool{}
		if b, _, _ := env.Store.GetKV("firms.static"); b != nil {
			var list [][2]int
			if json.Unmarshal(b, &list) == nil {
				for _, k := range list {
					mask[k] = true
				}
			}
		}
		return mask
	}
	daily = func(ctx context.Context, env *Env) (*Result, error) {
		r, err := env.HTTP.Get(ctx, egress.Req{URL: firmsBase + "24h.csv", Timeout: 150 * time.Second, Fresh: again.Swap(false)})
		if err != nil {
			return nil, err
		}
		if r.NotModified {
			return &Result{Same: true}, nil
		}
		spots, err := ParseFIRMS(bytes.NewReader(r.Body))
		if err != nil {
			return nil, err
		}
		now := env.Now().Unix()
		var events []*model.Event
		// Until the weekly file has shown which heat never goes out, every gas
		// flare would pass for a wildfire. The detections are still drawn.
		if mask := loadMask(env); len(mask) > 0 {
			events = finishFires(env, ClusterFires(spots, mask))
		}
		// NASA's "24 h" file reaches back to the start of yesterday. Counts and
		// the map cover the last 24 hours only, and so does "still burning".
		for _, e := range events {
			e.Open = e.T1 > now-86400
		}
		spots = slices.DeleteFunc(spots, func(h Hotspot) bool { return h.T <= now-86400 })
		return &Result{
			Events: events, Count: len(spots),
			Blobs:   map[string]Blob{"fires": {Type: "application/octet-stream", Data: packFires(spots, now), At: now}},
			Samples: []model.Sample{{Series: "fires.detections", T: now / 3600 * 3600, V: float64(len(spots))}},
		}, nil
	}
	// The weekly file does two jobs: it finds permanent heat sources, and it
	// gives the correlation engine a week of fire history on day one.
	weekly = func(ctx context.Context, env *Env) (*Result, error) {
		r, err := env.HTTP.Get(ctx, egress.Req{URL: firmsBase + "7d.csv", Timeout: 5 * time.Minute, Fresh: true})
		if err != nil {
			return nil, err
		}
		spots, err := ParseFIRMS(bytes.NewReader(r.Body))
		if err != nil {
			return nil, err
		}
		mask := StaticHeat(spots)
		list := make([][2]int, 0, len(mask))
		for k := range mask {
			list = append(list, k)
		}
		if b, err := json.Marshal(list); err == nil {
			if err := env.Store.SetKV("firms.static", env.Now().Unix(), b); err != nil {
				return nil, err
			}
			again.Store(true)
		}
		byDay := map[int64][]Hotspot{}
		for _, h := range spots {
			byDay[h.T/86400] = append(byDay[h.T/86400], h)
		}
		out := &Result{Count: len(spots)}
		today := env.Now().Unix() / 86400
		for d, s := range byDay {
			if d >= today-1 {
				continue // the 24-hour file covers these with fresher data
			}
			for _, e := range finishFires(env, ClusterFires(s, mask)) {
				e.Open = false
				out.Events = append(out.Events, e)
			}
		}
		return out, nil
	}
	return daily, weekly
}
