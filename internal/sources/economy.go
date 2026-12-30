package sources

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	"gios/internal/egress"
	"gios/internal/model"
)

// ---------------------------------------------------------------- currencies

// Currency is the money of each country and territory, by ISO code.
var Currency = func() map[string]string {
	out := map[string]string{}
	for line := range strings.Lines(`
AED ARE|AFN AFG|ALL ALB|AMD ARM|AOA AGO|ARS ARG|AUD AUS KIR NRU TUV|AWG ABW|AZN AZE|BAM BIH|BBD BRB|BDT BGD|BHD BHR|BIF BDI|BMD BMU|BND BRN
BOB BOL|BRL BRA|BSD BHS|BTN BTN|BWP BWA|BYN BLR|BZD BLZ|CAD CAN|CDF COD|CHF CHE LIE|CLP CHL|CNY CHN|COP COL|CRC CRI|CUP CUB|CVE CPV|CZK CZE
DJF DJI|DKK DNK FRO GRL|DOP DOM|DZD DZA|EGP EGY|ERN ERI|ETB ETH|FJD FJI|FKP FLK|GEL GEO|GHS GHA|GIP GIB|GMD GMB|GNF GIN|GTQ GTM|GYD GUY
EUR AND AUT BEL BGR CYP DEU ESP EST FIN FRA GRC HRV IRL ITA LTU LUX LVA MCO MLT MNE NLD PRT SMR SVK SVN VAT XKX KOS GUF GLP MTQ REU MYT SPM BLM MAF ALA
GBP GBR GGY IMN JEY|HKD HKG|HNL HND|HTG HTI|HUF HUN|IDR IDN|ILS ISR PSE|INR IND|IQD IRQ|IRR IRN|ISK ISL|JMD JAM|JOD JOR|JPY JPN|KES KEN|KGS KGZ
KHR KHM|KMF COM|KPW PRK|KRW KOR|KWD KWT|KYD CYM|KZT KAZ|LAK LAO|LBP LBN|LKR LKA|LRD LBR|LSL LSO|LYD LBY|MAD MAR ESH|MDL MDA|MGA MDG|MKD MKD
MMK MMR|MNT MNG|MOP MAC|MRU MRT|MUR MUS|MVR MDV|MWK MWI|MXN MEX|MYR MYS|MZN MOZ|NAD NAM|NGN NGA|NIO NIC|NOK NOR SJM|NPR NPL|NZD NZL COK NIU PCN TKL
OMR OMN|PAB PAN|PEN PER|PGK PNG|PHP PHL|PKR PAK|PLN POL|PYG PRY|QAR QAT|RON ROU|RSD SRB|RUB RUS|RWF RWA|SAR SAU|SBD SLB|SCR SYC|SDG SDN|SEK SWE
SGD SGP|SHP SHN|SLE SLE|SOS SOM|SRD SUR|SSP SSD|STN STP|SYP SYR|SZL SWZ|THB THA|TJS TJK|TMT TKM|TND TUN|TOP TON|TRY TUR|TTD TTO|TWD TWN|TZS TZA
UAH UKR|UGX UGA|USD USA PRI GUM ASM VIR MNP ECU SLV TLS MHL FSM PLW TCA VGB UMI|UYU URY|UZS UZB|VES VEN|VND VNM|VUV VUT|WST WSM|XAF CMR CAF TCD COG GNQ GAB
XCD ATG DMA GRD KNA LCA VCT AIA MSR|XCG CUW SXM|XOF BEN BFA CIV GNB MLI NER SEN TGO|XPF NCL PYF WLF|YER YEM|ZAR ZAF|ZMW ZMB|ZWG ZWE`) {
		for group := range strings.SplitSeq(line, "|") {
			f := strings.Fields(group)
			for i := 1; i < len(f); i++ {
				out[f[i]] = f[0]
			}
		}
	}
	return out
}()

// Money is what a US dollar buys in one country, and bought before.
type Money struct {
	Code  string  `json:"code"`
	Name  string  `json:"name,omitempty"`
	Rate  float64 `json:"rate"`
	Date  string  `json:"date"`
	Day   float64 `json:"day,omitempty"` // the rates back then
	Week  float64 `json:"week,omitempty"`
	Month float64 `json:"month,omitempty"`
	Year  float64 `json:"year,omitempty"`
}

type fxRow struct {
	Date  string
	Quote string
	Rate  float64
}

const frankfurter = "https://api.frankfurter.dev/v2/"

func fetchFX(ctx context.Context, env *Env) (*Result, error) {
	var rows []fxRow
	if _, err := fetchFresh(ctx, env, frankfurter+"rates?base=USD", &rows); err != nil {
		return nil, err
	}
	now := env.Now().UTC()
	then := map[string][]fxRow{}
	for key, d := range map[string]time.Time{"day": now.AddDate(0, 0, -1), "week": now.AddDate(0, 0, -7), "month": now.AddDate(0, -1, 0), "year": now.AddDate(-1, 0, 0)} {
		var old []fxRow
		if _, err := fetchFresh(ctx, env, frankfurter+"rates?base=USD&date="+d.Format(time.DateOnly), &old); err == nil {
			then[key] = old
		}
	}
	var names []struct {
		Code string `json:"iso_code"`
		Name string
	}
	_, _ = fetchFresh(ctx, env, frankfurter+"currencies", &names)
	name := map[string]string{}
	for _, n := range names {
		name[n.Code] = n.Name
	}
	res, err := moneyOf(env, rows, then, name)
	if err == nil && res.Count < 100 {
		return nil, fmt.Errorf("unexpected format: rates for %d countries only", res.Count)
	}
	return res, err
}

// fetchFresh decodes a JSON address without the shortcut for unchanged data.
func fetchFresh(ctx context.Context, env *Env, url string, v any) (int, error) {
	r, err := env.HTTP.Get(ctx, egress.Req{URL: url, Fresh: true})
	if err != nil {
		return 0, err
	}
	return len(r.Body), readJSON(r.Body, v)
}

func moneyOf(env *Env, rows []fxRow, then map[string][]fxRow, name map[string]string) (*Result, error) {
	find := func(l []fxRow, code string) fxRow {
		for _, r := range l {
			if r.Quote == code {
				return r
			}
		}
		return fxRow{}
	}
	out := map[string]Money{}
	for iso, code := range Currency {
		r := find(rows, code)
		if r.Rate <= 0 || code == "USD" {
			continue
		}
		out[iso] = Money{code, name[code], r.Rate, r.Date, find(then["day"], code).Rate, find(then["week"], code).Rate, find(then["month"], code).Rate, find(then["year"], code).Rate}
	}
	return jsonBlob("fx", out, env.Now().Unix(), len(out))
}

// Course is a currency's daily rate against the US dollar over a year or more.
func Course(ctx context.Context, env *Env, code string, days int) (*Chart, error) {
	known := false
	for _, c := range Currency {
		known = known || c == code
	}
	if !known {
		return nil, errors.New("no such currency")
	}
	var rows []fxRow
	if _, err := fetchFresh(ctx, env, fmt.Sprintf("%srates?base=USD&quotes=%s&from=%s", frankfurter, code, env.Now().UTC().AddDate(0, 0, -days).Format(time.DateOnly)), &rows); err != nil {
		return nil, err
	}
	out := &Chart{ID: code, Src: "Frankfurter, central bank rates"}
	for _, r := range rows {
		if t := unix(r.Date); t > 0 && r.Rate > 0 {
			out.Line = append(out.Line, [2]float64{float64(t), r.Rate})
		}
	}
	if len(out.Line) < 2 {
		return nil, errors.New("no rates for this time")
	}
	return out, nil
}

// ---------------------------------------------------------------- what borrowing costs

// Yields is what the US government pays to borrow, by how long it borrows.
type Yields struct {
	Terms []float64 `json:"terms"` // years
	Now   []float64 `json:"now"`
	Week  []float64 `json:"week"`
	Month []float64 `json:"month"`
	Start []float64 `json:"start"` // the first day of the record, up to a year ago
	T     []int64   `json:"t"`     // of Now, Week, Month and Start
	Days  []int64   `json:"days"`
	Two   []float64 `json:"two"` // the course of two and of ten years
	Ten   []float64 `json:"ten"`
}

var terms = []struct {
	tag   string
	years float64
}{{"BC_1MONTH", 1.0 / 12}, {"BC_3MONTH", 0.25}, {"BC_6MONTH", 0.5}, {"BC_1YEAR", 1}, {"BC_2YEAR", 2}, {"BC_3YEAR", 3}, {"BC_5YEAR", 5}, {"BC_7YEAR", 7}, {"BC_10YEAR", 10}, {"BC_20YEAR", 20}, {"BC_30YEAR", 30}}

type curve struct {
	t int64
	v map[string]float64
}

func parseYields(body []byte) ([]curve, error) {
	d := xml.NewDecoder(bytes.NewReader(body))
	var out []curve
	var c *curve
	field := ""
	for {
		t, err := d.Token()
		if err == io.EOF {
			break
		} else if err != nil {
			return nil, fmt.Errorf("unexpected format: %w", err)
		}
		switch t := t.(type) {
		case xml.StartElement:
			field = t.Name.Local
			if field == "properties" {
				c = &curve{v: map[string]float64{}}
			}
		case xml.CharData:
			if c != nil && field == "NEW_DATE" {
				c.t = unix(string(t))
			} else if v := num(string(t)); c != nil && strings.HasPrefix(field, "BC_") && !math.IsNaN(v) {
				c.v[field] = v
			}
		case xml.EndElement:
			if t.Name.Local == "properties" && c != nil {
				if c.t > 0 && len(c.v) > 5 {
					out = append(out, *c)
				}
				c = nil
			}
			field = ""
		}
	}
	slices.SortFunc(out, func(a, b curve) int { return cmp.Compare(a.t, b.t) })
	return out, nil
}

func fetchYields(ctx context.Context, env *Env) (*Result, error) {
	var all []curve
	now := env.Now().UTC()
	for _, y := range []int{now.Year() - 1, now.Year()} {
		r, err := env.HTTP.Get(ctx, egress.Req{Fresh: true, URL: fmt.Sprintf("https://home.treasury.gov/resource-center/data-chart-center/interest-rates/pages/xml?data=daily_treasury_yield_curve&field_tdr_date_value=%d", y)})
		if err != nil {
			return nil, err
		}
		l, err := parseYields(r.Body)
		if err != nil {
			return nil, err
		}
		all = append(all, l...)
	}
	return yieldsOf(all)
}

func yieldsOf(all []curve) (*Result, error) {
	if len(all) == 0 {
		return nil, errors.New("unexpected format: no yields")
	}
	last := all[len(all)-1]
	at := func(back int64) curve {
		c := all[0]
		for _, x := range all {
			if x.t <= last.t-back {
				c = x
			}
		}
		return c
	}
	week, month, start := at(7*86400), at(30*86400), at(365*86400)
	y := Yields{T: []int64{last.t, week.t, month.t, start.t}}
	for _, term := range terms {
		y.Terms = append(y.Terms, round(term.years, 3))
		y.Now, y.Week, y.Month, y.Start = append(y.Now, last.v[term.tag]), append(y.Week, week.v[term.tag]), append(y.Month, month.v[term.tag]), append(y.Start, start.v[term.tag])
	}
	for _, x := range all {
		if x.t >= start.t {
			y.Days, y.Two, y.Ten = append(y.Days, x.t), append(y.Two, x.v["BC_2YEAR"]), append(y.Ten, x.v["BC_10YEAR"])
		}
	}
	return jsonBlob("yields", y, last.t, len(y.Days))
}

// parseDebt reads what the US government owes, to the cent.
func parseDebt(body []byte, env *Env) (*Result, error) {
	var d struct {
		Data []struct {
			Date  string `json:"record_date"`
			Total string `json:"tot_pub_debt_out_amt"`
		}
	}
	if err := readJSON(body, &d); err != nil {
		return nil, err
	}
	line := [][2]float64{}
	for _, r := range d.Data {
		if v, t := num(r.Total), unix(r.Date); v > 0 && t > 0 {
			line = append(line, [2]float64{float64(t), v})
		}
	}
	if len(line) == 0 {
		return nil, errors.New("unexpected format: no debt")
	}
	slices.Reverse(line)
	return jsonBlob("debt", line, int64(line[len(line)-1][0]), len(line))
}

// Policy is the interest rate a central bank sets.
type Policy struct {
	Rate  float64      `json:"rate"`
	Was   float64      `json:"was"`
	Since int64        `json:"since"` // when it was last changed
	At    int64        `json:"at"`    // the day the record reaches
	Line  [][2]float64 `json:"line"`  // every change of the past years
}

// readPolicy goes through the Bank for International Settlements' record of
// central bank rates. Unpacked it is half a gigabyte, so it is read as it
// comes and never held in memory.
func readPolicy(from io.Reader, since string) (map[string]*Policy, error) {
	r := csv.NewReader(from)
	r.ReuseRecord, r.LazyQuotes, r.FieldsPerRecord = true, true, -1
	head, err := r.Read()
	if err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	col := func(start string) int {
		return slices.IndexFunc(head, func(h string) bool { return strings.HasPrefix(strings.TrimPrefix(h, "\ufeff"), start) })
	}
	freq, area, period, value := col("FREQ:"), col("REF_AREA:"), col("TIME_PERIOD:"), col("OBS_VALUE:")
	if min(freq, area, period, value) < 0 {
		return nil, errors.New("unexpected format: the columns have changed")
	}
	type obs struct {
		t int64
		v float64
	}
	seen := map[string][]obs{}
	for {
		row, err := r.Read()
		if err == io.EOF {
			break
		} else if err != nil {
			return nil, err
		}
		if len(row) <= max(freq, area, period, value) || !strings.HasPrefix(row[freq], "D") || row[period] < since {
			continue
		}
		iso, _, _ := strings.Cut(row[area], ":")
		if v, t := num(row[value]), unix(row[period]); !math.IsNaN(v) && t > 0 {
			iso = strings.Clone(iso)
			seen[iso] = append(seen[iso], obs{t, v})
		}
	}
	out := map[string]*Policy{}
	for iso, l := range seen {
		slices.SortFunc(l, func(a, b obs) int { return cmp.Compare(a.t, b.t) })
		p := &Policy{}
		for i, o := range l {
			if i == 0 || o.v != l[i-1].v {
				p.Line = append(p.Line, [2]float64{float64(o.t), o.v})
			}
		}
		end := l[len(l)-1]
		p.Rate, p.At = end.v, end.t
		if n := len(p.Line); n > 1 {
			p.Was, p.Since = p.Line[n-2][1], int64(p.Line[n-1][0])
		}
		out[iso] = p
	}
	return out, nil
}

// Euro lists the countries whose money the European Central Bank makes.
var Euro = strings.Fields("AUT BEL BGR HRV CYP EST FIN FRA DEU GRC IRL ITA LVA LTU LUX MLT NLD PRT SVK SVN ESP")

func fetchPolicy(ctx context.Context, env *Env) (*Result, error) {
	r, err := env.HTTP.Get(ctx, egress.Req{URL: "https://data.bis.org/static/bulk/WS_CBPOL_csv_flat.zip", Timeout: 3 * time.Minute})
	if err != nil {
		return nil, err
	}
	if r.NotModified {
		return &Result{Same: true}, nil
	}
	z, err := zip.NewReader(bytes.NewReader(r.Body), int64(len(r.Body)))
	if err != nil || len(z.File) == 0 {
		return nil, fmt.Errorf("unexpected format: %v", err)
	}
	f, err := z.File[0].Open()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	byArea, err := readPolicy(io.LimitReader(f, 2<<30), env.Now().UTC().AddDate(-4, 0, 0).Format(time.DateOnly))
	if err != nil {
		return nil, err
	}
	out := map[string]*Policy{}
	for iso2, p := range byArea {
		if env.Now().Unix()-p.At > 200*86400 { // some banks stop setting a rate, as Argentina's did in 2025
			continue
		}
		if iso2 == "XM" {
			for _, iso := range Euro {
				out[iso] = p
			}
		} else if c := env.Geo.ByISO2(iso2); c != nil {
			out[c.ISO3] = p
		}
	}
	if len(byArea) < 20 {
		return nil, fmt.Errorf("unexpected format: %d central banks", len(byArea))
	}
	return jsonBlob("policy", out, env.Now().Unix(), len(byArea))
}

// ---------------------------------------------------------------- what the IMF expects

const everybody = "WLD" // the code the World Bank uses for the world as a whole

var expected = map[string]string{"NGDP_RPCH": "growth", "PCPIPCH": "prices", "LUR": "jobless", "GGXWDG_NGDP": "debt", "NGDPD": "gdp", "NGDPDPC": "each"}

func fetchOutlook(ctx context.Context, env *Env) (*Result, error) {
	codes := []string{}
	for c := range expected {
		codes = append(codes, c)
	}
	slices.Sort(codes)
	y := env.Now().UTC().Year()
	r, err := env.HTTP.Get(ctx, egress.Req{Fresh: true, Timeout: time.Minute, URL: fmt.Sprintf("https://api.imf.org/external/sdmx/2.1/data/IMF.RES,WEO/.%s.A?startPeriod=%d&endPeriod=%d", strings.Join(codes, "+"), y-1, y+2)})
	if err != nil {
		return nil, err
	}
	out, issued, n, err := parseOutlook(r.Body, env)
	if err == nil && len(out) < 100 {
		err = fmt.Errorf("unexpected format: forecasts for %d countries", len(out))
	}
	if err != nil {
		return nil, err
	}
	return jsonBlob("outlook", map[string]any{"issued": issued, "of": out}, env.Now().Unix(), n)
}

// eachValue walks through a table in the IMF's format. What it hands over looks
// up what the file says about the whole table, a line of it, and one value.
func eachValue(body []byte, each func(table, line, value func(string) string)) error {
	d := xml.NewDecoder(bytes.NewReader(body))
	said := func(s xml.StartElement) func(string) string {
		return func(name string) string {
			for _, a := range s.Attr {
				if a.Name.Local == name {
					return a.Value
				}
			}
			return ""
		}
	}
	var table, line func(string) string
	for {
		t, err := d.Token()
		if err == io.EOF {
			return nil
		} else if err != nil {
			return fmt.Errorf("unexpected format: %w", err)
		}
		s, ok := t.(xml.StartElement)
		if !ok {
			continue
		}
		switch s.Name.Local {
		case "DataSet":
			table = said(s.Copy())
		case "Series":
			line = said(s.Copy())
		case "Obs":
			if table != nil && line != nil {
				each(table, line, said(s))
			}
		}
	}
}

// imfLand turns the few codes that only the IMF uses into the usual ones.
func imfLand(code string) string {
	switch code {
	case "UVK", "KOS":
		return "XKX"
	case "WBG":
		return "PSE"
	}
	return code
}

// parseOutlook reads the World Economic Outlook: country, measure, year.
func parseOutlook(body []byte, env *Env) (out map[string]map[string][][2]float64, issued int64, n int, err error) {
	out = map[string]map[string][][2]float64{}
	err = eachValue(body, func(table, line, value func(string) string) {
		issued = unix(table("PUBLICATION_DATE"))
		iso, what := imfLand(line("COUNTRY")), expected[line("INDICATOR")]
		if iso == "G001" {
			iso = everybody
		}
		v, y := num(value("OBS_VALUE")), num(value("TIME_PERIOD"))
		if what == "" || len(iso) != 3 || math.IsNaN(v) || math.IsNaN(y) || (iso != everybody && env.Geo.ByISO3(iso) == nil) {
			return
		}
		if out[iso] == nil {
			out[iso] = map[string][][2]float64{}
		}
		out[iso][what] = append(out[iso][what], [2]float64{y, digits(v, 6)})
		n++
	})
	return out, issued, n, err
}

// ---------------------------------------------------------------- month by month

var monthly = []struct {
	key, code string
	years     int
}{
	{"prices", "CPTOTSAXNZGY", 2}, {"stocks", "DSTKMKTXN", 2}, {"industry", "IPTOTSAKD", 3}, {"reserves", "TOTRESV", 2}, {"jobless", "UNEMPSA_", 2},
}

type monthRow struct {
	Country struct{ ID, Value string }
	ISO3    string `json:"countryiso3code"`
	Date    string
	Value   *float64
}

// parseMonths reads a table of the World Bank's Global Economic Monitor.
func parseMonths(body []byte, env *Env) (map[string][][2]float64, error) {
	var d []json.RawMessage
	var rows []monthRow
	if err := readJSON(body, &d); err != nil {
		return nil, err
	}
	if len(d) < 2 || readJSON(d[1], &rows) != nil {
		return nil, errors.New("unexpected format: no table")
	}
	out := map[string][][2]float64{}
	for _, r := range rows {
		iso := cmp.Or(r.ISO3, r.Country.ID)
		t, err := time.Parse("2006M01", r.Date)
		if r.Value == nil || err != nil || env.Geo.ByISO3(iso) == nil {
			continue
		}
		out[iso] = append(out[iso], [2]float64{float64(t.Unix()), digits(*r.Value, 6)})
	}
	for _, l := range out {
		slices.SortFunc(l, func(a, b [2]float64) int { return cmp.Compare(a[0], b[0]) })
	}
	return out, nil
}

// fitMonths turns what the World Bank writes into what the window shows:
// dollars instead of millions of them, and for industry the change on a year
// ago instead of an amount in the prices of 2005.
func fitMonths(key string, t map[string][][2]float64) {
	for iso, l := range t {
		switch key {
		case "stocks": // a zero stands for a month that is missing
			l = slices.DeleteFunc(l, func(p [2]float64) bool { return p[1] <= 0 })
		case "reserves":
			for i := range l {
				l[i][1] *= 1e6
			}
		case "industry":
			l = onYear(l)
		}
		if t[iso] = l; len(l) == 0 {
			delete(t, iso)
		}
	}
}

// onYear holds every month against the same month of the year before, in per cent.
func onYear(l [][2]float64) [][2]float64 {
	of := map[int64]float64{}
	out := [][2]float64{}
	for _, p := range l {
		t := time.Unix(int64(p[0]), 0).UTC()
		if old := of[t.AddDate(-1, 0, 0).Unix()]; old > 0 {
			out = append(out, [2]float64{p[0], round(100*(p[1]/old-1), 1)})
		}
		of[t.Unix()] = p[1]
	}
	return out
}

// parseTrade reads what every country sells to and buys from the whole world,
// month by month in US dollars. The World Bank has the same, but gives some
// countries in millions and others in billions without saying so.
func parseTrade(body []byte, env *Env) (map[string]map[string][][2]float64, error) {
	out := map[string]map[string][][2]float64{"exports": {}, "imports": {}}
	err := eachValue(body, func(_, line, value func(string) string) {
		t := out[map[string]string{"XG_FOB_USD": "exports", "MG_CIF_USD": "imports"}[line("INDICATOR")]]
		iso, v := imfLand(line("COUNTRY")), num(value("OBS_VALUE"))
		at, err := time.Parse("2006-M01", value("TIME_PERIOD"))
		if t == nil || err != nil || math.IsNaN(v) || v <= 0 || env.Geo.ByISO3(iso) == nil {
			return
		}
		t[iso] = append(t[iso], [2]float64{float64(at.Unix()), math.Round(v/1e5) * 1e5})
	})
	if err == nil && len(out["exports"]) == 0 {
		err = errors.New("unexpected format: no trade")
	}
	return out, err
}

// parseShares reads the OECD's monthly share price indexes, which are a few
// months fresher than the World Bank's but cover fewer countries.
func parseShares(body []byte) (map[string][][2]float64, error) {
	rows, err := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(body, []byte("\ufeff")))).ReadAll()
	if err != nil || len(rows) < 2 {
		return nil, fmt.Errorf("unexpected format: %v", err)
	}
	area, period, value := slices.Index(rows[0], "REF_AREA"), slices.Index(rows[0], "TIME_PERIOD"), slices.Index(rows[0], "OBS_VALUE")
	if min(area, period, value) < 0 {
		return nil, errors.New("unexpected format: the columns have changed")
	}
	out := map[string][][2]float64{}
	for _, r := range rows[1:] {
		t, err := time.Parse("2006-01", r[period])
		if v := num(r[value]); err == nil && v > 0 && len(r[area]) == 3 { // Chile's missing months are zeros
			out[r[area]] = append(out[r[area]], [2]float64{float64(t.Unix()), digits(v, 6)})
		}
	}
	for _, l := range out {
		slices.SortFunc(l, func(a, b [2]float64) int { return cmp.Compare(a[0], b[0]) })
	}
	return out, nil
}

func fetchMonths(ctx context.Context, env *Env) (*Result, error) {
	now := env.Now().UTC()
	from := now.AddDate(-2, 0, 0)
	tables := map[string]map[string][][2]float64{}
	var last error
	n := 0
	for _, m := range monthly {
		r, err := env.HTTP.Get(ctx, egress.Req{Fresh: true, Timeout: 40 * time.Second, URL: fmt.Sprintf("https://api.worldbank.org/v2/country/all/indicator/%s?source=15&format=json&per_page=20000&date=%s:%s", m.code, now.AddDate(-m.years, 0, 0).Format("2006M01"), now.Format("2006M01"))})
		if err != nil {
			last = err
			continue
		}
		t, err := parseMonths(r.Body, env)
		if err != nil {
			last = err
			continue
		}
		fitMonths(m.key, t)
		tables[m.key] = t
		n += len(t)
	}
	asked := len(monthly) + 1
	r, err := env.HTTP.Get(ctx, egress.Req{Fresh: true, Timeout: time.Minute, URL: "https://api.imf.org/external/sdmx/2.1/data/IMF.STA,IMTS/.XG_FOB_USD+MG_CIF_USD.G001.M?startPeriod=" + from.Format("2006-01")})
	if err == nil {
		var t map[string]map[string][][2]float64
		if t, err = parseTrade(r.Body, env); err == nil {
			tables["exports"], tables["imports"] = t["exports"], t["imports"]
			n += len(t["exports"])
			asked++ // two tables in one answer
		}
	}
	if err != nil {
		last = err
	}
	if len(tables) == 0 {
		return nil, last
	}
	src := map[string]string{}
	if r, err := env.HTTP.Get(ctx, egress.Req{Fresh: true, URL: "https://sdmx.oecd.org/public/rest/data/OECD.SDD.STES,DSD_STES@DF_FINMARK,4.0/.M.SHARE.......?startPeriod=" + from.Format("2006-01") + "&format=csvfile"}); err == nil {
		if t, err := parseShares(r.Body); err == nil {
			if tables["stocks"] == nil {
				tables["stocks"] = map[string][][2]float64{}
			}
			for iso, l := range t {
				if old := tables["stocks"][iso]; len(old) == 0 || l[len(l)-1][0] >= old[len(old)-1][0] {
					tables["stocks"][iso], src[iso] = l, "OECD"
				}
			}
		}
	}
	out := map[string]map[string][][2]float64{}
	for key, t := range tables {
		for iso, l := range t {
			if out[iso] == nil {
				out[iso] = map[string][][2]float64{}
			}
			out[iso][key] = l
		}
	}
	res, err := jsonBlob("months", map[string]any{"of": out, "oecd": src}, now.Unix(), n)
	if miss := asked - len(tables); err == nil && miss > 0 {
		res.Note, res.Retry = fmt.Sprintf("%d of %d tables did not answer and will be asked for again.", miss, asked), time.Hour
	}
	return res, err
}

// ---------------------------------------------------------------- food and supply

// parseFood reads the UN's index of what food costs on the world market.
func parseFood(body []byte, _ *Env) (*Result, error) {
	r := csv.NewReader(bytes.NewReader(body))
	r.FieldsPerRecord, r.LazyQuotes = -1, true
	rows, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	names := []string{"all", "meat", "dairy", "cereals", "oils", "sugar"}
	out := map[string][]float64{}
	times := []int64{}
	for _, row := range rows {
		t, err := time.Parse("2006-01", strings.TrimSpace(row[0]))
		if err != nil || len(row) < 7 || math.IsNaN(num(row[1])) {
			continue
		}
		times = append(times, t.Unix())
		for i, name := range names {
			out[name] = append(out[name], numOr(row[i+1], 0))
		}
	}
	if len(times) < 12 {
		return nil, errors.New("unexpected format: no food prices")
	}
	return jsonBlob("food", map[string]any{"t": times, "v": out}, times[len(times)-1], len(times))
}

// parseSupply reads the New York Fed's measure of trouble in supply chains:
// the newest estimate is the last column, the months go down.
func parseSupply(body []byte, env *Env) (*Result, error) {
	r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(body, []byte("\ufeff"))))
	r.FieldsPerRecord, r.LazyQuotes = -1, true
	rows, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	line := [][2]float64{}
	for _, row := range rows {
		t, err := time.Parse("2-Jan-06", strings.TrimSpace(row[0]))
		if v := num(row[len(row)-1]); err == nil && !math.IsNaN(v) && t.Year() > env.Now().Year()-8 {
			line = append(line, [2]float64{float64(t.Unix()), round(v, 3)})
		}
	}
	if len(line) < 12 {
		return nil, errors.New("unexpected format: no index")
	}
	return jsonBlob("supply", line, int64(line[len(line)-1][0]), len(line))
}

// ---------------------------------------------------------------- business news

// Story is one headline, linked and not copied.
type Story struct {
	T    int64  `json:"t"`
	Text string `json:"text"`
	URL  string `json:"url"`
	From string `json:"from"`
	Bank bool   `json:"bank,omitempty"` // a central bank speaking for itself
}

var papers = []struct {
	name, url string
	bank      bool
}{
	{"BBC", "https://feeds.bbci.co.uk/news/business/rss.xml", false},
	{"The Guardian", "https://www.theguardian.com/business/rss", false},
	{"Deutsche Welle", "https://rss.dw.com/rdf/rss-en-bus", false},
	{"CNA", "https://www.channelnewsasia.com/api/v1/rss-outbound-feed?_format=xml&category=6936", false},
	{"US Federal Reserve", "https://www.federalreserve.gov/feeds/press_monetary.xml", true},
	{"European Central Bank", "https://www.ecb.europa.eu/rss/press.html", true},
	{"Bank of England", "https://www.bankofengland.co.uk/rss/news", true},
}

func parseStories(body []byte, from string, bank bool) ([]Story, error) {
	items, err := parseFeed(body)
	if err != nil {
		return nil, err
	}
	out := []Story{}
	for _, it := range items {
		link := it.Link
		for _, l := range it.Links {
			if link == "" || l.Rel == "alternate" {
				link = l.Href
			}
		}
		if t, title := it.when(), plain(string(it.Title), 200); t > 0 && title != "" && !it.paid() {
			out = append(out, Story{t, title, safeURL(link), from, bank})
		}
	}
	return out, nil
}

func fetchBusiness(ctx context.Context, env *Env) (*Result, error) {
	var mu sync.Mutex
	var wg sync.WaitGroup
	all, silent := []Story{}, []string{}
	var last error
	for _, p := range papers {
		wg.Go(func() {
			r, err := env.HTTP.Get(ctx, egress.Req{URL: p.url, Fresh: true, Timeout: 20 * time.Second})
			var l []Story
			if err == nil {
				err = model.Guard(func() (err error) { l, err = parseStories(r.Body, p.name, p.bank); return err })
			}
			mu.Lock()
			defer mu.Unlock()
			if err != nil || len(l) == 0 {
				last, silent = cmp.Or(err, last), append(silent, p.name)
				return
			}
			all = append(all, l...)
		})
	}
	wg.Wait()
	if len(all) == 0 {
		return nil, cmp.Or(last, errors.New("no newsroom answered"))
	}
	now := env.Now().Unix()
	seen := map[string]bool{}
	all = slices.DeleteFunc(all, func(s Story) bool {
		old := int64(7 * 86400)
		if s.Bank {
			old = 45 * 86400 // central banks speak less often
		}
		twice := seen[s.Text]
		seen[s.Text] = true
		return twice || s.T < now-old || s.T > now+3600
	})
	slices.SortFunc(all, func(a, b Story) int { return cmp.Compare(b.T, a.T) })
	res, err := jsonBlob("business", all[:min(len(all), 120)], now, len(all))
	if len(silent) > 0 && err == nil {
		slices.Sort(silent)
		res.Note = "No stories came from " + strings.Join(silent, ", ") + "."
	}
	return res, err
}

func economyFeeds() []Source {
	return []Source{
		{ID: "fx", Name: "Exchange rates of 200 countries", Org: "Frankfurter, central bank rates", Class: "open", Home: "https://frankfurter.dev/", Terms: "Free to use", Every: 12 * time.Hour, Rev: 3, Fetch: fetchFX},
		{ID: "yields", Name: "US government borrowing rates", Org: "US Department of the Treasury", Class: "official", Home: "https://home.treasury.gov/", Terms: "Public domain", Every: 6 * time.Hour, Fetch: fetchYields},
		{ID: "debt", Name: "US government debt", Org: "US Department of the Treasury", Class: "official", Home: "https://fiscaldata.treasury.gov/", Terms: "Public domain", Every: 12 * time.Hour,
			Fetch: simple("https://api.fiscaldata.treasury.gov/services/api/fiscal_service/v2/accounting/od/debt_to_penny?sort=-record_date&page%5Bsize%5D=260", parseDebt)},
		{ID: "policy", Name: "Central bank interest rates", Org: "Bank for International Settlements", Class: "official", Home: "https://data.bis.org/topics/CBPOL", Terms: "Free to use, credit BIS", Every: 3 * days, Fetch: fetchPolicy},
		{ID: "outlook", Name: "Economic forecasts for every country", Org: "International Monetary Fund", Class: "official", Home: "https://www.imf.org/en/Publications/WEO", Terms: "Free to use, credit IMF", Every: 7 * days, Fetch: fetchOutlook},
		{ID: "months", Name: "Prices, trade and share indexes by month", Org: "World Bank, IMF and OECD", Class: "official", Home: "https://datacatalog.worldbank.org/search/dataset/0037798", Terms: "CC BY 4.0, IMF data free to use with credit", Every: 4 * days, Rev: 1, Fetch: fetchMonths},
		{ID: "food", Name: "World food prices", Org: "UN Food and Agriculture Organization", Class: "official", Home: "https://www.fao.org/worldfoodsituation/foodpricesindex/en/", Terms: "CC BY 4.0", Every: 24 * time.Hour,
			Fetch: simple("https://www.fao.org/media/docs/worldfoodsituationlibraries/wfs-library/food_price_indices_data.csv", parseFood)},
		{ID: "supply", Name: "Supply chain pressure", Org: "Federal Reserve Bank of New York", Class: "official", Home: "https://www.newyorkfed.org/research/policy/gscpi", Terms: "Free to use, credit New York Fed", Every: 24 * time.Hour,
			Fetch: simple("https://www.newyorkfed.org/medialibrary/research/interactives/data/gscpi/gscpi_interactive_data.csv", parseSupply)},
		{ID: "business", Name: "Business headlines and central banks", Org: "Newsrooms and central banks", Class: "media", Home: "", Terms: "Headline and link only", Every: 15 * time.Minute, Fetch: fetchBusiness},
	}
}
