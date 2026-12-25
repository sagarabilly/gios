package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"gios/internal/egress"
	"gios/internal/sources"
)

// flight merges identical requests that arrive together into one.
type flight struct {
	mu    sync.Mutex
	calls map[string]*call
}

type call struct {
	done chan struct{}
	body []byte
	err  error
}

func (f *flight) do(key string, fn func() ([]byte, error)) ([]byte, error) {
	f.mu.Lock()
	if c := f.calls[key]; c != nil {
		f.mu.Unlock()
		<-c.done
		return c.body, c.err
	}
	if f.calls == nil {
		f.calls = map[string]*call{}
	}
	c := &call{done: make(chan struct{})}
	f.calls[key] = c
	f.mu.Unlock()
	c.body, c.err = fn()
	close(c.done)
	f.mu.Lock()
	delete(f.calls, key)
	f.mu.Unlock()
	return c.body, c.err
}

// cached serves a tile from disk, or fetches and files it. Tiles are the bulk
// of GIOS's traffic, and most never change.
func (s *Server) cached(w http.ResponseWriter, r *http.Request, name, kind string, life time.Duration, url func(context.Context) (string, error)) {
	file := filepath.Join(s.Cache, filepath.FromSlash(name))
	send := func(b []byte) {
		w.Header().Set("Content-Type", kind)
		w.Header().Set("Cache-Control", "max-age=3600")
		_, _ = w.Write(b)
	}
	if st, err := os.Stat(file); err == nil && time.Since(st.ModTime()) < life {
		if b, err := os.ReadFile(file); err == nil {
			send(b)
			return
		}
	}
	b, err := s.flight.do(name, func() ([]byte, error) {
		ctx := context.WithoutCancel(r.Context())
		u, err := url(ctx)
		if err != nil {
			return nil, err
		}
		res, err := s.Env.HTTP.Get(ctx, egress.Req{URL: u, Fresh: true, Timeout: 30 * time.Second})
		if err != nil {
			if res != nil && res.Status >= 400 && res.Status < 500 {
				return nil, fs.ErrNotExist
			}
			return nil, err
		}
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err == nil {
			tmp := file + ".part"
			if os.WriteFile(tmp, res.Body, 0o644) == nil {
				_ = os.Rename(tmp, file)
			}
		}
		return res.Body, nil
	})
	switch {
	case errors.Is(err, fs.ErrNotExist):
		w.Header().Set("Cache-Control", "max-age=600")
		w.WriteHeader(http.StatusNotFound)
	case err != nil:
		if old, e := os.ReadFile(file); e == nil { // an old tile beats a hole
			send(old)
			return
		}
		s.fail(w, http.StatusBadGateway, err)
	default:
		send(b)
	}
}

func (s *Server) imagery(w http.ResponseWriter, r *http.Request) {
	layer, date := r.PathValue("layer"), r.PathValue("date")
	z, row, col := int(atoi(r.PathValue("z"), -1)), int(atoi(r.PathValue("row"), -1)), int(atoi(r.PathValue("col"), -1))
	url, ok := sources.TileURL(layer, date, z, row, col)
	if !ok {
		http.NotFound(w, r)
		return
	}
	life := 365 * 24 * time.Hour
	if d, err := time.Parse(time.DateOnly, date); err == nil && time.Since(d) < 72*time.Hour {
		life = 3 * time.Hour // swaths are still arriving for the newest days
	}
	kind := "image/jpeg"
	if strings.HasSuffix(url, "png") {
		kind = "image/png"
	}
	if sources.Layers[layer].Step == "" {
		date = "static"
	}
	s.cached(w, r, fmt.Sprintf("%s/%s/%d/%d_%d", layer, date, z, row, col), kind, life, func(context.Context) (string, error) { return url, nil })
}

var mapTemplate struct {
	sync.Mutex
	url string
	at  time.Time
}

var tileURL = regexp.MustCompile(`^https://tiles\.openfreemap\.org/planet/[\w-]+/\{z\}/\{x\}/\{y\}\.pbf$`)

// streets proxies OpenStreetMap vector tiles. The provider publishes a new
// data version now and then, so the address is looked up once a day.
func (s *Server) streets(w http.ResponseWriter, r *http.Request) {
	z, x, y := atoi(r.PathValue("z"), -1), atoi(r.PathValue("x"), -1), atoi(r.PathValue("y"), -1)
	if z < 0 || z > 14 || x < 0 || y < 0 || x >= 1<<z || y >= 1<<z {
		http.NotFound(w, r)
		return
	}
	s.cached(w, r, fmt.Sprintf("streets/%d/%d_%d", z, x, y), "application/x-protobuf", 30*24*time.Hour, func(ctx context.Context) (string, error) {
		t := &mapTemplate
		t.Lock()
		defer t.Unlock()
		if t.url == "" || time.Since(t.at) > 24*time.Hour {
			res, err := s.Env.HTTP.Get(ctx, egress.Req{URL: "https://tiles.openfreemap.org/planet", Fresh: true})
			if err != nil {
				return "", err
			}
			var d struct{ Tiles []string }
			if json.Unmarshal(res.Body, &d) != nil || len(d.Tiles) == 0 || !tileURL.MatchString(d.Tiles[0]) {
				return "", errors.New("unexpected map description")
			}
			t.url, t.at = d.Tiles[0], time.Now()
		}
		return strings.NewReplacer("{z}", strconv.FormatInt(z, 10), "{x}", strconv.FormatInt(x, 10), "{y}", strconv.FormatInt(y, 10)).Replace(t.url), nil
	})
}

// TrimCache deletes the oldest tiles once the cache outgrows its limit.
func TrimCache(dir string, limit int64) (freed int64) {
	type tile struct {
		path string
		size int64
		at   time.Time
	}
	var all []tile
	var total int64
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if st, err := d.Info(); err == nil {
				all = append(all, tile{p, st.Size(), st.ModTime()})
				total += st.Size()
			}
		}
		return nil
	})
	sort.Slice(all, func(i, j int) bool { return all[i].at.Before(all[j].at) })
	for _, t := range all {
		if total <= limit {
			break
		}
		if os.Remove(t.path) == nil {
			total -= t.size
			freed += t.size
		}
	}
	return freed
}
