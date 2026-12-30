package sources

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"gios/internal/egress"
)

func TestGridOperators(t *testing.T) {
	now := time.Date(2026, 12, 27, 0, 16, 0, 0, time.UTC)
	for _, c := range []struct {
		file           string
		parse          func([]byte, time.Time) ([]PowerGrid, error)
		at             string
		kind           string
		mw, made, load float64
		net            float64
	}{
		{"elexon.json", parseElexon, "2026-12-27T00:35:00Z", "gas", 2307, 27033, 0, -1092},
		{"eco2mix.json", parseFrance, "2026-12-26T23:30:00Z", "nuclear", 41836, 58923, 53796, -1608},
		{"energinet.json", parseDenmark, "2026-12-26T23:44:00Z", "wind", 5515, 5979, 6111, 132},
		{"ons.json", parseBrazil, "2026-12-26T23:36:00Z", "nuclear", 1978, 100619, 100619, 0},
		{"caiso.csv", parseCalifornia, "2026-12-26T23:30:00Z", "solar", 9329, 21970, 0, 987},
		{"miso.json", parseMidwest, "2026-12-26T23:45:00Z", "coal", 21235, 0, 0, math.NaN()},
		{"taipower.json", parseTaiwan, "2026-12-26T23:40:00Z", "coal", 2632, 0, 0, math.NaN()},
		{"pgcb.html", parseBangladesh, "2026-12-26T17:00:00Z", "coal", 3618, 8395, 10256, 1861},
		{"cenace.html", parseMexico, "2026-12-26T23:45:28Z", "", 0, 0, 34057, math.NaN()},
		{"niggrid.html", parseNigeria, "2026-12-26T09:00:00Z", "hydro", 1149, 4191, 0, math.NaN()},
		{"tepco.csv", parseTokyo, "2026-12-26T23:45:00Z", "solar", 6010, 0, 36670, math.NaN()},
	} {
		l, err := c.parse(fixture(t, c.file), now)
		if err != nil || len(l) == 0 || !slices.IsSortedFunc(l, func(a, b PowerGrid) int { return cmp.Compare(b.T, a.T) }) {
			t.Errorf("%s: %d moments, %v", c.file, len(l), err)
			continue
		}
		g := l[0]
		made := math.Max(g.Make, total(g.MW))
		near := func(a, b float64) bool { return b == 0 || math.Abs(a-b) < 2 }
		if g.T != unix(c.at) || !near(g.MW[c.kind], c.mw) || !near(made, c.made) || !near(g.Load, c.load) || !math.IsNaN(c.net) && (g.Net == nil || !near(*g.Net, c.net)) {
			t.Errorf("%s: at %s it makes %.0f and uses %.0f, %+v", c.file, time.Unix(g.T, 0).UTC().Format(time.RFC3339), made, g.Load, g.MW)
		}
	}
}

// TestNigeriaIsNotCountedTooEarly: at 24 minutes past nine its operator had
// heard from all power stations, but at 45 minutes past ten two of the largest
// were still missing.
func TestNigeriaIsNotCountedTooEarly(t *testing.T) {
	body, hour := fixture(t, "niggrid.html"), time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)
	l, err := parseNigeria(body, hour.Add(26*time.Minute))
	if err != nil || l[0].T != hour.Unix() || l[0].Make != 4190.86 || math.Abs(l[0].MW["gas"]-3042) > 1 || len(l[0].MW) != 2 {
		t.Fatalf("%+v, %v", l, err)
	}
	const minute = time.Minute
	for _, c := range []struct {
		before, now float64
		age         time.Duration // of the sum before, then how far the hour has gone
		past, wait  time.Duration
	}{
		{4275, 4190.86, time.Hour, 24 * minute, 0},
		{4190.86, 1092.94, time.Hour, 6 * minute, 10 * minute},
		{4190.86, 3472.85, time.Hour, 45 * minute, 10 * minute},
		{4190.86, 3472.85, time.Hour, 53 * minute, 3 * minute}, // or the end of the hour would be missed
		{4190.86, 3472.85, time.Hour, 57 * minute, 0},          // less is made indeed
		{4190.86, 3900, 9 * time.Hour, 45 * minute, 10 * minute},
		{0, 4100, 0, 30 * minute, 10 * minute}, // nothing to compare it with
		{0, 4100, 0, 58 * minute, 0},
	} {
		g := &grids{of: map[string]PowerGrid{}}
		if c.before > 0 {
			g.of["ng"] = PowerGrid{T: hour.Add(-c.age).Unix(), Make: c.before}
		}
		env := &Env{Now: func() time.Time { return hour.Add(c.past) }}
		if got := g.counting(env, "ng", PowerGrid{T: hour.Unix(), Make: c.now}); got != c.wait {
			t.Errorf("%v MW after %v, %v past the hour: wait %v, want %v", c.now, c.before, c.past, got, c.wait)
		}
	}
	// A station of an unknown kind is not called anything, and a list that does not fit the sum is left out.
	if l, _ = parseNigeria(bytes.Replace(body, []byte("KAINJI (HYDRO)"), []byte("KATSINA"), 1), hour.Add(time.Hour)); l[0].MW["other"] != 235 {
		t.Errorf("%+v", l[0].MW)
	}
	if l, _ = parseNigeria(bytes.Replace(body, []byte("4,190.86 MW"), []byte("5,190.86 MW"), 1), hour.Add(time.Hour)); len(l[0].MW) != 0 || l[0].Make != 5190.86 {
		t.Errorf("%+v", l[0])
	}
}

// TestANewDayBeginsEmpty: the table of Nigeria's operator says "0.00 MW as
// reported by 0 Gencos" from midnight in Lagos until the first station reports.
// That is no fault, and at other hours it would be one.
func TestANewDayBeginsEmpty(t *testing.T) {
	full := string(fixture(t, "niggrid.html"))
	bare := strings.NewReplacer(">10:00<", "><", ">4,190.86 MW<", ">0.00 MW<", ">20<", ">0<").Replace(full)
	if bare == full || !strings.Contains(bare, ">0.00 MW<") {
		t.Fatal("the page of midnight is not what it should be")
	}
	feeds := map[string]Source{}
	for _, s := range powerFeeds() {
		feeds[s.ID] = s
	}
	page, now := "", time.Time{}
	env := testEnv()
	env.Now = func() time.Time { return now }
	env.HTTP = egress.New()
	env.HTTP.HTTP = &http.Client{Transport: web(func(string) (int, string) { return 200, page })}
	for _, host := range []string{"niggrid.org", "www.tepco.co.jp", "erp.powergrid.gov.bd", "data.elexon.co.uk"} {
		rule := egress.Allow[host]
		quick := rule
		quick.Gap = 0
		egress.Allow[host] = quick
		defer func() { egress.Allow[host] = rule }()
	}
	const tokyo = "DATE,TIME,A,B,C\n2026/12/31,0:00,,,\n2026/12/31,0:05,,,\n"
	for _, c := range []struct {
		id, page, now string
		waits         bool
	}{
		{"power-ng", bare, "2026-12-30T23:17:00Z", true},
		{"power-ng", bare, "2026-12-31T00:29:00Z", true},
		{"power-ng", bare, "2026-12-31T00:31:00Z", false}, // half past one in Lagos
		{"power-ng", bare, "2026-12-30T22:59:00Z", false},
		{"power-jp", tokyo, "2026-12-30T15:04:00Z", true},
		{"power-jp", tokyo, "2026-12-30T17:04:00Z", false},
		{"power-bd", "<table></table>", "2026-12-30T18:20:00Z", true},
		{"power-bd", "<table></table>", "2026-12-30T17:20:00Z", false},
		{"power-gb", "[]", "2026-12-31T00:05:00Z", false}, // it tells the past 24 hours, whatever the day
	} {
		page, now = c.page, time.Unix(unix(c.now), 0)
		r, err := feeds[c.id].Fetch(context.Background(), env)
		if waits := err == nil && r.Same && r.Retry == 10*time.Minute; waits != c.waits || !c.waits && err == nil {
			t.Errorf("%s at %s: waits %v, %v", c.id, c.now, waits, err)
		}
	}
	page, now = full, time.Date(2026, 12, 31, 9, 58, 0, 0, time.UTC)
	if r, err := feeds["power-ng"].Fetch(context.Background(), env); err != nil || r.Same {
		t.Errorf("a full table: %+v, %v", r, err)
	}
}

func TestNordicGridsIgnoreWhatIsStale(t *testing.T) {
	now := time.Date(2026, 12, 27, 0, 16, 0, 0, time.UTC)
	l, err := parseNordic(fixture(t, "statnett.json"), now)
	if err != nil || len(l) != 6 {
		t.Fatalf("%d grids, %v", len(l), err)
	}
	if g := l[1]; g.ISO3 != "SWE" || g.MW["nuclear"] != 5884 || g.MW["wind"] != 9124 || g.Load != 15388 || *g.Net != -4856 {
		t.Errorf("%+v", g)
	}
	if g := l[0]; g.MW["hydro"] != 7804 || g.MW["nuclear"] != 0 {
		t.Errorf("%+v", g)
	}
	if l, err := parseNordic(fixture(t, "statnett.json"), now.AddDate(0, 0, 1)); err == nil {
		t.Errorf("yesterday's figures passed for new: %+v", l)
	}
}

func TestGermanyWaitsForAllItsSeries(t *testing.T) {
	s, err := parseSMARD(fixture(t, "smard.json"))
	if err != nil || len(s) != 4 || s[1798326900] != 9443.94*4 {
		t.Fatalf("%v %v", s, err)
	}
	all := map[string]map[int64]float64{}
	for code := range german {
		all[code] = map[int64]float64{100: 10, 200: 20}
	}
	all["4068"] = map[int64]float64{100: 4} // the sun reports later
	all["410"] = map[int64]float64{100: 100, 200: 120}
	l, err := joinSMARD(all)
	if err != nil || l[0].T != 100 || l[0].MW["coal"] != 20 || l[0].MW["solar"] != 4 || l[0].Load != 100 || *l[0].Net != 100-94-10 {
		t.Errorf("%+v %v", l, err)
	}
	// Days later the sun is still missing: the rest goes on without it, and says so.
	for code := range german {
		if code != "4068" {
			all[code][180000] = 10
		}
	}
	l, err = joinSMARD(all)
	if err != nil || l[0].T != 180000 || len(l[0].Lack) != 1 || l[0].Lack[0] != "solar" || l[0].Net != nil || l[0].Load != 10 || l[0].MW["wind"] != 20 {
		t.Errorf("%+v %v", l, err)
	}
	if s := l[0].samples(); len(s) != 1 {
		t.Errorf("a share of clean power was worked out without the sun: %+v", s)
	}
	delete(all, "4067")
	if _, err := joinSMARD(all); err == nil {
		t.Error("a missing series went unnoticed")
	}
}

func TestPowerIsGatheredFromAll(t *testing.T) {
	env := sunday()
	g := &grids{of: map[string]PowerGrid{}}
	now := env.Now().Unix()
	if _, err := g.add(env, operators[0], []PowerGrid{{T: now - 600, MW: map[string]float64{"wind": 100.4, "storage": 20}, Net: ptr(-10)}}); err != nil {
		t.Fatal(err)
	}
	r, err := g.add(env, operators[10], []PowerGrid{{T: now, MW: map[string]float64{}, Load: 34057}})
	if err != nil {
		t.Fatal(err)
	}
	l := unpack[[]PowerGrid](t, r, "power")
	if len(l) != 2 || l[0].Name != "Mexico" || l[1].Make != 100 || l[1].Load != 110 || l[1].Org != "Elexon" || l[1].ISO3 != "GBR" {
		t.Errorf("%+v", l)
	}
	if _, err := g.add(env, operators[0], []PowerGrid{{MW: map[string]float64{"wind": 1}}}); err == nil {
		t.Error("figures without a time were taken")
	}

	// The present goes on the page, and the past only into the history, one reading for each half hour.
	half := now - now%1800
	made := func(t int64, v float64) PowerGrid {
		return PowerGrid{T: t, MW: map[string]float64{"wind": v, "gas": v}, Net: ptr(0)}
	}
	r, err = g.add(env, operators[0], []PowerGrid{made(half+300, 30), made(half, 20), made(half-60, 10), made(half-1800, 5)})
	if err != nil {
		t.Fatal(err)
	}
	if l := unpack[[]PowerGrid](t, r, "power"); l[1].T != half+300 || l[1].Load != 60 {
		t.Errorf("not the present: %+v", l[1])
	}
	got := []string{}
	for _, s := range r.Samples {
		got = append(got, fmt.Sprint(s.Series, " ", (s.T-half)/60, " ", s.V))
	}
	if want := "power.gb 0 60, power.gb.low 0 50, power.gb -30 20, power.gb.low -30 50"; strings.Join(got, ", ") != want {
		t.Errorf("history: %s", strings.Join(got, ", "))
	}
}

func TestServices(t *testing.T) {
	now := time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		file, state string
		parse       func([]byte, time.Time) (Service, error)
		open        int
	}{
		{"status-github.json", "ok", parseStatuspage, 0},
		{"status-cloudflare.json", "minor", parseStatuspage, 3},
		{"status-slack.json", "ok", parseSlack, 0},
		{"status-google.json", "ok", parseGoogleCloud, 0},
		{"status-aws.xml", "ok", parseAWS, 0},
		{"status-azure.xml", "ok", parseAzure, 0},
	} {
		s, err := c.parse(fixture(t, c.file), now)
		if err != nil || s.State != c.state || (len(s.Open) == 0) != (c.open == 0) || s.Text == "" {
			t.Errorf("%s: %+v %v", c.file, s, err)
		}
		if _, err := c.parse([]byte("<html>blocked</html>"), now); err == nil {
			t.Errorf("%s: a wall passed for good news", c.file)
		}
	}
	s, err := parseAWS(fixture(t, "status-aws.xml"), time.Date(2026, 9, 15, 12, 0, 0, 0, time.UTC))
	if err != nil || s.State != "minor" || len(s.Open) != 2 || s.Open[0] != "Service disruption: Increased Error Rates in me-central-1" || s.Since != unix("2026-09-15T10:22:28Z") {
		t.Errorf("Amazon's trouble in September: %+v %v", s, err)
	}
	for _, x := range stations {
		if u, err := url.Parse(x.url); err != nil || egress.Check(u) != nil {
			t.Errorf("%s: %s is not allowed", x.name, x.url)
		}
	}
	for _, o := range operators {
		if o.url == nil {
			continue
		}
		if u, err := url.Parse(o.url(now)); err != nil || egress.Check(u) != nil {
			t.Errorf("%s is not allowed", o.name)
		}
		if o.iso3 != "" && world.ByISO3(o.iso3) == nil {
			t.Errorf("%s lies in no country", o.name)
		}
	}
}

func TestDeepSpaceNetwork(t *testing.T) {
	n := &dsnNames{}
	if err := n.parse(fixture(t, "dsn-config.xml")); err != nil || n.craft["ace"] != "Advanced Composition Explorer" {
		t.Fatalf("%v %v", n.craft, err)
	}
	d, err := parseDSN(fixture(t, "dsn.xml"), map[string]string{"lro": "Lunar Reconnaissance Orbiter"})
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Dishes) != 12 || d.T != 1798328540 {
		t.Fatalf("%d antennas at %d", len(d.Dishes), d.T)
	}
	found := false
	for _, x := range d.Dishes {
		for _, c := range x.With {
			if c.Name == "Lunar Reconnaissance Orbiter" {
				found = true
				if x.Name != "DSS 54" || x.Site != "Madrid" || !c.Up || !c.Down || c.Rate != 28590000 || c.Km != 0 || x.Lat != 40.241 || *x.Wind != 18 {
					t.Errorf("%+v", x)
				}
			}
			if c.Name == "DSN" {
				t.Error("the network talks to itself")
			}
		}
	}
	if !found {
		t.Error("nobody talks to the Moon")
	}
}
