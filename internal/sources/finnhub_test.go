package sources

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gios/internal/config"
	"gios/internal/egress"
)

type answers func(*http.Request) (int, string)

func (f answers) RoundTrip(r *http.Request) (*http.Response, error) {
	code, body := f(r)
	return &http.Response{StatusCode: code, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

func TestFinnhubTakesOverAndGivesBack(t *testing.T) {
	rule := egress.Allow["finnhub.io"]
	quick := rule
	quick.Gap = 0
	egress.Allow["finnhub.io"] = quick
	defer func() { egress.Allow["finnhub.io"] = rule }()

	const key = "0123456789abcdef0123"
	now := time.Date(2026, 12, 28, 16, 0, 0, 0, time.UTC)
	env := &Env{HTTP: egress.New(), Now: func() time.Time { return now }}
	var err error
	if env.Config, err = config.Open(filepath.Join(t.TempDir(), "gios.cfg")); err != nil {
		t.Fatal(err)
	}
	asked, code, traded := 0, 200, now.Unix()
	env.HTTP.HTTP.Transport = answers(func(r *http.Request) (int, string) {
		asked++
		if r.Header.Get("X-Finnhub-Token") != key || strings.Contains(r.URL.String(), key) {
			t.Errorf("the key belongs in the header alone: %s", r.URL)
		}
		switch r.URL.Query().Get("symbol") {
		case "SPY":
			return code, fmt.Sprintf(`{"c":740.5,"d":1.5,"dp":0.2,"h":742,"l":738,"o":739,"pc":739,"t":%d}`, traded)
		case "NVDA": // the letters of somebody else
			return code, fmt.Sprintf(`{"c":12.5,"d":0,"dp":0,"h":13,"l":12,"o":12,"pc":12,"t":%d}`, traded)
		case "SPCX", "SKHY", "GOLD", "BTC":
			t.Errorf("asked for %s, which is no US share", r.URL)
		}
		return code, `{"c":0,"d":null,"dp":null,"h":0,"l":0,"o":0,"pc":0,"t":0}`
	})

	b := newBoard()
	token := func(id string, bid float64) {
		t.Helper()
		if err := b.krakenMessage(fmt.Appendf(nil, `{"channel":"ticker","data":[{"symbol":"%sx/USD","bid":%f,"ask":%f,"last":%f,"change_pct":1}]}`, id, bid, bid+0.01, bid), env); err != nil {
			t.Fatal(err)
		}
	}
	token("SPY", 738)
	token("NVDA", 141)
	if err := env.Config.SetKey("finnhub", key); err != nil {
		t.Fatal(err)
	}
	if _, err := b.fetchFinnhub(context.Background(), env); err != nil {
		t.Fatal(err)
	}
	token("SPY", 700)
	token("NVDA", 142)
	if q := b.q["SPY"]; q.Price != 740.5 || q.Src != "Finnhub" || *q.Day != 0.2 || q.Live || q.Shut {
		t.Errorf("a token took the place of the share: %+v", q)
	}
	if q := b.q["NVDA"]; q.Src != "Kraken" || q.Price < 142 {
		t.Errorf("another company's price was taken: %+v", q)
	}

	// Switched off, the token is good enough again at once.
	_ = env.Config.Use("finnhub", false)
	token("SPY", 739)
	if q := b.q["SPY"]; q.Src != "Kraken" || !q.Live {
		t.Errorf("%+v", q)
	}
	_ = env.Config.Use("finnhub", true)

	code = 401
	if _, err := b.fetchFinnhub(context.Background(), env); err == nil || !strings.Contains(err.Error(), "does not accept") || strings.Contains(err.Error(), key) {
		t.Errorf("a wrong key gave %v", err)
	}
}

func TestFinnhubAsksOnceWhileClosed(t *testing.T) {
	now := int64(1_798_000_000)
	b := newBoard()
	day := 0.2
	x := finnhubQuote{Now: 740, Day: &day, At: now - 7200}
	env := &Env{Now: func() time.Time { return time.Unix(now, 0) }}
	if b.still("SPY", x, now) {
		t.Error("nothing is known yet")
	}
	if !b.takeFinnhub(env, "SPY", x) || !b.takeFinnhub(env, "AAPL", x) || !b.q["SPY"].Shut {
		t.Fatalf("%+v", b.q["SPY"])
	}
	now += 1000
	if !b.still("SPY", x, now) || b.real["AAPL"] != now {
		t.Error("the last prices of the day are not kept")
	}
	x.At = now - 5
	if b.still("SPY", x, now) {
		t.Error("the exchange has opened, and nobody noticed")
	}
}
