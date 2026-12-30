package fusion

import (
	"os"
	"testing"
	"time"

	"gios/internal/geo"
	"gios/internal/model"
	"gios/internal/sources"
)

const t0 = int64(1_798_136_000)

var world = func() *geo.DB {
	g, err := geo.Load()
	if err != nil {
		panic(err)
	}
	return g
}()

func quake(src string, dt int64, lat, lon, mag float64) *event {
	return &event{ID: src + ":" + itoa(t0+dt), Src: src, Kind: model.Quake, T0: t0 + dt, T1: t0 + dt, Geo: true, Lat: lat, Lon: lon, Mag: mag, Title: src, URL: "https://" + src + ".example/"}
}

func TestOneEarthquakeFourAgencies(t *testing.T) {
	in := []*event{
		quake("jma", 31, 38.3, 142.4, 6.4), quake("emsc", 3, 38.2, 142.6, 6.2), quake("bmkg", -4, 38.4, 142.3, 6.3), quake("usgs", 0, 38.25, 142.45, 6.2),
		quake("usgs", 95, 38.3, 142.5, 5.9),   // an aftershock a minute and a half later
		quake("emsc", 97, 38.31, 142.52, 5.8), // and EMSC's view of that aftershock
		quake("emsc", 1, -20, -70, 6.2),       // same moment, other side of the world
	}
	out := Merge(model.Quake, in)
	if len(out) != 3 {
		t.Fatalf("%d events, want 3", len(out))
	}
	for _, e := range out {
		if e.T0 == t0 && e.Src == "usgs" {
			a := e.Props["agencies"].([]Agency)
			if len(e.Reports) != 4 || len(a) != 4 || a[0].Src != "usgs" || a[3].DT != 31 {
				t.Errorf("reports %v agencies %+v", e.Reports, a)
			}
		}
	}
	if in[3].Reports != nil || in[3].Props != nil {
		t.Error("the input was modified")
	}
}

// Real feeds captured minutes apart must agree with each other.
func TestRealFeedsAgree(t *testing.T) {
	env := &sources.Env{Geo: world, Now: func() time.Time { return time.Date(2026, 12, 24, 18, 30, 0, 0, time.UTC) }}
	var all []*event
	for name, parse := range map[string]func([]byte, *sources.Env) (*sources.Result, error){
		"usgs.json": sources.ParseUSGS, "emsc.json": sources.ParseEMSC, "bmkg_m5.json": sources.ParseBMKG, "bmkg_felt.json": sources.ParseBMKG, "jma.json": sources.ParseJMA,
	} {
		b, err := os.ReadFile("../sources/testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		r, err := parse(b, env)
		if err != nil {
			t.Fatal(err)
		}
		seen := map[string]bool{}
		for _, e := range all {
			seen[e.ID] = true
		}
		for _, e := range r.Events {
			if !seen[e.ID] {
				all = append(all, e)
			}
		}
	}
	out := Merge(model.Quake, all)
	n, merged, total := map[string]int{}, 0, 0
	for _, e := range out {
		total += len(e.Reports)
		if len(e.Reports) > 1 {
			merged++
		}
		srcs := map[string]bool{}
		for _, r := range e.Reports {
			s := r[:4]
			if srcs[s] {
				t.Errorf("%s holds two reports from %s", e.ID, s)
			}
			srcs[s] = true
			n[s]++
		}
	}
	t.Logf("%d reports became %d earthquakes, %d of them seen by more than one agency", len(all), len(out), merged)
	if total != len(all) || merged != 4 { // the four quakes that appear in more than one capture
		t.Errorf("%d of %d reports kept, %d merged", total, len(all), merged)
	}
	// Any strong quake both networks list should have become one entry.
	for i, a := range out {
		for _, b := range out[i+1:] {
			if a.Mag >= 4.8 && b.Mag >= 4.8 && apart(a, b) < 40 && km(a, b) < 120 {
				t.Errorf("left separate: %s M%.1f and %s M%.1f, %d s and %.0f km apart", a.ID, a.Mag, b.ID, b.Mag, apart(a, b), km(a, b))
			}
		}
	}
}

func TestStormNames(t *testing.T) {
	for title, want := range map[string]string{
		"Tropical Cyclone ZITA-26": "zita", "Tropical Cyclone 08P": "", "Super Typhoon Ragasa": "ragasa", "Tropical Storm Twenty-One-26": "", "Hurricane Melissa": "melissa",
		"Tropical Cyclone ONE-26": "", "Major hurricane Milton": "milton", "Tropical Depression Ten-E": "",
	} {
		if got := StormName(title); got != want {
			t.Errorf("%q is %q, want %q", title, got, want)
		}
	}
}

func TestStormsMergeByTrackAndName(t *testing.T) {
	gd := &event{ID: "gdacs:TC1", Src: "gdacs", Kind: model.Storm, Title: "Tropical Cyclone ZITA-26", T0: t0, T1: t0 + 2*day, Open: true, Geo: true, Lat: -14.6, Lon: -149, Mag: 65}
	eo := &event{ID: "eonet:1", Src: "eonet", Kind: model.Storm, Title: "Tropical Cyclone 08P", T0: t0, T1: t0 + 2*day, Geo: true, Lat: -14.6, Lon: -149, Mag: 60,
		Track: []model.TrackPoint{{T: t0, Lat: -12, Lon: -155}, {T: t0 + 2*day, Lat: -14.6, Lon: -149}}}
	near := &event{ID: "eonet:2", Src: "eonet", Kind: model.Storm, Title: "Tropical Cyclone Alvaro", T0: t0, T1: t0 + 2*day, Geo: true, Lat: -14.9, Lon: -149.3}
	out := Merge(model.Storm, []*event{gd, near, eo})
	if len(out) != 2 {
		t.Fatalf("%d storms, want 2", len(out))
	}
	for _, e := range out {
		if e.Src == "gdacs" && (len(e.Reports) != 2 || len(e.Track) != 2 || e.Title != "Tropical Cyclone ZITA-26") {
			t.Errorf("%+v", e)
		}
	}
}

func TestVolcanoFireFloodSpace(t *testing.T) {
	v := Merge(model.Volcano, []*event{
		{ID: "gvp:1", Src: "gvp", Geo: true, Lat: 1.7, Lon: 127.9, T0: t0, T1: t0 + 7*day, Props: map[string]any{"volcano": "dukono"}},
		{ID: "eonet:1", Src: "eonet", Geo: true, Lat: 1.69, Lon: 127.88, T0: t0 + 3*day, T1: t0 + 3*day, Title: "Dukono Volcano, Indonesia"},
		{ID: "gvp:2", Src: "gvp", Geo: true, Lat: 1.49, Lon: 127.63, T0: t0, T1: t0 + 7*day, Props: map[string]any{"volcano": "ibu"}},
	})
	if len(v) != 2 {
		t.Errorf("%d volcanoes, want 2", len(v))
	}
	f := Merge(model.Fire, []*event{
		{ID: "firms:1", Src: "firms", Geo: true, Lat: 10, Lon: 10, T0: t0, T1: t0 + day, Mag: 900, Unit: "MW"},
		{ID: "gdacs:1", Src: "gdacs", Geo: true, Lat: 10.1, Lon: 10.1, T0: t0 - day, T1: t0, Mag: 12000, Unit: "ha"},
	})
	if len(f) != 1 || f[0].Props["MW"] != 900.0 || f[0].Props["ha"] != 12000.0 || f[0].T0 != t0-day {
		t.Errorf("fire %+v", f[0])
	}
	s := Merge(model.Space, []*event{
		{ID: "kp:1", Src: "swpc", T0: t0, T1: t0 + 9*3600, Mag: 5.7, Props: map[string]any{"sub": "geomag"}},
		{ID: "donki:g", Src: "donki", T0: t0 + 3*3600, T1: t0 + 6*3600, Mag: 6, Props: map[string]any{"sub": "geomag", "linked": []string{"donki:x"}}},
		{ID: "donki:x", Src: "donki", T0: t0, T1: t0, Props: map[string]any{"sub": "ips"}},
	})
	if len(s) != 2 {
		t.Errorf("%d space events, want 2", len(s))
	}
	for _, e := range s {
		if e.Props["sub"] == "geomag" && e.Props["linked"] == nil {
			t.Error("lost NASA's stated link")
		}
	}
}

func TestTsunamiBulletinsSupersede(t *testing.T) {
	b := func(dt int64, cat string) *event {
		return &event{ID: "tsu:" + itoa(t0+dt), Src: "tsunami", Kind: model.Tsunami, Geo: true, Lat: 38, Lon: 142, T0: t0 + dt, T1: t0 + dt + 3600, Title: cat, Props: map[string]any{"category": cat}}
	}
	grade := func(l ...*event) *event {
		e := Merge(model.Tsunami, l)[0]
		Grade(e, world)
		return e
	}
	if e := grade(b(0, "Information"), b(600, "Warning")); e.Level != model.Warning || e.Title != "Warning" || e.T0 != t0 {
		t.Errorf("rising threat: %+v", e)
	}
	if e := grade(b(0, "Warning"), b(7200, "Information")); e.Level != model.Caution {
		t.Errorf("after the all-clear: %v %s", e.Level, e.Why)
	}
}

func TestContinue(t *testing.T) {
	old := &event{ID: "gvp:9", T0: t0, T1: t0 + 7*day, Props: map[string]any{"onset": "unknown"}}
	keep, past := Continue(old, &event{ID: "gvp:9", T0: t0 + 7*day, T1: t0 + 14*day, Props: map[string]any{}})
	if past != nil || keep.T0 != t0 || keep.Props["onset"] != "unknown" {
		t.Errorf("an unbroken spell should be one event: %+v", keep)
	}
	keep, past = Continue(old, &event{ID: "gvp:9", T0: t0 + 90*day, T1: t0 + 97*day})
	if past == nil || past.ID == "gvp:9" || keep.T0 != t0+90*day {
		t.Errorf("a new spell should be a new event: %+v, %+v", keep, past)
	}
}

func TestGrades(t *testing.T) {
	jkt := [2]float64{-6.6, 106.6}
	for _, c := range []struct {
		name string
		e    event
		want model.Level
	}{
		{"great quake", event{Kind: model.Quake, Mag: 7.4, Depth: 20, Lat: 10, Lon: -140}, model.Warning},
		{"great but very deep", event{Kind: model.Quake, Mag: 7.1, Depth: 600, Lat: -20, Lon: -178}, model.Caution},
		{"moderate, under a city", event{Kind: model.Quake, Mag: 5.6, Depth: 10, Lat: jkt[0], Lon: jkt[1]}, model.Caution},
		{"moderate, mid-ocean", event{Kind: model.Quake, Mag: 5.6, Depth: 10, Lat: 10, Lon: -140}, model.Advisory},
		{"small, mid-ocean", event{Kind: model.Quake, Mag: 3.1, Depth: 10, Lat: 10, Lon: -140}, model.Info},
		{"PAGER outranks size", event{Kind: model.Quake, Mag: 5.7, Depth: 10, Lat: 35, Lon: 45, Props: map[string]any{"pager": "red"}}, model.Warning},
		{"software-coded news stays an advisory", event{Kind: model.Unrest, Mag: 90, Props: map[string]any{"type": "Armed violence"}}, model.Advisory},
		{"chronic smog", event{Kind: model.Air, Mag: 410, Props: map[string]any{"surge": false}}, model.Caution},
		{"sudden smog", event{Kind: model.Air, Mag: 410, Props: map[string]any{"surge": true}}, model.Warning},
		{"drought", event{Kind: model.Drought, Props: map[string]any{"alert": "red"}}, model.Caution},
		{"widespread warning, from JSON", event{Kind: model.Weather, Props: map[string]any{"capSeverity": 3.0, "areas": 40.0}}, model.Caution},
		{"blackout on two signals", event{Kind: model.Outage, Mag: 64, T1: 10800, Props: map[string]any{"corroborated": true}}, model.Warning},
		{"blackout on one signal", event{Kind: model.Outage, Mag: 64, T1: 10800, Props: map[string]any{"corroborated": false}}, model.Caution},
		{"shallow outage", event{Kind: model.Outage, Mag: 14, T1: 10800, Props: map[string]any{"corroborated": true}}, model.Advisory},
		{"weeks-long drop", event{Kind: model.Outage, Mag: 90, T1: 21 * 86400, Props: map[string]any{"corroborated": true}}, model.Advisory},
		{"G4", event{Kind: model.Space, Mag: 8, Props: map[string]any{"sub": "geomag"}}, model.Warning},
	} {
		Grade(&c.e, world)
		if c.e.Level != c.want {
			t.Errorf("%s: %v (%s), want %v", c.name, c.e.Level, c.e.Why, c.want)
		}
		if c.e.Level > model.Info && c.e.Why == "" {
			t.Errorf("%s has no reason", c.name)
		}
	}
}

// TestSpellsAreJudgedByToday: a storm or smog that has eased must not keep
// alarming with last week's figure, but its peak is still told.
func TestSpellsAreJudgedByToday(t *testing.T) {
	for _, c := range []struct {
		name        string
		e           event
		want, worst model.Level
		says        string
	}{
		{"storm past its peak", event{Kind: model.Storm, Mag: 131, Now: 45}, model.Advisory, model.Warning, "Winds of 45 kt, storm strength. Peaked at 131 kt"},
		{"storm at its peak", event{Kind: model.Storm, Mag: 100, Now: 100}, model.Warning, model.Warning, "Winds of 100 kt, category 3 or stronger"},
		{"storm of unknown strength now", event{Kind: model.Storm, Mag: 100}, model.Warning, model.Warning, "Winds up to 100 kt, category 3 or stronger"},
		{"smog easing", event{Kind: model.Air, Mag: 653, Now: 233, Props: map[string]any{"surge": true, "norm": 120.0}}, model.Caution, model.Warning, "Very unhealthy, and well above normal here. Peaked at 500+"},
		{"smog back to its usual level", event{Kind: model.Air, Mag: 480, Now: 233, Props: map[string]any{"surge": true, "norm": 200.0}}, model.Advisory, model.Warning, "Very unhealthy, though not unusual here. Peaked at 480"},
		{"smog at its worst today", event{Kind: model.Air, Mag: 404, Now: 404, Props: map[string]any{"surge": true, "norm": 210.0}}, model.Warning, model.Warning, "Hazardous, and well above normal here"},
		{"weeks of smog, twice as bad today", event{Kind: model.Air, Mag: 528, Now: 471, T1: 31 * 86400, Props: map[string]any{"surge": true, "norm": 228.0}}, model.Warning, model.Caution, "Hazardous, and well above normal here. Peaked at 500+"},
		{"smog in a city without a record", event{Kind: model.Air, Mag: 310, Now: 310, Props: map[string]any{"surge": false}}, model.Caution, model.Caution, "Hazardous"},
		{"dust that no airport sees", event{Kind: model.Air, Mag: 2700, Now: 2397, Props: map[string]any{"surge": false, "norm": 1549.0, "airport": "OERK", "sees": 9.7, "far": 29.0}}, model.Advisory, model.Advisory, "Doubtful. An airport 29 km away sees 10 km or more, too far for air as bad as the model says"},
		{"smog lifting", event{Kind: model.Air, Mag: 190, Now: 120, Props: map[string]any{"surge": true, "norm": 90.0}}, model.Advisory, model.Advisory, "Easing. Peaked at 190"},
	} {
		c.e.Open = true
		Grade(&c.e, world)
		worst, _ := AtWorst(&c.e)
		if c.e.Level != c.want || c.e.Why != c.says || worst != c.worst {
			t.Errorf("%s: %v %q, at worst %v", c.name, c.e.Level, c.e.Why, worst)
		}
	}
}

func TestPresentWinds(t *testing.T) {
	track := func(end int64, w ...float64) (l []model.TrackPoint) {
		for i, v := range w {
			l = append(l, model.TrackPoint{T: end - int64(len(w)-1-i)*6*3600, Wind: v})
		}
		return l
	}
	end := t0 + 5*day
	storm := func(src string, mag float64, tr []model.TrackPoint) *event {
		return &event{ID: src, Src: src, Kind: model.Storm, T0: t0, T1: end, Open: true, Mag: mag, Track: tr}
	}
	for name, c := range map[string]struct {
		l    []*event
		want float64
	}{
		"weakening, both agree on the peak":        {[]*event{storm("gdacs", 65, nil), storm("eonet", 65, track(end-12*3600, 50, 65, 60, 55))}, 55},
		"another agency has seen stronger winds":   {[]*event{storm("gdacs", 120, nil), storm("eonet", 90, track(end-12*3600, 60, 75, 90))}, 0},
		"the hurricane centre's word is final":     {[]*event{storm("nhc", 80, track(end, 80)), storm("gdacs", 120, nil)}, 80},
		"the last fix is two days old":             {[]*event{storm("gdacs", 65, nil), storm("eonet", 65, track(end-2*day, 65, 60))}, 0},
		"no agency gives the wind along the track": {[]*event{storm("gdacs", 65, nil)}, 0},
	} {
		if got := winds(c.l); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
	over := storm("eonet", 65, track(end, 65, 30))
	over.Now, over.Open = 30, false
	if e := Merge(model.Storm, []*event{over})[0]; e.Now != 0 {
		t.Error("a storm that is over has no present wind")
	}
}

func BenchmarkMergeQuakes(b *testing.B) {
	var l []*event
	for i := range int64(9000) {
		l = append(l, quake("usgs", i*3500, float64(i%160)-80, float64(i*7%360)-180, 5), quake("emsc", i*3500+3, float64(i%160)-80, float64(i*7%360)-180, 5.1))
	}
	for b.Loop() {
		Merge(model.Quake, l)
	}
}
