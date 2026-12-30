package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"gios/internal/geo"
	"gios/internal/hub"
	"gios/internal/model"
	"gios/internal/radio"
	"gios/internal/report"
	"gios/internal/sources"
	"gios/internal/store"
)

// newServer has no network client at all: any test that made GIOS call out
// would crash instead of quietly passing.
func newServer(t *testing.T) (*Server, http.Handler) {
	t.Helper()
	g, err := geo.Load()
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "gios.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	env := &sources.Env{Geo: g, Store: st, Now: time.Now}
	h := hub.New(env, t.Logf)
	s := &Server{Hub: h, Env: env, Desk: report.NewDesk(h, env, t.TempDir(), t.Logf), Cache: t.TempDir(), Log: t.Logf, Quit: func() {},
		Radio: radio.New(env, nil), DB: "missing.db", UI: fstest.MapFS{"index.html": {Data: []byte("<title>GIOS</title>")}, "assets/a.js": {Data: []byte("1")}}}
	return s, s.Handler()
}

func ask(h http.Handler, method, host, path string, headers ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://"+host+path, nil)
	for i := 0; i+1 < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestWatchAnotherCountry(t *testing.T) {
	s, h := newServer(t)
	post := func(body string, headers ...string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "http://127.0.0.1/api/watch", strings.NewReader(body))
		for i := 0; i+1 < len(headers); i += 2 {
			r.Header.Set(headers[i], headers[i+1])
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := post(`["MYS"]`); w.Code != 403 || len(s.Env.Geo.Added()) != 0 {
		t.Errorf("another website could change the list: %d", w.Code)
	}
	for _, wrong := range []string{`["XXX"]`, `["ATA"]`, `"MYS"`, `{`, ``} {
		if w := post(wrong, "X-GIOS", "1"); w.Code != 400 || !strings.Contains(w.Body.String(), "error") {
			t.Errorf("%s: %d %s", wrong, w.Code, w.Body)
		}
	}
	if w := post(`["MYS","SGP"]`, "X-GIOS", "1"); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var b struct {
		Theatres []struct {
			ISO3   string
			Added  bool
			Cities []struct{ Name string }
		}
	}
	if err := json.Unmarshal(ask(h, "GET", "127.0.0.1", "/api/boot").Body.Bytes(), &b); err != nil {
		t.Fatal(err)
	}
	if n := len(b.Theatres); n != 25 || b.Theatres[22].Added || !b.Theatres[23].Added || b.Theatres[23].Cities[0].Name != "Kuala Lumpur" {
		t.Errorf("%d countries: %+v", n, b.Theatres[max(0, n-3):])
	}
	var c struct {
		ISO3  string
		Towns int
		First []struct{ Name, TZ string }
	}
	if err := json.Unmarshal(ask(h, "GET", "127.0.0.1", "/api/country/THA").Body.Bytes(), &c); err != nil || c.ISO3 != "THA" || c.Towns != 12 || len(c.First) != 1 || c.First[0].TZ != "Asia/Bangkok" {
		t.Errorf("Thailand: %+v %v", c, err)
	}
	if w := ask(h, "GET", "127.0.0.1", "/api/country/ATA"); w.Code != 200 || !strings.Contains(w.Body.String(), `"towns":0,"first":[]`) {
		t.Errorf("Antarctica, where nobody lives: %d", w.Code)
	}
}

// TestAnEmptyRecordIsAList: on a first launch the window may ask before any
// feed has answered. A null instead of a list would leave it at the start page.
func TestAnEmptyRecordIsAList(t *testing.T) {
	_, h := newServer(t)
	for path, lists := range map[string][]string{"/api/snapshot": {"events"}, "/api/reports": {"days"}, "/api/boot": {"theatres", "kinds", "outlets"}, "/api/series?names=kp": {"kp"}} {
		w := ask(h, "GET", "127.0.0.1:4600", path)
		var got map[string]json.RawMessage
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != 200 {
			t.Fatalf("%s: %d %v", path, w.Code, err)
		}
		for _, l := range lists {
			if !strings.HasPrefix(string(got[l]), "[") {
				t.Errorf("%s: %s is %.20s, want a list", path, l, got[l])
			}
		}
	}
}

func TestOtherWebsitesAreKeptOut(t *testing.T) {
	s, h := newServer(t)
	stopped := 0
	s.Quit = func() { stopped++ }
	for _, c := range []struct {
		why, method, host, path string
		headers                 []string
		want                    int
	}{
		{"own window", "GET", "127.0.0.1:4600", "/api/reports", []string{"Sec-Fetch-Site", "same-origin"}, 200},
		{"typed address", "GET", "localhost:4600", "/", []string{"Sec-Fetch-Site", "none"}, 200},
		{"a hostile name pointing here", "GET", "evil.example:4600", "/api/reports", nil, 403},
		{"another site's script", "GET", "127.0.0.1:4600", "/api/snapshot", []string{"Sec-Fetch-Site", "cross-site"}, 403},
		{"another local program's page", "GET", "127.0.0.1:4600", "/api/snapshot", []string{"Sec-Fetch-Site", "same-site"}, 403},
		{"a form on another site", "POST", "127.0.0.1:4600", "/api/report", []string{"Sec-Fetch-Site", "cross-site", "X-GIOS", "1"}, 403},
		{"a post without the header", "POST", "127.0.0.1:4600", "/api/report", nil, 403},
		{"own request for a report", "POST", "127.0.0.1:4600", "/api/report", []string{"X-GIOS", "1"}, 200},
		{"deleting", "DELETE", "127.0.0.1:4600", "/api/report", []string{"X-GIOS", "1"}, 405},
		{"another site stopping the program", "POST", "127.0.0.1:4600", "/api/quit", []string{"Sec-Fetch-Site", "cross-site"}, 403},
		{"stopping it without the header", "POST", "127.0.0.1:4600", "/api/quit", nil, 403},
		{"stopping it with a link", "GET", "127.0.0.1:4600", "/api/quit", []string{"X-GIOS", "1"}, 404},
		{"a newer GIOS taking over", "POST", "127.0.0.1:4600", "/api/quit", []string{"X-GIOS", "1"}, 204},
	} {
		if w := ask(h, c.method, c.host, c.path, c.headers...); w.Code != c.want {
			t.Errorf("%s: got %d, want %d", c.why, w.Code, c.want)
		}
	}
	if stopped != 1 {
		t.Errorf("the program was stopped %d times, want once", stopped)
	}
	w := ask(h, "GET", "127.0.0.1:4600", "/")
	csp := w.Header().Get("Content-Security-Policy")
	for _, must := range []string{"default-src 'self'", "script-src 'self';", "connect-src 'self'", "frame-ancestors 'none'"} {
		if !strings.Contains(csp, must) {
			t.Errorf("the page policy lacks %q", must)
		}
	}
	if w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Error("content sniffing is allowed")
	}
}

func TestBadAddressesNeverLeaveTheComputer(t *testing.T) {
	_, h := newServer(t)
	for _, p := range []string{
		"/api/tile/truecolor/2026-12-24/99/0/0", "/api/tile/truecolor/yesterday/3/0/0", "/api/tile/nope/2026-12-24/3/0/0", "/api/tile/truecolor/2026-12-24/3/-1/0", "/api/tile/truecolor/2026-12-24/3/0/999",
		"/api/tile/truecolor/..%2f..%2fx/3/0/0", "/api/map/15/0/0", "/api/map/3/8/0", "/api/map/3/0/-1", "/api/map/x/0/0", "/api/city/0/traffic", "/api/city/abc/forecast", "/api/country/XXX", "/api/blob/passwords", "/api/event?id=none",
	} {
		if w := ask(h, "GET", "127.0.0.1", p); w.Code != 404 {
			t.Errorf("%s: got %d, want 404", p, w.Code)
		}
	}
	for _, p := range []string{"/../go.mod", "/assets/../../store.go", "/%2e%2e/go.mod", "/assets", "/.env"} {
		if w := ask(h, "GET", "127.0.0.1", p); w.Code == 200 && !strings.Contains(w.Body.String(), "<title>GIOS") {
			t.Errorf("%s served %q", p, w.Body.String())
		}
	}
	// The Society page wants three series of every country on the list.
	for n, want := range map[int]int{3 * (len(geo.Theatres) + geo.Spare): 200, maxSeries: 200, maxSeries + 1: 400} {
		if w := ask(h, "GET", "127.0.0.1", "/api/series?names="+strings.Repeat("a,", n-1)+"b"); w.Code != want {
			t.Errorf("%d series: got %d", n, w.Code)
		}
	}
}

func TestTileComesFromDiskWhileFresh(t *testing.T) {
	s, h := newServer(t)
	file := filepath.Join(s.Cache, "streets", "3", "4_2")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("tile"), 0o644); err != nil {
		t.Fatal(err)
	}
	if w := ask(h, "GET", "127.0.0.1", "/api/map/3/4/2"); w.Code != 200 || w.Body.String() != "tile" {
		t.Errorf("got %d %q", w.Code, w.Body.String())
	}
}

func TestTrimCacheDropsTheOldest(t *testing.T) {
	dir := t.TempDir()
	for i, n := range []string{"old", "middle", "new"} {
		p := filepath.Join(dir, n)
		if err := os.WriteFile(p, make([]byte, 1000), 0o644); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(time.Duration(i-3) * time.Hour)
		_ = os.Chtimes(p, at, at)
	}
	if n := TrimCache(dir, 2100); n != 1000 {
		t.Errorf("freed %d bytes", n)
	}
	if _, err := os.Stat(filepath.Join(dir, "old")); err == nil {
		t.Error("the oldest tile survived")
	}
}

func TestThinningKeepsSpikes(t *testing.T) {
	p := make([]store.Point, 10000)
	for i := range p {
		p[i] = store.Point{T: int64(i), V: 1}
	}
	p[7777].V, p[1234].V = 99, -5
	out := thin(p, 100)
	if len(out) > 110 {
		t.Fatalf("%d points", len(out))
	}
	hi, lo := 0.0, 0.0
	for i, x := range out {
		hi, lo = max(hi, x[1]), min(lo, x[1])
		if i > 0 && x[0] <= out[i-1][0] {
			t.Fatal("points out of order")
		}
	}
	if hi != 99 || lo != -5 {
		t.Errorf("extremes became %v and %v", lo, hi)
	}
}

func TestBootDescribesTheCountries(t *testing.T) {
	_, h := newServer(t)
	var b struct {
		App      string
		Theatres []struct {
			ISO3       string
			Added, G20 bool
			Cities     []struct{ Name string }
		}
		Kinds []struct{ Kind, Code string }
	}
	if err := json.Unmarshal(ask(h, "GET", "127.0.0.1", "/api/boot").Body.Bytes(), &b); err != nil {
		t.Fatal(err)
	}
	if b.App != "gios" || len(b.Theatres) != 23 || len(b.Kinds) != len(model.Kinds) {
		t.Errorf("app %q, %d countries, %d kinds", b.App, len(b.Theatres), len(b.Kinds))
	}
	twenty := 0
	for _, x := range b.Theatres {
		if x.G20 {
			twenty++
		}
		if x.Added || x.G20 == slices.Contains([]string{"PAK", "NGA", "BGD", "ETH"}, x.ISO3) {
			t.Errorf("%s: added %v, of the G20 %v", x.ISO3, x.Added, x.G20)
		}
		if len(x.Cities) != 12 {
			t.Errorf("%s has %d cities", x.ISO3, len(x.Cities))
		}
	}
	if twenty != 19 {
		t.Errorf("%d countries of the G20", twenty)
	}
}

func TestIdenticalRequestsShareOneAnswer(t *testing.T) {
	var f flight
	calls, gate := 0, make(chan struct{})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	done := make(chan string, 5)
	for range 5 {
		go func() {
			b, _ := f.do("x", func() ([]byte, error) { calls++; <-gate; return []byte("same"), nil })
			done <- string(b)
		}()
	}
	time.Sleep(50 * time.Millisecond)
	close(gate)
	for range 5 {
		select {
		case b := <-done:
			if b != "same" {
				t.Errorf("got %q", b)
			}
		case <-ctx.Done():
			t.Fatal("stuck")
		}
	}
	if calls != 1 {
		t.Errorf("%d requests went out", calls)
	}
}

// TestLookupsRefuseNonsense: the server has no network client, so a request
// that got past the checks would crash the test.
func TestLookupsRefuseNonsense(t *testing.T) {
	_, h := newServer(t)
	for _, path := range []string{"/api/guide/XXX", "/api/guide/..%2F", "/api/quake/x%2F..", "/api/quake/US7000&a=b", "/api/quake/us7000u727/map", "/api/taf/wiii", "/api/taf/WIII%26ids", "/api/gauge/..%2F",
		"/api/epic/nothing", "/api/camera/..%2Fx/1", "/api/camera/akutan-n/0", "/api/radar/..%2F/1/0/0", "/api/radar/82649ad67e0c/9/0/0", "/api/radio/in/XXX", "/api/radio/play/https:%2F%2Fevil.example", "/api/radio/part/abc/p.ts", "/api/tile/rain/2026-12-25/1/0/0"} {
		if w := ask(h, "GET", "127.0.0.1:4600", path); w.Code < 400 {
			t.Errorf("%s answered %d", path, w.Code)
		}
	}
}

func TestStandingAnswers(t *testing.T) {
	_, h := newServer(t)
	for path, want := range map[string]string{"/api/log": "[", "/api/safety": `{"checked"`, "/api/radio": `[{"id"`, "/api/about": `{`} {
		w := ask(h, "GET", "127.0.0.1:4600", path)
		if w.Code != 200 || !json.Valid(w.Body.Bytes()) || !strings.HasPrefix(w.Body.String(), want) {
			t.Errorf("%s answered %d %.80s", path, w.Code, w.Body.String())
		}
	}
	// The About page may end up in a screenshot or a bug report.
	if b := ask(h, "GET", "127.0.0.1:4600", "/api/about").Body.String(); strings.Contains(b, "\\\\") || strings.Contains(strings.ToLower(b), "users") || !strings.Contains(b, Version) {
		t.Errorf("about says %s", b)
	}
	// Stations are named by host only; the page never learns a stream's address.
	if b := ask(h, "GET", "127.0.0.1:4600", "/api/radio").Body.String(); strings.Contains(b, ".m3u8") || strings.Contains(b, `"url"`) {
		t.Error("stream addresses left the program")
	}
}

// TestFailuresAreToldInPlainWords: the window shows these texts to people, who
// can do nothing with the address of a host or the name of a system call.
func TestFailuresAreToldInPlainWords(t *testing.T) {
	refused := &url.Error{Op: "Get", URL: "https://example.org/rest?date=1", Err: &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connectex: refused")}}
	busy := errors.New("opendata.adsb.fi has asked GIOS to pause until 27 Dec 08:00 UTC")
	for _, c := range []struct {
		err  error
		want string
	}{
		{refused, "The service cannot be reached right now."},
		{&url.Error{Op: "Get", URL: "https://example.org", Err: context.DeadlineExceeded}, "The service took too long to answer."},
		{fmt.Errorf("reading: %w", os.ErrDeadlineExceeded), "The service took too long to answer."},
		{busy, busy.Error()},
	} {
		if got := plain(c.err).Error(); got != c.want {
			t.Errorf("%v is told as %q", c.err, got)
		}
	}
}

func TestAnswersAreForgottenInTime(t *testing.T) {
	s := &Server{}
	s.remember("planes over there", []byte("old"), -time.Second)
	s.remember("planes here", []byte("new"), time.Minute)
	s.remember("a board", []byte("new"), time.Minute)
	n := 0
	s.memo.Range(func(k, _ any) bool {
		if n++; k == "planes over there" {
			t.Error("an answer whose time is over still takes up memory")
		}
		return true
	})
	if n != 2 {
		t.Errorf("%d answers are kept, want 2", n)
	}
}
