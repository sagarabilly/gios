package api

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gios/internal/config"
)

func TestSettingsFileNeverShowsAKey(t *testing.T) {
	s, h := newServer(t)
	opened := ""
	s.Edit = func(path string) error { opened = path; return nil }
	var err error
	if s.Env.Config, err = config.Open(filepath.Join(t.TempDir(), "gios.cfg")); err != nil {
		t.Fatal(err)
	}
	const key = "0123456789abcdef0123"
	send := func(path, body string, own bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "http://127.0.0.1"+path, strings.NewReader(body))
		if own {
			r.Header.Set("X-GIOS", "1")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	for _, path := range []string{"/api/key/finnhub", "/api/use/finnhub", "/api/config/edit"} {
		if w := send(path, key, false); w.Code != 403 {
			t.Errorf("another website reached %s: %d", path, w.Code)
		}
	}
	if w := send("/api/key/finnhub", key, true); w.Code != 200 || strings.Contains(w.Body.String(), key) || s.Env.Key("finnhub") != key {
		t.Errorf("%d %s", w.Code, w.Body)
	}
	if w := send("/api/use/finnhub", "no", true); w.Code != 200 || s.Env.Key("finnhub") != "" {
		t.Errorf("still used: %d %s", w.Code, w.Body)
	}
	if w := ask(h, "GET", "127.0.0.1", "/api/config"); w.Code != 200 || strings.Contains(w.Body.String(), key) || !strings.Contains(w.Body.String(), `"kept":true,"used":false`) {
		t.Errorf("%d %s", w.Code, w.Body)
	}
	if w := send("/api/key/nobody", key, true); w.Code != 400 {
		t.Errorf("%d", w.Code)
	}
	if w := send("/api/config/edit", "C:/Windows/evil.exe", true); w.Code != 204 || opened != s.Env.Config.Path {
		t.Errorf("%d opened %q", w.Code, opened)
	}
	if b, _ := os.ReadFile(s.Env.Config.Path); !strings.Contains(string(b), key) {
		t.Error("switching off lost the key")
	}
}
