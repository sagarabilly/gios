package sources

import (
	"bytes"
	"cmp"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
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

// Some write the state first: "Victoria: Central Coast" in Australia, "Asir
// region - Abha : The entire governorate" in Saudi Arabia.
var beforeColon = regexp.MustCompile(`([^:;|]+?)(?: region - [^:;|]*)?:`)

// The number of a Chinese warning starts with that of the province. The names of
// the counties do not help: there is a Fangshan near Beijing and one in Shanxi.
var chineseProvinces = map[string]string{
	"11": "Beijing", "12": "Tianjin", "13": "Hebei", "14": "Shanxi", "15": "Inner Mongolia", "21": "Liaoning", "22": "Jilin", "23": "Heilongjiang",
	"31": "Shanghai", "32": "Jiangsu", "33": "Zhejiang", "34": "Anhui", "35": "Fujian", "36": "Jiangxi", "37": "Shandong",
	"41": "Henan", "42": "Hubei", "43": "Hunan", "44": "Guangdong", "45": "Guangxi", "46": "Hainan",
	"50": "Chongqing", "51": "Sichuan", "52": "Guizhou", "53": "Yunnan", "54": "Tibet", "61": "Shaanxi", "62": "Gansu", "63": "Qinghai", "64": "Ningxia", "65": "Xinjiang",
}

// warned finds the places that a warning is for.
func warned(g *geo.DB, id, areas, iso3 string) (at []geo.Mention) {
	for _, m := range beforeColon.FindAllStringSubmatch(areas, -1) {
		at = append(at, g.Areas(m[1], iso3)...)
	}
	if len(at) == 0 {
		at = g.Areas(areas, iso3)
	}
	if iso3 == "CHN" && len(id) > 2 && chineseProvinces[id[:2]] != "" {
		p := chineseProvinces[id[:2]]
		at = slices.DeleteFunc(at, func(m geo.Mention) bool { return m.Province != p })
		if len(at) == 0 {
			at = g.Areas(p, iso3)
		}
	}
	return at
}

// ParseWMO groups the World Meteorological Organization's worldwide warning
// list by country, province and type. The US and Indonesia have richer feeds of
// their own and are skipped here.
func ParseWMO(b []byte, env *Env) (*Result, error) {
	var doc struct {
		Items []struct {
			ID, Event, Headline, Sent, Expires, Effective, AreaDesc, CapURL, URL string
			S                                                                    int
		}
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	now := env.Now().Unix()
	groups := map[string]*warnGroup{}
	perCountry := map[string]int{}
	// Argentina draws its areas without naming them, and sends all of them again
	// with every forecast. Only the last set counts.
	last := map[string]int64{}
	for _, it := range doc.Items {
		if link := it.CapURL + it.URL; len(link) > 1 && it.AreaDesc == "" {
			last[link[:2]] = max(last[link[:2]], unix(it.Sent))
		}
	}
	for _, it := range doc.Items {
		link := it.CapURL + it.URL
		if len(link) < 2 || (it.AreaDesc == "" && unix(it.Sent) < last[link[:2]]-600) {
			continue
		}
		cc := link[:2]
		if cc == "uk" { // the only one that does not go by its ISO code
			cc = "gb"
		}
		c := env.Geo.ByISO2(cc)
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
		t0 := unix(it.Effective)
		if t0 == 0 {
			t0 = unix(it.Sent)
		}
		if t0 == 0 {
			continue
		}
		// One province, or the country if the areas lie in several of them.
		name, region := warnName(it.Event), c.Name
		at := warned(env.Geo, it.ID, plain(it.AreaDesc, 1500), c.ISO3)
		if len(at) > 0 && !slices.ContainsFunc(at, func(m geo.Mention) bool { return m.Province != at[0].Province }) {
			if region = at[0].Province; !strings.Contains(region, c.Name) { // "Western Australia" says it already
				region += ", " + c.Name
			}
		}
		key := c.ISO3 + "|" + name + "|" + region
		g := groups[key]
		if g == nil {
			g = &warnGroup{event: name, region: region, iso3: c.ISO3, lat: c.Lat, lon: c.Lon, t0: t0, note: plain(it.Headline, 220), url: "https://severeweather.wmo.int/"}
			groups[key] = g
		}
		for _, m := range at { // the middle of all that are named
			g.located++
			g.lat += (m.Lat - g.lat) / float64(g.located)
			g.lon += (m.Lon - g.lon) / float64(g.located)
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
	Doubt  *Doubt   `json:"doubt,omitempty"` // an airport contradicts the bad air of the model
}

func coords(cs []geo.City) string {
	la, lo := make([]string, len(cs)), make([]string, len(cs))
	for i, c := range cs {
		la[i], lo[i] = strconv.FormatFloat(c.Lat, 'f', 3, 64), strconv.FormatFloat(c.Lon, 'f', 3, 64)
	}
	return "latitude=" + strings.Join(la, ",") + "&longitude=" + strings.Join(lo, ",")
}

const cityBatch = 48

// eachBatch walks the cities in request-sized groups. Open-Meteo counts every
// city as one question, as long as it is about ten values for two weeks or one
// value for a month.
func eachBatch(ctx context.Context, env *Env, cities []geo.City, base string, each func(c geo.City, hours map[string][]*float64)) error {
	for cs := range slices.Chunk(cities, cityBatch) {
		r, err := env.HTTP.Get(ctx, egress.Req{URL: base + "&" + coords(cs), Cost: len(cs), Fresh: true, Timeout: 60 * time.Second})
		if err != nil {
			return err
		}
		body := r.Body
		if len(cs) == 1 { // about a single city the answer is not a list
			body = slices.Concat([]byte("["), body, []byte("]"))
		}
		var rows []struct{ Hourly map[string][]*float64 }
		if err := json.Unmarshal(body, &rows); err != nil || len(rows) != len(cs) {
			return fmt.Errorf("unexpected format: %d of %d locations", len(rows), len(cs))
		}
		for i, row := range rows {
			each(cs[i], row.Hourly)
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

var cityLock sync.Mutex

// A forecaster tells the hours around now for any number of places.
type forecaster struct {
	name  string // of the record it fills, and of the outlooks it leaves
	base  string
	vars  []string // the first is the one on record
	ahead int      // hours to ask for, enough until a city's turn comes again
	every time.Duration
}

var (
	skies = forecaster{"temp", "https://api.open-meteo.com/v1/forecast?timeformat=unixtime&wind_speed_unit=kn",
		[]string{"temperature_2m", "relative_humidity_2m", "apparent_temperature", "is_day", "precipitation", "weather_code", "cloud_cover", "pressure_msl", "wind_speed_10m", "wind_direction_10m"}, 6, time.Hour}
	airs = forecaster{"aqi", "https://air-quality-api.open-meteo.com/v1/air-quality?timeformat=unixtime",
		[]string{"us_aqi", "pm2_5", "pm10", "ozone", "nitrogen_dioxide", "sulphur_dioxide", "carbon_monoxide", "dust", "uv_index"}, 8, 2 * time.Hour}
)

// outlook is what a forecaster said about a city, hour by hour.
type outlook struct {
	Asked int64        `json:"asked"`
	From  int64        `json:"from"` // the first hour
	V     [][]*float64 `json:"v"`    // in the order of vars
}

// outlooks is what is kept of them between two visits and across restarts.
type outlooks struct {
	Round  int64            `json:"round"` // the last ordinary visit
	Cities map[int]*outlook `json:"cities"`
}

func (o *outlook) hour(v int, t int64) *float64 {
	if i := (t - o.From) / 3600; v < len(o.V) && t >= o.From && i < int64(len(o.V[v])) {
		return o.V[v][i]
	}
	return nil
}

// at reads a value between two hours.
func (o *outlook) at(v int, now int64, places int) *float64 {
	h := now / 3600 * 3600
	a, b := o.hour(v, h), o.hour(v, h+3600)
	if a == nil || b == nil {
		return a
	}
	x := round(*a+(*b-*a)*float64(now-h)/3600, places)
	return &x
}

// near is for what cannot be halfway, such as day and night.
func (o *outlook) near(v int, now int64) *float64 { return o.hour(v, nearest(now)) }

// during is for what an hour brings, which carries the time of its end.
func (o *outlook) during(v int, now int64) *float64 { return o.hour(v, now/3600*3600+3600) }

func nearest(now int64) int64 { return (now + 1800) / 3600 * 3600 }

// covers tells whether the hours before and after now are there.
func (o *outlook) covers(now int64, vars int) bool {
	return len(o.V) == vars && o.Asked <= now && o.From <= now && now/3600*3600+3600 < o.From+3600*int64(len(o.V[0]))
}

// visit brings the outlooks up to date. A visit of the usual rhythm asks about
// half of the cities, those that have waited longest, and any visit about those
// of which nothing is known for now. So a city that has just been added costs
// its own questions only, and everything together stays far below the 10,000 a
// day that Open-Meteo gives away. It tells how many hours back the answers go.
func (f *forecaster) visit(ctx context.Context, env *Env, record map[int][]store.Point) (*outlooks, int64, error) {
	now, l := env.Now().Unix(), &outlooks{}
	if b, _, err := env.Store.GetKV("outlook:" + f.name); err == nil && b != nil {
		_ = json.Unmarshal(b, l)
	}
	old := l.Cities
	l.Cities = map[int]*outlook{}
	var ask, rest []geo.City
	for _, c := range env.Geo.Cities() {
		if o := old[c.ID]; o != nil && o.covers(now, len(f.vars)) {
			l.Cities[c.ID] = o
			rest = append(rest, c)
		} else {
			ask = append(ask, c)
		}
	}
	if now < l.Round || float64(now-l.Round) >= 0.8*f.every.Seconds() {
		l.Round = now
		slices.SortStableFunc(rest, func(a, b geo.City) int { return cmp.Compare(l.Cities[a.ID].Asked, l.Cities[b.ID].Asked) })
		if n := (len(rest)+len(ask)+1)/2 - len(ask); n > 0 {
			ask = append(ask, rest[:n]...)
		}
	}
	// Reach back to the last hour on record, so that a night with the computer
	// off leaves no hole. Two weeks cost no more than one hour.
	back := int64(3)
	for _, c := range ask {
		if p := record[c.ID]; len(p) > 0 {
			back = min(max(back, (now-p[len(p)-1].T)/3600+1), 13*24)
		}
	}
	came := false
	err := eachBatch(ctx, env, ask, fmt.Sprintf("%s&hourly=%s&past_hours=%d&forecast_hours=%d", f.base, strings.Join(f.vars, ","), back, f.ahead), func(c geo.City, hours map[string][]*float64) {
		o := &outlook{Asked: now, V: make([][]*float64, len(f.vars))}
		if t := hours["time"]; len(t) > 0 && t[0] != nil {
			o.From = int64(*t[0])
		}
		for i, v := range f.vars {
			o.V[i] = hours[v]
		}
		if o.covers(now, len(f.vars)) {
			l.Cities[c.ID] = o
			came = came || o.near(0, now) != nil
		}
	})
	if len(ask) > 0 && !came { // otherwise what did come is worth having
		return nil, 0, cmp.Or(err, errors.New("no city has a value for this hour"))
	}
	return l, back, nil
}

// keep stores the hours that the next visits may need.
func (f *forecaster) keep(env *Env, l *outlooks) error {
	now := env.Now().Unix()
	for id, o := range l.Cities {
		skip := (now/3600*3600 - o.From) / 3600
		short := outlook{Asked: o.Asked, From: o.From + skip*3600, V: make([][]*float64, len(o.V))}
		for i, v := range o.V {
			short.V[i] = v[min(int(skip), len(v)):]
		}
		l.Cities[id] = &short
	}
	b, err := json.Marshal(l)
	if err != nil {
		return err
	}
	return env.Store.SetKV("outlook:"+f.name, now, b)
}

// month reads what the first value of some cities was over thirty days.
func (f *forecaster) month(ctx context.Context, env *Env, cities []geo.City, res *Result) (map[int][]store.Point, error) {
	now := env.Now().Unix()
	out := map[int][]store.Point{}
	err := eachBatch(ctx, env, cities, f.base+"&hourly="+f.vars[0]+"&past_days=30&forecast_days=1", func(c geo.City, hours map[string][]*float64) {
		times := hours["time"]
		pts := []store.Point{}
		for i, v := range hours[f.vars[0]] {
			if v == nil || i >= len(times) || times[i] == nil || int64(*times[i]) > now {
				continue
			}
			res.Samples = append(res.Samples, model.Sample{Series: fmt.Sprintf("%s.%d", f.name, c.ID), T: int64(*times[i]), V: *v})
			if int64(*times[i]) >= now-30*86400 { // the answer begins at midnight, and the record is read for thirty days
				pts = append(pts, store.Point{T: int64(*times[i]), V: *v})
			}
		}
		out[c.ID] = pts
	})
	return out, err
}

// recall reads the past thirty days of every city from the record. Cities that
// have none, because their country was added or is new in this release, get
// theirs from the forecaster. Only on a first launch, when no city has any, is
// this left to cityHistory.
func (f *forecaster) recall(ctx context.Context, env *Env, res *Result) (map[int][]store.Point, error) {
	now := env.Now().Unix()
	record := map[int][]store.Point{}
	var bare []geo.City
	cities := env.Geo.Cities()
	for _, c := range cities {
		p, err := env.Store.Series(ctx, fmt.Sprintf("%s.%d", f.name, c.ID), now-30*86400, now)
		if err != nil {
			return nil, err
		}
		if record[c.ID] = p; len(p) < 48 {
			bare = append(bare, c)
		}
	}
	if len(bare) == 0 || len(bare) == len(cities) {
		return record, nil
	}
	got := Result{}
	months, err := f.month(ctx, env, bare, &got)
	if err != nil { // the present matters more, and the month is asked for again next time
		return record, ctx.Err()
	}
	res.Samples = append(res.Samples, got.Samples...)
	for id, p := range months {
		record[id] = p
	}
	return record, nil
}

// look is one visit: the hours that have passed go on record, and each makes of
// a city's outlook and its past month what the city has now.
func (f *forecaster) look(ctx context.Context, env *Env, each func(c geo.City, o *outlook, past []store.Point, res *Result) func(*CityNow)) (*Result, error) {
	res := &Result{}
	record, err := f.recall(ctx, env, res)
	if err != nil {
		return nil, err
	}
	l, back, err := f.visit(ctx, env, record)
	if err != nil {
		return nil, err
	}
	now, cities := env.Now().Unix(), env.Geo.Cities()
	changes := map[int]func(*CityNow){}
	for _, c := range cities {
		o := l.Cities[c.ID]
		if o == nil {
			continue
		}
		past := record[c.ID]
		for i, v := range o.V[0] {
			t := o.From + int64(i)*3600
			if v == nil || t > now {
				continue
			}
			// What is on record stays as it is, and only the holes are filled.
			if at, known := slices.BinarySearchFunc(past, t, func(p store.Point, t int64) int { return cmp.Compare(p.T, t) }); !known {
				past = slices.Insert(past, at, store.Point{T: t, V: *v})
				res.Samples = append(res.Samples, model.Sample{Series: fmt.Sprintf("%s.%d", f.name, c.ID), T: t, V: *v})
			}
		}
		changes[c.ID] = each(c, o, past, res)
	}
	res.Count, res.Reach = len(changes), time.Duration(back)*time.Hour
	if n := len(cities) - len(changes); n > 0 {
		res.Retry, res.Note = 5*time.Minute, fmt.Sprintf("%d cities got no answer and will be asked about again.", n)
	}
	if err := f.keep(env, l); err != nil {
		return nil, err
	}
	b, err := mergeCities(env, changes)
	res.Blobs = map[string]Blob{"cities": b}
	return res, err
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
	return skies.look(ctx, env, func(_ geo.City, o *outlook, past []store.Point, _ *Result) func(*CityNow) {
		now := env.Now().Unix()
		norm := sameHourMean(past, nearest(now))
		return func(n *CityNow) {
			n.T, n.Norm = now, norm
			n.Temp, n.RH, n.Feels, n.Cloud, n.Press, n.Wind = o.at(0, now, 1), o.at(1, now, 0), o.at(2, now, 1), o.at(6, now, 0), o.at(7, now, 1), o.at(8, now, 1)
			n.Day, n.Dir, n.Rain, n.Code = o.near(3, now), o.near(9, now), o.during(4, now), o.during(5, now)
		}
	})
}

// sameHourMean is what a city had at this hour of the day on the days before.
func sameHourMean(past []store.Point, at int64) *float64 {
	var sum float64
	n := 0
	for _, p := range past {
		if p.T < at && (at-p.T)%86400 == 0 {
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

// newCityAir looks at the air of the cities. Just after a start no airport may
// have reported yet. Air so thick that one could contradict it is then left out
// until they have, or for ten minutes, so that no start raises a false alarm.
func newCityAir() func(context.Context, *Env) (*Result, error) {
	var began int64         // the first look
	var reach time.Duration // of the looks since the last one that left nothing out
	return func(ctx context.Context, env *Env) (*Result, error) {
		now := env.Now().Unix()
		began = cmp.Or(began, now)
		before, airports, left := latestCities(env), lastReports(env), 0
		wait := began + grace - now
		if airports.speak(now) {
			wait = 0
		}
		r, err := airs.look(ctx, env, func(c geo.City, o *outlook, past []store.Point, res *Result) func(*CityNow) {
			var norm *float64
			if m := median(past); !math.IsNaN(m) {
				norm = &m
			}
			var doubt *Doubt
			if n := before[c.ID]; n != nil {
				doubt = n.Doubt
			}
			fine, all, dust := o.at(1, now, 1), o.at(2, now, 1), o.at(7, now, 0)
			if wait > 0 && doubt == nil && murky(fine, all, dust) {
				left++
				return func(*CityNow) {}
			}
			doubt = airports.judge(c, doubt, fine, all, dust, now)
			res.Events = append(res.Events, AirEpisodes(c, past, doubt)...)
			return func(n *CityNow) {
				n.AQI, n.AQNorm, n.Doubt = o.at(0, now, 0), norm, doubt
				n.PM25, n.PM10, n.O3, n.NO2, n.SO2 = fine, all, o.at(3, now, 0), o.at(4, now, 1), o.at(5, now, 1)
				n.CO, n.Dust, n.UV = o.at(6, now, 0), dust, o.at(8, now, 1)
			}
		})
		if err != nil {
			return nil, err
		}
		if left > 0 && r.Retry == 0 {
			r.Retry, r.Note = time.Duration(wait)*time.Second, fmt.Sprintf("Cities with very thick air wait for the word of an airport: %d.", left)
		}
		r.Reach, reach = max(r.Reach, reach), 0
		if r.Retry > 0 {
			reach = r.Reach
		}
		return r, nil
	}
}

// cityHistory gives every city a thirty-day baseline on first launch, so
// "unusual for here" means something straight away. The spells of bad air in it
// are found by the look at the air that follows.
func cityHistory(ctx context.Context, env *Env) (*Result, error) {
	res := &Result{}
	cities := env.Geo.Cities()
	air, err := airs.month(ctx, env, cities, res)
	if err != nil {
		return nil, err
	}
	temp, err := skies.month(ctx, env, cities, res)
	if err != nil {
		return nil, err
	}
	changes := map[int]func(*CityNow){}
	for _, c := range cities {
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
		n.Norm = sameHourMean(temp, nearest(n.T))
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
// mistaken for something new. If an airport contradicts the model, that is said
// of every spell, because a model that is wrong about a place is so for weeks.
func AirEpisodes(c geo.City, pts []store.Point, doubt *Doubt) []*model.Event {
	norm := median(pts)
	var out []*model.Event
	var cur *model.Event
	hours := 0
	flush := func() {
		if cur != nil && hours >= 3 {
			surge := doubt == nil && !math.IsNaN(norm) && cur.Mag >= 1.5*norm
			cur.Props = map[string]any{"city": c.ID, "norm": round(norm, 0), "surge": surge, "hours": hours}
			if math.IsNaN(norm) {
				delete(cur.Props, "norm")
			}
			if doubt != nil {
				cur.Props["airport"], cur.Props["sees"], cur.Props["far"] = doubt.ID, doubt.Sees, doubt.Far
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
