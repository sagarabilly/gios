package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"regexp"
	"strings"
	"time"

	"gios/internal/model"

	"github.com/coder/websocket"
)

func quakeTitle(mag float64, place string) string { return fmt.Sprintf("M %.1f, %s", mag, place) }

// ---------------------------------------------------------------- USGS

type usgsFeed struct {
	Features []struct {
		ID         string `json:"id"`
		Properties struct {
			Mag     *float64 `json:"mag"`
			Place   string   `json:"place"`
			Time    int64    `json:"time"`
			Updated int64    `json:"updated"`
			URL     string   `json:"url"`
			Felt    *int     `json:"felt"`
			MMI     *float64 `json:"mmi"`
			Alert   *string  `json:"alert"`
			Status  string   `json:"status"`
			Tsunami int      `json:"tsunami"`
			MagType string   `json:"magType"`
			Type    string   `json:"type"`
		} `json:"properties"`
		Geometry struct {
			Coordinates []float64 `json:"coordinates"`
		} `json:"geometry"`
	} `json:"features"`
}

// ParseUSGS reads the USGS GeoJSON summary and query formats.
func ParseUSGS(b []byte, env *Env) (*Result, error) {
	var f usgsFeed
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	var out []*model.Event
	for _, q := range f.Features {
		p := q.Properties
		if p.Mag == nil || *p.Mag < 1 || len(q.Geometry.Coordinates) < 3 || p.Type != "earthquake" {
			continue
		}
		lon, lat, depth := q.Geometry.Coordinates[0], q.Geometry.Coordinates[1], q.Geometry.Coordinates[2]
		e := &model.Event{
			ID: "usgs:" + q.ID, Src: "usgs", Kind: model.Quake, Title: quakeTitle(*p.Mag, p.Place), Place: p.Place,
			T0: p.Time / 1000, T1: p.Time / 1000, Upd: p.Updated / 1000, Geo: true, Lat: round(lat, 4), Lon: round(lon, 4),
			Depth: round(math.Max(0, depth), 1), Mag: round(*p.Mag, 1), Unit: p.MagType, URL: safeURL(p.URL),
			Props: map[string]any{"status": p.Status},
		}
		if p.Felt != nil {
			e.Props["felt"] = *p.Felt
		}
		if p.MMI != nil {
			e.Props["mmi"] = round(*p.MMI, 1)
		}
		if p.Alert != nil {
			e.Props["pager"] = *p.Alert
		}
		if p.Tsunami == 1 {
			e.Props["tsunamiFlag"] = true
		}
		out = append(out, locate(env, e, 300))
	}
	return eventsResult(out), nil
}

func usgsHistory(ctx context.Context, env *Env) (*Result, error) {
	from := env.Now().UTC().AddDate(-1, 0, 0).Format(time.DateOnly)
	r, err := env.get(ctx, "https://earthquake.usgs.gov/fdsnws/event/1/query?format=geojson&minmagnitude=4.5&orderby=time&starttime="+from)
	if err != nil {
		return nil, err
	}
	if r.NotModified {
		return &Result{Same: true}, nil
	}
	return ParseUSGS(r.Body, env)
}

// ---------------------------------------------------------------- EMSC

type emscFeature struct {
	ID         string `json:"id"`
	Properties struct {
		Time    string  `json:"time"`
		Updated string  `json:"lastupdate"`
		Region  string  `json:"flynn_region"`
		Lat     float64 `json:"lat"`
		Lon     float64 `json:"lon"`
		Depth   float64 `json:"depth"`
		Mag     float64 `json:"mag"`
		MagType string  `json:"magtype"`
		Auth    string  `json:"auth"`
		Type    string  `json:"evtype"`
	} `json:"properties"`
}

func (f emscFeature) event(env *Env) *model.Event {
	p := f.Properties
	t := unix(p.Time)
	if t == 0 || p.Mag < 2 || !validPoint(p.Lat, p.Lon) || (p.Type != "ke" && p.Type != "") {
		return nil
	}
	place := titleCase(p.Region)
	return locate(env, &model.Event{
		ID: "emsc:" + f.ID, Src: "emsc", Kind: model.Quake, Title: quakeTitle(p.Mag, place), Place: place,
		T0: t, T1: t, Upd: unix(p.Updated), Geo: true, Lat: p.Lat, Lon: p.Lon, Depth: math.Abs(p.Depth), Mag: round(p.Mag, 1), Unit: p.MagType,
		URL: "https://www.seismicportal.eu/eventdetails.html?unid=" + f.ID, Props: map[string]any{"network": p.Auth},
	}, 300)
}

// ParseEMSC reads the FDSN JSON format served by the seismic portal.
func ParseEMSC(b []byte, env *Env) (*Result, error) {
	var f struct{ Features []emscFeature }
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	var out []*model.Event
	for _, q := range f.Features {
		if e := q.event(env); e != nil {
			out = append(out, e)
		}
	}
	return eventsResult(out), nil
}

// StreamEMSC holds the EMSC live socket open and delivers each earthquake as
// soon as it is located, usually within a couple of minutes of the shaking.
func StreamEMSC(ctx context.Context, env *Env, deliver func(*Result), status func(up bool, note string)) {
	wait := 5 * time.Second
	for ctx.Err() == nil {
		err := func() error {
			dial, cancel := context.WithTimeout(ctx, 20*time.Second)
			defer cancel()
			ws, _, err := websocket.Dial(dial, "wss://www.seismicportal.eu/standing_order/websocket", &websocket.DialOptions{HTTPClient: env.HTTP.HTTP})
			if err != nil {
				return err
			}
			defer ws.CloseNow()
			ws.SetReadLimit(1 << 20)
			status(true, "listening")
			wait = 5 * time.Second
			go func() {
				for ctx.Err() == nil {
					time.Sleep(45 * time.Second)
					ping, stop := context.WithTimeout(ctx, 15*time.Second)
					err := ws.Ping(ping)
					stop()
					if err != nil {
						ws.CloseNow()
						return
					}
				}
			}()
			for {
				_, r, err := ws.Reader(ctx)
				if err != nil {
					return err
				}
				b, err := io.ReadAll(r)
				if err != nil {
					return err
				}
				var m struct {
					Action string      `json:"action"`
					Data   emscFeature `json:"data"`
				}
				if json.Unmarshal(b, &m) != nil {
					continue
				}
				if e := m.Data.event(env); e != nil {
					deliver(eventsResult([]*model.Event{e}))
				}
			}
		}()
		if ctx.Err() != nil {
			return
		}
		status(false, fmt.Sprintf("reconnecting: %v", err))
		select {
		case <-time.After(wait):
			wait = min(wait*2, 5*time.Minute)
		case <-ctx.Done():
			return
		}
	}
}

// ---------------------------------------------------------------- BMKG

type bmkgQuake struct {
	DateTime    string
	Coordinates string
	Magnitude   string
	Kedalaman   string // depth
	Wilayah     string // region
	Potensi     string // tsunami potential
	Dirasakan   string // felt intensities
}

var (
	bmkgPlace = regexp.MustCompile(`(?i)(\d+)\s*km\s+(barat\s*laut|barat\s*daya|timur\s*laut|tenggara|utara|selatan|barat|timur)\s+(.+)$`)
	bmkgDir   = map[string]string{"baratlaut": "NW", "baratdaya": "SW", "timurlaut": "NE", "tenggara": "SE", "utara": "N", "selatan": "S", "barat": "W", "timur": "E"}
)

// ParseBMKG reads both BMKG layouts: a single quake, or a list of them.
func ParseBMKG(b []byte, env *Env) (*Result, error) {
	var doc struct {
		Info struct {
			Gempa json.RawMessage `json:"gempa"`
		} `json:"Infogempa"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	var list []bmkgQuake
	if json.Unmarshal(doc.Info.Gempa, &list) != nil {
		var one bmkgQuake
		if err := json.Unmarshal(doc.Info.Gempa, &one); err != nil {
			return nil, fmt.Errorf("unexpected format: %w", err)
		}
		list = []bmkgQuake{one}
	}
	var out []*model.Event
	for _, q := range list {
		lat, lon, ok := strings.Cut(q.Coordinates, ",")
		t := unix(q.DateTime)
		la, lo, mag := num(lat), num(lon), num(q.Magnitude)
		if !ok || t == 0 || !validPoint(la, lo) || math.IsNaN(mag) {
			continue
		}
		place := q.Wilayah
		if m := bmkgPlace.FindStringSubmatch(place); m != nil {
			dir := bmkgDir[strings.ToLower(spaceRe.ReplaceAllString(m[2], ""))]
			where := m[3]
			if where == strings.ToUpper(where) {
				where = titleCase(strings.ReplaceAll(where, "-", ", "))
			}
			place = fmt.Sprintf("%s km %s of %s", m[1], dir, where)
		}
		e := &model.Event{
			ID: fmt.Sprintf("bmkg:%d", t), Src: "bmkg", Kind: model.Quake, Title: quakeTitle(mag, place), Place: place,
			T0: t, T1: t, Upd: t, Geo: true, Lat: la, Lon: lo, Depth: numOr(strings.TrimSuffix(q.Kedalaman, " km"), 0), Mag: mag, Unit: "M",
			URL: "https://www.bmkg.go.id/gempabumi/gempabumi-terkini", Props: map[string]any{},
		}
		if f := strings.TrimSpace(q.Dirasakan); f != "" && f != "-" {
			e.Props["feltAt"] = f
		}
		if p := strings.ToLower(q.Potensi); p != "" {
			e.Props["bmkgTsunami"] = strings.Contains(p, "potensi tsunami") && !strings.Contains(p, "tidak")
		}
		out = append(out, locate(env, e, 300))
	}
	return eventsResult(out), nil
}

func fetchBMKG(ctx context.Context, env *Env) (*Result, error) {
	all := &Result{Same: true}
	byID := map[string]*model.Event{}
	for _, f := range []string{"autogempa", "gempaterkini", "gempadirasakan"} {
		r, err := env.get(ctx, "https://data.bmkg.go.id/DataMKG/TEWS/"+f+".json")
		if err != nil {
			return nil, err
		}
		if r.NotModified {
			continue
		}
		p, err := ParseBMKG(r.Body, env)
		if err != nil {
			return nil, err
		}
		all.Same = false
		for _, e := range p.Events {
			if old := byID[e.ID]; old != nil { // the same quake appears in several lists
				for k, v := range old.Props {
					e.Props[k] = v
				}
			}
			byID[e.ID] = e
		}
	}
	for _, e := range byID {
		all.Events = append(all.Events, e)
	}
	all.Count = len(all.Events)
	return all, nil
}

// ---------------------------------------------------------------- JMA

var jmaCod = regexp.MustCompile(`^([+-]\d+(?:\.\d+)?)([+-]\d+(?:\.\d+)?)([+-]\d+)?/`)

// ParseJMA reads the bulletin list. A quake gets several bulletins; the list
// is newest first, so the first complete one for each event wins.
func ParseJMA(b []byte, env *Env) (*Result, error) {
	var list []struct {
		EID  string `json:"eid"`
		RDT  string `json:"rdt"`
		At   string `json:"at"`
		Cod  string `json:"cod"`
		Mag  string `json:"mag"`
		Maxi string `json:"maxi"`
		Name string `json:"en_anm"`
	}
	if err := json.Unmarshal(b, &list); err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	var out []*model.Event
	seen := map[string]bool{}
	for _, q := range list {
		m := jmaCod.FindStringSubmatch(q.Cod)
		mag, t := num(q.Mag), unix(q.At)
		if m == nil || math.IsNaN(mag) || t == 0 || seen[q.EID] {
			continue
		}
		seen[q.EID] = true
		place := q.Name
		if place == "" {
			place = "Japan region"
		}
		e := &model.Event{
			ID: "jma:" + q.EID, Src: "jma", Kind: model.Quake, Title: quakeTitle(mag, place), Place: place,
			T0: t, T1: t, Upd: unix(q.RDT), Geo: true, Lat: num(m[1]), Lon: num(m[2]), Depth: math.Abs(numOr(m[3], 0)) / 1000, Mag: mag, Unit: "Mj",
			URL: "https://www.jma.go.jp/bosai/map.html#contents=earthquake_map&lang=en", Props: map[string]any{},
		}
		if q.Maxi != "" {
			e.Props["shindo"] = q.Maxi
		}
		if validPoint(e.Lat, e.Lon) {
			out = append(out, locate(env, e, 300))
		}
	}
	return eventsResult(out), nil
}

// ---------------------------------------------------------------- tsunami

var (
	tsuCat = regexp.MustCompile(`Category:</strong>\s*([^<]+)`)
	tsuMag = regexp.MustCompile(`Magnitude:\s*</strong>\s*([\d.]+)\s*\((\w+)\)`)
	tsuTxt = regexp.MustCompile(`href="(https://www\.tsunami\.gov/[^"]+\.txt)"`)
)

// ParseTsunami reads a warning centre's Atom feed. Every bulletin names the
// earthquake it was issued for, which GIOS keeps as an attributed link.
func ParseTsunami(centre string) func([]byte, *Env) (*Result, error) {
	return func(b []byte, env *Env) (*Result, error) {
		items, err := parseFeed(b)
		if err != nil {
			return nil, err
		}
		var out []*model.Event
		for _, it := range items {
			lat, lon, t := num(it.Lat), num(it.Long), it.when()
			cat := tsuCat.FindStringSubmatch(it.Summary.Body)
			if cat == nil || t == 0 || !validPoint(lat, lon) {
				continue
			}
			c := strings.TrimSpace(cat[1])
			place := titleCase(plain(string(it.Title), 90))
			e := &model.Event{
				ID: fmt.Sprintf("tsu:%s:%d", centre, t), Src: "tsunami", Kind: model.Tsunami, Place: place,
				Title: "Tsunami " + strings.ToLower(c) + " statement, " + place, T0: t, T1: t, Upd: t, Geo: true, Lat: lat, Lon: lon,
				URL: "https://www.tsunami.gov/", Props: map[string]any{"category": c, "centre": centre, "qlat": lat, "qlon": lon},
			}
			switch strings.ToLower(c) {
			case "warning", "threat":
				e.Title = "TSUNAMI WARNING, " + place
				e.T1 = t + 6*3600
			case "watch", "advisory":
				e.Title = "Tsunami " + strings.ToLower(c) + ", " + place
				e.T1 = t + 3*3600
			}
			if m := tsuMag.FindStringSubmatch(it.Summary.Body); m != nil {
				e.Props["qmag"] = numOr(m[1], 0)
			}
			if m := tsuTxt.FindStringSubmatch(it.Summary.Body); m != nil {
				e.URL = m[1]
			}
			out = append(out, locate(env, e, 500))
		}
		return eventsResult(out), nil
	}
}
