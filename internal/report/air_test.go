package report

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gios/internal/egress"
	"gios/internal/geo"
	"gios/internal/hub"
	"gios/internal/sources"
	"gios/internal/store"
)

// A city whose airport contradicts the model is named as such and counted
// nowhere else, and no index goes past the end of its scale.
func TestAirOfTheCities(t *testing.T) {
	world, err := geo.Load()
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "gios.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Date(2026, 12, 30, 22, 0, 0, 0, time.UTC)
	env := &sources.Env{HTTP: egress.New(), Geo: world, Store: st, Now: func() time.Time { return now }}
	aqi := func(v float64) *float64 { return &v }
	told := func(cities ...*sources.CityNow) string {
		p := &pack{h: hub.New(env, t.Logf), env: env, now: now.Unix(), from: now.Unix() - 86400, n: map[string]int{}}
		p.air(cities)
		var all []string
		for _, f := range p.facts {
			all = append(all, f.Text)
		}
		if err := checkFacts(p.facts); err != nil {
			t.Error(err)
		}
		return strings.Join(all, "\n")
	}
	riyadh := &sources.CityNow{ID: 108410, AQI: aqi(2397), Doubt: &sources.Doubt{ID: "OERK", Far: 29, Sees: 9.7, Most: 2.4}}
	got := told(&sources.CityNow{ID: 1642911, AQI: aqi(80)}, riyadh, &sources.CityNow{ID: 1816670, AQI: aqi(307)}, &sources.CityNow{ID: 2322911, AQI: aqi(974)})
	if want := `2 of the 3 monitored cities are above the unhealthy air threshold (US AQI 150).
The air of Riyadh, Saudi Arabia is not counted: the model has it thick with dust or smoke, but an airport nearby sees too far for that.
At the time of writing, the highest modelled US AQI values are in Sokoto, Nigeria (over 500) and Beijing, China (307).`; got != want {
		t.Errorf("got\n%s", got)
	}
	if got := told(riyadh); got != "" {
		t.Errorf("said about no city: %s", got)
	}
}

// The cities are told of twice, first by their air and then by their
// temperature. One whose air is in doubt is missing from the first list only.
func TestADoubtfulCityStaysOnTheList(t *testing.T) {
	const now = int64(1798668000)
	world, err := geo.Load()
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "gios.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	v := func(v float64) *float64 { return &v }
	list, err := json.Marshal([]*sources.CityNow{
		{ID: 1642911, AQI: v(80), Temp: v(30), Norm: v(29)}, {ID: 108410, AQI: v(2397), Temp: v(31), Norm: v(18.6), Doubt: &sources.Doubt{ID: "OERK", Far: 29, Sees: 9.7, Most: 2.4}}, {ID: 1816670, AQI: v(160), Temp: v(-4), Norm: v(-3)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetKV("blob:cities", now, []byte(hub.Label("cities", "application/json")+"\n"+string(list))); err != nil {
		t.Fatal(err)
	}
	env := &sources.Env{HTTP: egress.New(), Geo: world, Store: st, Now: func() time.Time { return time.Unix(now, 0) }}
	h := hub.New(env, t.Logf)
	if err := h.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	p := &pack{h: h, env: env, now: now, from: now - 86400, n: map[string]int{}}
	for _, id := range []string{"openmeteo", "openmeteo-air"} {
		p.feeds = append(p.feeds, hub.Health{ID: id, Name: id, Every: 7200, State: "ok", Last: now - 60})
	}
	p.fires(context.Background())
	said := ""
	for _, f := range p.facts {
		said += f.Text + "\n"
	}
	for _, want := range []string{"1 of the 2 monitored cities is above", "The air of Riyadh, Saudi Arabia is not counted", "The largest temperature departure is in Riyadh, Saudi Arabia, 12°C warmer"} {
		if !strings.Contains(said, want) {
			t.Errorf("not said: %s\n%s", want, said)
		}
	}
}

// A slip in the writing costs the report, not the program, and the page says so.
func TestTheDeskSurvivesASlip(t *testing.T) {
	world, err := geo.Load()
	if err != nil {
		t.Fatal(err)
	}
	env := &sources.Env{HTTP: egress.New(), Geo: world, Now: time.Now}
	h, logged := hub.New(env, t.Logf), ""
	d := NewDesk(h, env, t.TempDir(), func(format string, args ...any) { logged += format })
	env.Now = func() time.Time { panic("no clock") }
	if d.write(context.Background(), false) {
		t.Error("a report without a clock")
	}
	if s := d.Status(); s.Busy || !strings.Contains(s.Err, "an error in GIOS itself: no clock, in air_test.go line ") || !strings.HasPrefix(logged, "no report was written") {
		t.Errorf("%+v, logged %q", s, logged)
	}
}
