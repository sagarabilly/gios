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
	other, err := net.Listen("tcp", "127.0.0.1:0") // some other program's port
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	go http.Serve(other, http.NotFoundHandler())
	port := other.Addr().(*net.TCPAddr).Port

	ln, url, there, err := listen(port)
	if err != nil || ln == nil || there != "" {
		t.Fatalf("a taken port should lead to the next one, got %v %q %q %v", ln, url, there, err)
	}
	// Once GIOS answers there, a second launch finds it instead of a new port.
	var says atomic.Value
	says.Store(`{"app":"gios","version":"` + api.Version + `"}`)
	app := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(says.Load().(string))) }))
	app.Listener.Close()
	app.Listener = ln
	app.Start()
	defer app.Close()
	again, same, there, err := listen(port)
	if err != nil || again != nil || same != url || there != api.Version {
		t.Fatalf("second launch: got %v %q %q %v, want the running copy at %q", again, same, there, err, url)
	}
	// An older one must not pass for the new one after an update.
	for older, answer := range map[string]string{"1": `{"app":"gios"}`, "1.9.0": `{"app":"gios","version":"1.9.0"}`} {
		says.Store(answer)
		if err := run(port, t.TempDir(), t.TempDir(), true); err == nil || !strings.HasPrefix(err.Error(), "GIOS "+older+" is still open") {
			t.Errorf("version %s is open: got %v", older, err)
		}
	}
}
