package sources

import (
	"bytes"
	"encoding/json"
	"math"
	"slices"
	"strings"
	"testing"
	"time"
)

// These fixtures were captured in the first minutes of 27 December 2026, a Sunday.
func sunday() *Env {
	return &Env{Geo: world, Now: func() time.Time { return time.Date(2026, 12, 27, 0, 16, 0, 0, time.UTC) }}
}

func unpack[T any](t *testing.T, r *Result, name string) T {
	t.Helper()
	var v T
	b, ok := r.Blobs[name]
	if !ok {
		t.Fatalf("no data set %q", name)
	}
	if err := json.Unmarshal(b.Data, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func quotes(t *testing.T, r *Result) map[string]Quote {
	t.Helper()
	out := map[string]Quote{}
	for _, q := range unpack[[]Quote](t, r, "quotes") {
		out[q.ID] = q
	}
	return out
}

func TestEveryInstrumentHasOneSource(t *testing.T) {
	seen := map[string]bool{}
	for _, in := range instruments {
		n := 0
		for _, s := range []string{cmpOr(in.kraken, in.gecko), in.future, in.cross} {
			if s != "" {
				n++
			}
		}
		if seen[in.id] || n > 1 || n == 0 && in.id != "USDTIDR" && in.id != "USDMXN" || in.name == "" || in.what == "" {
			t.Errorf("%s: twice, or %d sources", in.id, n)
		}
		if in.iso3 != "" && world.ByISO3(in.iso3) == nil {
			t.Errorf("%s belongs to the unknown country %s", in.id, in.iso3)
		}
		seen[in.id] = true
	}
	if len(geckoURL()) > 4000 {
		t.Errorf("the address has %d characters", len(geckoURL()))
	}
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func TestTheBoardGathersEverySource(t *testing.T) {
	b, env := newBoard(), sunday()
	r, err := b.parseGecko(fixture(t, "gecko.json"), env)
	if err != nil {
		t.Fatal(err)
	}
	q := quotes(t, r)
	if x := q["FXI"]; x.Price != 32.36 || x.Name != "China" || x.ISO3 != "CHN" || x.Thin || len(x.Spark) < 20 || x.Day == nil || math.Abs(*x.Day+0.2679) > 0.01 {
		t.Errorf("the China fund: %+v", x)
	}
	if x := q["INDA"]; !x.Thin || x.Day != nil { // last traded on the 23rd
		t.Errorf("the India fund: %+v", x)
	}

	r, err = b.parseGMO(fixture(t, "gmo.json"), env)
	if err != nil {
		t.Fatal(err)
	}
	q = quotes(t, r)
	if x := q["USDJPY"]; math.Abs(x.Price-161.9235) > 1e-6 || !x.Shut || x.At != unix("2026-12-26T23:54:12Z") {
		t.Errorf("the yen: %+v", x)
	}
	if x := q["USDCAD"]; x.Price < 1.2 || x.Price > 1.6 {
		t.Errorf("the Canadian dollar: %+v", x)
	}
	if q["FXI"].Price != 32.36 {
		t.Error("the currency feed has wiped out the shares")
	}
	h, err := parseCandles(fixture(t, "gmo-candles.json"))
	if err != nil || len(h) != 200 {
		t.Fatalf("%d candles, %v", len(h), err)
	}
	b.hist["USD_JPY"] = h
	r, _ = b.parseGMO(fixture(t, "gmo.json"), env)
	if x := quotes(t, r)["USDJPY"]; x.Day == nil || math.Abs(*x.Day) > 2 || x.Week == nil || len(x.Spark) < 20 {
		t.Errorf("the past of the yen: %+v", x)
	}
	// Only what moved is passed on, and only once.
	first := b.ticks()
	if !slices.ContainsFunc(first, func(x Tick) bool { return x[0] == "USDJPY" }) || len(b.ticks()) != 0 {
		t.Errorf("ticks: %v", first)
	}
	if _, err := b.parseGMO([]byte(`{"status":5,"messages":[{"message_code":"ERR-5201","message_string":"MAINTENANCE. Please wait"}]}`), env); err == nil || !strings.Contains(err.Error(), "MAINTENANCE") {
		t.Errorf("maintenance gave %v", err)
	}
}

// TestAStrayTokenMovesNoMarket: the token of a Korean fund lost 8.8 % within an
// hour on 28 December 2026 at 08:00 UTC, and won it back within another on the
// 30th at 08:00. In Seoul and New York nobody traded at either hour.
func TestAStrayTokenMovesNoMarket(t *testing.T) {
	now := time.Date(2026, 12, 30, 23, 10, 0, 0, time.UTC)
	line := make([]float64, 168) // until 22:00
	for i := range line {
		line[i] = 138 + math.Sin(float64(i))
		if i >= 105 && i < 153 {
			line[i] -= 13
		}
	}
	left, back := time.Date(2026, 12, 28, 7, 0, 0, 0, time.UTC).Unix(), time.Date(2026, 12, 30, 8, 0, 0, 0, time.UTC).Unix()
	if got := strayed(line, now.Truncate(time.Hour).Unix()-3600); !slices.Equal(got, []int64{left, back}) {
		t.Fatalf("away %v, want %d to %d", got, left, back)
	}
	fell := slices.Clone(line)
	for i := 153; i < len(fell); i++ { // it never came back, as after bad news
		fell[i] -= 13
	}
	climbed := slices.Clone(line)
	for i := 153; i < len(climbed); i++ { // it came back step by step, as people trade
		climbed[i] -= 13 - min(13, float64(i-152)*2)
	}
	for name, l := range map[string][]float64{"a fall": fell, "a climb": climbed, "missing hours": line[20:], "nothing": nil, "a line of zeros": make([]float64, 168)} {
		if got := strayed(l, 0); got != nil {
			t.Errorf("%s counts as astray: %v", name, got)
		}
	}

	b, at := newBoard(), now
	ask := func(id string, line []float64) Quote {
		t.Helper()
		body, _ := json.Marshal([]map[string]any{{
			"id": id, "current_price": 135.5, "high_24h": 139.1, "low_24h": 124.8, "last_updated": at.Format(time.RFC3339),
			"price_change_percentage_24h_in_currency": 8.1, "price_change_percentage_7d_in_currency": -2.3, "price_change_percentage_30d_in_currency": -6.4,
			"sparkline_in_7d": map[string]any{"price": line},
		}})
		r, err := b.parseGecko(body, &Env{Now: func() time.Time { return at }})
		if err != nil {
			t.Fatal(err)
		}
		return quotes(t, r)[instruments[slices.IndexFunc(instruments, func(x instrument) bool { return x.gecko == id })].id]
	}
	const korea = "ishares-msci-south-korea-etf-ondo-tokenized"
	told := func(q Quote) [4]bool { return [4]bool{q.Day != nil, q.Week != nil, q.Month != nil, q.High > 0} }
	if q := ask(korea, line); told(q) != [4]bool{false, true, true, false} || q.Price != 135.5 {
		t.Errorf("on the day it came back: %+v", q)
	}
	flat := slices.Repeat([]float64{138}, 168)
	for _, c := range []struct {
		after time.Duration
		want  [4]bool
	}{ // each change is left out as long as it would begin while the token was away
		{24 * time.Hour, [4]bool{true, true, true, true}},
		{5 * 24 * time.Hour, [4]bool{true, false, true, true}},
		{8 * 24 * time.Hour, [4]bool{true, true, true, true}},
		{28 * 24 * time.Hour, [4]bool{true, true, false, true}},
		{33 * 24 * time.Hour, [4]bool{true, true, true, true}},
	} {
		at = now.Add(c.after)
		if q := ask(korea, flat); told(q) != c.want {
			t.Errorf("after %v: %v, want %v", c.after, told(q), c.want)
		}
	}
	at = now
	if q := ask("bitcoin", line); told(q) != [4]bool{true, true, true, true} {
		t.Errorf("a coin that follows nothing: %+v", q)
	}
}

func TestKrakenStream(t *testing.T) {
	b := newBoard()
	at1000 := &Env{Now: func() time.Time { return time.Unix(1000, 0) }}
	say := func(s string) {
		t.Helper()
		if err := b.krakenMessage([]byte(s), at1000); err != nil {
			t.Fatal(err)
		}
	}
	say(`{"channel":"status","type":"update","data":[{"system":"online"}]}`)
	say(`{"channel":"heartbeat"}`)
	say(`{"channel":"ticker","type":"snapshot","data":[{"symbol":"SPYx/USD","bid":738.59,"ask":738.65,"last":738.60,"volume":137,"low":737.1,"high":739.2,"change_pct":0.08,"timestamp":"2026-12-27T00:10:00Z"}]}`)
	say(`{"channel":"ticker","type":"update","data":[{"symbol":"BTC/USD","bid":49310.1,"ask":49310.2,"last":49310.2,"low":49000,"high":50000,"change_pct":-0.75}]}`)
	say(`{"channel":"ticker","type":"update","data":[{"symbol":"META/XXX","bid":1,"ask":2,"last":1.5}]}`)
	if q := b.q["SPY"]; q == nil || q.Price != 738.62 || q.Thin || !q.Live || q.At != 1000 || *q.Day != 0.08 {
		t.Fatalf("%+v", q)
	}
	if l := b.ticks(); len(l) != 2 {
		t.Errorf("ticks: %v", l)
	}
	// A cent of a cent is not a move; nobody bidding leaves the last trade.
	say(`{"channel":"ticker","type":"update","data":[{"symbol":"SPYx/USD","bid":738.59,"ask":738.651,"last":738.60,"change_pct":0.08}]}`)
	if l := b.ticks(); len(l) != 0 {
		t.Errorf("ticks: %v", l)
	}
	say(`{"channel":"ticker","type":"update","data":[{"symbol":"SPYx/USD","bid":11.9,"ask":0,"last":735.5,"change_pct":-0.4}]}`)
	if q := b.q["SPY"]; q.Price != 735.5 || !q.Thin {
		t.Errorf("without bids: %+v", q)
	}
	// While the stream runs, the slower feed leaves its price alone.
	if _, err := b.parseGecko(fixture(t, "gecko.json"), sunday()); err != nil {
		t.Fatal(err)
	}
	if b.krakenMessage([]byte(`{"method":"subscribe","success":false,"error":"Currency pair not supported"}`), at1000) == nil {
		t.Error("a refusal went unnoticed")
	}
}

func TestMaterialsAndPesos(t *testing.T) {
	price, at, err := parseFutures(fixture(t, "futures.json"))
	if err != nil || price["PF_XAUUSD"] != 3643.54905 || at == 0 {
		t.Errorf("gold %v at %d, %v", price["PF_XAUUSD"], at, err)
	}
	for _, in := range instruments {
		if in.future != "" && price[in.future] <= 0 {
			t.Errorf("no price for %s", in.name)
		}
	}
	if h, err := parseFuturesHistory(fixture(t, "futures-candles.json")); err != nil || len(h) != 60 || h[59].V < 3000 || h[59].T != 1798329600 {
		t.Errorf("the past of gold: %v %v", h, err)
	}
	if p, at, err := parseIndodax(fixture(t, "indodax.json")); err != nil || p != 18515.5 || at != 1798329011 {
		t.Errorf("rupiah %v at %d, %v", p, at, err)
	}
	if h, err := parseIndodaxHistory(fixture(t, "indodax-history.json")); err != nil || len(h) != 60 || h[59].V != 18519 {
		t.Errorf("the past of the rupiah: %v", err)
	}
	if p, at, err := parseBitso(fixture(t, "bitso.json")); err != nil || p != 19.8485 || at != unix("2026-12-27T00:15:23Z") {
		t.Errorf("peso %v at %d, %v", p, at, err)
	}
	if h, err := parseBitsoHistory(fixture(t, "bitso-history.json")); err != nil || len(h) != 60 || h[0].V < 15 {
		t.Errorf("the past of the peso: %v", err)
	}
	if h, err := parseOHLC(fixture(t, "ohlc.json")); err != nil || len(h) != 20 || h[19].V != 344.03 {
		t.Errorf("Kraken's candles: %v %v", h, err)
	}
	if _, err := parseOHLC([]byte(`{"error":["EGeneral:Too many requests"]}`)); err == nil {
		t.Error("a refusal passed for a chart")
	}
}

func TestAllCurrencies(t *testing.T) {
	r, err := parseRates(fixture(t, "currencies.json"), sunday())
	if err != nil {
		t.Fatal(err)
	}
	now := unpack[Now](t, r, "fxnow")
	if x := now.Rates["IDR"]; x < 18000 || x > 19000 || now.Rates["USD"] != 1 || now.Rates["ETH"] != 0 || len(r.Samples) != 20 { // of 23 countries, three have the euro
		t.Errorf("%+v with %d samples", now, len(r.Samples))
	}
	for _, c := range world.Countries {
		if c.Pop > 0 && Currency[c.ISO3] == "" && c.ISO3 != "ATA" {
			t.Logf("no currency for %s %s", c.ISO3, c.Name)
		}
	}
	for iso, want := range map[string]string{"IDN": "IDR", "DEU": "EUR", "BGR": "EUR", "SLV": "USD", "GRL": "DKK", "SEN": "XOF", "XKX": "EUR"} {
		if Currency[iso] != want {
			t.Errorf("%s pays with %s", iso, Currency[iso])
		}
	}
	var rows []fxRow
	if err := json.Unmarshal(fixture(t, "fx.json"), &rows); err != nil {
		t.Fatal(err)
	}
	r, err = moneyOf(sunday(), rows, map[string][]fxRow{"week": {{Quote: "IDR", Rate: 18300}}}, map[string]string{"IDR": "Indonesian Rupiah"})
	if err != nil {
		t.Fatal(err)
	}
	m := unpack[map[string]Money](t, r, "fx")
	if x := m["IDN"]; x.Rate != 18427 || x.Week != 18300 || x.Name != "Indonesian Rupiah" || x.Year != 0 || m["FRA"].Code != "EUR" || m["USA"].Code != "" {
		t.Errorf("%+v", x)
	}
}

func TestBorrowing(t *testing.T) {
	l, err := parseYields(fixture(t, "yields.xml"))
	if err != nil || len(l) != 12 {
		t.Fatalf("%d days, %v", len(l), err)
	}
	r, err := yieldsOf(l)
	if err != nil {
		t.Fatal(err)
	}
	y := unpack[Yields](t, r, "yields")
	if y.T[0] != unix("2026-12-24") || y.Now[4] != 4.85 || y.Now[8] != 5.04 || y.Now[10] != 5.43 || y.Start[8] != 4.19 || len(y.Terms) != 11 || len(y.Ten) != len(y.Days) {
		t.Errorf("%+v", y)
	}
	r, err = parseDebt(fixture(t, "debt.json"), sunday())
	if err != nil {
		t.Fatal(err)
	}
	if d := unpack[[][2]float64](t, r, "debt"); len(d) != 3 || d[2][1] != 40833934536082.87 || d[0][0] >= d[2][0] {
		t.Errorf("debt %v", d)
	}
	p, err := readPolicy(bytes.NewReader(fixture(t, "policy.csv")), "2022-12-27")
	if err != nil {
		t.Fatal(err)
	}
	if x := p["ID"]; x == nil || x.Rate != 6.25 || x.Was != 6 || x.Since != unix("2026-12-16") || x.At != unix("2026-12-21") || len(x.Line) != 4 {
		t.Errorf("Bank Indonesia: %+v", x)
	}
	if x := p["XM"]; x == nil || x.Rate != 2.5 || p["US"].Rate != 4.125 {
		t.Errorf("the euro area: %+v", x)
	}
}

// TestMonthsAreMadeReadable: the World Bank gives reserves in millions,
// industry as an amount, and a zero for a month that it does not have.
func TestMonthsAreMadeReadable(t *testing.T) {
	month := func(k int) float64 { return float64(time.Date(2025, time.Month(1+k), 1, 0, 0, 0, 0, time.UTC).Unix()) }
	line := func(n int) (l [][2]float64) {
		for k := range n {
			l = append(l, [2]float64{month(k), 100 + float64(k)})
		}
		return l
	}
	of := map[string][][2]float64{"IDN": line(14), "CHL": line(9)}
	fitMonths("industry", of)
	if x := of["IDN"]; len(of) != 1 || len(x) != 2 || x[0] != [2]float64{month(12), 12} || x[1] != [2]float64{month(13), 11.9} {
		t.Errorf("industry: %v", of)
	}
	holed := line(14)
	holed = append(holed[:1], holed[2:]...) // no February a year ago, so nothing to hold February against
	if x := onYear(holed); len(x) != 1 || x[0][0] != month(12) {
		t.Errorf("with a hole: %v", x)
	}
	of = map[string][][2]float64{"IDN": {{month(0), 145344}}}
	if fitMonths("reserves", of); of["IDN"][0][1] != 145344e6 {
		t.Errorf("reserves: %v", of)
	}
	of = map[string][][2]float64{"CHL": {{month(0), 299.5}, {month(1), 0}, {month(2), 0}}, "SYR": {{month(0), 0}}}
	if fitMonths("stocks", of); len(of) != 1 || len(of["CHL"]) != 1 {
		t.Errorf("share prices: %v", of)
	}
	of = map[string][][2]float64{"FJI": {{month(0), -2.4}, {month(1), 0}}}
	if fitMonths("prices", of); len(of["FJI"]) != 2 {
		t.Error("prices may fall or stand still")
	}
}

func TestForecastsAndMonths(t *testing.T) {
	of, issued, n, err := parseOutlook(fixture(t, "weo.xml"), sunday())
	if err != nil {
		t.Fatal(err)
	}
	if x := of["IDN"]; len(x) != 6 || len(x["growth"]) < 3 || x["growth"][0][0] != 2025 || issued != unix("2026-10-13T02:00:00Z") || n < 40 || of["XKX"] == nil || of["PSE"] == nil || len(of["WLD"]["growth"]) == 0 || len(of) != 4 {
		t.Errorf("%d countries, %d values, issued %d: %+v", len(of), n, issued, x)
	}
	m, err := parseMonths(fixture(t, "months.json"), sunday())
	if err != nil {
		t.Fatal(err)
	}
	if x := m["IDN"]; len(x) != 15 || x[14][1] != 243.99 && math.Abs(x[14][1]-243.99) > 0.01 || x[0][0] >= x[14][0] || m["BGD"] != nil {
		t.Errorf("Jakarta's index: %v", x)
	}
	x, err := parseTrade(fixture(t, "imts.xml"), sunday())
	if err != nil {
		t.Fatal(err)
	}
	august := float64(unix("2026-08-01"))
	if e, i := x["exports"]["HRV"], x["imports"]["IDN"]; len(e) != 6 || e[5] != [2]float64{august, 2146100000} || len(i) != 6 || i[5] != [2]float64{august, 23017400000} {
		t.Errorf("Croatia sold %v, Indonesia bought %v", e, i)
	}
	if len(x["exports"]) != 4 || x["exports"]["XKX"] == nil || x["imports"]["PSE"] == nil {
		t.Errorf("trade of %d countries", len(x["exports"]))
	}
	if _, err := parseTrade([]byte("<html><body>busy"), sunday()); err == nil {
		t.Error("a web page passed for trade figures")
	}
	s, err := parseShares(fixture(t, "shares.csv"))
	if err != nil {
		t.Fatal(err)
	}
	if x := s["JPN"]; len(x) == 0 || x[len(x)-1][1] != 247.461 {
		t.Errorf("Tokyo's index: %v", x)
	}
	if s, err := parseShares([]byte("REF_AREA,TIME_PERIOD,OBS_VALUE\nCHL,2026-08,299.5\nCHL,2026-09,0\nCHL,2026-10,\n")); err != nil || len(s["CHL"]) != 1 {
		t.Errorf("Santiago's index: %v, %v", s, err)
	}
	r, err := parseFood(fixture(t, "food.csv"), sunday())
	if err != nil {
		t.Fatal(err)
	}
	f := unpack[struct {
		T []int64
		V map[string][]float64
	}](t, r, "food")
	if k := len(f.T); k != 33 || f.V["all"][k-1] != 132 || f.V["oils"][k-1] != 198.3 || f.T[k-1] != unix("2026-11-01") {
		t.Errorf("food: %d months, %v", k, f.V["all"])
	}
	r, err = parseSupply(fixture(t, "supply.csv"), sunday())
	if err != nil {
		t.Fatal(err)
	}
	if l := unpack[[][2]float64](t, r, "supply"); l[len(l)-1][1] != 1.079 || l[len(l)-1][0] != float64(unix("2026-11-30")) {
		t.Errorf("supply chains: %v", l)
	}
}

func TestStories(t *testing.T) {
	l, err := parseStories(fixture(t, "fed-rss.xml"), "US Federal Reserve", true)
	if err != nil || len(l) != 2 || l[0].Text != "Federal Reserve issues FOMC statement" || !strings.HasPrefix(l[0].URL, "https://www.federalreserve.gov/") || !l[0].Bank {
		t.Errorf("%+v %v", l, err)
	}
	l, err = parseStories(fixture(t, "ecb-rss.xml"), "European Central Bank", true)
	if err != nil || len(l) != 2 || l[0].T != unix("2026-12-24T07:00:00Z") {
		t.Errorf("%+v %v", l, err)
	}
}

func TestThinnedKeepsTheLast(t *testing.T) {
	v := []float64{}
	for i := range 168 {
		v = append(v, float64(i))
	}
	if got := thinned(v, 48); len(got) != 42 || got[41] != 167 || got[0] != 3 {
		t.Errorf("%d values from %v to %v", len(got), got[0], got[len(got)-1])
	}
	for _, c := range [][3]float64{{18436.9029, 6, 18436.9}, {0.000276253, 3, 0.000276}, {0, 4, 0}, {-161.8749, 4, -161.9}} {
		if got := digits(c[0], int(c[1])); math.Abs(got-c[2]) > 1e-12 {
			t.Errorf("digits(%v, %v) = %v", c[0], c[1], got)
		}
	}
}
