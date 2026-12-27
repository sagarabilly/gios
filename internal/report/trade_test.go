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

// TestTradeInTheReport: prices, ships and services are told from fresh data
// only, and in words that claim no cause.
func TestTradeInTheReport(t *testing.T) {
	const now = int64(1798149600) // 24 December 2026, 22:00 UTC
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
		"straits":     `{"t0":1797000000,"t1":1797724800,"of":[{"id":"chokepoint6","name":"Strait of Hormuz","usual":89,"n":[90,3,4,4,3,4,4,4]},{"id":"chokepoint9","name":"Kerch Strait","usual":29,"n":[1,1,1,1,1,1,1]},{"id":"chokepoint5","name":"Malacca Strait","usual":196,"n":[213,213,213,213,213,213,213]}]}`,
		"disruptions": `[{"id":1,"name":"HORMUZ-26","text":"due to something","from":1772323200,"to":0,"ports":["chokepoint6"]},{"id":2,"name":"OVER","from":1772323200,"to":1772409600,"ports":["chokepoint5"]}]`,
		"quotes":      `[{"id":"SPY","name":"S&P 500","group":"index","p":738.65,"d":0.09,"t":1798149500},{"id":"QQQ","name":"Nasdaq 100","group":"index","p":678.1,"d":-1.26,"t":1798149500},{"id":"EWJ","name":"Japan","group":"index","p":90,"d":7,"thin":true,"t":1798149500},{"id":"GOLD","name":"Gold","group":"material","p":3643.2,"d":0.01,"t":1798149500},{"id":"BRENT","name":"Oil","group":"material","p":88.25,"d":-2.04,"t":1798149500},{"id":"BTC","name":"Bitcoin","group":"coin","p":49253.5,"d":-1.41,"t":1798000000}]`,
		"policy":      `{"JPN":{"rate":1.5,"was":1.25,"since":1797811200},"AUT":{"rate":1.75,"was":2,"since":1797811200},"DEU":{"rate":1.75,"was":2,"since":1797811200},"USA":{"rate":4,"was":3.75,"since":1796860800}}`,
		"fx":          `{"NGA":{"code":"NGN","name":"Nigerian Naira","rate":1600,"day":1500},"JPN":{"code":"JPY","name":"Yen","rate":161,"day":160.9}}`,
		"services":    `[{"id":"a","name":"Cloud A","state":"major","text":"Partial System Outage"},{"id":"b","name":"Cloud B","state":"ok"},{"id":"c","name":"Cloud C","state":"ok"},{"id":"d","name":"Cloud D","state":"silent"}]`,
		"flights":     `{"t":1798149000,"hex":["a","b","c"]}`,
	} {
		if err := st.SetKV("blob:"+name, now, []byte(hub.Label(name, "application/json")+"\n"+body)); err != nil {
			t.Fatal(err)
		}
	}
	env := &sources.Env{HTTP: egress.New(), Geo: world, Store: st, Now: func() time.Time { return time.Unix(now, 0) }}
	h := hub.New(env, t.Logf)
	if err := h.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	told := func(age int64) (all []string, facts []Fact) {
		p := &pack{h: h, env: env, now: now, from: now - 86400, n: map[string]int{}}
		for _, id := range []string{"straits", "disruptions", "policy", "fx", "services", "opensky"} {
			p.feeds = append(p.feeds, hub.Health{ID: id, Name: id, Every: 600, State: "ok", Last: now - age})
		}
		p.trade()
		for _, f := range p.facts {
			all = append(all, f.Text)
		}
		return all, p.facts
	}
	got, facts := told(60)
	want := []string{
		"On average 3.7 ships a day passed the Strait of Hormuz in the week to 20 December, against 89 usually.",
		"Fewer than half of the usual ships also passed the Kerch Strait (1.0 a day, usually 29).",
		"IMF PortWatch lists disruptions of sea trade that last: the Strait of Hormuz since 1 March 2026.",
		"Share funds within 24 hours, by the price of their tokens: S&P 500 up 0.1% and Nasdaq 100 down 1.3%.",
		"Goods and coins within 24 hours: an ounce of gold unchanged at $3,643 and a barrel of Brent oil down 2.0% at $88.25.",
		"Central banks that changed their interest rate in the past week: the euro area from 2% to 1.75%, Japan from 1.25% to 1.5%.",
		"Of 2 currencies the Nigerian Naira moved most within a day: down 6.2% against the US dollar.",
		"3 aircraft were in the air within reach of a receiver at 21:50 UTC.",
		"Online services that report trouble of their own: Cloud A (\"Partial System Outage\"). 2 others report that all is well.",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s", strings.Join(got, "\n"))
	}
	if err := checkFacts(facts); err != nil {
		t.Errorf("the evidence claims a cause: %v", err)
	}
	if got, _ := told(30 * 86400); len(got) != 2 { // prices carry their own time
		t.Errorf("said on the word of silent feeds: %q", got)
	}
}
