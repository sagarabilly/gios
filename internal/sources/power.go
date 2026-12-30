package sources

import (
	"bytes"
	"cmp"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"gios/internal/egress"
	"gios/internal/model"
)

// ---------------------------------------------------------------- electricity, live

// PowerGrid is what one grid operator says about the electricity of its country or
// region at this moment. All powers are megawatts.
type PowerGrid struct {
	ID   string             `json:"id"`
	Name string             `json:"name"`
	ISO3 string             `json:"iso3"`
	Org  string             `json:"org"`
	Home string             `json:"home"`
	T    int64              `json:"t"`
	MW   map[string]float64 `json:"mw"`             // by source: coal, gas, oil, fuel (burnt, not told apart), nuclear, hydro, wind, solar, bio, geo, other, storage
	Make float64            `json:"make"`           // all of it, without what storage gives back
	Load float64            `json:"load"`           // what is used; 0 when not told
	Net  *float64           `json:"net,omitempty"`  // brought in from outside, negative when sent out
	CO2  float64            `json:"co2,omitempty"`  // grams for each kilowatt hour, when the operator works it out
	Note string             `json:"note,omitempty"` // what the figures leave out
	Lack []string           `json:"lack,omitempty"` // sources that the operator usually tells, but not this time
}

type operator struct {
	id, name, iso3, org, home, terms string
	every                            time.Duration
	url                              func(now time.Time) string
	day                              func(now time.Time) string                       // the address that also holds the past 24 hours, if that is another
	parse                            func([]byte, time.Time) ([]PowerGrid, error)     // the present first, then what else the answer holds
	fetch                            func(context.Context, *Env) ([]PowerGrid, error) // when one address is not enough
	late                             bool                                             // the figure is a sum, and the power stations report one after the other during the hour
	anew                             int                                              // hours ahead of UTC of one whose table begins empty at each midnight
	note                             string
}

// empty tells that the table of the new day may hold nothing yet.
func (o operator) empty(now time.Time) bool {
	return o.anew != 0 && (now.Unix()+int64(o.anew)*3600)%86400 < 90*60
}

func at(u string) func(time.Time) string { return func(time.Time) string { return u } }

func elexon(back time.Duration) func(time.Time) string {
	const clock = "2006-01-02T15:04Z"
	return func(now time.Time) string {
		return "https://data.elexon.co.uk/bmrs/api/v1/datasets/FUELINST/stream?publishDateTimeFrom=" + now.UTC().Add(-back).Format(clock) + "&publishDateTimeTo=" + now.UTC().Format(clock)
	}
}

func whole(v float64) float64 { return math.Round(v) }

func ptr(v float64) *float64 { return &v }

var errGrid = errors.New("unexpected format: no power figures")

// latestFirst puts the present before the past.
func latestFirst(l []PowerGrid) ([]PowerGrid, error) {
	if len(l) == 0 {
		return nil, errGrid
	}
	slices.SortFunc(l, func(a, b PowerGrid) int { return cmp.Compare(b.T, a.T) })
	return l, nil
}

func parseElexon(body []byte, _ time.Time) ([]PowerGrid, error) {
	var d []struct {
		StartTime  string
		FuelType   string
		Generation float64
	}
	if err := readJSON(body, &d); err != nil {
		return nil, err
	}
	at := map[string]PowerGrid{}
	kinds := map[string]string{"CCGT": "gas", "OCGT": "gas", "COAL": "coal", "OIL": "oil", "NUCLEAR": "nuclear", "NPSHYD": "hydro", "WIND": "wind", "BIOMASS": "bio", "PS": "storage"}
	for _, x := range d {
		g, ok := at[x.StartTime]
		if !ok {
			g = PowerGrid{T: unix(x.StartTime), MW: map[string]float64{}, Net: ptr(0)}
			at[x.StartTime] = g
		}
		if strings.HasPrefix(x.FuelType, "INT") { // a cable to a neighbour
			*g.Net += x.Generation
			continue
		}
		g.MW[cmp.Or(kinds[x.FuelType], "other")] += x.Generation
	}
	return latestFirst(slices.Collect(maps.Values(at)))
}

func parseFrance(body []byte, _ time.Time) ([]PowerGrid, error) {
	var d struct {
		Results []struct {
			At           string `json:"date_heure"`
			Consommation *float64
			Fioul        float64
			Charbon      float64
			Gaz          float64
			Nucleaire    float64
			Eolien       float64
			Solaire      float64
			Hydraulique  float64
			Pompage      float64
			Bioenergies  float64
			Net          float64 `json:"ech_physiques"`
			CO2          float64 `json:"taux_co2"`
		}
	}
	if err := readJSON(body, &d); err != nil {
		return nil, err
	}
	out := []PowerGrid{}
	for _, r := range d.Results {
		if r.Consommation != nil && r.Nucleaire > 0 {
			out = append(out, PowerGrid{T: unix(r.At), Load: *r.Consommation, Net: ptr(r.Net), CO2: r.CO2,
				MW: map[string]float64{"oil": r.Fioul, "coal": r.Charbon, "gas": r.Gaz, "nuclear": r.Nucleaire, "wind": r.Eolien, "solar": r.Solaire, "hydro": r.Hydraulique, "bio": r.Bioenergies, "storage": r.Pompage}})
		}
	}
	return latestFirst(out)
}

// Germany publishes one series for each kind of power station, in megawatt
// hours for each quarter of an hour, and starts a new file every Monday.
var german = map[string]string{"1223": "coal", "4069": "coal", "4071": "gas", "1227": "other", "4066": "bio", "1226": "hydro", "1228": "geo", "1225": "wind", "4067": "wind", "4068": "solar", "4070": "storage", "410": "load"}

func parseSMARD(body []byte) (map[int64]float64, error) {
	var d struct{ Series [][2]*float64 }
	if err := readJSON(body, &d); err != nil {
		return nil, err
	}
	out := map[int64]float64{}
	for _, p := range d.Series {
		if p[0] != nil && p[1] != nil {
			out[int64(*p[0]/1000)] = *p[1] * 4
		}
	}
	return out, nil
}

// joinSMARD takes the quarter hours that every series has reached. One that has
// fallen far behind, as over holidays, does not hold up the others: it is
// named as missing.
func joinSMARD(all map[string]map[int64]float64) ([]PowerGrid, error) {
	end := map[string]int64{}
	for code := range german {
		if len(all[code]) == 0 {
			return nil, errGrid
		}
		end[code] = slices.Max(slices.Collect(maps.Keys(all[code])))
	}
	usual := slices.Sorted(maps.Values(end))[len(end)/2]
	last := usual
	for code, t := range end {
		if german[code] == "load" || t > usual-6*3600 {
			last = min(last, t)
		}
	}
	out := []PowerGrid{}
	for t := last; t > last-86400; t -= 900 {
		g, whole := PowerGrid{T: t, MW: map[string]float64{}}, true
		for code, kind := range german {
			v, ok := all[code][t]
			switch {
			case ok && kind == "load":
				g.Load = v
			case ok:
				g.MW[kind] += v
			case end[code] < t && !slices.Contains(g.Lack, kind):
				g.Lack = append(g.Lack, kind)
			case end[code] >= t:
				whole = false
			}
		}
		if whole {
			if g.Lack == nil { // what is used and not made here must have come from outside
				g.Net = ptr(g.Load - total(g.MW) - g.MW["storage"])
			}
			out = append(out, g)
		}
	}
	return latestFirst(out)
}

func fetchSMARD(ctx context.Context, env *Env) ([]PowerGrid, error) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		return nil, err
	}
	now := env.Now().In(berlin).Add(-90 * time.Minute) // on Monday after midnight the new file is still empty
	monday := time.Date(now.Year(), now.Month(), now.Day()-(int(now.Weekday())+6)%7, 0, 0, 0, 0, berlin)
	all := map[string]map[int64]float64{}
	codes := slices.SortedFunc(maps.Keys(german), func(a, b string) int { // what is used comes first
		if x := german[a] == "load"; x != (german[b] == "load") {
			return map[bool]int{true: -1, false: 1}[x]
		}
		return strings.Compare(a, b)
	})
	for _, code := range codes {
		get := func(week time.Time) (*egress.Resp, error) {
			return env.HTTP.Get(ctx, egress.Req{URL: fmt.Sprintf("https://www.smard.de/app/chart_data/%s/DE/%s_DE_quarterhour_%d.json", code, code, week.UnixMilli()), Fresh: true, Timeout: 20 * time.Second})
		}
		r, err := get(monday)
		if r != nil && r.Status == 404 { // the file of a new week sometimes comes a day late
			before := monday.AddDate(0, 0, -7)
			r, err = get(before)
			if german[code] == "load" { // without it nothing can be said about the new week
				monday = before
			}
		}
		if err != nil {
			return nil, err
		}
		if all[code], err = parseSMARD(r.Body); err != nil {
			return nil, err
		}
	}
	return joinSMARD(all)
}

func parseDenmark(body []byte, _ time.Time) ([]PowerGrid, error) {
	var d struct {
		Records []struct {
			At       string `json:"Minutes1UTC"`
			CO2      float64
			Emission float64 `json:"CO2Emission"`
			Large    float64 `json:"ProductionGe100MW"`
			Small    float64 `json:"ProductionLt100MW"`
			Solar    float64 `json:"SolarPower"`
			Offshore float64 `json:"OffshoreWindPower"`
			Onshore  float64 `json:"OnshoreWindPower"`
			Net      float64 `json:"Exchange_Sum"`
		}
	}
	if err := readJSON(body, &d); err != nil {
		return nil, err
	}
	out := []PowerGrid{}
	for _, r := range d.Records {
		mw := map[string]float64{"fuel": r.Large + r.Small, "solar": r.Solar, "wind": r.Offshore + r.Onshore}
		out = append(out, PowerGrid{T: unix(r.At), MW: mw, Load: whole(total(mw) + r.Net), Net: ptr(whole(r.Net)), CO2: whole(r.Emission)})
	}
	return latestFirst(out)
}

// parseNordic reads the table of the Norwegian operator, which also covers its
// neighbours. Some cells have not moved for weeks, so each is judged by its
// own time.
func parseNordic(body []byte, now time.Time) ([]PowerGrid, error) {
	type cell struct{ Value, MeasuredAt, CountryCode string }
	var d struct{ NuclearData, HydroData, ThermalData, WindData, NotSpecifiedData, ConsumptionData, NetExchangeData []cell }
	if err := readJSON(body, &d); err != nil {
		return nil, err
	}
	out := []PowerGrid{}
	for _, c := range []struct{ code, iso3, name string }{{"NO", "NOR", "Norway"}, {"SE", "SWE", "Sweden"}, {"FI", "FIN", "Finland"}, {"EE", "EST", "Estonia"}, {"LV", "LVA", "Latvia"}, {"LT", "LTU", "Lithuania"}} {
		g := PowerGrid{ID: strings.ToLower(c.code), Name: c.name, ISO3: c.iso3, MW: map[string]float64{}}
		whole := true
		read := func(l []cell, timed bool) (float64, bool) {
			for _, x := range l {
				if x.CountryCode != c.code {
					continue
				}
				v := num(strings.Map(func(r rune) rune {
					if r == '\u00a0' || r == ' ' || r == '\u202f' {
						return -1
					}
					return r
				}, x.Value))
				if math.IsNaN(v) { // a dash: the country has none
					return 0, false
				}
				if t := unix(x.MeasuredAt); timed {
					if now.Unix()-t > 4*3600 {
						whole = false
						return 0, false
					}
					g.T = max(g.T, t)
				}
				return v, true
			}
			return 0, false
		}
		for kind, l := range map[string][]cell{"nuclear": d.NuclearData, "hydro": d.HydroData, "fuel": d.ThermalData, "wind": d.WindData, "other": d.NotSpecifiedData} {
			if v, ok := read(l, true); ok {
				g.MW[kind] = v
			}
		}
		g.Load, _ = read(d.ConsumptionData, true)
		if v, ok := read(d.NetExchangeData, false); ok {
			g.Net = &v
		}
		if whole && g.T > 0 && len(g.MW) > 0 {
			out = append(out, g)
		}
	}
	if len(out) == 0 {
		return nil, errGrid
	}
	return out, nil
}

func parseBrazil(body []byte, _ time.Time) ([]PowerGrid, error) {
	type region struct {
		Geracao struct {
			Hidraulica, Termica, Eolica, Nuclear, Solar, Mmgd float64
			Itaipu50HzBrasil, Itaipu60Hz                      float64
		}
		CargaVerificada float64
	}
	var d struct {
		Data                                      string
		SudesteECentroOeste, Sul, Nordeste, Norte region
		Internacional                             struct{ Argentina, Paraguai, Uruguai float64 }
	}
	if err := readJSON(body, &d); err != nil {
		return nil, err
	}
	g := PowerGrid{T: unix(d.Data), MW: map[string]float64{}}
	for _, r := range []region{d.SudesteECentroOeste, d.Sul, d.Nordeste, d.Norte} {
		x := r.Geracao
		g.MW["hydro"] += x.Hidraulica + x.Itaipu50HzBrasil + x.Itaipu60Hz
		g.MW["fuel"] += x.Termica
		g.MW["wind"] += x.Eolica
		g.MW["nuclear"] += x.Nuclear
		g.MW["solar"] += max(0, x.Solar) + x.Mmgd
		g.Load += r.CargaVerificada
	}
	if g.T == 0 || g.Load == 0 {
		return nil, errGrid
	}
	g.Net = ptr(whole(g.Load - total(g.MW)))
	return []PowerGrid{g}, nil
}

func parseCalifornia(body []byte, now time.Time) ([]PowerGrid, error) {
	pacific, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		return nil, err
	}
	rows, err := csv.NewReader(bytes.NewReader(body)).ReadAll()
	if err != nil || len(rows) < 2 {
		return nil, errGrid
	}
	kinds := map[string]string{"Solar": "solar", "Wind": "wind", "Geothermal": "geo", "Biomass": "bio", "Biogas": "bio", "Small hydro": "hydro", "Large Hydro": "hydro", "Coal": "coal", "Nuclear": "nuclear", "Natural Gas": "gas", "Batteries": "storage", "Other": "other"}
	out := []PowerGrid{}
	for _, r := range rows[1:] {
		if len(r) != len(rows[0]) || math.IsNaN(num(r[1])) {
			continue // the rest of the day is still empty
		}
		here := now.In(pacific)
		t, err := time.ParseInLocation("2006-01-02 15:04", here.Format("2006-01-02 ")+r[0], pacific)
		if err != nil {
			return nil, errGrid
		}
		if t.Sub(now) > 15*time.Minute {
			t = t.AddDate(0, 0, -1)
		}
		g := PowerGrid{T: t.Unix(), MW: map[string]float64{}}
		for j, name := range rows[0] {
			if name == "Imports" {
				g.Net = ptr(numOr(r[j], 0))
			} else if k := kinds[name]; k != "" {
				g.MW[k] += numOr(r[j], 0)
			}
		}
		g.MW["solar"] = max(0, g.MW["solar"]) // at night the plants use a little themselves
		out = append(out, g)
	}
	return latestFirst(out)
}

func parseMidwest(body []byte, _ time.Time) ([]PowerGrid, error) {
	var d struct {
		Fuel struct {
			Type []struct {
				At   string `json:"INTERVALEST"`
				Kind string `json:"CATEGORY"`
				MW   string `json:"ACT"`
			}
		}
	}
	if err := readJSON(body, &d); err != nil {
		return nil, err
	}
	g := PowerGrid{MW: map[string]float64{}}
	kinds := map[string]string{"Coal": "coal", "Natural Gas": "gas", "Nuclear": "nuclear", "Wind": "wind", "Solar": "solar", "Hydro": "hydro", "Battery Storage": "storage"}
	for _, x := range d.Fuel.Type {
		if x.Kind == "Imports" {
			g.Net = ptr(numOr(x.MW, 0))
			continue
		}
		g.MW[cmp.Or(kinds[x.Kind], "other")] += numOr(x.MW, 0)
		if t, err := time.ParseInLocation("2006-01-02 3:04:05 PM", x.At, time.FixedZone("EST", -5*3600)); err == nil {
			g.T = t.Unix()
		}
	}
	if g.T == 0 {
		return nil, errGrid
	}
	return []PowerGrid{g}, nil
}

func parseTaiwan(body []byte, _ time.Time) ([]PowerGrid, error) {
	var d struct {
		DateTime string
		Data     []map[string]string `json:"aaData"`
	}
	if err := readJSON(bytes.TrimPrefix(body, []byte("\ufeff")), &d); err != nil {
		return nil, err
	}
	t, err := time.ParseInLocation("2006-01-02T15:04:05", d.DateTime, hongkong)
	if err != nil {
		return nil, errGrid
	}
	g := PowerGrid{T: t.Unix(), MW: map[string]float64{}}
	for _, u := range d.Data {
		kind, name, v := u["機組類型"], u["機組名稱"], num(strings.ReplaceAll(u["淨發電量(MW)"], ",", ""))
		if strings.Contains(name, "小計") || math.IsNaN(v) { // subtotals, and units that send nothing
			continue
		}
		k := "other"
		switch {
		case strings.Contains(kind, "儲能"):
			k = "storage"
		case strings.Contains(kind, "燃氣"):
			k = "gas"
		case strings.Contains(kind, "燃煤"):
			k = "coal"
		case strings.Contains(kind, "汽電共生"): // factories that make steam and power
			k = "fuel"
		case strings.Contains(kind, "油"):
			k = "oil"
		case strings.Contains(kind, "核能"):
			k = "nuclear"
		case strings.Contains(kind, "水力"):
			k = "hydro"
		case strings.Contains(kind, "風力"):
			k = "wind"
		case strings.Contains(kind, "太陽能"):
			k = "solar"
		}
		g.MW[k] += v
	}
	if len(g.MW) < 4 {
		return nil, errGrid
	}
	g.Load = whole(total(g.MW) + g.MW["storage"])
	return []PowerGrid{g}, nil
}

var (
	rowRe  = regexp.MustCompile(`(?s)<tr.*?</tr>`)
	cellRe = regexp.MustCompile(`(?s)<t[dh][^>]*>(.*?)</t[dh]>`)
)

func parseBangladesh(body []byte, _ time.Time) ([]PowerGrid, error) {
	out := []PowerGrid{}
	for _, row := range rowRe.FindAll(body, -1) {
		c := []string{}
		for _, m := range cellRe.FindAllSubmatch(row, -1) {
			c = append(c, plain(string(m[1]), 40))
		}
		if len(c) < 16 {
			continue
		}
		t, err := time.ParseInLocation("02-01-2006 15:04:05", c[0]+" "+c[1], time.FixedZone("BST", 6*3600))
		if err != nil {
			continue
		}
		v := func(i int) float64 { return numOr(strings.ReplaceAll(c[i], ",", ""), 0) }
		// Gas, oil, coal, hydro, solar, wind, nuclear, then what comes from India and Nepal.
		g := PowerGrid{T: t.Unix(), MW: map[string]float64{"gas": v(5), "oil": v(6), "coal": v(7), "hydro": v(8), "solar": v(9), "wind": v(10), "nuclear": v(11)}, Net: ptr(v(12) + v(13) + v(14) + v(15)), Load: v(2)}
		if total(g.MW) > 0 {
			out = append(out, g)
		}
	}
	return latestFirst(out)
}

func span(body []byte, id string) string {
	m := regexp.MustCompile(`(?s)<span id="` + regexp.QuoteMeta(id) + `"[^>]*>(.*?)</span>`).FindSubmatch(body)
	if m == nil {
		return ""
	}
	return plain(string(m[1]), 60)
}

func megawatts(s string) float64 {
	return num(strings.ReplaceAll(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "MW")), ",", ""))
}

func parseMexico(body []byte, _ time.Time) ([]PowerGrid, error) {
	when := strings.NewReplacer("a. m.", "AM", "p. m.", "PM").Replace(span(body, "ContentPlaceHolder1_datetimeNAC"))
	t, err := time.ParseInLocation("02/01/2006 03:04:05 PM", when, time.FixedZone("Mexico City", -6*3600))
	load := megawatts(span(body, "ContentPlaceHolder1_demandaNAC"))
	if err != nil || !(load > 1000) {
		return nil, errGrid
	}
	return []PowerGrid{{T: t.Unix(), MW: map[string]float64{}, Load: load}}, nil
}

var stationRe = regexp.MustCompile(`(?s)lblSN_\d+".*?</span>.*?<font[^>]*>([^<]*)</font>.*?<font[^>]*>([^<]*)</font>`)

// parseNigeria reads what the power stations have told the Nigerian operator
// for the last full hour. Those that have not reported yet stand there with a
// zero, like those that are switched off.
func parseNigeria(body []byte, now time.Time) ([]PowerGrid, error) {
	lagos := time.FixedZone("WAT", 3600)
	v, clock := megawatts(span(body, "MainContent_lblRealtimeGeneration")), span(body, "MainContent_lblTime")
	t, err := time.ParseInLocation("2006-01-02 15:04", now.In(lagos).Format("2006-01-02 ")+clock, lagos)
	if err != nil || !(v > 0) {
		return nil, errGrid
	}
	if t.Sub(now) > 20*time.Minute {
		t = t.AddDate(0, 0, -1)
	}
	g := PowerGrid{T: t.Unix(), MW: map[string]float64{}, Make: v}
	for _, m := range stationRe.FindAllSubmatch(body, -1) {
		name, mw, kind := strings.ToUpper(string(m[1])), numOr(strings.ReplaceAll(string(m[2]), ",", ""), 0), "other"
		if mw <= 0 {
			continue
		}
		is := func(words ...string) bool {
			return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(name, w) })
		}
		if is("HYDRO", "ZUNGERU", "DADIN", "KASHIMBILA") {
			kind = "hydro"
		} else if is("GAS", "STEAM", "NIPP", "AFAM") { // about the emergency plant of Maiduguri nobody agrees
			kind = "gas"
		}
		g.MW[kind] += mw
	}
	if math.Abs(total(g.MW)-v) > v/100 { // not the stations that the sum is made of
		clear(g.MW)
	}
	return []PowerGrid{g}, nil
}

// parseTokyo reads five-minute figures in units of ten megawatts.
func parseTokyo(body []byte, _ time.Time) ([]PowerGrid, error) {
	out := []PowerGrid{}
	for line := range bytes.Lines(body) {
		f := strings.Split(strings.TrimSpace(string(line)), ",")
		if len(f) != 5 { // the hourly table above has six columns
			continue
		}
		t, err := time.ParseInLocation("2006/1/2 15:04", f[0]+" "+f[1], time.FixedZone("JST", 9*3600))
		if load := num(f[2]); err == nil && load > 0 {
			out = append(out, PowerGrid{T: t.Unix(), Load: load * 10, MW: map[string]float64{"solar": numOr(f[3], 0) * 10}})
		}
	}
	return latestFirst(out)
}

// total adds up what power stations make. Storage only gives back what was
// made before.
func total(mw map[string]float64) (sum float64) {
	for k, v := range mw {
		if k != "storage" {
			sum += max(0, v)
		}
	}
	return sum
}

var operators = []operator{
	{id: "gb", name: "Great Britain", iso3: "GBR", org: "Elexon", home: "https://bmrs.elexon.co.uk/", terms: "BMRS Data Licence", every: 5 * time.Minute, url: elexon(40 * time.Minute), day: elexon(24 * time.Hour), parse: parseElexon, note: "Without small solar and wind plants, which do not report."},
	{id: "fr", name: "France", iso3: "FRA", org: "RTE", home: "https://www.rte-france.com/en/eco2mix", terms: "Etalab open licence", every: 15 * time.Minute, url: at("https://odre.opendatasoft.com/api/explore/v2.1/catalog/datasets/eco2mix-national-tr/records?limit=2&order_by=date_heure%20desc&where=consommation%20is%20not%20null"), day: at("https://odre.opendatasoft.com/api/explore/v2.1/catalog/datasets/eco2mix-national-tr/records?limit=100&order_by=date_heure%20desc&where=consommation%20is%20not%20null"), parse: parseFrance},
	{id: "de", name: "Germany", iso3: "DEU", org: "Bundesnetzagentur, SMARD.de", home: "https://www.smard.de/en", terms: "CC BY 4.0", every: time.Hour, fetch: fetchSMARD, note: "Mostly told one to two hours late, now and then a day."},
	{id: "dk", name: "Denmark", iso3: "DNK", org: "Energinet", home: "https://www.energidataservice.dk/", terms: "Free to use, credit Energinet", every: 5 * time.Minute, url: at("https://api.energidataservice.dk/dataset/PowerSystemRightNow?limit=1"), day: at("https://api.energidataservice.dk/dataset/PowerSystemRightNow?limit=1440"), parse: parseDenmark},
	{id: "nordic", name: "Nordic and Baltic countries", org: "Statnett", home: "https://www.statnett.no/en/for-stakeholders-in-the-power-industry/data-from-the-power-system/", terms: "Free to use, credit Statnett", every: 10 * time.Minute, url: at("https://driftsdata.statnett.no/restapi/ProductionConsumption/GetLatestDetailedOverview"), parse: parseNordic},
	{id: "br", name: "Brazil", iso3: "BRA", org: "ONS", home: "https://www.ons.org.br/", terms: "Public data, credit ONS", every: 5 * time.Minute, url: at("https://tr.ons.org.br/Content/GetBalancoEnergetico/null"), parse: parseBrazil},
	{id: "ca", name: "California", iso3: "USA", org: "California ISO", home: "https://www.caiso.com/todays-outlook/supply", terms: "Public data", every: 10 * time.Minute, url: at("https://www.caiso.com/outlook/current/fuelsource.csv"), parse: parseCalifornia},
	{id: "miso", name: "US Midwest and South", iso3: "USA", org: "MISO", home: "https://www.misoenergy.org/markets-and-operations/real-time--market-data/markets-displays/", terms: "Public data", every: 10 * time.Minute, url: at("https://public-api.misoenergy.org/api/FuelMix"), parse: parseMidwest, note: "Fifteen states from Minnesota to Louisiana."},
	{id: "tw", name: "Taiwan", iso3: "TWN", org: "Taiwan Power Company", home: "https://www.taipower.com.tw/", terms: "Taiwan open government data licence", every: 10 * time.Minute, url: at("https://service.taipower.com.tw/data/opendata/apply/file/d006001/001.json"), parse: parseTaiwan},
	{id: "bd", name: "Bangladesh", iso3: "BGD", org: "Power Grid Bangladesh", home: "https://erp.powergrid.gov.bd/w/generations/view_generations", terms: "Public data", every: 30 * time.Minute, url: at("https://erp.powergrid.gov.bd/w/generations/view_generations"), parse: parseBangladesh, anew: 6},
	{id: "mx", name: "Mexico", iso3: "MEX", org: "CENACE", home: "https://www.cenace.gob.mx/GraficaDemanda.aspx", terms: "Public data", every: 10 * time.Minute, url: at("https://www.cenace.gob.mx/GraficaDemanda.aspx"), parse: parseMexico, note: "The operator tells how much is used, not how it is made."},
	{id: "jp", name: "Tokyo region", iso3: "JPN", org: "TEPCO Power Grid", home: "https://www.tepco.co.jp/en/forecast/html/index-e.html", terms: "Public data, credit TEPCO", every: 10 * time.Minute, url: at("https://www.tepco.co.jp/forecast/html/images/juyo-d1-j.csv"), parse: parseTokyo, anew: 9, note: "The operator tells how much is used and what the sun adds."},
	{id: "ng", name: "Nigeria", iso3: "NGA", org: "Nigerian Independent System Operator", home: "https://niggrid.org/Dashboard", terms: "Public data", every: 30 * time.Minute, url: at("https://niggrid.org/Dashboard"), parse: parseNigeria, late: true, anew: 1, note: "The sum of what its power stations report, once an hour."},
}

type grids struct {
	mu    sync.Mutex
	of    map[string]PowerGrid
	asked map[string]int64 // when an operator was last asked for a whole day
}

// gap tells whether much of the past day is missing here, as after the first
// start or a long pause, and has not just been asked for.
func (g *grids) gap(ctx context.Context, env *Env, id string) bool {
	now := env.Now().Unix()
	g.mu.Lock()
	defer g.mu.Unlock()
	if env.Store == nil || now-g.asked[id] < 2*3600 {
		return false
	}
	g.asked[id] = now
	p, err := env.Store.Series(ctx, "power."+id, now-86400, now)
	return err == nil && len(p) < 40
}

// remember brings back what was known before a restart.
func (g *grids) remember(env *Env) {
	if len(g.of) > 0 || env.Store == nil {
		return
	}
	if b, _, err := env.Store.GetKV("blob:power"); err == nil && b != nil {
		_, data, _ := bytes.Cut(b, []byte("\n"))
		var old []PowerGrid
		if json.Unmarshal(data, &old) == nil {
			for _, x := range old {
				g.of[x.ID] = x
			}
		}
	}
}

// counting tells how long to wait for a sum that is still being added up, or 0
// if it can be believed. In the first minutes of an hour it would look as if
// half of the country had gone dark. A sum near the last one is whole. Any
// other counts only when its hour is nearly over.
func (g *grids) counting(env *Env, id string, x PowerGrid) time.Duration {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.remember(env)
	end := time.Unix(x.T, 0).Add(56 * time.Minute).Sub(env.Now())
	last, ok := g.of[id]
	if end <= 0 || ok && x.T-last.T <= 6*3600 && x.Make >= last.Make*0.95 {
		return 0
	}
	return min(10*time.Minute, max(time.Minute, end))
}

// add puts new figures beside those of the other operators. The first of each
// grid is its present, and what follows only goes into its history.
func (g *grids) add(env *Env, o operator, l []PowerGrid) (*Result, error) {
	now := env.Now().Unix()
	g.mu.Lock()
	defer g.mu.Unlock()
	g.remember(env) // after a start, keep what the others said before
	var past []model.Sample
	seen, kept := map[string]bool{}, map[string]bool{}
	for _, x := range l {
		x.ID, x.Name, x.ISO3 = cmp.Or(x.ID, o.id), cmp.Or(x.Name, o.name), cmp.Or(x.ISO3, o.iso3)
		x.Org, x.Home, x.Note = o.org, o.home, o.note
		if x.T <= 0 || x.T > now+1800 {
			return nil, errors.New("unexpected format: figures without a time")
		}
		if x.Make == 0 {
			x.Make = total(x.MW)
		}
		if x.Load == 0 && x.Net != nil {
			x.Load = x.Make + x.MW["storage"] + *x.Net
		}
		for k, v := range x.MW {
			x.MW[k] = whole(v)
		}
		x.Make, x.Load = whole(x.Make), whole(x.Load)
		if !seen[x.ID] {
			g.of[x.ID], seen[x.ID] = x, true
		}
		for _, s := range x.samples() { // the latest of each half hour
			if k := fmt.Sprint(s.Series, s.T); !kept[k] {
				kept[k] = true
				past = append(past, s)
			}
		}
	}
	out := []PowerGrid{}
	for _, x := range g.of {
		if now-x.T < 2*86400 {
			out = append(out, x)
		}
	}
	slices.SortFunc(out, func(a, b PowerGrid) int { return cmp.Compare(max(b.Make, b.Load), max(a.Make, a.Load)) })
	r, err := jsonBlob("power", out, now, len(seen))
	if err == nil {
		b := r.Blobs["power"]
		b.Brief = true
		r.Blobs["power"] = b
		r.Samples = past
	}
	return r, err
}

// samples keep two readings of each half hour: what is used, and the share
// that is made without coal, oil and gas where the operator tells it all.
func (x PowerGrid) samples() []model.Sample {
	t := x.T - x.T%1800
	out := []model.Sample{{Series: "power." + x.ID, T: t, V: cmp.Or(x.Load, x.Make)}}
	low, all, kinds := 0.0, 0.0, 0
	for k, v := range x.MW {
		if k == "storage" || v <= 0 {
			continue
		}
		kinds++
		all += v
		if slices.Contains([]string{"hydro", "bio", "geo", "nuclear", "solar", "wind"}, k) {
			low += v
		}
	}
	if kinds > 1 && x.Lack == nil {
		out = append(out, model.Sample{Series: "power." + x.ID + ".low", T: t, V: round(low/all*100, 1)})
	}
	return out
}

func powerFeeds() []Source {
	g := &grids{of: map[string]PowerGrid{}, asked: map[string]int64{}}
	out := []Source{}
	for _, o := range operators {
		out = append(out, Source{ID: "power-" + o.id, Name: "Electricity: " + o.name, Org: o.org, Class: "official", Home: o.home, Terms: o.terms, Every: o.every, Demand: true, Fetch: func(ctx context.Context, env *Env) (*Result, error) {
			if o.fetch != nil {
				l, err := o.fetch(ctx, env)
				if err != nil {
					return nil, err
				}
				return g.add(env, o, l)
			}
			from := o.url
			if o.day != nil && g.gap(ctx, env, o.id) {
				from = o.day
			}
			r, err := env.HTTP.Get(ctx, egress.Req{URL: from(env.Now()), Fresh: true, Timeout: 30 * time.Second})
			if err != nil {
				return nil, err
			}
			l, err := o.parse(r.Body, env.Now())
			if err != nil && o.empty(env.Now()) {
				return &Result{Same: true, Retry: 10 * time.Minute}, nil // the figure before stays
			}
			if err != nil {
				return nil, err
			}
			if o.late {
				if wait := g.counting(env, o.id, l[0]); wait > 0 {
					return &Result{Same: true, Retry: wait}, nil // the figure before stays
				}
			}
			return g.add(env, o, l)
		}})
	}
	return out
}
