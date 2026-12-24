package correlate

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"testing"

	"gios/internal/geo"
	"gios/internal/model"
)

var world = func() *geo.DB {
	g, err := geo.Load()
	if err != nil {
		panic(err)
	}
	return g
}()

const (
	day    = int64(86400)
	simNow = int64(1_798_136_000)
	year   = 365 * day
)

// ---------------------------------------------------------------- statistics

// TestShiftTestMatchesBruteForce checks the one-pass count against the obvious
// slow version on random inputs, including windows that wrap around the loop.
func TestShiftTestMatchesBruteForce(t *testing.T) {
	rng := rand.New(rand.NewPCG(4, 2))
	for trial := range 60 {
		span, step := (70+rng.Int64N(200))*day, day
		if trial%2 == 0 {
			span, step = (20+rng.Int64N(30))*day, 3*3600
		}
		var near [][]int64
		var wins []window
		longest := int64(0)
		for range 5 + rng.IntN(30) {
			ts := make([]int64, rng.IntN(12))
			for i := range ts {
				ts[i] = rng.Int64N(span)
			}
			from := rng.Int64N(span)
			w := window{from, min(span-1, from+rng.Int64N(6*day))}
			near, wins, longest = append(near, ts), append(wins, w), max(longest, w.to-w.from)
		}
		hits := func(shift int64) (n int) {
			for i, ts := range near {
				for _, x := range ts {
					if y := (x + shift) % span; y >= wins[i].from && y <= wins[i].to {
						n++
						break
					}
				}
			}
			return
		}
		guard := min(longest, span/4)/step + 1
		sum, k := 0, 0
		for j := guard; j < span/step-guard; j++ {
			sum, k = sum+hits(j*step), k+1
		}
		mean := float64(sum) / float64(k)
		got := shiftTest(near, wins, 0, span)
		if got.Hits != hits(0) || math.Abs(got.Expected-mean) > 1e-9 {
			t.Fatalf("trial %d: got %+v, want hits %d mean %.4f", trial, got, hits(0), mean)
		}
	}
}

func TestFarApartNeverRejectsNeighbours(t *testing.T) {
	rng := rand.New(rand.NewPCG(8, 8))
	rejected := 0
	for range 200000 {
		la, lo := rng.Float64()*178-89, rng.Float64()*360-180
		lb, lp := clampLat(la+rng.NormFloat64()*8), wrapLon(lo+rng.NormFloat64()*20)
		km := 50 + rng.Float64()*900
		if farApart(la, lo, lb, lp, km) {
			rejected++
			if d := geo.Km(la, lo, lb, lp); d <= km {
				t.Fatalf("%.2f,%.2f and %.2f,%.2f are %.0f km apart, within %.0f", la, lo, lb, lp, d, km)
			}
		}
	}
	if rejected < 100000 {
		t.Errorf("only %d of 200000 pairs rejected cheaply", rejected)
	}
}

func TestSurpriseMatchesSciPy(t *testing.T) {
	for _, c := range []struct {
		n, k      int
		e, w, pr  float64
		p, expect float64
	}{ // scipy.stats.nbinom.sf(n-1, 0.5+k, rate/(rate+w))
		{1, 0, 100, 1, .01, 0.0033167587, 0.0033333333}, {3, 10, 100, 10, .05, 0.0798369396, 0.9545454545},
		{2, 1, 30, 3, .02, 0.0049290042, 0.0818181818}, {12, 40, 365, 30, .1, 0.0003469239, 3.2837837838},
	} {
		p, x := surprise(c.n, c.k, c.e, c.w, c.pr)
		if math.Abs(p-c.p) > 1e-9 || math.Abs(x-c.expect) > 1e-9 {
			t.Errorf("%+v: got %.10f, %.10f", c, p, x)
		}
	}
	if p, _ := surprise(0, 5, 10, 1, 1); p != 1 {
		t.Error("seeing nothing is never surprising")
	}
}

func TestCorrectionsMatchSciPy(t *testing.T) {
	got := benjaminiHochberg([]float64{.01, .04, .03, .5, .002})
	for i, want := range []float64{.025, .05, .05, .5, .01} {
		if math.Abs(got[i]-want) > 1e-9 {
			t.Errorf("q[%d] = %v, want %v", i, got[i], want)
		}
	}
	if p := binomialTail(2, 6, .05); math.Abs(p-0.0327738281) > 1e-9 {
		t.Errorf("binomial tail %v", p)
	}
}

// ---------------------------------------------------------------- synthetic worlds

type sim struct {
	rng    *rand.Rand
	events []*model.Event
	n      int
}

func (s *sim) add(k model.Kind, src string, t int64, lat, lon float64, iso string, mag float64, fill func(*model.Event)) *model.Event {
	s.n++
	feed := map[string]string{"openmeteo-air": "aqi", "swpc": "kp", "fireball": "bolide", "tsunami": "tsu"}[src]
	if feed == "" {
		feed = src
	}
	e := &model.Event{ID: fmt.Sprintf("%s:%d", feed, s.n), Src: src, Kind: k, Title: fmt.Sprintf("%s %d", k, s.n), T0: t, T1: t, Geo: true, Lat: lat, Lon: lon, ISO3: iso, Mag: mag, Level: 1, Place: "Testville", Props: map[string]any{}}
	if fill != nil {
		fill(e)
	}
	s.events = append(s.events, e)
	return e
}

func (s *sim) when() int64 { return simNow - s.rng.Int64N(year) }

func (s *sim) country() *geo.Country {
	return world.Countries[s.rng.IntN(len(world.Countries))]
}

func outageFill(e *model.Event)   { e.Unit, e.Props["corroborated"] = "IODA score", true }
func geomag(e *model.Event)       { e.Geo, e.ISO3, e.Props["sub"] = false, "", "geomag" }
func gdacsFlood(e *model.Event)   { e.Level = model.Caution }
func surgeEpisode(e *model.Event) { e.Props["surge"] = true }

// nullWorld makes a year in which nothing is related to anything, but
// everything is clustered in space and time the way real hazards are.
func nullWorld(seed uint64) *sim {
	s := &sim{rng: rand.New(rand.NewPCG(seed, 7))}
	hot := make([]*geo.Country, 12) // a few countries produce most events of every kind
	for i := range hot {
		hot[i] = s.country()
	}
	where := func() *geo.Country {
		if s.rng.Float64() < 0.7 {
			return hot[s.rng.IntN(len(hot))]
		}
		return s.country()
	}
	burst := func(k model.Kind, src string, parents int, perBurst float64, spreadDays float64, mag func() float64, fill func(*model.Event)) {
		for range parents {
			t, c := s.when(), where()
			for range 1 + int(s.rng.ExpFloat64()*perBurst) {
				at := t + int64(s.rng.NormFloat64()*spreadDays*86400)
				if at < simNow && at > simNow-year {
					s.add(k, src, at, clampLat(c.Lat+s.rng.NormFloat64()*3), wrapLon(c.Lon+s.rng.NormFloat64()*3), c.ISO3, mag(), fill)
				}
			}
		}
	}
	gr := func(min float64) func() float64 { return func() float64 { return min + s.rng.ExpFloat64()/2.3 } }
	burst(model.Quake, "usgs", 900, 1.5, 4, gr(4.5), func(e *model.Event) { e.Depth = 20 })
	burst(model.Outage, "ioda", 160, 1.5, 3, gr(1000), outageFill)
	burst(model.Flood, "gdacs", 180, 0.8, 4, gr(1), gdacsFlood)
	burst(model.Volcano, "gdacs", 60, 0.2, 10, gr(1), func(e *model.Event) { e.Level = model.Caution })
	burst(model.Fire, "firms", 200, 1.5, 6, func() float64 { return 1500 + 4000*s.rng.ExpFloat64() }, func(e *model.Event) { e.Props["MW"] = e.Mag })
	burst(model.Fire, "eonet", 200, 1.5, 6, func() float64 { return 500 + 4000*s.rng.ExpFloat64() }, nil)
	burst(model.Drought, "gdacs", 25, 0, 6, gr(1), func(e *model.Event) { e.T1 = min(simNow, e.T0+40*day) })
	burst(model.Air, "openmeteo-air", 150, 1, 5, gr(160), surgeEpisode)
	burst(model.Unrest, "gdelt", 250, 1.5, 3, func() float64 { return 5 + 4*s.rng.ExpFloat64() }, nil)
	burst(model.Object, "fireball", 45, 0, 1, gr(1), func(e *model.Event) { e.Props["sub"] = "bolide" })
	burst(model.Health, "who", 90, 0.2, 5, gr(1), nil)
	for range 90 { // storms live for days and move
		t := s.when()
		c := where()
		s.add(model.Storm, "gdacs", t, c.Lat, c.Lon, c.ISO3, 40+40*s.rng.Float64(), func(e *model.Event) {
			e.T1 = min(simNow, t+int64((2+6*s.rng.Float64())*86400))
			for h := t; h <= e.T1; h += 6 * 3600 {
				e.Track = append(e.Track, model.TrackPoint{T: h, Lat: clampLat(c.Lat + float64(h-t)/86400*2), Lon: wrapLon(c.Lon + float64(h-t)/86400*3)})
			}
		})
	}
	for range 45 {
		s.add(model.Space, "swpc", s.when(), 0, 0, "", 5+2*s.rng.Float64(), geomag)
	}
	for range 40 {
		s.add(model.Space, "flare", s.when(), 0, 0, "", 1e-4, func(e *model.Event) { e.Geo, e.ISO3, e.Props["sub"] = false, "", "flare" })
	}
	return s
}

func clampLat(v float64) float64 { return math.Max(-85, math.Min(85, v)) }
func wrapLon(v float64) float64  { return math.Mod(v+540, 360) - 180 }

func analyse(s *sim) *Analysis {
	since := map[string]int64{"eonet": simNow - year, "flare": simNow - year}
	for _, feeds := range Records {
		for _, f := range feeds {
			since[f] = simNow - year
		}
	}
	return Run(Input{Events: s.events, Since: since, Now: simNow, Geo: world})
}

// inParallel runs fn for n seeds on all cores.
func inParallel(n int, fn func(seed uint64)) {
	var wg sync.WaitGroup
	gate := make(chan struct{}, 8)
	for i := range n {
		wg.Add(1)
		gate <- struct{}{}
		go func() {
			defer func() { <-gate; wg.Done() }()
			fn(uint64(i + 1))
		}()
	}
	wg.Wait()
}

func count(a *Analysis, g Grade) (n int) {
	for _, r := range a.Relations {
		if r.Grade == g {
			n++
		}
	}
	return
}

func verdict(a *Analysis, id string) *Verdict {
	for i := range a.Verdicts {
		if a.Verdicts[i].ID == id {
			return &a.Verdicts[i]
		}
	}
	return nil
}

// ---------------------------------------------------------------- the point of it all

// TestUnrelatedWorldsStayQuiet is the test that matters most. In 400
// worlds where nothing is connected, the engine should almost never claim a
// link, even though events pile up in the same places and in bursts.
func TestUnrelatedWorldsStayQuiet(t *testing.T) {
	t.Parallel()
	const worlds = 400
	var mu sync.Mutex
	fooledPair, fooledPattern, checks, flagged, degraded := 0, 0, 0, 0, 0
	var ps []float64
	inParallel(worlds, func(seed uint64) {
		a := analyse(nullWorld(seed))
		supported := 0
		for _, v := range a.Verdicts {
			if v.Status == "supported" {
				supported++
			}
		}
		mu.Lock()
		defer mu.Unlock()
		for _, v := range a.Verdicts {
			if v.Status != "too-little-data" {
				ps = append(ps, v.P)
			}
		}
		checks += a.Audit.Tests
		flagged += count(a, Consistent)
		if count(a, Consistent) > 0 {
			fooledPair++
		}
		if supported > 0 {
			fooledPattern++
		}
		if a.Audit.Trust != "nominal" {
			degraded++
		}
	})
	t.Logf("%d worlds, %d pair checks: %d false links in %d worlds; %d worlds with a false pattern; %d declared degraded", worlds, checks, flagged, fooledPair, fooledPattern, degraded)

	if fooledPair > worlds*145/1000 { // 10% plus three standard errors
		t.Errorf("claimed a link in %d of %d unrelated worlds", fooledPair, worlds)
	}
	if fooledPattern > worlds*83/1000 { // 5% plus three standard errors
		t.Errorf("claimed a pattern in %d of %d unrelated worlds", fooledPattern, worlds)
	}
	// The pattern p-values themselves must be honest, or slightly cautious.
	slices.Sort(ps)
	rate := func(at float64) float64 {
		i, _ := slices.BinarySearch(ps, at)
		return float64(i) / float64(len(ps))
	}
	t.Logf("%d pattern tests: %.1f%% below 0.05, %.2f%% below 0.01, %.2f%% below 0.001", len(ps), rate(.05)*100, rate(.01)*100, rate(.001)*100)
	if rate(.05) > .06 || rate(.01) > .015 || rate(.001) > .003 {
		t.Errorf("pattern tests see significance too easily")
	}
	if checks < worlds*20 {
		t.Errorf("only %d checks ran, so staying quiet proves little", checks)
	}
}

// TestPlantedLinksAreFound guards the other side: an engine that never says
// anything would pass the test above.
func TestPlantedLinksAreFound(t *testing.T) {
	t.Parallel()
	const worlds = 100
	var mu sync.Mutex
	patterns, planted, found := 0, 0, 0
	inParallel(worlds, func(seed uint64) {
		s := nullWorld(seed + 1000)
		want := map[string]string{}
		for i := range 24 {
			at := simNow - year + int64(i)*15*day + s.rng.Int64N(5*day)
			if i >= 20 { // some of them recent enough to be assessed one by one
				at = simNow - int64(i-18)*2*day
			}
			c := s.country()
			q := s.add(model.Quake, "usgs", at, c.Lat, c.Lon, c.ISO3, 6.1+s.rng.Float64(), func(e *model.Event) { e.Depth = 15 })
			if s.rng.Float64() < 0.8 {
				o := s.add(model.Outage, "ioda", at+3600+s.rng.Int64N(8*3600), c.Lat, c.Lon, c.ISO3, 50000, outageFill)
				if i >= 20 {
					want[q.ID] = o.ID
				}
			}
		}
		a := analyse(s)
		hit := 0
		for _, r := range a.Relations {
			if r.Grade == Consistent && want[r.A] == r.B {
				hit++
			}
		}
		mu.Lock()
		defer mu.Unlock()
		planted += len(want)
		found += hit
		if v := verdict(a, "quake-outage"); v.Status == "supported" {
			patterns++
		}
	})
	t.Logf("pattern recognised in %d of %d worlds; %d of %d individual links found", patterns, worlds, found, planted)
	if patterns < worlds*7/10 {
		t.Errorf("missed the planted pattern in %d of %d worlds", worlds-patterns, worlds)
	}
	if found < planted*6/10 {
		t.Errorf("found only %d of %d planted links", found, planted)
	}
}

// TestHiddenDriverIsNamed plants storms that bring both floods and outages.
// Floods then line up with outages although neither matters to the other, and
// the engine must point at the storm.
func TestHiddenDriverIsNamed(t *testing.T) {
	t.Parallel()
	s := nullWorld(5)
	named, seen := 0, 0
	storms := map[string]bool{}
	for i := range 25 {
		at := simNow - year + int64(i)*14*day
		if i >= 20 {
			at = simNow - int64(i-18)*day*3/2
		}
		c := s.country()
		st := s.add(model.Storm, "gdacs", at, c.Lat, c.Lon, c.ISO3, 90, func(e *model.Event) { e.T1 = min(simNow, at+2*day) })
		storms[st.ID] = true
		s.add(model.Flood, "gdacs", at+10*3600, c.Lat+0.5, c.Lon, c.ISO3, 1, gdacsFlood)
		s.add(model.Outage, "ioda", at+20*3600, c.Lat, c.Lon, c.ISO3, 60000, outageFill)
	}
	for _, r := range analyse(s).Relations {
		if r.Rule != "flood-outage" {
			continue
		}
		for _, d := range r.Drivers {
			if storms[d] {
				named++
				break
			}
		}
		seen++
	}
	if seen < 4 || named < 4 {
		t.Errorf("named the storm behind %d of %d flood and outage pairs", named, seen)
	}
}

// TestSharedRhythmIsNotASequence gives two feeds the same busy weeks with no
// order between them. Correlation is real; "A then B" is not.
func TestSharedRhythmIsNotASequence(t *testing.T) {
	t.Parallel()
	const worlds = 100
	var mu sync.Mutex
	wrong, twoWay := 0, 0
	inParallel(worlds, func(seed uint64) {
		s := nullWorld(seed + 2000)
		for range 40 {
			centre, c := s.when(), s.country()
			for range 4 {
				if at := centre + int64(s.rng.NormFloat64()*2*86400); at < simNow {
					s.add(model.Unrest, "gdelt", at, c.Lat, c.Lon, c.ISO3, 12, nil)
				}
				if at := centre + int64(s.rng.NormFloat64()*2*86400); at < simNow {
					s.add(model.Outage, "ioda", at, c.Lat, c.Lon, c.ISO3, 9000, outageFill)
				}
			}
		}
		v := verdict(analyse(s), "unrest-outage")
		mu.Lock()
		defer mu.Unlock()
		switch v.Status {
		case "supported":
			wrong++
		case "two-way":
			twoWay++
		}
	})
	t.Logf("called it two-way in %d of %d worlds, a sequence in %d", twoWay, worlds, wrong)
	if wrong > worlds/10 {
		t.Errorf("mistook a shared rhythm for a sequence in %d of %d worlds", wrong, worlds)
	}
	if twoWay < worlds*7/10 {
		t.Errorf("noticed the shared rhythm in only %d of %d worlds", twoWay, worlds)
	}
}

// TestNewFeedsAreNotOutbreaks starts a feed halfway through the record. Its
// first day must not look like a wave of new events.
func TestNewFeedsAreNotOutbreaks(t *testing.T) {
	t.Parallel()
	s := nullWorld(21)
	for i := range 60 { // a monitor switched on three days ago reports what it finds
		c := s.country()
		s.add(model.Quake, "usgs", simNow-4*day-int64(i)*600, c.Lat, c.Lon, c.ISO3, 6.4, nil)
		s.add(model.Volcano, "gvp", simNow-3*day, c.Lat, c.Lon, c.ISO3, 1, nil)
		s.add(model.Volcano, "gdacs", simNow-3*day, c.Lat, c.Lon, c.ISO3, 1, func(e *model.Event) { e.Props["onset"] = "unknown" })
	}
	for _, r := range analyse(s).Relations {
		if r.Rule == "quake-volcano" && r.Grade == Consistent && r.Lag < 2*day {
			t.Fatalf("mistook a new monitor for new eruptions: %s", r.Statement)
		}
	}
}

// TestEverydayEventsExplainNothing puts daily violence in one country and a
// single rare outage after it. Some report always precedes the outage, so no
// link may be drawn. This is what live data got wrong first.
func TestEverydayEventsExplainNothing(t *testing.T) {
	t.Parallel()
	s := nullWorld(31)
	for h := int64(0); h < 60*24; h += 5 {
		s.add(model.Unrest, "gdelt", simNow-h*3600, 39.9, -75.1, "TTT", 9, nil)
	}
	for i := range int64(3) {
		s.add(model.Outage, "ioda", simNow-(3+4*i)*day, 38, -97, "TTT", 40000, outageFill)
	}
	n := 0
	for _, r := range analyse(s).Relations {
		if r.Rule == "unrest-outage" && r.T > simNow-12*day && r.Grade == Consistent {
			t.Fatalf("read meaning into everyday events: %v", r.For)
		}
		if r.Rule == "unrest-outage" && r.Grade == Chance {
			n++
		}
	}
	if n == 0 {
		t.Error("the overlap was not even considered")
	}
}

// TestRiggedControlsBreakTrust fakes an impossible link and checks that the
// engine reacts by doubting itself.
func TestRiggedControlsBreakTrust(t *testing.T) {
	t.Parallel()
	s := &sim{rng: rand.New(rand.NewPCG(9, 9))}
	for i := range 40 {
		at := simNow - year + int64(i)*8*day + s.rng.Int64N(4*day)
		s.add(model.Space, "swpc", at, 0, 0, "", 6, geomag)
		s.add(model.Quake, "usgs", at+5*3600, 10, 100, "THA", 6.5, func(e *model.Event) { e.Depth = 10 })
		s.add(model.Flood, "gdacs", at+9*3600, 15, 100, "THA", 1, gdacsFlood)
		s.add(model.Volcano, "gdacs", at+6*3600, -8, 115, "IDN", 1, nil)
	}
	a := analyse(s)
	if a.Audit.Trust != "degraded" || a.Audit.Limit >= baseLimit || a.Audit.ControlsFired < 2 {
		t.Errorf("%+v", a.Audit)
	}
}

func TestPlaceboIsCalibrated(t *testing.T) {
	t.Parallel()
	a := analyse(nullWorld(77))
	if a.Audit.PlaceboTests < 2000 || a.Audit.PlaceboRate > 0.07 {
		t.Errorf("%d placebo tests, %.1f%% flagged at the 5%% level", a.Audit.PlaceboTests, a.Audit.PlaceboRate*100)
	}
	if a.Audit.Curve[20] != 1 || !slices.IsSorted(a.Audit.Curve[:]) {
		t.Errorf("curve %v", a.Audit.Curve)
	}
}

// TestLittleToTell: on a first launch the engine runs before most feeds have
// answered. The page counts on lists, so none may be missing.
func TestLittleToTell(t *testing.T) {
	for name, ev := range map[string][]*model.Event{
		"nothing":   nil,
		"one event": {{ID: "usgs:a", Src: "usgs", Kind: model.Quake, Title: "M 6.1", T0: simNow - day, T1: simNow - day, Geo: true, Lat: 38, Lon: 142, Mag: 6.1}},
		"a year":    nullWorld(3).events,
	} {
		b, err := json.Marshal(analyse(&sim{events: ev}))
		if err != nil {
			t.Fatal(err)
		}
		if i := strings.Index(string(b), "null"); i >= 0 {
			t.Errorf("%s: a missing list near %s", name, b[max(0, i-60):i+4])
		}
	}
}

func TestAnswersAreReproducible(t *testing.T) {
	t.Parallel()
	a, b := analyse(nullWorld(3)), analyse(nullWorld(3))
	if len(a.Relations) != len(b.Relations) {
		t.Fatal("different number of links")
	}
	for i := range a.Relations {
		if a.Relations[i].ID != b.Relations[i].ID || a.Relations[i].Q != b.Relations[i].Q {
			t.Fatalf("link %d differs", i)
		}
	}
	for i := range a.Verdicts {
		if a.Verdicts[i].P != b.Verdicts[i].P {
			t.Fatalf("verdict %s differs", a.Verdicts[i].ID)
		}
	}
}

// ---------------------------------------------------------------- stated links, sequences, coverage

func TestStatedLinks(t *testing.T) {
	s := &sim{rng: rand.New(rand.NewPCG(1, 1))}
	q := s.add(model.Quake, "usgs", simNow-7200, 17.3, 146.2, "MNP", 5.6, nil)
	s.add(model.Quake, "usgs", simNow-7300, -20, -70, "CHL", 6.5, nil) // elsewhere, bigger
	tsu := s.add(model.Tsunami, "tsunami", simNow-6500, 17.34, 146.1, "MNP", 0, func(e *model.Event) { e.Props["qlat"], e.Props["qlon"] = 17.34, 146.1 })
	shock := s.add(model.Space, "donki", simNow-2*day, 0, 0, "", 0, func(e *model.Event) { e.Geo, e.Props["sub"] = false, "ips" })
	st := s.add(model.Space, "donki", simNow-day, 0, 0, "", 5.67, func(e *model.Event) { geomag(e); e.Props["linked"] = []any{shock.ID, "donki:gone"} })
	got := map[string]string{}
	for _, r := range analyse(s).Relations {
		if r.Grade == Stated {
			got[r.A] = r.B
		}
	}
	if len(got) != 2 || got[q.ID] != tsu.ID || got[shock.ID] != st.ID {
		t.Errorf("stated links %v", got)
	}
}

func TestAftershocksShareOneSequence(t *testing.T) {
	s := &sim{rng: rand.New(rand.NewPCG(1, 1))}
	m := s.add(model.Quake, "usgs", simNow-3*day, 38, 142, "JPN", 7, nil)
	s.add(model.Quake, "usgs", simNow-2*day, 38.1, 142.1, "JPN", 6, nil)
	s.add(model.Quake, "usgs", simNow-day, 38.2, 142, "JPN", 5, nil)   // must attach to the mainshock, not the M 6
	s.add(model.Quake, "usgs", simNow-day, 45, 150, "RUS", 5.2, nil)   // far away
	s.add(model.Quake, "usgs", simNow-4*day, 38, 142, "JPN", 5.1, nil) // came before
	a := analyse(s)
	n := 0
	for _, r := range a.Relations {
		if r.Grade == Sequence {
			n++
			if r.A != m.ID {
				t.Errorf("%s attached to %s", r.B, r.A)
			}
		}
	}
	if n != 2 {
		t.Errorf("%d aftershocks, want 2", n)
	}
	if len(a.Situations) != 1 || a.Situations[0].Title != m.Title || len(a.Situations[0].Events) != 3 {
		t.Errorf("situations %+v", a.Situations)
	}
}

// TestLateAftershockIsNoSituation: a small quake months after a big one is
// grouped with it for the statistics, but nothing is "under way" there.
func TestLateAftershockIsNoSituation(t *testing.T) {
	s := &sim{rng: rand.New(rand.NewPCG(1, 1))}
	s.add(model.Quake, "usgs", simNow-200*day, 38, 142, "JPN", 7, nil)
	s.add(model.Quake, "usgs", simNow-day, 38.1, 142.1, "JPN", 5, nil)
	a := analyse(s)
	if len(a.Situations) != 0 {
		t.Errorf("situations %+v", a.Situations)
	}
	for _, r := range a.Relations {
		if r.Grade == Sequence {
			if len(r.Against) != 2 || !strings.Contains(r.Against[0], "199 days") {
				t.Errorf("no doubt about a late aftershock: %q", r.Against)
			}
			return
		}
	}
	t.Error("the aftershock was not grouped at all")
}

// TestShortageIsExplained: a question that cannot be answered yet has to name
// what is really missing.
func TestShortageIsExplained(t *testing.T) {
	const d = 86400
	for want, v := range map[string]Verdict{
		"for 6.0 days. The test needs 9":                      {Anchors: 22, Days: 6, window: 3 * d},
		"No event of the second kind in the 34 days":          {Anchors: 22, Days: 34, window: 3 * d, absent: true},
		"No finished case in the 34 days":                     {Days: 34, window: 3 * d},
		"Only 1 finished case in the 34 days":                 {Anchors: 1, Days: 34, window: 3 * d},
		"Only 3 finished cases in the 34 days":                {Anchors: 3, Days: 34, window: 3 * d},
		"11 finished cases, but the window is 57 days long, ": {Anchors: 11, Days: 364, window: 57 * d},
	} {
		v.Status = "too-little-data"
		if got := (&engine{}).verdictText(&v); !strings.Contains(got, want) {
			t.Errorf("%q does not say %q", got, want)
		} else if err := CheckLanguage(got); err != nil {
			t.Error(err)
		}
	}
}

func TestCoverageMatchesTheRightEvent(t *testing.T) {
	s := &sim{rng: rand.New(rand.NewPCG(1, 1))}
	q := s.add(model.Quake, "usgs", simNow-5*3600, -0.8, 119.9, "IDN", 6.2, nil)
	s.add(model.Quake, "usgs", simNow-6*3600, -8.5, 115, "IDN", 4.6, nil)
	news := func(title, iso string, lat, lon float64, specific bool) *model.Event {
		return s.add(model.News, "news", simNow-3600, lat, lon, iso, 0, func(e *model.Event) {
			e.Title, e.Props["outlet"], e.Props["places"] = title, "BBC", []geo.Mention{{ISO3: iso, Specific: specific}}
		})
	}
	hit := news("Magnitude 6.2 quake strikes Indonesia's Sulawesi", "IDN", -1.4, 121.4, true)
	news("Magnitude 7.8 quake strikes Indonesia", "IDN", -2, 118, false) // no such event on record
	news("Political earthquake in France", "FRA", 46, 2, false)
	news("President visits Indonesia", "IDN", -2, 118, false)
	var got []Relation
	for _, r := range analyse(s).Relations {
		if r.Grade == Coverage {
			got = append(got, r)
		}
	}
	if len(got) != 1 || got[0].A != q.ID || got[0].B != hit.ID {
		t.Errorf("coverage %+v", got)
	}
}

func TestDownwindEvidence(t *testing.T) {
	fire := &model.Event{ID: "f", Kind: model.Fire, Geo: true, Lat: 0, Lon: 100, T0: simNow, T1: simNow}
	east := &model.Event{ID: "e", Kind: model.Air, Geo: true, Lat: 0, Lon: 102, T0: simNow, T1: simNow, Place: "Eastville"}
	en := &engine{Input: Input{WindAt: simNow, Wind: func(_, _ float64) (float64, float64) { return 5, 90 }}}
	if _, toward, ok := en.downwind(fire, east); !ok || !toward {
		t.Error("a city to the east is downwind of a westerly")
	}
	en.Wind = func(_, _ float64) (float64, float64) { return 5, 270 }
	if _, toward, ok := en.downwind(fire, east); !ok || toward {
		t.Error("an easterly blows smoke away from it")
	}
	en.Wind = func(_, _ float64) (float64, float64) { return 0.5, 90 }
	if _, _, ok := en.downwind(fire, east); ok {
		t.Error("calm air says nothing")
	}
}

// ---------------------------------------------------------------- wording

func TestLanguageGuard(t *testing.T) {
	for _, bad := range []string{
		"The earthquake caused the outage.", "The outage was due to the storm.", "Flooding triggered a blackout.", "Smoke from the fire led to poor air.",
		"The quake knocked out the internet.", "Air quality fell because of the fire.", "This resulted in 12 outages.", "Heavy rain is responsible for the flood.",
		"The flood was driven by the cyclone.", "This does not matter. The storm caused it.",
	} {
		if CheckLanguage(bad) == nil {
			t.Errorf("let through: %s", bad)
		}
	}
	for _, good := range []string{
		"Began 3 hours later, 40 km away.", "This does not show that one caused the other.", "NASA wrote \"the storm was caused by a shock\".",
		"Two sources report the same earthquake.", "No accepted mechanism.", "Overlaps like this are common here.",
	} {
		if err := CheckLanguage(good); err != nil {
			t.Errorf("rejected %q: %v", good, err)
		}
	}
}

// TestNothingPublishedClaimsCausation runs every sentence the engine can
// produce, in every state, through the guard.
func TestNothingPublishedClaimsCausation(t *testing.T) {
	check := func(where, s string) {
		if err := CheckLanguage(s); err != nil {
			t.Errorf("%s: %v in %q", where, err, s)
		}
	}
	for _, h := range Hypotheses {
		check(h.ID, h.Name)
		check(h.ID, h.Mechanism)
	}
	en := &engine{}
	for _, st := range []string{"supported", "two-way", "not-seen", "clean", "false-alarm", "too-little-data"} {
		check(st, en.verdictText(&Verdict{Status: st, Hits: 3, Anchors: 9, Expected: 1.2, Days: 100}))
	}
	seen := map[Grade]bool{}
	for seed := uint64(1); seed <= 3; seed++ {
		s := nullWorld(seed)
		at := simNow - 2*day
		s.add(model.Quake, "usgs", at, -1, 120, "IDN", 7.1, func(e *model.Event) { e.Depth = 10 })
		s.add(model.Outage, "ioda", at+3600, -2, 118, "IDN", 90000, nil)
		a := analyse(s)
		check("audit", a.Audit.Note)
		for _, r := range a.Relations {
			seen[r.Grade] = true
			check(r.ID, r.Statement)
			for _, l := range append(append([]string{}, r.For...), r.Against...) {
				check(r.ID, l)
			}
			if r.Grade != Coverage && len(r.Against) == 0 {
				t.Errorf("%s gives no reason for doubt", r.ID)
			}
		}
	}
	if !seen[Chance] || !seen[Sequence] {
		t.Errorf("grades exercised: %v", seen)
	}
}
