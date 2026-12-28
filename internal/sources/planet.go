package sources

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"gios/internal/egress"
)

// The slow numbers: what the sea, the ice, the air and the climate are doing.
// They change by the day or the month, and matter more than most alerts.

// jsonBlob wraps a prepared answer for the interface.
func jsonBlob(name string, v any, at int64, count int) (*Result, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return &Result{Count: count, Blobs: map[string]Blob{name: {Type: "application/json", Data: data, At: at, Turn: made.Add(1)}}}, nil
}

// freshReq asks for the whole file even if it has not changed, for answers
// put together from several files.
func freshReq(url string) egress.Req { return egress.Req{URL: url, Fresh: true} }

// ------------------------------------------------------------------- the sea

// Buoys is one round of readings from moored and drifting buoys, in columns.
type Buoys struct {
	T    int64      `json:"t"`
	ID   []string   `json:"id"`
	Lat  []float64  `json:"lat"`
	Lon  []float64  `json:"lon"`
	At   []int64    `json:"at"`
	Wind []*float64 `json:"wind"` // kt
	Gust []*float64 `json:"gust"`
	From []*float64 `json:"dir"`
	Wave []*float64 `json:"wave"` // m, significant height
	Per  []*float64 `json:"per"`  // s, dominant period
	Sea  []*float64 `json:"sea"`  // °C, water
	Air  []*float64 `json:"air"`
	Pres []*float64 `json:"pres"` // hPa
}

// ParseBuoys reads the table of the latest report from every station. "MM"
// marks an instrument that is missing.
func ParseBuoys(b []byte, env *Env) (*Result, error) {
	now := env.Now().Unix()
	out := &Buoys{T: now}
	sc := bufio.NewScanner(bytes.NewReader(b))
	if !sc.Scan() || !strings.HasPrefix(sc.Text(), "#STN") {
		return nil, errors.New("unexpected format: no header")
	}
	at := map[string]int{}
	for i, h := range strings.Fields(sc.Text()) {
		at[h] = i
	}
	for _, need := range []string{"LAT", "LON", "YYYY", "WVHT", "WTMP", "WSPD", "PRES"} {
		if _, ok := at[need]; !ok {
			return nil, fmt.Errorf("unexpected format: no %s", need)
		}
	}
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < len(at) || strings.HasPrefix(f[0], "#") {
			continue
		}
		v := func(k string) *float64 { return opt(f[at[k]]) }
		t := unix(fmt.Sprintf("%s-%s-%s %s:%s", f[at["YYYY"]], f[at["MM"]], f[at["DD"]], f[at["hh"]], f[at["mm"]]))
		lat, lon := num(f[at["LAT"]]), num(f[at["LON"]])
		if !validPoint(lat, lon) || t < now-6*3600 || t > now+1800 {
			continue
		}
		wave, sea := v("WVHT"), v("WTMP")
		if wave != nil && (*wave < 0 || *wave > 25) {
			wave = nil
		}
		if sea != nil && (*sea < -3 || *sea > 38) {
			sea = nil
		}
		out.ID = append(out.ID, f[0])
		out.Lat, out.Lon, out.At = append(out.Lat, lat), append(out.Lon, lon), append(out.At, t)
		out.Wind, out.Gust, out.From = append(out.Wind, optRound(v("WSPD"), 1.943844, 0)), append(out.Gust, optRound(v("GST"), 1.943844, 0)), append(out.From, v("WDIR"))
		out.Wave, out.Per, out.Sea, out.Air = append(out.Wave, wave), append(out.Per, v("DPD")), append(out.Sea, sea), append(out.Air, v("ATMP"))
		out.Pres = append(out.Pres, v("PRES"))
	}
	if len(out.ID) < 10 {
		return nil, fmt.Errorf("only %d usable reports", len(out.ID))
	}
	return jsonBlob("buoys", out, now, len(out.ID))
}

// Gauge is one tide gauge that reported lately.
type Gauge struct {
	Code string  `json:"id"`
	Name string  `json:"name"`
	ISO3 string  `json:"iso3"`
	Lat  float64 `json:"lat"`
	Lon  float64 `json:"lon"`
	Last int64   `json:"last"`
}

// ParseGauges reads the station list of the UNESCO sea level facility, which
// has one row per sensor, and keeps one row per place still reporting.
func ParseGauges(b []byte, env *Env) (*Result, error) {
	var in []struct {
		Code string   `json:"Code"`
		Name string   `json:"Location"`
		Lat  *float64 `json:"Lat"`
		Lon  *float64 `json:"Lon"`
		Last string   `json:"lasttime"`
	}
	if err := json.Unmarshal(b, &in); err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	now := env.Now().Unix()
	best := map[string]*Gauge{}
	for _, s := range in {
		t := unix(strings.TrimSuffix(s.Last, ".000"))
		if s.Lat == nil || s.Lon == nil || !validPoint(*s.Lat, *s.Lon) || t < now-3*86400 || !gaugeCode.MatchString(s.Code) {
			continue
		}
		if g := best[s.Code]; g != nil {
			g.Last = max(g.Last, t)
			continue
		}
		g := &Gauge{Code: s.Code, Name: plain(s.Name, 50), Lat: *s.Lat, Lon: *s.Lon, Last: t}
		if c, _ := env.Geo.Near(g.Lat, g.Lon, 60); c != nil {
			g.ISO3 = c.ISO3
		}
		best[s.Code] = g
	}
	out := make([]*Gauge, 0, len(best))
	for _, g := range best {
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	if len(out) < 5 {
		return nil, fmt.Errorf("only %d gauges reporting", len(out))
	}
	return jsonBlob("gauges", out, now, len(out))
}

var gaugeCode = regexp.MustCompile(`^[a-z0-9_]{2,12}$`)

// SeaLevel is the last day at one gauge: the sensor with the most readings,
// thinned to about one value every three minutes.
type SeaLevel struct {
	Code   string       `json:"id"`
	Sensor string       `json:"sensor"`
	Pts    [][2]float64 `json:"pts"` // unix seconds, metres about the day's own mean
}

func FetchSeaLevel(ctx context.Context, env *Env, code string, from, to int64) (*SeaLevel, error) {
	if !gaugeCode.MatchString(code) {
		return nil, errors.New("not a gauge code")
	}
	stamp := func(t int64) string { return time.Unix(t, 0).UTC().Format("2006-01-02T15:04:05") }
	r, err := env.get(ctx, fmt.Sprintf("https://www.ioc-sealevelmonitoring.org/service.php?query=data&code=%s&timestart=%s&timestop=%s&format=json", code, stamp(from), stamp(to)))
	if err != nil {
		return nil, err
	}
	return ParseSeaLevel(r.Body, code)
}

func ParseSeaLevel(b []byte, code string) (*SeaLevel, error) {
	var in []struct {
		Level  *float64 `json:"slevel"`
		Time   string   `json:"stime"`
		Sensor string   `json:"sensor"`
	}
	if err := json.Unmarshal(b, &in); err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	by := map[string][][2]float64{}
	for _, x := range in {
		if t := unix(strings.TrimSpace(x.Time)); x.Level != nil && t > 0 && math.Abs(*x.Level) < 1000 {
			by[x.Sensor] = append(by[x.Sensor], [2]float64{float64(t), *x.Level})
		}
	}
	out := &SeaLevel{Code: code, Pts: [][2]float64{}}
	span := func(p [][2]float64) float64 { return p[len(p)-1][0] - p[0][0] }
	var best [][2]float64
	for s, p := range by {
		sort.Slice(p, func(i, j int) bool { return p[i][0] < p[j][0] })
		// "bat" is the battery, "sw1" and "sw2" are switches: not the sea.
		if len(p) < 6 || strings.HasPrefix(s, "bat") || strings.HasPrefix(s, "sw") {
			continue
		}
		if best == nil || span(p) > span(best)*1.05 || span(p) > span(best)*0.95 && s < out.Sensor {
			best, out.Sensor = p, s
		}
	}
	if best == nil {
		return out, nil
	}
	vals := make([]float64, len(best))
	for i, p := range best {
		vals[i] = p[1]
	}
	sort.Float64s(vals)
	mid := vals[len(vals)/2]
	for i := 0; i < len(best); {
		slot := math.Floor(best[i][0] / 180)
		var pile []float64
		for ; i < len(best) && math.Floor(best[i][0]/180) == slot; i++ {
			pile = append(pile, best[i][1]-mid)
		}
		sort.Float64s(pile)
		if v := pile[len(pile)/2]; math.Abs(v) < 15 { // a spike of 15 m is the instrument
			out.Pts = append(out.Pts, [2]float64{slot*180 + 90, round(v, 3)})
		}
	}
	return out, nil
}

// ------------------------------------------------------------------- the air

type yearly struct {
	Year int     `json:"y"`
	V    float64 `json:"v"`
}

// ParseCO2 reads the daily record of Mauna Loa: monthly means for the long
// view, single days for the last two years.
func ParseCO2(b []byte, env *Env) (*Result, error) {
	type point = [2]float64
	months := []point{}
	daily := []point{}
	now := env.Now().Unix()
	var sum float64
	var n, month int
	var start int64
	flush := func() {
		if n >= 10 {
			months = append(months, point{float64(start + 15*86400), round(sum/float64(n), 2)})
		}
		sum, n = 0, 0
	}
	for line := range strings.Lines(string(b)) {
		f := strings.Split(strings.TrimSpace(line), ",")
		if len(f) != 5 || strings.HasPrefix(f[0], "#") {
			continue
		}
		y, e1 := strconv.Atoi(f[0])
		m, e2 := strconv.Atoi(f[1])
		d, e3 := strconv.Atoi(f[2])
		v := num(f[4])
		if e1 != nil || e2 != nil || e3 != nil || v < 200 || v > 700 || math.IsNaN(v) {
			continue
		}
		t := time.Date(y, time.Month(m), d, 12, 0, 0, 0, time.UTC).Unix()
		if y*12+m != month {
			flush()
			month, start = y*12+m, time.Date(y, time.Month(m), 1, 0, 0, 0, 0, time.UTC).Unix()
		}
		sum, n = sum+v, n+1
		if t > now-740*86400 {
			daily = append(daily, point{float64(t), v})
		}
	}
	flush()
	if len(months) < 24 || len(daily) < 30 {
		return nil, errors.New("unexpected format: too few readings")
	}
	return jsonBlob("co2", map[string]any{"months": months, "days": daily}, int64(daily[len(daily)-1][0]), len(daily))
}

// ParseCH4 reads the monthly world average of methane.
func ParseCH4(b []byte, _ *Env) (*Result, error) {
	pts := [][2]float64{}
	for line := range strings.Lines(string(b)) {
		f := strings.Split(strings.TrimSpace(line), ",")
		if len(f) < 4 || strings.HasPrefix(f[0], "#") {
			continue
		}
		y, m, v := num(f[0]), num(f[1]), num(f[3])
		if math.IsNaN(y) || math.IsNaN(m) || math.IsNaN(v) || v < 1000 || v > 4000 {
			continue
		}
		pts = append(pts, [2]float64{float64(time.Date(int(y), time.Month(int(m)), 15, 0, 0, 0, 0, time.UTC).Unix()), v})
	}
	if len(pts) < 24 {
		return nil, errors.New("unexpected format: too few readings")
	}
	return jsonBlob("ch4", pts, int64(pts[len(pts)-1][0]), len(pts))
}

// ------------------------------------------------------------------- the ice

// Ice compares one pole's sea ice with every earlier year on the same date.
type Ice struct {
	T    int64      `json:"t"`
	Now  float64    `json:"now"`  // million km²
	Mid  []float64  `json:"mid"`  // median of 1981 to 2010, for each day of the year
	Lo   []float64  `json:"lo"`   // 10th percentile
	Hi   []float64  `json:"hi"`   // 90th
	This []*float64 `json:"this"` // this year
	Last []*float64 `json:"last"` // last year
	Rank int        `json:"rank"` // 1 is the lowest ever for this date
	Of   int        `json:"of"`
	Year int        `json:"year"`
}

func ParseIce(b []byte) (*Ice, error) {
	years := map[int]map[int]float64{} // year, then day of a leap year
	var lastT int64
	var lastV float64
	for line := range strings.Lines(string(b)) {
		f := strings.SplitN(line, ",", 6)
		if len(f) < 5 {
			continue
		}
		y, e1 := strconv.Atoi(strings.TrimSpace(f[0]))
		m, e2 := strconv.Atoi(strings.TrimSpace(f[1]))
		d, e3 := strconv.Atoi(strings.TrimSpace(f[2]))
		v := num(f[3])
		if e1 != nil || e2 != nil || e3 != nil || math.IsNaN(v) || v <= 0 || v > 30 {
			continue
		}
		if years[y] == nil {
			years[y] = map[int]float64{}
		}
		years[y][time.Date(2000, time.Month(m), d, 0, 0, 0, 0, time.UTC).YearDay()-1] = v
		if t := time.Date(y, time.Month(m), d, 12, 0, 0, 0, time.UTC).Unix(); t > lastT {
			lastT, lastV = t, v
		}
	}
	if lastT == 0 || len(years) < 30 {
		return nil, errors.New("unexpected format: too few years")
	}
	when := time.Unix(lastT, 0).UTC()
	out := &Ice{T: lastT, Now: lastV, Year: when.Year()}
	for d := range 366 {
		var pile []float64
		for y := 1981; y <= 2010; y++ {
			for _, k := range []int{d - 1, d, d + 1} { // the early record has every other day only
				if v, ok := years[y][k]; ok {
					pile = append(pile, v)
				}
			}
		}
		if len(pile) == 0 {
			return nil, errors.New("unexpected format: the reference years have gaps")
		}
		sort.Float64s(pile)
		at := func(q float64) float64 { return round(pile[int(q*float64(len(pile)-1))], 2) }
		out.Mid, out.Lo, out.Hi = append(out.Mid, at(0.5)), append(out.Lo, at(0.1)), append(out.Hi, at(0.9))
		pick := func(y int) *float64 {
			if v, ok := years[y][d]; ok {
				v = round(v, 2)
				return &v
			}
			return nil
		}
		out.This, out.Last = append(out.This, pick(out.Year)), append(out.Last, pick(out.Year-1))
	}
	today := time.Date(2000, when.Month(), when.Day(), 0, 0, 0, 0, time.UTC).YearDay() - 1
	out.Rank, out.Of = 1, 1
	for y, l := range years {
		if y == out.Year {
			continue
		}
		v, ok := l[today]
		if !ok {
			if v, ok = l[today-1]; !ok {
				continue
			}
		}
		out.Of++
		if v < lastV {
			out.Rank++
		}
	}
	return out, nil
}

func fetchIce(ctx context.Context, env *Env) (*Result, error) {
	out := map[string]*Ice{}
	at := int64(0)
	for _, p := range []struct{ key, path string }{{"n", "north/daily/data/N"}, {"s", "south/daily/data/S"}} {
		r, err := env.HTTP.Get(ctx, freshReq("https://noaadata.apps.nsidc.org/NOAA/G02135/"+p.path+"_seaice_extent_daily_v4.0.csv"))
		if err != nil {
			return nil, err
		}
		if out[p.key], err = ParseIce(r.Body); err != nil {
			return nil, err
		}
		at = max(at, out[p.key].T)
	}
	return jsonBlob("ice", out, at, 2)
}

// --------------------------------------------------------- ocean and climate

// ParseNino reads the weekly sea surface temperatures of the tropical Pacific.
// The columns are fixed: a negative anomaly runs into the number before it.
func ParseNino(b []byte, env *Env) (*Result, error) {
	type week struct {
		T    int64   `json:"t"`
		SST  float64 `json:"sst"` // °C, Niño 3.4
		Anom float64 `json:"a"`   // difference from 1991 to 2020
		East float64 `json:"e"`   // anomaly off Peru, Niño 1+2
		West float64 `json:"w"`   // anomaly near the date line, Niño 4
	}
	out := []week{}
	since := env.Now().AddDate(-12, 0, 0).Unix()
	for line := range strings.Lines(string(b)) {
		line = strings.TrimRight(line, "\r\n ")
		if len(line) < 60 {
			continue
		}
		t, err := time.Parse("02Jan2006", strings.TrimSpace(line[:10]))
		if err != nil || t.Unix() < since {
			continue
		}
		var v []float64
		for _, x := range ninoNumber.FindAllString(line[10:], -1) {
			v = append(v, num(x))
		}
		if len(v) != 8 {
			continue
		}
		out = append(out, week{t.Unix(), v[4], v[5], v[1], v[7]})
	}
	if len(out) < 50 {
		return nil, errors.New("unexpected format: too few weeks")
	}
	return jsonBlob("nino", out, out[len(out)-1].T, len(out))
}

var ninoNumber = regexp.MustCompile(`-?\d+\.\d`)

// fetchWarming joins two independent records of the world's temperature:
// NASA's by month, and the Met Office's by year since the 1850s.
func fetchWarming(ctx context.Context, env *Env) (*Result, error) {
	r, err := env.HTTP.Get(ctx, freshReq("https://data.giss.nasa.gov/gistemp/tabledata_v4/GLB.Ts+dSST.csv"))
	if err != nil {
		return nil, err
	}
	months, err := ParseGISTEMP(r.Body)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"months": months}
	if r, err := env.HTTP.Get(ctx, freshReq("https://climate.metoffice.cloud/formatted_data/gmt_HadCRUT5.csv")); err == nil {
		if y := ParseHadCRUT(r.Body); len(y) > 100 {
			out["years"] = y
		}
	}
	whole := out["years"] != nil
	if !whole { // the years from last time are as good as new
		out["years"] = []any{}
		if old, _, _ := env.Store.GetKV("blob:warming"); old != nil {
			var had struct{ Years []any }
			_, body, _ := strings.Cut(string(old), "\n")
			if json.Unmarshal([]byte(body), &had) == nil && len(had.Years) > 0 {
				out["years"] = had.Years
			}
		}
	}
	res, err := jsonBlob("warming", out, int64(months[len(months)-1][0]), len(months))
	if err == nil && !whole {
		res.Retry = time.Hour
	}
	return res, err
}

// ParseGISTEMP returns the monthly difference from the 1951 to 1980 average.
func ParseGISTEMP(b []byte) ([][2]float64, error) {
	pts := [][2]float64{}
	for line := range strings.Lines(string(b)) {
		f := strings.Split(strings.TrimSpace(line), ",")
		y, err := strconv.Atoi(f[0])
		if err != nil || len(f) < 13 {
			continue
		}
		for m := 1; m <= 12; m++ {
			if v := num(f[m]); !math.IsNaN(v) && math.Abs(v) < 10 {
				pts = append(pts, [2]float64{float64(time.Date(y, time.Month(m), 15, 0, 0, 0, 0, time.UTC).Unix()), v})
			}
		}
	}
	if len(pts) < 500 {
		return nil, errors.New("unexpected format: too few months")
	}
	return pts, nil
}

// ParseHadCRUT returns the yearly difference from the 1850 to 1900 average.
func ParseHadCRUT(b []byte) []yearly {
	var out []yearly
	for line := range strings.Lines(string(b)) {
		f := strings.Split(strings.TrimSpace(line), ",")
		if len(f) < 2 {
			continue
		}
		if y, err := strconv.Atoi(f[0]); err == nil && y >= 1850 && y < 2200 {
			if v := num(f[1]); !math.IsNaN(v) && math.Abs(v) < 10 {
				out = append(out, yearly{y, v})
			}
		}
	}
	return out
}

// ----------------------------------------------------------------- volcanoes

// ParseVolcanoes reads the Smithsonian's list of every volcano active in the
// last 12,000 years.
func ParseVolcanoes(b []byte, env *Env) (*Result, error) {
	var in struct {
		Features []struct {
			Geometry struct {
				Coordinates []float64 `json:"coordinates"`
			} `json:"geometry"`
			P struct {
				Number int      `json:"Volcano_Number"`
				Name   string   `json:"Volcano_Name"`
				Type   string   `json:"Primary_Volcano_Type"`
				Last   *float64 `json:"Last_Eruption_Year"`
				Elev   *float64 `json:"Elevation"`
			} `json:"properties"`
		} `json:"features"`
	}
	if err := json.Unmarshal(b, &in); err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	type mount struct {
		ID   int      `json:"id"`
		Name string   `json:"name"`
		Lat  float64  `json:"lat"`
		Lon  float64  `json:"lon"`
		Type string   `json:"type"`
		Last *float64 `json:"last"` // negative before the common era
		Elev *float64 `json:"elev"`
		ISO3 string   `json:"iso3,omitempty"`
	}
	out := []mount{}
	for _, f := range in.Features {
		c := f.Geometry.Coordinates
		if len(c) < 2 || !validPoint(c[1], c[0]) || f.P.Name == "" {
			continue
		}
		m := mount{ID: f.P.Number, Name: plain(f.P.Name, 60), Lat: round(c[1], 3), Lon: round(c[0], 3), Type: plain(f.P.Type, 40), Last: f.P.Last, Elev: f.P.Elev}
		if n, _ := env.Geo.Near(m.Lat, m.Lon, 60); n != nil {
			m.ISO3 = n.ISO3
		}
		out = append(out, m)
	}
	if len(out) < 5 {
		return nil, fmt.Errorf("only %d volcanoes", len(out))
	}
	return jsonBlob("volcanoes", out, env.Now().Unix(), len(out))
}

// ------------------------------------------------------- the whole Earth seen

// ParseEPIC lists the latest day of pictures from 1.5 million km away.
func ParseEPIC(b []byte, _ *Env) (*Result, error) {
	var in []struct {
		Image string `json:"image"`
		Date  string `json:"date"`
		At    struct {
			Lat float64 `json:"lat"`
			Lon float64 `json:"lon"`
		} `json:"centroid_coordinates"`
	}
	if err := json.Unmarshal(b, &in); err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	type shot struct {
		ID  string  `json:"id"`
		T   int64   `json:"t"`
		Lat float64 `json:"lat"`
		Lon float64 `json:"lon"`
	}
	out := []shot{}
	for _, x := range in {
		if t := unix(x.Date); t > 0 && epicName.MatchString(x.Image) {
			out = append(out, shot{x.Image, t, round(x.At.Lat, 1), round(x.At.Lon, 1)})
		}
	}
	if len(out) == 0 {
		return nil, errors.New("no pictures listed")
	}
	return jsonBlob("epic", out, out[len(out)-1].T, len(out))
}

var epicName = regexp.MustCompile(`^epic_1b_(20\d\d)([01]\d)([0-3]\d)\d{6}$`)

// EPICURL builds the address of one picture, or reports false.
func EPICURL(id string) (string, bool) {
	m := epicName.FindStringSubmatch(id)
	if m == nil {
		return "", false
	}
	return "https://epic.gsfc.nasa.gov/archive/natural/" + m[1] + "/" + m[2] + "/" + m[3] + "/jpg/" + id + ".jpg", true
}
