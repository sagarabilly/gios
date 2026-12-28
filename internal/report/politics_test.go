package report

import (
	"context"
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

func TestGovernmentsInTheReport(t *testing.T) {
	const now = int64(1798149600) // 24 December 2026
	world, err := geo.Load()
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "gios.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for name, body := range map[string]string{
		"leaders":   `{"NPL":{"gov":[{"name":"New Person","role":"Prime Minister","since":"2026-12-20"}]},"USA":{"gov":[{"name":"Old Hand","role":"President","since":"2025-01-20"}]},"FRA":{"gov":[{"name":"Unknown Day","role":"Prime Minister"}]},"TON":{"state":[{"name":"Both","role":"King","since":"2026-12-19"}],"gov":[{"name":"Both","role":"King","since":"2026-12-19"}]}}`,
		"elections": `[{"iso3":"DMA","chamber":"House of Assembly","day":"2026-12-19","seats":21,"by":[{"p":"Labour","n":16}]},{"iso3":"FJI","chamber":"Parliament","day":"2026-12-18"},{"iso3":"IDN","chamber":"House of Representatives","day":"2024-02-14","seats":580,"by":[{"p":"X","n":110}]}]`,
	} {
		if err := st.SetKV("blob:"+name, now, []byte(hub.Label(name, "application/json")+"\n"+body)); err != nil {
			t.Fatal(err)
		}
	}
	tell := func(last int64) string {
		env := &sources.Env{HTTP: egress.New(), Geo: world, Store: st, Now: func() time.Time { return time.Unix(now, 0) }}
		h := hub.New(env, t.Logf)
		if err := h.Load(context.Background()); err != nil {
			t.Fatal(err)
		}
		p := &pack{h: h, env: env, now: now, from: now - 86400, n: map[string]int{}, feeds: []hub.Health{{ID: "leaders", State: "ok", Every: 43200, Last: last}, {ID: "elections", State: "ok", Every: 86400, Last: last}}}
		p.governments()
		var s []string
		for _, f := range p.facts {
			s = append(s, f.Text)
		}
		return strings.Join(s, "\n")
	}
	want := `New Person took office in Nepal on 20 December as prime minister.
Both took office in Tonga on 19 December as king.
The House of Assembly of Dominica was elected on 19 December. The most seats went to Labour, with 16 of 21.
The Parliament of Fiji was elected on 18 December. The IPU has not published the result yet.`
	if got := tell(now - 60); got != want {
		t.Errorf("got:\n%s", got)
	}
	if got := tell(now - 60*86400); got != "" {
		t.Errorf("told from a feed silent for two months: %s", got)
	}
}
