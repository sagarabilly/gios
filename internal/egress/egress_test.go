package egress

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestOnlyVettedEncryptedHosts(t *testing.T) {
	for raw, ok := range map[string]bool{
		"https://earthquake.usgs.gov/x":               true,
		"wss://www.seismicportal.eu/standing_order":   true,
		"http://earthquake.usgs.gov/x":                false, // unencrypted
		"https://usgs.gov.evil.example/x":             false,
		"https://evil.example/?u=earthquake.usgs.gov": false,
		"https://earthquake.usgs.gov:8443/x":          false, // unexpected port
		"https://user:pw@earthquake.usgs.gov/x":       false, // credentials in the URL
		"https://127.0.0.1/x":                         false,
		"file:///etc/passwd":                          false,
	} {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if got := Check(u) == nil; got != ok {
			t.Errorf("%s allowed=%v, want %v", raw, got, ok)
		}
	}
}

func TestPrivateAddressesAreRefused(t *testing.T) {
	for addr, ok := range map[string]bool{
		"8.8.8.8:443": true, "[2607:f8b0::1]:443": true, "127.0.0.1:443": false, "10.0.0.5:443": false, "192.168.1.1:443": false,
		"172.16.4.4:443": false, "169.254.169.254:80": false, "[::1]:443": false, "[fe80::1]:443": false, "0.0.0.0:443": false,
	} {
		if got := publicOnly("tcp", addr, nil) == nil; got != ok {
			t.Errorf("%s allowed=%v, want %v", addr, got, ok)
		}
	}
}

func TestRedirectsStayOnTheAllowlist(t *testing.T) {
	c := New()
	to := func(s string) *http.Request {
		r, _ := http.NewRequest(http.MethodGet, s, nil)
		return r
	}
	if err := c.HTTP.CheckRedirect(to("https://evil.example/"), nil); !errors.Is(err, ErrBlocked) {
		t.Errorf("redirect off the list: %v", err)
	}
	if err := c.HTTP.CheckRedirect(to("https://www.gdacs.org/x"), nil); err != nil {
		t.Errorf("redirect within the list: %v", err)
	}
}

type fakeNet struct {
	calls int
	seen  http.Header
	code  int
	after string
}

func (f *fakeNet) RoundTrip(r *http.Request) (*http.Response, error) {
	f.calls++
	f.seen = r.Header
	if f.code != 0 {
		return &http.Response{StatusCode: f.code, Body: http.NoBody, Header: http.Header{"Retry-After": {f.after}}, Request: r}, nil
	}
	return &http.Response{StatusCode: 200, Body: http.NoBody, Header: http.Header{"Etag": {`"v1"`}}, Request: r}, nil
}

func TestBudgetStopsSpending(t *testing.T) {
	c := New()
	f := &fakeNet{}
	c.HTTP.Transport = f
	q := Req{URL: "https://opensky-network.org/api/states/all", Cost: 200}
	ctx, stop := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer stop()
	if _, err := c.Get(ctx, q); err != nil {
		t.Fatal(err)
	}
	c.Get(ctx, q) // spends the rest of the 400, then times out waiting its turn
	_, err := c.Get(context.Background(), q)
	var p *Pause
	if !errors.Is(err, ErrBudget) || !errors.As(err, &p) || time.Until(p.Until) > 24*time.Hour || p.Until.UTC().Hour() != 0 {
		t.Errorf("over budget, to rest until midnight UTC: %v", err)
	}
	if f.calls != 1 {
		t.Errorf("%d requests left the machine", f.calls)
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// TestNoConnectionCostsNothing: free services allow so many requests a day.
// Tries that never left this computer must not use them up.
func TestNoConnectionCostsNothing(t *testing.T) {
	c := New()
	down := true
	c.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		if down {
			return nil, &net.OpError{Op: "dial", Net: "tcp", Err: &net.DNSError{Err: "no such host", Name: r.URL.Host}}
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("{}")), Header: http.Header{}, Request: r}, nil
	})}
	const host = "api.nasa.gov"
	rule := Allow[host]
	defer func() { Allow[host] = rule }()
	quick := rule
	quick.Gap = 0 // the pacing between requests would only slow this down
	Allow[host] = quick
	budget := rule.Daily
	if budget == 0 {
		t.Fatal("this host should have a daily budget")
	}
	for range 3 * budget {
		_, err := c.Get(context.Background(), Req{URL: "https://" + host + "/x"})
		if p := (*Pause)(nil); err == nil || errors.As(err, &p) || !Unreached(err) {
			t.Fatalf("while offline: %v", err)
		}
	}
	down = false
	if _, err := c.Get(context.Background(), Req{URL: "https://" + host + "/x"}); err != nil {
		t.Errorf("once back online: %v", err)
	}
	for _, u := range c.Usage() {
		if u.Host == host && u.Cost != 1 {
			t.Errorf("spent %d, want 1", u.Cost)
		}
	}
	if !Unreached(&net.OpError{Op: "proxyconnect", Err: errors.New("refused")}) {
		t.Error("a dead proxy leads nowhere")
	}
	if Unreached(errors.New("HTTP 500")) || Unreached(&net.OpError{Op: "read", Err: errors.New("reset")}) {
		t.Error("a host that answered badly was reached")
	}
	// A server that is not the one asked for, as on hotel Wi-Fi before login.
	portal := httptest.NewTLSServer(http.NotFoundHandler())
	defer portal.Close()
	portal.Config.ErrorLog = log.New(io.Discard, "", 0)
	if _, err := http.Get(portal.URL); err == nil || !Unreached(err) {
		t.Errorf("a stranger's answer counted as reached: %v", err)
	}
}

// TestPausesAreHonoured: when a service says "not before", nothing is sent
// before, whichever feed asks and however often GIOS is restarted.
func TestPausesAreHonoured(t *testing.T) {
	clock := time.Date(2026, 12, 24, 23, 0, 0, 0, time.UTC)
	start := func(f *fakeNet) *Client {
		c := New()
		c.HTTP.Transport, c.now = f, func() time.Time { return clock }
		return c
	}
	f := &fakeNet{code: 429, after: "7200"}
	c := start(f)
	get := func(path string) error {
		_, err := c.Get(context.Background(), Req{URL: "https://gibs.earthdata.nasa.gov/" + path})
		return err
	}
	var p *Pause
	if err := get("a"); !errors.As(err, &p) || !p.Until.Equal(clock.Add(2*time.Hour)) {
		t.Fatalf("got %v", err)
	}
	if err := get("b"); !errors.As(err, &p) || f.calls != 1 {
		t.Errorf("asked again during the pause: %d calls, %v", f.calls, err)
	}
	saved := map[string]Usage{}
	for _, u := range c.Usage() {
		saved[u.Host] = u
	}
	clock = clock.Add(90 * time.Minute) // past midnight, before the pause ends
	c = start(f)
	c.Restore("2026-12-24", saved)
	if err := get("a"); !errors.As(err, &p) || f.calls != 1 {
		t.Errorf("a restart cut the pause short: %d calls, %v", f.calls, err)
	}
	clock = clock.Add(31 * time.Minute)
	f.code = 0
	if err := get("a"); err != nil || f.calls != 2 {
		t.Errorf("after the pause: %d calls, %v", f.calls, err)
	}
	for after, want := range map[string]time.Duration{
		"": 5 * time.Minute, "0": 5 * time.Second, "600": 10 * time.Minute, "99999999": 24 * time.Hour, "-5": 5 * time.Second, "soon": 5 * time.Minute,
		clock.Add(time.Hour).Format(http.TimeFormat): time.Hour, clock.Add(-time.Hour).Format(http.TimeFormat): 5 * time.Second,
	} {
		if got := pauseFor(after, clock); got != want {
			t.Errorf("Retry-After %q: %v, want %v", after, got, want)
		}
	}
}

type answer func(*http.Request) *http.Response

func (f answer) RoundTrip(r *http.Request) (*http.Response, error) { return f(r), nil }

// TestTrafficIsCountedAsSent: many sources pack their files to a tenth. What
// GIOS says it downloaded must be what crossed the network.
func TestTrafficIsCountedAsSent(t *testing.T) {
	pack := func(b []byte) []byte {
		var z bytes.Buffer
		w := gzip.NewWriter(&z)
		w.Write(b)
		w.Close()
		return z.Bytes()
	}
	text := bytes.Repeat([]byte("solar wind "), 20000)
	for name, x := range map[string]struct {
		body   []byte
		packed bool
		want   []byte
		fails  bool
	}{
		"packed":          {pack(text), true, text, false},
		"plain":           {text, false, text, false},
		"packed, empty":   {nil, true, nil, false},
		"broken":          {[]byte("this is not gzip at all"), true, nil, true},
		"a bomb":          {pack(make([]byte, 40<<20)), true, nil, true},
		"cut off halfway": {pack(text)[:200], true, nil, true},
	} {
		c := New()
		c.HTTP.Transport = answer(func(r *http.Request) *http.Response {
			if r.Header.Get("Accept-Encoding") != "gzip" {
				t.Error("packed data was not asked for")
			}
			h := http.Header{}
			if x.packed {
				h.Set("Content-Encoding", "gzip")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(x.body)), Header: h, Request: r}
		})
		res, err := c.Get(context.Background(), Req{URL: "https://data.gdeltproject.org/x"})
		if (err != nil) != x.fails || err == nil && !bytes.Equal(res.Body, x.want) {
			t.Errorf("%s: %v", name, err)
		}
		if n := c.host("data.gdeltproject.org").usage.Bytes; !x.fails && n != int64(len(x.body)) {
			t.Errorf("%s: counted %d bytes, %d were sent", name, n, len(x.body))
		}
	}
}

func TestRestoreCarriesTodayOnly(t *testing.T) {
	spent := map[string]Usage{"opensky-network.org": {Cost: 400}, "gone.example": {Cost: 5}}
	today := time.Now().UTC().Format(time.DateOnly)
	c := New()
	c.Restore("2020-01-01", spent)
	if c.host("opensky-network.org").usage.Cost != 0 {
		t.Error("yesterday's spending should not count")
	}
	c.Restore(today, spent)
	if _, err := c.Get(context.Background(), Req{URL: "https://opensky-network.org/x"}); !errors.Is(err, ErrBudget) {
		t.Errorf("a restart must not refill the budget: %v", err)
	}
}

func TestRequestsRevealNothingPersonal(t *testing.T) {
	c := New()
	f := &fakeNet{}
	c.HTTP.Transport = f
	for range 2 {
		if _, err := c.Get(context.Background(), Req{URL: "https://gibs.earthdata.nasa.gov/x"}); err != nil {
			t.Fatal(err)
		}
	}
	if f.seen.Get("User-Agent") != Agent || strings.Contains(Agent, "@") || f.seen.Get("Cookie") != "" || f.seen.Get("Referer") != "" {
		t.Errorf("headers %v", f.seen)
	}
	if f.seen.Get("If-None-Match") != `"v1"` {
		t.Error("the second request should be conditional")
	}
}

// After sleep or a change of network, a connection can be dead without either
// end having heard of it. It must be found out and replaced.
func TestDeadConnectionIsReplaced(t *testing.T) {
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, r.Proto) }))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()
	// A relay that can swallow what its present connections carry.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	var mu sync.Mutex
	var deaf []*atomic.Bool
	go func() {
		for {
			in, err := ln.Accept()
			if err != nil {
				return
			}
			out, err := net.Dial("tcp", srv.Listener.Addr().String())
			if err != nil {
				return
			}
			off := &atomic.Bool{}
			mu.Lock()
			deaf = append(deaf, off)
			mu.Unlock()
			for _, c := range [][2]net.Conn{{in, out}, {out, in}} {
				go func() {
					defer c[1].Close()
					for b := make([]byte, 32<<10); ; {
						n, err := c[0].Read(b)
						if err != nil {
							return
						}
						if !off.Load() {
							c[1].Write(b[:n])
						}
					}
				}()
			}
		}
	}()
	tr := New().HTTP.Transport.(*http.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	tr.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", ln.Addr().String())
	}
	if tr.HTTP2 != nil { // a hundred times faster, for the test
		tr.HTTP2.SendPingTimeout, tr.HTTP2.PingTimeout = tr.HTTP2.SendPingTimeout/100, tr.HTTP2.PingTimeout/100
	}
	defer tr.CloseIdleConnections()
	get := func() (string, error) {
		r, err := (&http.Client{Transport: tr, Timeout: time.Second}).Get(srv.URL)
		if err != nil {
			return "", err
		}
		defer r.Body.Close()
		b, err := io.ReadAll(r.Body)
		return string(b), err
	}
	if s, err := get(); s != "HTTP/2.0" {
		t.Fatalf("first answer %q, %v", s, err)
	}
	mu.Lock()
	for _, off := range deaf {
		off.Store(true)
	}
	mu.Unlock()
	if s, err := get(); err == nil {
		t.Fatalf("the dead connection answered %q", s)
	}
	if _, err := get(); err != nil {
		t.Errorf("still on the dead connection: %v", err)
	}
}

// TestShortErrors: what went wrong is shown to people, and the question is not.
func TestShortErrors(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	c := New()
	c.HTTP.Transport = roundTrip(func(*http.Request) (*http.Response, error) { return nil, errors.New("connection lost") })
	defer cancel()
	_, err := c.Get(ctx, Req{URL: "https://query.wikidata.org/sparql?query=" + strings.Repeat("x", 4000), Fresh: true})
	if err == nil || err.Error() != `Get "query.wikidata.org": connection lost` {
		t.Errorf("%.200v", err)
	}
}

func TestAKeyStaysWithItsService(t *testing.T) {
	c := New()
	c.HTTP.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		res := &http.Response{StatusCode: 302, Header: http.Header{"Location": {"https://api.nasa.gov/x"}}, Body: http.NoBody, Request: r}
		if r.URL.Host == "api.nasa.gov" {
			if r.Header.Get("X-Key") != "" {
				t.Error("the key went along to another host")
			}
			res.StatusCode, res.Header = 200, http.Header{}
		} else if r.Header.Get("X-Key") != "mine" {
			t.Error("the service did not get its key")
		}
		return res, nil
	})
	if _, err := c.Get(context.Background(), Req{URL: "https://finnhub.io/api/v1/quote", Secret: [2]string{"X-Key", "mine"}}); err != nil {
		t.Fatal(err)
	}
}
