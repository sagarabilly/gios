package sources

import (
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
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"gios/internal/egress"
	"gios/internal/geo"
	"gios/internal/model"
	"gios/internal/store"
)

// ---------------------------------------------------------------- US NWS

var usStates = map[string]string{
	"AL": "Alabama", "AK": "Alaska", "AZ": "Arizona", "AR": "Arkansas", "CA": "California", "CO": "Colorado", "CT": "Connecticut", "DE": "Delaware", "DC": "Washington DC",
	"FL": "Florida", "GA": "Georgia (US)", "HI": "Hawaii", "ID": "Idaho", "IL": "Illinois", "IN": "Indiana", "IA": "Iowa", "KS": "Kansas", "KY": "Kentucky", "LA": "Louisiana",
	"ME": "Maine", "MD": "Maryland", "MA": "Massachusetts", "MI": "Michigan", "MN": "Minnesota", "MS": "Mississippi", "MO": "Missouri", "MT": "Montana", "NE": "Nebraska",
	"NV": "Nevada", "NH": "New Hampshire", "NJ": "New Jersey", "NM": "New Mexico", "NY": "New York", "NC": "North Carolina", "ND": "North Dakota", "OH": "Ohio", "OK": "Oklahoma",
	"OR": "Oregon", "PA": "Pennsylvania", "PR": "Puerto Rico", "RI": "Rhode Island", "SC": "South Carolina", "SD": "South Dakota", "TN": "Tennessee", "TX": "Texas", "UT": "Utah",
	"VT": "Vermont", "VA": "Virginia", "WA": "Washington", "WV": "West Virginia", "WI": "Wisconsin", "WY": "Wyoming", "GU": "Guam",
}

var usCentre = map[string][2]float64{
	"AL": {32.8, -86.8}, "AK": {61.5, -150}, "AZ": {33.6, -111.8}, "AR": {34.8, -92.4}, "CA": {36.5, -119.5}, "CO": {39.2, -105.2}, "CT": {41.6, -72.7}, "DE": {39, -75.5}, "DC": {38.9, -77},
	"FL": {28.2, -81.8}, "GA": {33, -83.6}, "HI": {20.8, -157}, "ID": {44.2, -114.5}, "IL": {40, -89.2}, "IN": {39.9, -86.3}, "IA": {42, -93.5}, "KS": {38.5, -98}, "KY": {37.6, -85.3},
	"LA": {31, -92}, "ME": {45.2, -69}, "MD": {39, -76.7}, "MA": {42.3, -71.8}, "MI": {43.5, -84.7}, "MN": {46, -94.3}, "MS": {32.8, -89.7}, "MO": {38.4, -92.5}, "MT": {47, -109.6},
	"NE": {41.5, -99.8}, "NV": {39.3, -116.7}, "NH": {43.7, -71.6}, "NJ": {40.2, -74.7}, "NM": {34.4, -106.1}, "NY": {42.9, -75.5}, "NC": {35.6, -79.4}, "ND": {47.5, -100.5},
	"OH": {40.3, -82.8}, "OK": {35.6, -97.5}, "OR": {44, -120.6}, "PA": {40.9, -77.8}, "PR": {18.2, -66.4}, "RI": {41.7, -71.6}, "SC": {33.9, -80.9}, "SD": {44.4, -100.2}, "TN": {35.9, -86.4},
	"TX": {31.5, -99.3}, "UT": {39.3, -111.7}, "VT": {44, -72.7}, "VA": {37.5, -78.9}, "WA": {47.4, -120.4}, "WV": {38.6, -80.6}, "WI": {44.6, -89.9}, "WY": {43, -107.5}, "GU": {13.4, 144.8},
}

type warnGroup struct {
	event, region, iso3 string
	lat, lon            float64
	n, located          int
	t0, t1, upd         int64
	severity            int // CAP: 4 extreme, 3 severe, 2 moderate, 1 minor
	note, url           string
	areas               []string
}

func (g *warnGroup) toEvent(src string) *model.Event {
	kind := model.Weather
	if l := strings.ToLower(g.event); strings.Contains(l, "flood") {
		kind = model.Flood
	}
	e := &model.Event{
		ID: fmt.Sprintf("%s:%s", src, hash(g.event+"|"+g.region+"|"+strconv.FormatInt(g.t0/86400, 10))), Src: src, Kind: kind,
		Title: g.event + ", " + g.region, Place: g.region, Note: g.note, T0: g.t0, T1: max(g.t0, g.t1), Upd: g.upd, Open: true,
		Geo: true, Lat: round(g.lat, 3), Lon: round(g.lon, 3), ISO3: g.iso3, URL: g.url,
		Props: map[string]any{"areas": g.n, "capSeverity": g.severity},
	}
	if len(g.areas) > 0 {
		e.Props["where"] = strings.Join(g.areas[:min(len(g.areas), 8)], "; ")
	}
	return e
}

// ParseNWS groups thousands of county-level US warnings by type and state.
func ParseNWS(b []byte, env *Env) (*Result, error) {
	var doc struct {
		Features []struct {
			Geometry *struct {
				Type        string
				Coordinates json.RawMessage
			}
			Properties struct {
				Event, Headline, Severity, AreaDesc, Sent, Onset, Ends, Expires string
				Geocode                                                         struct{ UGC []string }
			}
		}
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	groups := map[string]*warnGroup{}
	for _, f := range doc.Features {
		p := f.Properties
		states := map[string]int{}
		for _, u := range p.Geocode.UGC {
			if len(u) > 2 && usStates[u[:2]] != "" {
				states[u[:2]]++
			}
		}
		for st, zones := range states {
			key := p.Event + "|" + st
			g := groups[key]
			t0 := unix(p.Onset)
			if t0 == 0 {
				t0 = unix(p.Sent)
			}
			if g == nil {
				g = &warnGroup{event: p.Event, region: usStates[st], iso3: "USA", t0: t0, note: plain(p.Headline, 200), url: "https://www.weather.gov/alerts"}
				groups[key] = g
			}
			g.n += zones
			g.t0 = min(g.t0, t0)
			g.t1 = max(g.t1, unix(p.Ends), unix(p.Expires))
			g.upd = max(g.upd, unix(p.Sent))
			g.severity = max(g.severity, map[string]int{"Extreme": 4, "Severe": 3, "Moderate": 2}[p.Severity])
			if len(g.areas) < 8 {
				g.areas = append(g.areas, plain(strings.Split(p.AreaDesc, ";")[0], 60))
			}
			var poly [][][2]float64
			if f.Geometry != nil && f.Geometry.Type == "Polygon" && len(states) == 1 && json.Unmarshal(f.Geometry.Coordinates, &poly) == nil && len(poly) > 0 && len(poly[0]) > 2 {
				var la, lo float64
				for _, c := range poly[0] {
					la, lo = la+c[1], lo+c[0]
				}
				n := float64(len(poly[0]))
				g.lat, g.lon = g.lat+la/n, g.lon+lo/n
				g.located++
			}
		}
	}
	var out []*model.Event
	for key, g := range groups {
		if g.located > 0 {
			g.lat, g.lon = g.lat/float64(g.located), g.lon/float64(g.located)
		} else {
			c := usCentre[key[strings.LastIndex(key, "|")+1:]]
			g.lat, g.lon = c[0], c[1]
		}
		out = append(out, g.toEvent("nws"))
	}
	return &Result{Events: out, Count: len(doc.Features)}, nil
}

// ---------------------------------------------------------------- WMO SWIC

// ParseWMO groups the World Meteorological Organization's worldwide warning
// list by country, region and type. The US and Indonesia have richer feeds of
// their own and are skipped here.
func ParseWMO(b []byte, env *Env) (*Result, error) {
	var doc struct {
		Items []struct {
			Event, Headline, Sent, Expires, Effective, AreaDesc, CapURL, URL string
			S                                                                int
		}
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	now := env.Now().Unix()
	groups := map[string]*warnGroup{}
	perCountry := map[string]int{}
	for _, it := range doc.Items {
		link := it.CapURL + it.URL
		if len(link) < 2 {
			continue
		}
		c := env.Geo.ByISO2(link[:2])
		if c == nil || c.ISO3 == "USA" || c.ISO3 == "IDN" {
			continue
		}
		exp := unix(it.Expires)
		if exp > 0 && exp < now {
			continue
		}
		perCountry[c.ISO3]++
		if it.S < 3 && !(it.S == 2 && slices.Contains(env.Geo.Watched(), c.ISO3)) {
			continue
		}
		name := warnName(it.Event)
		// Chinese titles carry the province: "Bozhou Meteorological Observatory…".
		region, lat, lon := c.Name, c.Lat, c.Lon
		for _, m := range env.Geo.Mentions(plain(it.AreaDesc, 120) + ". " + plain(it.Headline, 160)) {
			if m.Specific && m.ISO3 == c.ISO3 {
				region, lat, lon = titleCase(m.Name)+", "+c.Name, m.Lat, m.Lon
				break
			}
		}
		key := c.ISO3 + "|" + name + "|" + region
		g := groups[key]
		t0 := unix(it.Effective)
		if t0 == 0 {
			t0 = unix(it.Sent)
		}
		if t0 == 0 {
			continue
		}
		if g == nil {
			g = &warnGroup{event: name, region: region, iso3: c.ISO3, lat: lat, lon: lon, t0: t0, note: plain(it.Headline, 220), url: "https://severeweather.wmo.int/"}
			groups[key] = g
		}
		g.n++
		g.t0, g.t1, g.upd = min(g.t0, t0), max(g.t1, exp), max(g.upd, unix(it.Sent))
		g.severity = max(g.severity, it.S)
		if a := plain(it.AreaDesc, 60); a != "" && len(g.areas) < 8 {
			g.areas = append(g.areas, a)
		}
	}
	res := &Result{Count: len(doc.Items)}
	for _, g := range groups {
		res.Events = append(res.Events, g.toEvent("wmo"))
	}
	for iso, n := range perCountry {
		res.Samples = append(res.Samples, model.Sample{Series: "warn." + iso, T: now / 3600 * 3600, V: float64(n)})
	}
	return res, nil
}

// ---------------------------------------------------------------- BMKG warnings

type province struct {
	en       string
	lat, lon float64
}

var provinces = map[string]province{
	"aceh": {"Aceh", 4.7, 96.7}, "sumatera utara": {"North Sumatra", 2.6, 99}, "sumatera barat": {"West Sumatra", -0.8, 100.6}, "riau": {"Riau", 0.5, 101.8}, "kepulauan riau": {"Riau Islands", 0.9, 104.5},
	"jambi": {"Jambi", -1.6, 102.8}, "bengkulu": {"Bengkulu", -3.6, 102.3}, "sumatera selatan": {"South Sumatra", -3.3, 104}, "kepulauan bangka belitung": {"Bangka Belitung", -2.5, 106.4},
	"bangka belitung": {"Bangka Belitung", -2.5, 106.4}, "lampung": {"Lampung", -4.9, 105}, "banten": {"Banten", -6.4, 106.1}, "dki jakarta": {"Jakarta", -6.2, 106.85}, "jakarta": {"Jakarta", -6.2, 106.85},
	"jawa barat": {"West Java", -6.9, 107.6}, "jawa tengah": {"Central Java", -7.2, 110}, "di yogyakarta": {"Yogyakarta", -7.8, 110.4}, "yogyakarta": {"Yogyakarta", -7.8, 110.4}, "jawa timur": {"East Java", -7.7, 112.7},
	"bali": {"Bali", -8.4, 115.2}, "nusa tenggara barat": {"West Nusa Tenggara", -8.7, 117.4}, "nusa tenggara timur": {"East Nusa Tenggara", -8.7, 121.1}, "kalimantan barat": {"West Kalimantan", -0.1, 111},
	"kalimantan tengah": {"Central Kalimantan", -1.7, 113.4}, "kalimantan selatan": {"South Kalimantan", -3.1, 115.4}, "kalimantan timur": {"East Kalimantan", 0.5, 116.4}, "kalimantan utara": {"North Kalimantan", 3.1, 116.9},
	"sulawesi utara": {"North Sulawesi", 1.3, 124.8}, "gorontalo": {"Gorontalo", 0.7, 122.4}, "sulawesi tengah": {"Central Sulawesi", -1.4, 121.4}, "sulawesi barat": {"West Sulawesi", -2.8, 119.2},
	"sulawesi selatan": {"South Sulawesi", -4, 120}, "sulawesi tenggara": {"Southeast Sulawesi", -4.1, 122.2}, "maluku": {"Maluku", -3.2, 129}, "maluku utara": {"North Maluku", 1, 127.8},
	"papua barat": {"West Papua", -1.3, 133.2}, "papua barat daya": {"Southwest Papua", -1, 131.3}, "papua": {"Papua", -2.9, 139.5}, "papua tengah": {"Central Papua", -3.7, 136.5},
	"papua pegunungan": {"Highland Papua", -4.1, 139.5}, "papua selatan": {"South Papua", -7, 139.5},
}

var (
	bmkgSpan  = regexp.MustCompile(`(\d{1,2} \w+ \d{4}), (\d{2}:\d{2}) (WITA|WIB|WIT)`)
	bmkgWords = strings.NewReplacer("hujan sangat lebat", "Very heavy rain", "hujan lebat", "Heavy rain", "hujan sedang", "Moderate rain", "disertai", "with", "petir", "lightning", "angin kencang", "strong wind", "dan", "and", "puting beliung", "waterspout risk")
	bmkgZone  = map[string]int{"WIB": 7, "WITA": 8, "WIT": 9}
)

// ParseBMKGWarn reads BMKG's nowcast warnings, one per province, in English.
func ParseBMKGWarn(b []byte, env *Env) (*Result, error) {
	items, err := parseFeed(b)
	if err != nil {
		return nil, err
	}
	var out []*model.Event
	for _, it := range items {
		what, where, ok := strings.Cut(strings.ToLower(strings.TrimSpace(string(it.Title))), " di ")
		p, known := provinces[strings.TrimSpace(where)]
		if !ok || !known {
			continue
		}
		var ts []int64
		for _, m := range bmkgSpan.FindAllStringSubmatch(it.Desc, 2) {
			if t, err := time.Parse("2 January 2006 15:04", m[1]+" "+m[2]); err == nil {
				ts = append(ts, t.Unix()-int64(bmkgZone[m[3]])*3600)
			}
		}
		if len(ts) == 0 {
			continue
		}
		name := sentence(bmkgWords.Replace(what))
		area := ""
		if i := strings.Index(it.Desc, "khususnya di "); i > 0 {
			area = titleCase(strings.SplitN(it.Desc[i+13:], ".", 2)[0])
		}
		out = append(out, &model.Event{
			ID: "bmkgw:" + hash(it.Link), Src: "bmkgw", Kind: model.Weather, Title: name + ", " + p.en, Place: p.en, T0: ts[0], T1: ts[len(ts)-1], Upd: ts[0], Open: true,
			Geo: true, Lat: p.lat, Lon: p.lon, ISO3: "IDN", URL: "https://www.bmkg.go.id/cuaca/peringatan-dini-cuaca",
			Props: map[string]any{"areas": strings.Count(area, ",") + 1, "capSeverity": 2, "where": plain(area, 200)},
		})
	}
	return eventsResult(out), nil
}

// ---------------------------------------------------------------- Open-Meteo

// CityNow is the current state of one monitored city.
type CityNow struct {
	ID     int      `json:"id"`
	T      int64    `json:"t"`
	Temp   *float64 `json:"temp"`
	Feels  *float64 `json:"feels"`
	RH     *float64 `json:"rh"`
	Rain   *float64 `json:"rain"`
	Code   *float64 `json:"code"`
	Cloud  *float64 `json:"cloud"`
	Press  *float64 `json:"press"`
	Wind   *float64 `json:"wind"` // knots
	Dir    *float64 `json:"dir"`
	Day    *float64 `json:"day"`
	AQI    *float64 `json:"aqi"`
	PM25   *float64 `json:"pm25"`
	PM10   *float64 `json:"pm10"`
	O3     *float64 `json:"o3"`
	NO2    *float64 `json:"no2"`
	SO2    *float64 `json:"so2"`
	CO     *float64 `json:"co"`
	Dust   *float64 `json:"dust"`
	UV     *float64 `json:"uv"`
	Norm   *float64 `json:"norm"` // mean temperature at this hour over the last 30 days
	AQNorm *float64 `json:"aqNorm"`
}

func coords(cs []geo.City) string {
	la, lo := make([]string, len(cs)), make([]string, len(cs))
	for i, c := range cs {
		la[i], lo[i] = strconv.FormatFloat(c.Lat, 'f', 3, 64), strconv.FormatFloat(c.Lon, 'f', 3, 64)
	}
	return "latitude=" + strings.Join(la, ",") + "&longitude=" + strings.Join(lo, ",")
}

const cityBatch = 48

// eachBatch walks the cities in request-sized groups. unitCost is Open-Meteo's
// own price for one location, so the budget matches what they count.
func eachBatch(ctx context.Context, env *Env, cities []geo.City, base string, unitCost float64, each func(c geo.City, raw json.RawMessage)) error {
	for i := 0; i < len(cities); i += cityBatch {
		cs := cities[i:min(i+cityBatch, len(cities))]
		r, err := env.HTTP.Get(ctx, egress.Req{URL: base + "&" + coords(cs), Cost: int(math.Ceil(unitCost * float64(len(cs)))), Fresh: true, Timeout: 60 * time.Second})
		if err != nil {
			return err
		}
		var rows []json.RawMessage
		if err := json.Unmarshal(r.Body, &rows); err != nil || len(rows) != len(cs) {
			return fmt.Errorf("unexpected format: %d of %d locations", len(rows), len(cs))
		}
		for j, raw := range rows {
			each(cs[j], raw)
		}
	}
	return nil
}

func latestCities(env *Env) map[int]*CityNow {
	out := map[int]*CityNow{}
	if b, _, _ := env.Store.GetKV("cities"); b != nil {
		var list []*CityNow
		if json.Unmarshal(b, &list) == nil {
			for _, c := range list {
				out[c.ID] = c
			}
		}
	}
	return out
}

var (
	cityLock  sync.Mutex
	cityAsked = map[string]int64{} // when each value of each city last came in
)

// due leaves out the cities that were asked about a moment ago, so that adding
// a country costs no more requests than its own cities need.
func due(env *Env, what string, every time.Duration) []geo.City {
	cityLock.Lock()
	defer cityLock.Unlock()
	now := env.Now().Unix()
	return slices.DeleteFunc(slices.Clone(env.Geo.Cities()), func(c geo.City) bool {
		t, known := cityAsked[fmt.Sprintf("%s.%d", what, c.ID)]
		return known && now >= t && float64(now-t) < 0.8*every.Seconds()
	})
}

func answered(env *Env, what string, cities []geo.City) {
	cityLock.Lock()
	defer cityLock.Unlock()
	for _, c := range cities {
		cityAsked[fmt.Sprintf("%s.%d", what, c.ID)] = env.Now().Unix()
	}
}

const (
	weatherAPI = "https://api.open-meteo.com/v1/forecast?timeformat=unixtime"
	airAPI     = "https://air-quality-api.open-meteo.com/v1/air-quality?timeformat=unixtime"
)

// month reads what one hourly value of some cities was over thirty days.
func month(ctx context.Context, env *Env, cities []geo.City, base, field, prefix string, res *Result) (map[int][]store.Point, error) {
	now := env.Now().Unix()
	out := map[int][]store.Point{}
	const price = 31.0 / 14 // Open-Meteo prices history per two weeks
	err := eachBatch(ctx, env, cities, base+"&hourly="+field+"&past_days=30&forecast_days=1", price, func(c geo.City, raw json.RawMessage) {
		var d struct{ Hourly map[string][]*float64 }
		if json.Unmarshal(raw, &d) != nil {
			return
		}
		times := d.Hourly["time"]
		pts := []store.Point{}
		for i, v := range d.Hourly[field] {
			if v == nil || i >= len(times) || times[i] == nil || int64(*times[i]) > now {
				continue
			}
			pts = append(pts, store.Point{T: int64(*times[i]), V: *v})
			res.Samples = append(res.Samples, model.Sample{Series: fmt.Sprintf("%s.%d", prefix, c.ID), T: int64(*times[i]), V: *v})
		}
		out[c.ID] = pts
	})
	return out, err
}

// newcomers finds the cities of added countries that have no month on record
// yet. The first twelve countries get theirs on the first launch.
func newcomers(ctx context.Context, env *Env, prefix string) []geo.City {
	now := env.Now().Unix()
	var out []geo.City
	for _, iso := range env.Geo.Added() {
		for _, c := range env.Geo.CitiesOf(iso) {
			if p, err := env.Store.Series(ctx, fmt.Sprintf("%s.%d", prefix, c.ID), now-30*86400, now); err == nil && len(p) < 48 {
				out = append(out, c)
			}
		}
	}
	return out
}

// pastMonth gives the thirty days that an hour of a city is held against, from
// what was just read or else from the record.
func pastMonth(ctx context.Context, env *Env, fresh map[int][]store.Point, prefix string, city int, hour int64) []store.Point {
	if p := fresh[city]; len(p) > 0 {
		return slices.DeleteFunc(slices.Clone(p), func(x store.Point) bool { return x.T >= hour })
	}
	p, err := env.Store.Series(ctx, fmt.Sprintf("%s.%d", prefix, city), hour-30*86400, hour-1)
	if err != nil {
		return nil
	}
	return p
}

// mergeCities applies one feed's changes to the shared table. Weather and air
// arrive separately, often at the same moment, so each change is made to the
// newest copy and never to one read before the download began.
func mergeCities(env *Env, changes map[int]func(*CityNow)) (Blob, error) {
	cityLock.Lock()
	defer cityLock.Unlock()
	m := latestCities(env)
	for id, change := range changes {
		if m[id] == nil {
			m[id] = &CityNow{ID: id}
		}
		change(m[id])
	}
	list := make([]*CityNow, 0, len(m))
	for _, c := range env.Geo.Cities() { // and none of a country that is no longer watched
		if m[c.ID] != nil {
			list = append(list, m[c.ID])
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	b, err := json.Marshal(list)
	if err != nil {
		return Blob{}, err
	}
	at := env.Now().Unix()
	return Blob{Type: "application/json", Data: b, At: at, Turn: made.Add(1)}, env.Store.SetKV("cities", at, b)
}

func fetchCityWeather(ctx context.Context, env *Env) (*Result, error) {
	changes := map[int]func(*CityNow){}
	res := &Result{}
	fresh, err := month(ctx, env, newcomers(ctx, env, "temp"), weatherAPI, "temperature_2m", "temp", res)
	if err != nil { // the present matters more, and the month is asked for again next time
		*res = Result{}
	}
	cities := due(env, "temp", time.Hour)
	base := weatherAPI + "&wind_speed_unit=kn&current=temperature_2m,relative_humidity_2m,apparent_temperature,is_day,precipitation,weather_code,cloud_cover,pressure_msl,wind_speed_10m,wind_direction_10m"
	err = eachBatch(ctx, env, cities, base, 1, func(c geo.City, raw json.RawMessage) {
		var d struct {
			Current struct {
				Time  int64
				T     *float64 `json:"temperature_2m"`
				RH    *float64 `json:"relative_humidity_2m"`
				Feels *float64 `json:"apparent_temperature"`
				Day   *float64 `json:"is_day"`
				Rain  *float64 `json:"precipitation"`
				Code  *float64 `json:"weather_code"`
				Cloud *float64 `json:"cloud_cover"`
				Press *float64 `json:"pressure_msl"`
				Wind  *float64 `json:"wind_speed_10m"`
				Dir   *float64 `json:"wind_direction_10m"`
			}
		}
		if json.Unmarshal(raw, &d) != nil || d.Current.Time == 0 {
			return
		}
		w := d.Current
		var norm *float64
		if w.T != nil {
			hour := w.Time / 3600 * 3600
			res.Samples = append(res.Samples, model.Sample{Series: fmt.Sprintf("temp.%d", c.ID), T: hour, V: *w.T})
			norm = sameHourMean(pastMonth(ctx, env, fresh, "temp", c.ID, hour), hour)
		}
		changes[c.ID] = func(n *CityNow) {
			n.T, n.Temp, n.RH, n.Feels, n.Day, n.Rain, n.Code, n.Cloud, n.Press, n.Wind, n.Dir, n.Norm = w.Time, w.T, w.RH, w.Feels, w.Day, w.Rain, w.Code, w.Cloud, w.Press, w.Wind, w.Dir, norm
		}
		res.Count++
	})
	if err != nil {
		return nil, err
	}
	answered(env, "temp", cities)
	b, err := mergeCities(env, changes)
	res.Blobs = map[string]Blob{"cities": b}
	return res, err
}

func sameHourMean(past []store.Point, hour int64) *float64 {
	var sum float64
	n := 0
	for _, p := range past {
		if (hour-p.T)%86400 == 0 {
			sum += p.V
			n++
		}
	}
	if n < 5 {
		return nil
	}
	m := round(sum/float64(n), 1)
	return &m
}

func fetchCityAir(ctx context.Context, env *Env) (*Result, error) {
	changes := map[int]func(*CityNow){}
	res := &Result{}
	fresh, err := month(ctx, env, newcomers(ctx, env, "aqi"), airAPI, "us_aqi", "aqi", res)
	if err != nil {
		*res = Result{}
	}
	cities := due(env, "aqi", 2*time.Hour)
	base := airAPI + "&current=us_aqi,pm2_5,pm10,ozone,nitrogen_dioxide,sulphur_dioxide,carbon_monoxide,dust,uv_index"
	err = eachBatch(ctx, env, cities, base, 1, func(c geo.City, raw json.RawMessage) {
		var d struct {
			Current struct {
				Time int64
				AQI  *float64 `json:"us_aqi"`
				PM25 *float64 `json:"pm2_5"`
				PM10 *float64 `json:"pm10"`
				O3   *float64 `json:"ozone"`
				NO2  *float64 `json:"nitrogen_dioxide"`
				SO2  *float64 `json:"sulphur_dioxide"`
				CO   *float64 `json:"carbon_monoxide"`
				Dust *float64 `json:"dust"`
				UV   *float64 `json:"uv_index"`
			}
		}
		if json.Unmarshal(raw, &d) != nil || d.Current.Time == 0 || d.Current.AQI == nil {
			return
		}
		a := d.Current
		var norm *float64
		hour := a.Time / 3600 * 3600
		res.Samples = append(res.Samples, model.Sample{Series: fmt.Sprintf("aqi.%d", c.ID), T: hour, V: *a.AQI})
		past := pastMonth(ctx, env, fresh, "aqi", c.ID, hour)
		if m := median(past); !math.IsNaN(m) {
			norm = &m
		}
		res.Events = append(res.Events, AirEpisodes(c, append(past, store.Point{T: hour, V: *a.AQI}))...)
		changes[c.ID] = func(n *CityNow) {
			n.AQI, n.PM25, n.PM10, n.O3, n.NO2, n.SO2, n.CO, n.Dust, n.UV, n.AQNorm = a.AQI, a.PM25, a.PM10, a.O3, a.NO2, a.SO2, a.CO, a.Dust, a.UV, norm
		}
		res.Count++
	})
	if err != nil {
		return nil, err
	}
	answered(env, "aqi", cities)
	b, err := mergeCities(env, changes)
	res.Blobs = map[string]Blob{"cities": b}
	return res, err
}

// cityHistory gives every city a thirty-day baseline on first launch, so
// "unusual for here" means something straight away.
func cityHistory(ctx context.Context, env *Env) (*Result, error) {
	res := &Result{}
	cities := env.Geo.Cities()
	air, err := month(ctx, env, cities, airAPI, "us_aqi", "aqi", res)
	if err != nil {
		return nil, err
	}
	temp, err := month(ctx, env, cities, weatherAPI, "temperature_2m", "temp", res)
	if err != nil {
		return nil, err
	}
	changes := map[int]func(*CityNow){}
	for _, c := range cities {
		res.Events = append(res.Events, AirEpisodes(c, air[c.ID])...)
		changes[c.ID] = func(n *CityNow) { n.compare(temp[c.ID], air[c.ID]) }
	}
	res.Count = len(res.Samples)
	b, err := mergeCities(env, changes)
	res.Blobs = map[string]Blob{"cities": b}
	return res, err
}

// compare fills in what is normal for a city when its first reading came in
// before the month that it is held against.
func (n *CityNow) compare(temp, air []store.Point) {
	if n.Norm == nil && n.T > 0 {
		hour := n.T / 3600 * 3600
		past := make([]store.Point, 0, len(temp))
		for _, p := range temp {
			if p.T < hour {
				past = append(past, p)
			}
		}
		n.Norm = sameHourMean(past, hour)
	}
	if m := median(air); n.AQNorm == nil && !math.IsNaN(m) {
		n.AQNorm = &m
	}
}

func median(p []store.Point) float64 {
	if len(p) < 48 {
		return math.NaN()
	}
	v := make([]float64, len(p))
	for i := range p {
		v[i] = p[i].V
	}
	sort.Float64s(v)
	return v[len(v)/2]
}

// AirEpisodes finds spells of unhealthy air (US AQI above 150) in a city's
// hourly record. A spell counts as a surge only if it also stands well above
// that city's own recent normal, so chronic pollution is reported but never
// mistaken for something new.
func AirEpisodes(c geo.City, pts []store.Point) []*model.Event {
	norm := median(pts)
	var out []*model.Event
	var cur *model.Event
	hours := 0
	flush := func() {
		if cur != nil && hours >= 3 {
			surge := !math.IsNaN(norm) && cur.Mag >= 1.5*norm
			cur.Props = map[string]any{"city": c.ID, "norm": round(norm, 0), "surge": surge, "hours": hours}
			if math.IsNaN(norm) {
				delete(cur.Props, "norm")
			}
			cur.Title = fmt.Sprintf("Unhealthy air, %s", c.Name)
			out = append(out, cur)
		}
		cur, hours = nil, 0
	}
	for _, p := range pts {
		if p.V > 150 {
			if cur != nil && p.T-cur.T1 > 6*3600 {
				flush()
			}
			if cur == nil {
				cur = &model.Event{ID: fmt.Sprintf("aqi:%d:%d", c.ID, p.T/3600), Src: "openmeteo-air", Kind: model.Air, T0: p.T, Geo: true,
					Lat: c.Lat, Lon: c.Lon, ISO3: c.ISO3, Place: c.Name, Unit: "US AQI", URL: "https://open-meteo.com/en/docs/air-quality-api"}
			}
			hours++
			cur.T1, cur.Upd = p.T, p.T
			cur.Mag = math.Max(cur.Mag, p.V)
		}
	}
	if cur != nil && len(pts) > 0 {
		if last := pts[len(pts)-1]; last.T-cur.T1 <= 6*3600 {
			cur.Open, cur.Now = true, last.V
		}
	}
	flush()
	return out
}

// Forecast fetches the detailed outlook for one city, on demand.
func Forecast(ctx context.Context, env *Env, c geo.City) ([]byte, error) {
	r, err := env.HTTP.Get(ctx, egress.Req{Cost: 2, Fresh: true, Timeout: 20 * time.Second, URL: "https://api.open-meteo.com/v1/forecast?timeformat=unixtime&wind_speed_unit=kn&past_hours=12&forecast_hours=60&hourly=temperature_2m,precipitation,precipitation_probability,weather_code,wind_speed_10m,wind_gusts_10m,wind_direction_10m,pressure_msl&daily=temperature_2m_max,temperature_2m_min,precipitation_sum,sunrise,sunset,weather_code&forecast_days=7&timezone=" +
		strings.ReplaceAll(c.TZ, "/", "%2F") + "&" + coords([]geo.City{c})})
	if err != nil {
		return nil, err
	}
	return r.Body, nil
}

// ---------------------------------------------------------------- NOAA GFS

// Grid is a global one-degree snapshot of the GFS weather model. Row 0 is
// 90 N, column 0 is Greenwich.
type Grid struct {
	T          int64
	U, V       []float32 // wind, m/s
	Temp       []float32 // K
	Press      []float32 // Pa
	Rain       []float32 // kg/m2/s
	Rows, Cols int
}

// Wind returns the model wind at a point: speed in m/s and the bearing the
// air is moving toward.
func (g *Grid) Wind(lat, lon float64) (speed, toward float64) {
	row := max(0, min(g.Rows-1, int(math.Round(90-lat))))
	col := (int(math.Round(lon)) + 720) % g.Cols
	u, v := float64(g.U[row*g.Cols+col]), float64(g.V[row*g.Cols+col])
	return math.Hypot(u, v), math.Mod(math.Atan2(u, v)*180/math.Pi+360, 360)
}

// parseDODS reads the arrays out of an OPeNDAP binary response. Each gridded
// variable is its element count twice, then big-endian float32 values, then
// its coordinate axes.
func parseDODS(b []byte, vars, rows, cols int) ([][]float32, error) {
	i := bytes.Index(b, []byte("\nData:\n"))
	if i < 0 {
		return nil, fmt.Errorf("unexpected format: no data section")
	}
	b = b[i+7:]
	n := rows * cols
	need := 8 + n*4 + (8 + 8) + (8 + rows*8) + (8 + cols*8)
	out := make([][]float32, vars)
	for k := range out {
		if len(b) < need || int(binary.BigEndian.Uint32(b)) != n {
			return nil, fmt.Errorf("unexpected format: truncated grid")
		}
		v := make([]float32, n)
		for j := range v {
			v[j] = math.Float32frombits(binary.BigEndian.Uint32(b[8+j*4:]))
		}
		out[k] = v
		b = b[need:]
	}
	return out, nil
}

func fetchGFS(ctx context.Context, env *Env) (*Result, error) {
	at := env.Now().UTC().Add(90 * time.Minute).Truncate(3 * time.Hour)
	box := fmt.Sprintf("[(%s)][(90):2:(-90)][(0):2:(359)]", at.Format("2006-01-02T15:04:05Z"))
	var q []string
	for _, v := range []string{"ugrd10m", "vgrd10m", "tmp2m", "prmslmsl", "pratesfc"} {
		q = append(q, v+box)
	}
	url := "https://pae-paha.pacioos.hawaii.edu/erddap/griddap/ncep_global.dods?" + strings.NewReplacer("[", "%5B", "]", "%5D").Replace(strings.Join(q, ","))
	r, err := env.HTTP.Get(ctx, egress.Req{URL: url, Fresh: true, Timeout: 90 * time.Second})
	if err != nil {
		return nil, err
	}
	const rows, cols = 181, 360
	v, err := parseDODS(r.Body, 5, rows, cols)
	if err != nil {
		return nil, err
	}
	g := &Grid{T: at.Unix(), U: v[0], V: v[1], Temp: v[2], Press: v[3], Rain: v[4], Rows: rows, Cols: cols}
	return &Result{Grid: g, Count: rows * cols, Blobs: map[string]Blob{"gfs": {Type: "application/octet-stream", Data: g.pack(), At: g.T}}}, nil
}

// UnpackGrid rebuilds the wind layers of a packed grid; nil when malformed.
func UnpackGrid(b []byte) *Grid {
	if len(b) < 8 {
		return nil
	}
	g := &Grid{T: int64(binary.LittleEndian.Uint32(b)), Rows: int(binary.LittleEndian.Uint16(b[4:])), Cols: int(binary.LittleEndian.Uint16(b[6:]))}
	n := g.Rows * g.Cols
	if n == 0 || len(b) != 8+n*10 {
		return nil
	}
	layer := func(k int) []float32 {
		out := make([]float32, n)
		for i := range out {
			out[i] = float32(int16(binary.LittleEndian.Uint16(b[8+(k*n+i)*2:]))) / 100
		}
		return out
	}
	g.U, g.V = layer(0), layer(1)
	return g
}

// pack quantises the grid to int16 layers: wind in cm/s, temperature in
// hundredths of a degree C, pressure in tenths of hPa above 1000, rain in
// hundredths of mm/h. Header: uint32 time, uint16 rows, uint16 cols.
func (g *Grid) pack() []byte {
	b := make([]byte, 0, 8+g.Rows*g.Cols*10)
	b = binary.LittleEndian.AppendUint32(b, uint32(g.T))
	b = binary.LittleEndian.AppendUint16(b, uint16(g.Rows))
	b = binary.LittleEndian.AppendUint16(b, uint16(g.Cols))
	put := func(a []float32, f func(float64) float64) {
		for _, v := range a {
			x := f(float64(v))
			if math.IsNaN(x) {
				x = 0
			}
			b = binary.LittleEndian.AppendUint16(b, uint16(int16(math.Max(-32767, math.Min(32767, math.Round(x))))))
		}
	}
	put(g.U, func(v float64) float64 { return v * 100 })
	put(g.V, func(v float64) float64 { return v * 100 })
	put(g.Temp, func(v float64) float64 { return (v - 273.15) * 100 })
	put(g.Press, func(v float64) float64 { return (v/100 - 1000) * 10 })
	put(g.Rain, func(v float64) float64 { return v * 3600 * 100 })
	return b
}

// latin1 lets the XML decoder accept feeds declared as ISO-8859-1.
func latin1(charset string, in io.Reader) (io.Reader, error) {
	switch strings.ToLower(charset) {
	case "utf-8", "us-ascii":
		return in, nil
	}
	return &latinReader{in: in}, nil
}

type latinReader struct {
	in  io.Reader
	buf []byte
}

func (l *latinReader) Read(p []byte) (int, error) {
	if len(l.buf) == 0 {
		raw := make([]byte, 2048)
		n, err := l.in.Read(raw)
		if n == 0 {
			return 0, err
		}
		for _, c := range raw[:n] {
			l.buf = utf8.AppendRune(l.buf, rune(c))
		}
	}
	n := copy(p, l.buf)
	l.buf = l.buf[n:]
	return n, nil
}
