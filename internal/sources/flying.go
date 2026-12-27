package sources

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"gios/internal/aero"
	"gios/internal/egress"
	"gios/internal/geo"
)

// Aviation weather: what airports measure right now, and the warnings issued
// to aircraft. Unlike the city weather, which is a model, these are readings
// from instruments, so the interface may print them as measured.

const awc = "https://aviationweather.gov"

// Airports is one round of airport reports, in columns to keep it small.
type Airports struct {
	T     int64      `json:"t"`
	ID    []string   `json:"id"`
	Lat   []float64  `json:"lat"`
	Lon   []float64  `json:"lon"`
	Elev  []float64  `json:"elev"` // m
	At    []int64    `json:"at"`
	Temp  []*float64 `json:"temp"` // °C
	Dew   []*float64 `json:"dew"`
	Dir   []*float64 `json:"dir"` // degrees; missing when variable
	Speed []*float64 `json:"spd"` // kt
	Gust  []*float64 `json:"gust"`
	Vis   []*float64 `json:"vis"` // km; 16 stands for 10 miles or more
	QNH   []*float64 `json:"qnh"` // hPa
	Wx    []string   `json:"wx"`
	Ceil  []*float64 `json:"ceil"` // ft, lowest broken or overcast layer
	Cat   []string   `json:"cat"`  // VFR, MVFR, IFR, LIFR
	Raw   []string   `json:"raw"`

	// Rows that hold no record, by column: "temp", "spd" and "qnh". The airports
	// around contradict the reading, or it is an air pressure at sea level that
	// was worked out high above the sea.
	Odd map[string][]int `json:"odd"`
	// Rows of the most extreme readings among the others.
	Hot   []int `json:"hot"`
	Cold  []int `json:"cold"`
	Windy []int `json:"windy"`
	Murky []int `json:"murky"`
	High  []int `json:"high"`
	Low   []int `json:"low"`
}

func opt(s string) *float64 {
	f := num(s)
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return nil
	}
	return &f
}
func optRound(p *float64, by float64, places int) *float64 {
	if p == nil {
		return nil
	}
	v := round(*p*by, places)
	return &v
}

// ParseMETAR reads the hourly bundle of every airport report.
func ParseMETAR(b []byte, env *Env) (*Result, error) {
	if len(b) > 2 && b[0] == 0x1f && b[1] == 0x8b {
		zr, err := gzip.NewReader(bytes.NewReader(b))
		if err != nil {
			return nil, err
		}
		if b, err = io.ReadAll(io.LimitReader(zr, 32<<20)); err != nil {
			return nil, err
		}
	}
	i := bytes.Index(b, []byte("raw_text,"))
	if i < 0 {
		return nil, errors.New("unexpected format: no header")
	}
	r := csv.NewReader(bytes.NewReader(b[i:]))
	r.FieldsPerRecord = -1
	r.ReuseRecord = true
	head, err := r.Read()
	if err != nil {
		return nil, err
	}
	at := map[string]int{}
	var sky, base []int
	for i, h := range head {
		switch h {
		case "sky_cover":
			sky = append(sky, i)
		case "cloud_base_ft_agl":
			base = append(base, i)
		default:
			at[h] = i
		}
	}
	for _, need := range []string{"station_id", "observation_time", "latitude", "longitude", "temp_c", "wind_speed_kt", "flight_category"} {
		if _, ok := at[need]; !ok {
			return nil, fmt.Errorf("unexpected format: no %s", need)
		}
	}
	now := env.Now().Unix()
	a := &Airports{T: now}
	for {
		row, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		f := func(k string) string {
			if i, ok := at[k]; ok && i < len(row) {
				return row[i]
			}
			return ""
		}
		lat, lon, t := num(f("latitude")), num(f("longitude")), unix(f("observation_time"))
		if !validPoint(lat, lon) || t < now-3*3600 || t > now+900 || f("station_id") == "" {
			continue
		}
		vis := optRound(opt(strings.TrimSuffix(f("visibility_statute_mi"), "+")), 1.609344, 1)
		if vis != nil {
			*vis = min(*vis, 16)
		}
		var ceil *float64
		for k := range sky {
			if k < len(base) && base[k] < len(row) && (row[sky[k]] == "BKN" || row[sky[k]] == "OVC" || row[sky[k]] == "OVX") {
				if h := opt(row[base[k]]); h != nil && (ceil == nil || *h < *ceil) {
					ceil = h
				}
			}
		}
		if v := opt(f("vert_vis_ft")); v != nil && ceil == nil {
			ceil = v
		}
		a.ID = append(a.ID, strings.Clone(f("station_id")))
		a.Lat, a.Lon = append(a.Lat, round(lat, 3)), append(a.Lon, round(lon, 3))
		elev, qnh := numOr(f("elevation_m"), 0), optRound(opt(f("altim_in_hg")), 33.8639, 0)
		a.Elev = append(a.Elev, elev)
		a.At = append(a.At, t)
		a.Temp, a.Dew = append(a.Temp, opt(f("temp_c"))), append(a.Dew, opt(f("dewpoint_c")))
		wind, gust := opt(f("wind_speed_kt")), opt(f("wind_gust_kt"))
		if mistyped.MatchString(f("raw_text")) || wind != nil && *wind >= 50 && gust == nil && elev < 1000 && qnh != nil && *qnh >= 1000 {
			wind, gust = nil, nil
		}
		a.Dir, a.Speed, a.Gust = append(a.Dir, opt(f("wind_dir_degrees"))), append(a.Speed, wind), append(a.Gust, gust)
		a.Vis, a.QNH = append(a.Vis, vis), append(a.QNH, qnh)
		a.Wx, a.Ceil, a.Cat = append(a.Wx, strings.Clone(f("wx_string"))), append(a.Ceil, ceil), append(a.Cat, category(f("flight_category")))
		a.Raw = append(a.Raw, plain(f("raw_text"), 400))
	}
	if len(a.ID) < 20 {
		return nil, fmt.Errorf("only %d usable reports", len(a.ID))
	}
	a.rank()
	data, err := json.Marshal(a)
	if err != nil {
		return nil, err
	}
	return &Result{Count: len(a.ID), Blobs: map[string]Blob{"metar": {Type: "application/json", Data: data, At: now}}}, nil
}

// Reports are typed by hand in many places. A wind below 100 has two digits, so
// "070090KT" was meant to be 9 knots and not 90, or something else again. Half
// an hour later it was "07090KT", which only gives itself away because a storm
// comes in gusts and under low pressure. Some stations say themselves that
// their winds are unreliable.
var mistyped = regexp.MustCompile(`\b(?:\d{3}|VRB)0\d\d(?:G\d+)?(?:KT|MPS)\b|\bWI?NDS? UN-?RELIABLE`)

// Limits outside which a reading is a broken sensor, not weather.
var sane = map[string][2]float64{"temp": {-70, 54}, "spd": {0, 110}, "qnh": {900, 1070}}

// category keeps the four known names. The file says "null" where a report
// lacks the visibility or the ceiling to work one out.
func category(s string) string {
	switch s {
	case "VFR", "MVFR", "IFR", "LIFR":
		return strings.Clone(s)
	}
	return ""
}

// around lists the airports within 300 km of each one, except those that share
// its place.
func (a *Airports) around() [][]int {
	const far = 300
	order := make([]int, len(a.ID))
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(x, y int) bool { return a.Lat[order[x]] < a.Lat[order[y]] })
	out := make([][]int, len(a.ID))
	for n, i := range order {
		for _, j := range order[n+1:] {
			if (a.Lat[j]-a.Lat[i])*111 > far {
				break
			}
			if east := math.Remainder(a.Lon[j]-a.Lon[i], 360); math.Abs(east)*111*math.Cos(a.Lat[j]*math.Pi/180) > far*1.1 {
				continue
			}
			if km := geo.Km(a.Lat[i], a.Lon[i], a.Lat[j], a.Lon[j]); km > 1 && km < far {
				out[i], out[j] = append(out[i], j), append(out[j], i)
			}
		}
	}
	return out
}

// doubt finds the readings that are outside the limits, or far above or below
// what most airports around them tell. The functions say how high and how low
// the reading of a neighbour could well be at a place so many kilometres higher.
func doubt(col []*float64, near [][]int, elev []float64, lim [2]float64, above, below float64, most, least func(v, up float64) float64) []int {
	within := func(v *float64) bool { return v != nil && *v >= lim[0] && *v <= lim[1] }
	middle := func(l []float64) float64 { sort.Float64s(l); return l[len(l)/2] }
	out, highs, lows := []int{}, []float64{}, []float64{}
	for i, v := range col {
		if v == nil {
			continue
		}
		highs, lows = highs[:0], lows[:0]
		for _, j := range near[i] {
			if up := (elev[i] - elev[j]) / 1000; within(col[j]) {
				highs, lows = append(highs, most(*col[j], up)), append(lows, least(*col[j], up))
			}
		}
		if !within(v) || len(highs) > 0 && (*v > middle(highs)+above || *v < middle(lows)-below) {
			out = append(out, i)
		}
	}
	return out
}

// rank picks the extremes. One faulty thermometer would otherwise always win,
// so a reading has to agree with the airports around it.
func (a *Airports) rank() {
	near := a.around()
	a.Odd = map[string][]int{}
	same := func(v, _ float64) float64 { return v }
	// It is mostly colder higher up, but on a clear winter morning the cold lies in the valleys.
	a.Odd["temp"] = doubt(a.Temp, near, a.Elev, sane["temp"], 9, 14, func(v, up float64) float64 { return v - 6.5*min(0, up) }, func(v, up float64) float64 { return v - 6.5*max(0, up) })
	a.Odd["spd"] = doubt(a.Speed, near, a.Elev, sane["spd"], 32, 200, func(v, up float64) float64 { return v + 25*max(0, up) }, same)
	low, high := slices.Clone(a.QNH), []int{}
	for i, m := range a.Elev {
		if m > 1000 && low[i] != nil {
			low[i], high = nil, append(high, i)
		}
	}
	a.Odd["qnh"] = append(high, doubt(low, near, a.Elev, sane["qnh"], 14, 18, same, same)...)
	pick := func(col []*float64, odd []int, up bool) []int {
		rows := []int{}
		for i, v := range col {
			if v != nil && !slices.Contains(odd, i) {
				rows = append(rows, i)
			}
		}
		sort.SliceStable(rows, func(x, y int) bool {
			if up {
				return *col[rows[x]] > *col[rows[y]]
			}
			return *col[rows[x]] < *col[rows[y]]
		})
		return rows[:min(8, len(rows))]
	}
	a.Hot, a.Cold = pick(a.Temp, a.Odd["temp"], true), pick(a.Temp, a.Odd["temp"], false)
	a.Windy = pick(a.Speed, a.Odd["spd"], true)
	a.High, a.Low = pick(a.QNH, a.Odd["qnh"], true), pick(a.QNH, a.Odd["qnh"], false)
	a.Murky = pick(a.Vis, nil, false)
	if n := slices.IndexFunc(a.Murky, func(i int) bool { return *a.Vis[i] > 1.5 }); n >= 0 {
		a.Murky = a.Murky[:n]
	}
}

// ParseStations reads the names behind the four-letter airport codes.
func ParseStations(b []byte, env *Env) (*Result, error) {
	if len(b) > 2 && b[0] == 0x1f && b[1] == 0x8b {
		zr, err := gzip.NewReader(bytes.NewReader(b))
		if err != nil {
			return nil, err
		}
		if b, err = io.ReadAll(io.LimitReader(zr, 32<<20)); err != nil {
			return nil, err
		}
	}
	var in []struct {
		ID      string   `json:"id"`
		IATA    string   `json:"iataId"`
		Site    string   `json:"site"`
		Country string   `json:"country"`
		Kinds   []string `json:"siteType"`
	}
	if err := json.Unmarshal(b, &in); err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	out := map[string][3]string{}
	for _, s := range in {
		for _, k := range s.Kinds {
			if (k == "METAR" || k == "TAF") && s.ID != "" {
				iso3 := ""
				if c := env.Geo.ByISO2(s.Country); c != nil {
					iso3 = c.ISO3
				}
				out[s.ID] = [3]string{fuller(airportName(s.Site), aero.Get().Airport(s.ID)), s.IATA, iso3}
			}
		}
	}
	if len(out) < 20 {
		return nil, fmt.Errorf("only %d stations", len(out))
	}
	data, err := json.Marshal(out)
	if err != nil {
		return nil, err
	}
	return &Result{Count: len(out), Blobs: map[string]Blob{"airports": {Type: "application/json", Data: data, At: env.Now().Unix()}}}, nil
}

var (
	airportShort = regexp.MustCompile(`\b(?:Intl|Rgnl|Muni|Arpt|Cnty|Fld|Arfld|Mem|Exec|Univ|Ft|Mtn|AFB|ARB|AAF|NAS)\b`)
	airportLong  = map[string]string{"Intl": "International", "Rgnl": "Regional", "Muni": "Municipal", "Arpt": "Airport", "Cnty": "County", "Fld": "Field", "Arfld": "Airfield", "Mem": "Memorial", "Exec": "Executive", "Univ": "University", "Ft": "Fort", "Mtn": "Mountain", "ARB": "Air Reserve Base", "AFB": "Air Force Base", "AAF": "Army Airfield", "NAS": "Naval Air Station"}
	airportMarks = strings.NewReplacer("/", ", ", "(", " (")
	spacedComma  = regexp.MustCompile(`\s+,`)
	brackets     = strings.NewReplacer("(", " ", ")", " ")
)

// airportName spells out the short forms. Some names lost a bracket at their
// source, which cuts them to a fixed length.
func airportName(s string) string {
	s = airportShort.ReplaceAllStringFunc(plain(s, 70), func(w string) string { return airportLong[w] })
	s = airportMarks.Replace(s)
	if strings.Count(s, "(") != strings.Count(s, ")") {
		s = brackets.Replace(s)
	}
	return strings.Trim(strings.Join(strings.Fields(spacedComma.ReplaceAllString(s, ",")), " "), " ,")
}

var (
	airportWords = regexp.MustCompile(`\([^)]*\)|\b(?:International|Airport|Air Base|Airfield|Airpark|Aerodrome|Regional|Municipal|Domestic|National|Field)\b`)
	notLetters   = regexp.MustCompile(`[^\p{L}\p{N}]+`)
)

// fuller puts back what NOAA leaves out of the names of airports outside North
// America: "Jakarta, Hatta International" is Soekarno-Hatta. The directory of
// flight routes has the whole name. One that would only get a tail, or grow
// too long for a list, stays as it is.
func fuller(name string, a *aero.Airport) string {
	town, rest, ok := strings.Cut(name, ", ")
	if !ok || a == nil || a.ISO2 == "US" || a.ISO2 == "CA" {
		return name
	}
	bare := func(s string) string {
		s, _, _ = strings.Cut(s, ",")
		return strings.Trim(strings.Join(strings.Fields(airportWords.ReplaceAllString(s, "")), " "), " -–/")
	}
	spaced := func(s string) string {
		return " " + strings.TrimSpace(notLetters.ReplaceAllString(geo.Fold(s), " ")) + " "
	}
	short, whole := bare(rest), bare(a.Name)
	for _, t := range []string{town, a.City} {
		if n := len(t); n > 0 && len(whole) > n && strings.EqualFold(whole[:n], t) && strings.ContainsRune(" -/", rune(whole[n])) {
			whole = strings.Trim(whole[n:], " -–/")
		}
	}
	first, _ := utf8.DecodeRuneInString(whole)
	s, w := spaced(short), spaced(whole)
	if last := s[strings.LastIndex(strings.TrimSpace(s), " ")+1:]; len(last) > 7 {
		s = strings.TrimRight(s, " ") // "Perdanakusum" was cut off
	}
	if short == "" || !strings.Contains(rest, short) || !unicode.IsUpper(first) || strings.ContainsAny(whole, "(/") || len(strings.Fields(w)) > 3 ||
		!strings.Contains(w, s) || strings.HasPrefix(w, spaced(short)) || strings.Contains(w, spaced(town)) {
		return name
	}
	return town + ", " + strings.Replace(rest, short, whole, 1)
}

// NameAirports gives a directory of airports that an older version has stored
// the names of today.
func NameAirports(stored []byte) []byte {
	var of map[string][3]string
	if json.Unmarshal(stored, &of) != nil {
		return stored
	}
	for id, x := range of {
		x[0] = fuller(x[0], aero.Get().Airport(id))
		of[id] = x
	}
	b, err := json.Marshal(of)
	if err != nil {
		return stored
	}
	return b
}

// Sigmet is one warning to aircraft about an area of dangerous weather.
type Sigmet struct {
	ID     string       `json:"id"`
	Region string       `json:"fir"`
	Hazard string       `json:"haz"` // TS, TURB, ICE, VA, MTW, DS, SS, TC, GR, RDOACT_CLD
	Detail string       `json:"note,omitempty"`
	Later  bool         `json:"later,omitempty"` // where the same hazard is forecast to be
	Base   *float64     `json:"base,omitempty"`  // ft
	Top    *float64     `json:"top,omitempty"`
	From   int64        `json:"from"`
	To     int64        `json:"to"`
	Raw    string       `json:"raw"`
	Area   [][2]float64 `json:"area"` // lon, lat
}

type awcPoint struct {
	Lon *float64 `json:"lon"`
	Lat *float64 `json:"lat"`
}

// awcArea reads an outline that may be one ring or a list of rings.
func awcArea(raw json.RawMessage) [][2]float64 {
	var ring []awcPoint
	if json.Unmarshal(raw, &ring) != nil {
		var rings [][]awcPoint
		if json.Unmarshal(raw, &rings) != nil || len(rings) == 0 {
			return nil
		}
		ring = rings[0]
	}
	out := [][2]float64{}
	for _, p := range ring {
		if p.Lon != nil && p.Lat != nil && validPoint(*p.Lat, *p.Lon) {
			out = append(out, [2]float64{round(*p.Lon, 3), round(*p.Lat, 3)})
		}
	}
	return out
}

var hazardDialect = map[string]string{"CONVECTIVE": "TS", "TSGR": "TS", "MTN OBSCN": "OBSC", "IFR": "IFR"}

// ParseSigmets reads the international list; ParseUSSigmets the American one,
// which is published separately and in another shape.
// firName drops the code in front of a region's name. It is not always the
// region's own: Central America is MHTG, and named "MHCC CENTRAL AMERICAN".
func firName(id, name string) string {
	code, rest, ok := strings.Cut(strings.TrimSpace(name), " ")
	if ok && len(code) == 4 && len(id) > 1 && strings.HasPrefix(code, id[:2]) {
		name = rest
	}
	return titleCase(name)
}

func ParseSigmets(b []byte, now int64) ([]Sigmet, error) {
	var in []struct {
		ICAO   string          `json:"icaoId"`
		FIR    string          `json:"firId"`
		Name   string          `json:"firName"`
		From   int64           `json:"validTimeFrom"`
		To     int64           `json:"validTimeTo"`
		Series string          `json:"seriesId"`
		Hazard string          `json:"hazard"`
		Qual   string          `json:"qualifier"`
		Base   *float64        `json:"base"`
		Top    *float64        `json:"top"`
		Coords json.RawMessage `json:"coords"`
		Raw    string          `json:"rawSigmet"`
	}
	if err := json.Unmarshal(b, &in); err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	// An ash cloud or a cyclone comes as two areas with one text: number "2" is
	// where it was seen, "2F" where it is forecast to be.
	seen := map[string]bool{}
	for _, s := range in {
		seen[s.Series+s.Raw] = true
	}
	out := []Sigmet{}
	for _, s := range in {
		area := awcArea(s.Coords)
		if s.To < now || s.From == 0 || len(area) < 1 || s.Hazard == "" {
			continue
		}
		first, twin := strings.CutSuffix(s.Series, "F")
		out = append(out, Sigmet{ID: hash(fmt.Sprint("sigmet", s.FIR, s.Series, s.Hazard, s.From)), Region: firName(s.FIR, s.Name), Later: twin && seen[first+s.Raw], Hazard: s.Hazard, Detail: plain(s.Qual, 60), Base: s.Base, Top: s.Top, From: s.From, To: s.To, Raw: plain(s.Raw, 900), Area: area})
	}
	return out, nil
}

func ParseUSSigmets(b []byte, now int64) ([]Sigmet, error) {
	var in []struct {
		Kind   string          `json:"airSigmetType"`
		Series string          `json:"seriesId"`
		Hazard string          `json:"hazard"`
		From   int64           `json:"validTimeFrom"`
		To     int64           `json:"validTimeTo"`
		Low    *float64        `json:"altitudeLow1"`
		High   *float64        `json:"altitudeHi2"`
		High1  *float64        `json:"altitudeHi1"`
		Coords json.RawMessage `json:"coords"`
		Raw    string          `json:"rawAirSigmet"`
	}
	if err := json.Unmarshal(b, &in); err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	out := []Sigmet{}
	for _, s := range in {
		area := awcArea(s.Coords)
		if s.Kind != "SIGMET" || s.To < now || len(area) < 3 {
			continue
		}
		haz := s.Hazard
		if v, ok := hazardDialect[haz]; ok {
			haz = v
		}
		top := s.High
		if top == nil {
			top = s.High1
		}
		out = append(out, Sigmet{ID: hash(fmt.Sprint("sigmet", "US", s.Series, haz, s.From)), Region: "United States", Hazard: haz, Base: s.Low, Top: top, From: s.From, To: s.To, Raw: plain(s.Raw, 900), Area: area})
	}
	return out, nil
}

func fetchSigmets(ctx context.Context, env *Env) (*Result, error) {
	now := env.Now().Unix()
	all := []Sigmet{}
	for _, x := range []struct {
		path  string
		parse func([]byte, int64) ([]Sigmet, error)
	}{{"/api/data/isigmet?format=json", ParseSigmets}, {"/api/data/airsigmet?format=json", ParseUSSigmets}} {
		// Two halves of one list, so neither may answer "nothing new".
		r, err := env.HTTP.Get(ctx, egress.Req{URL: awc + x.path, Fresh: true})
		if err != nil {
			return nil, err
		}
		if r.Status == 204 || len(bytes.TrimSpace(r.Body)) == 0 { // nothing in force
			continue
		}
		s, err := x.parse(r.Body, now)
		if err != nil {
			return nil, err
		}
		all = append(all, s...)
	}
	data, err := json.Marshal(all)
	if err != nil {
		return nil, err
	}
	return &Result{Count: len(all), Blobs: map[string]Blob{"sigmet": {Type: "application/json", Data: data, At: now}}}, nil
}

// Delay is one American airport that is closed, stopped or slow.
type Delay struct {
	Airport string `json:"apt"`
	Kind    string `json:"kind"`
	Why     string `json:"why"`
	Extent  string `json:"extent,omitempty"`
	Until   string `json:"until,omitempty"`
}

var notam = regexp.MustCompile(`^!\w+ \d+/\d+ \w+ `)

// ParseFAA reads the status page of the US air traffic control system.
func ParseFAA(b []byte, env *Env) (*Result, error) {
	var in struct {
		Updated string `xml:"Update_Time"`
		Types   []struct {
			Name   string `xml:"Name"`
			Ground []struct {
				Apt string `xml:"ARPT"`
				Why string `xml:"Reason"`
				Avg string `xml:"Avg"`
				Max string `xml:"Max"`
			} `xml:"Ground_Delay_List>Ground_Delay"`
			Stops []struct {
				Apt string `xml:"ARPT"`
				Why string `xml:"Reason"`
				End string `xml:"End_Time"`
			} `xml:"Ground_Stop_List>Program"`
			Slow []struct {
				Apt string `xml:"ARPT"`
				Why string `xml:"Reason"`
				AD  struct {
					Type  string `xml:"Type,attr"`
					Min   string `xml:"Min"`
					Max   string `xml:"Max"`
					Trend string `xml:"Trend"`
				} `xml:"Arrival_Departure"`
			} `xml:"Arrival_Departure_Delay_List>Delay"`
			Closed []struct {
				Apt    string `xml:"ARPT"`
				Why    string `xml:"Reason"`
				Reopen string `xml:"Reopen"`
			} `xml:"Airport_Closure_List>Airport"`
		} `xml:"Delay_type"`
	}
	d := xml.NewDecoder(bytes.NewReader(b))
	d.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	if err := d.Decode(&in); err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	if in.Updated == "" {
		return nil, errors.New("unexpected format: no update time")
	}
	out := []Delay{}
	why := func(s string) string { return sentence(plain(s, 90)) }
	for _, t := range in.Types {
		for _, x := range t.Ground {
			out = append(out, Delay{Airport: x.Apt, Kind: "Ground delay", Why: why(x.Why), Extent: "average " + plain(x.Avg, 40)})
		}
		for _, x := range t.Stops {
			out = append(out, Delay{Airport: x.Apt, Kind: "Ground stop", Why: why(x.Why), Until: plain(x.End, 40)})
		}
		for _, x := range t.Slow {
			out = append(out, Delay{Airport: x.Apt, Kind: x.AD.Type + " delay", Why: why(x.Why), Extent: plain(x.AD.Min, 30) + " to " + plain(x.AD.Max, 30)})
		}
		for _, x := range t.Closed {
			// Standing notices that shut an airport to one kind of traffic only.
			if s := strings.ToUpper(x.Why); strings.Contains(s, "CLSD TO") || strings.Contains(s, "CLSD EXC") {
				continue
			}
			out = append(out, Delay{Airport: x.Apt, Kind: "Closed", Why: "Closed by a notice to pilots", Until: plain(x.Reopen, 40)})
		}
	}
	data, err := json.Marshal(out)
	if err != nil {
		return nil, err
	}
	return &Result{Count: len(out), Blobs: map[string]Blob{"faa": {Type: "application/json", Data: data, At: env.Now().Unix()}}}, nil
}

var icaoCode = regexp.MustCompile(`^[A-Z][A-Z0-9]{3}$`)

// Outlook is the official forecast for one airport, as issued.
func Outlook(ctx context.Context, env *Env, icao string) (string, error) {
	if !icaoCode.MatchString(icao) {
		return "", errors.New("not an airport code")
	}
	r, err := env.get(ctx, awc+"/api/data/taf?ids="+url.QueryEscape(icao)+"&format=raw")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(r.Body)), nil
}
