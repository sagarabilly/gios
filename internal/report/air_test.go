package report

import (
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
