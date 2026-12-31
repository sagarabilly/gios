package main

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gios/internal/api"
	"gios/internal/egress"
	"gios/internal/geo"
	"gios/internal/model"
	"gios/internal/sources"
)

// TestDamagedRecord: a broken database must not keep GIOS from starting, and
// must not be thrown away either.
func TestDamagedRecord(t *testing.T) {
	g, err := geo.Load()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	var some []*model.Event
	for i := range 3000 {
		some = append(some, &model.Event{ID: fmt.Sprintf("usgs:%d", i), Src: "usgs", Kind: model.Quake, Title: "M 5.0, somewhere", T0: now - int64(i), T1: now - int64(i), Mag: 5})
	}
	for name, spoil := range map[string]func(b []byte) []byte{
		"healthy":        nil,
		"not a database": func(b []byte) []byte { return bytes.Repeat([]byte("nonsense"), 5000) },
		"pages lost":     func(b []byte) []byte { return append(b[:4096:4096], bytes.Repeat([]byte{0xA5}, len(b)-4096)...) },
		"cut short":      func(b []byte) []byte { return b[:len(b)/8192*4096] },
	} {
		path := filepath.Join(t.TempDir(), "gios.db")
		env := &sources.Env{HTTP: egress.New(), Geo: g, Now: time.Now}
		if _, err := remember(env, path); err != nil {
			t.Fatal(err)
		}
		if err := env.Store.PutEvents(some); err != nil {
			t.Fatal(err)
		}
		env.Store.Close()
		b, err := os.ReadFile(path)
		if err != nil || len(b) < 40000 {
			t.Fatalf("%d bytes, %v", len(b), err)
		}
		want := 0
		if spoil != nil {
			b, want = spoil(b), 1
			if err := os.WriteFile(path, b, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := remember(env, path); err != nil {
			t.Fatalf("%s: GIOS would not start: %v", name, err)
		}
		if err := env.Store.PutEvents(some[:5]); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		left, err := env.Store.Events(context.Background(), 0)
		if err != nil || (spoil == nil) != (len(left) == len(some)) {
			t.Errorf("%s: %d events, %v", name, len(left), err)
		}
		env.Store.Close()
		kept, _ := filepath.Glob(path + ".damaged-*")
		if len(kept) != want {
			t.Errorf("%s: %d files set aside, want %d", name, len(kept), want)
		} else if want == 1 {
			if old, _ := os.ReadFile(kept[0]); !bytes.Equal(old, b) {
				t.Errorf("%s: the damaged file was changed", name)
			}
		}
	}
}

func TestListen(t *testing.T) {
	taken, err := net.Listen("tcp", "127.0.0.1:0") // some other program's port
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	go http.Serve(taken, http.NotFoundHandler())
	port := taken.Addr().(*net.TCPAddr).Port

	ln, url, there, err := listen(port)
	if err != nil || ln == nil || there != nil {
		t.Fatalf("a taken port should lead to the next one, got %v %q %v %v", ln, url, there, err)
	}
	// Once GIOS answers there, a second launch finds it instead of a new port.
	var says atomic.Value
	says.Store(`{"app":"gios","version":"` + api.Version + `","build":"a1"}`)
	app := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(says.Load().(string))) }))
	app.Listener.Close()
	app.Listener = ln
	app.Start()
	defer app.Close()
	again, same, there, err := listen(port)
	if want := (other{"gios", api.Version, "a1", ln.Addr().(*net.TCPAddr).Port}); err != nil || again != nil || same != url || there == nil || *there != want {
		t.Fatalf("second launch: got %v %q %v %v, want the running copy at %q", again, same, there, err, url)
	}
	// Without a window there is nobody to ask, whichever version it is.
	for older, answer := range map[string]string{"1": `{"app":"gios"}`, "0.9.0": `{"app":"gios","version":"0.9.0"}`, api.Version: says.Load().(string)} {
		says.Store(answer)
		if err := run(port, t.TempDir(), t.TempDir(), true); err == nil || !strings.HasPrefix(err.Error(), "GIOS "+older+" is already running at "+url) {
			t.Errorf("version %s is open: got %v", older, err)
		}
	}
	if stamp() == "" {
		t.Error("this build cannot be told from another")
	}
}

// TestAlone: the program ends soon after its window is gone, whoever holds the
// window, and never while somebody looks.
func TestAlone(t *testing.T) {
	beat = 2 * time.Millisecond
	defer func() { beat = time.Second }()
	watch := func(profile string, looking func() bool) chan struct{} {
		done := make(chan struct{})
		go func() { alone(profile, looking); close(done) }()
		return done
	}
	ends := func(done chan struct{}, within time.Duration) bool {
		select {
		case <-done:
			return true
		case <-time.After(within):
			return false
		}
	}
	nobody := func() bool { return false }

	profile := t.TempDir()
	done := watch(profile, nobody)
	if ends(done, 100*beat) {
		t.Fatal("it did not wait for the browser to start")
	}
	release := hold(t, profile)
	if ends(done, 900*beat) {
		t.Fatal("it ended although the window was open")
	}
	release()
	if !ends(done, 400*beat) {
		t.Error("the window was closed, but it runs on")
	}
	// In a usual browser only the connection tells that somebody looks.
	var looks atomic.Bool
	looks.Store(true)
	done = watch("", looks.Load)
	if ends(done, 900*beat) {
		t.Error("it ended although a tab was open")
	}
	looks.Store(false)
	if ends(done, 100*beat) {
		t.Error("a tab that fell asleep has ended it")
	}
	if !ends(done, 30*time.Second) {
		t.Error("nobody looks, but it runs on for ever")
	}
}
