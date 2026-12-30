package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"gios/internal/geo"
	"gios/internal/model"
)

const riyadh = 108410

// The air of Riyadh as the model and the airport had it on 30 December 2026.
func TestAirportsAgainstTheModel(t *testing.T) {
	now := captured.Unix()
	city := geo.City{ID: riyadh, Lat: 24.69, Lon: 46.72}
	reports := func(sees float64, age int64) *Airports {
		silent := 9.7
		return &Airports{ID: []string{"OEXX", "OERK", "OEDF"}, Lat: []float64{24.7, 24.958, 26.47}, Lon: []float64{46.71, 46.699, 49.8},
			At: []int64{now - 4*3600, now - age, now}, Vis: []*float64{&silent, &sees, nil}}
	}
	old := &Doubt{At: now - 5*86400, ID: "OEXX", Far: 1, Sees: 8, Most: 3}
	stale := &Doubt{At: now - 31*86400}
	for _, c := range []struct {
		name            string
		a               *Airports
		old             *Doubt
		fine, all, dust float64
		want            string
	}{
		{"dust that the airport does not see", reports(9.7, 900), nil, 307.5, 2531.9, 4472, "OERK, 30 km away, sees 9.7 and not 2.4"},
		{"dust that it does see", reports(1.5, 900), old, 307.5, 2531.9, 4472, "none"},
		{"sight that would just fit", reports(4.6, 900), old, 307.5, 2531.9, 4472, "none"},
		{"smog that the airport does not see", reports(9.7, 900), nil, 420, 440, 5, "OERK, 30 km away, sees 9.7 and not 3.1"},
		{"air too clean to be tested", reports(9.7, 900), old, 96.5, 530.9, 797, "OEXX, 1 km away, sees 8 and not 3"},
		{"no fresh report", reports(9.7, 4*3600), old, 307.5, 2531.9, 4472, "OEXX, 1 km away, sees 8 and not 3"},
		{"no reports at all", &Airports{}, nil, 307.5, 2531.9, 4472, "none"},
		{"nobody has said so for a month", &Airports{}, stale, 307.5, 2531.9, 4472, "none"},
	} {
		got := "none"
		if d := c.a.judge(city, c.old, &c.fine, &c.all, &c.dust, now); d != nil {
			got = fmt.Sprintf("%s, %v km away, sees %v and not %v", d.ID, d.Far, d.Sees, d.Most)
		}
		if got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	if d := reports(9.7, 900).judge(city, old, nil, nil, nil, now); d != old {
		t.Error("a model that says nothing changes the doubt")
	}
}

// TestDustThatNobodySees: the doubt goes with the city and with its spells of
// bad air, outlasts a silent airport and ends when an airport sees the dust.
func TestDustThatNobodySees(t *testing.T) {
	clock := captured.Truncate(time.Hour).Add(10 * time.Minute)
	env, m := weatherRoom(t, &clock)
	m.dust = 2500
	var past []model.Sample
	for _, c := range env.Geo.Cities() {
		for h := clock.Truncate(time.Hour).Add(-60 * time.Hour); h.Before(clock); h = h.Add(time.Hour) {
			v := 50.0
			if c.ID == riyadh && clock.Sub(h) < 20*time.Hour {
				v = 2000
			}
			past = append(past, model.Sample{Series: fmt.Sprintf("aqi.%d", c.ID), T: h.Unix(), V: v})
		}
	}
	if err := env.Store.PutSamples(past); err != nil {
		t.Fatal(err)
	}
	airport := func(sees float64) {
		b, _ := json.Marshal(&Airports{ID: []string{"OERK"}, Lat: []float64{24.958}, Lon: []float64{46.699}, At: []int64{clock.Unix() - 600}, Vis: []*float64{&sees}})
		if err := env.Store.SetKV("blob:metar", clock.Unix(), append([]byte("application/json; form=1\n"), b...)); err != nil {
			t.Fatal(err)
		}
	}
	look := newCityAir()
	visit := func(what string, sure bool) {
		t.Helper()
		r, err := look(context.Background(), env)
		if err != nil {
			t.Fatal(what, err)
		}
		n := 0
		for _, c := range latestCities(env) {
			if c.Doubt != nil {
				if n++; c.ID != riyadh {
					t.Errorf("%s: doubt about city %d", what, c.ID)
				}
			}
		}
		if len(r.Events) != 1 || r.Events[0].Props["city"] != riyadh || (r.Events[0].Props["sees"] == nil) != sure || r.Events[0].Props["surge"] != sure || (n == 0) != sure {
			t.Errorf("%s: %d doubts, %d spells, %+v", what, n, len(r.Events), r.Events[0].Props)
		}
	}
	// Just after a start nobody has said yet whether the model is right.
	start := func() *Result {
		t.Helper()
		look = newCityAir()
		r, err := look(context.Background(), env)
		if err != nil || len(r.Events) != 0 || r.Retry != 10*time.Minute || r.Note == "" {
			t.Fatalf("just after a start: %d spells, again in %v, %q, %v", len(r.Events), r.Retry, r.Note, err)
		}
		return r
	}
	r := start()
	if c := latestCities(env)[riyadh]; c.AQI != nil || c.PM25 != nil {
		t.Errorf("air that nobody has judged is shown: %+v", c)
	}
	clock = clock.Add(r.Retry)
	visit("no airport for ten minutes", true)
	airport(9.7)
	visit("the airport sees far", false)
	clock = clock.Add(5 * time.Hour)
	visit("the airport is silent", false)
	look = newCityAir()
	visit("a start with the doubt on record", false)
	airport(1.2)
	visit("the airport sees the dust", true)

	// The look that follows the first reports asks for nothing again, and the
	// record it completes reaches as far back as the look before it did.
	clock = clock.Add(5 * time.Hour)
	r = start()
	asked := m.present
	airport(9.7)
	visit("the first reports after a start", false)
	if m.present != asked {
		t.Errorf("asked for %d cities again", m.present-asked)
	}
	clock = clock.Add(5 * time.Hour)
	airport(1.2)
	visit("the dust is there", true)
	clock = clock.Add(5 * time.Hour)
	r = start()
	airport(1.2)
	if again, err := look(context.Background(), env); err != nil || again.Retry != 0 || r.Reach < 5*time.Hour || again.Reach != r.Reach {
		t.Errorf("a look back of %v is followed by one of %v, %v", r.Reach, again.Reach, err)
	}
}

// TestFirstReportsHaveTheAirJudged: the feed of the airports calls for the air
// when it was silent before, and not each time.
func TestFirstReportsHaveTheAirJudged(t *testing.T) {
	clock := christmas().Now()
	env, _ := weatherRoom(t, &clock)
	hurry(t, "aviationweather.gov")
	code := 500
	env.HTTP.HTTP.Transport = web(func(string) (int, string) { return code, string(fixture(t, "metar.csv")) })
	if r, err := fetchReports(context.Background(), env); err == nil {
		t.Errorf("a broken answer passes: %+v", r)
	}
	code = 200
	for _, want := range []string{"openmeteo-air", ""} {
		r, err := fetchReports(context.Background(), env)
		if err != nil {
			t.Fatal(err)
		}
		if r.Then != want {
			t.Errorf("calls for %q, want %q", r.Then, want)
		}
		if err := env.Store.SetKV("blob:metar", clock.Unix(), append([]byte("application/json; form=1\n"), r.Blobs["metar"].Data...)); err != nil {
			t.Fatal(err)
		}
	}
}
