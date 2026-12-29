package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"

	"gios/internal/config"
	"gios/internal/egress"
	"gios/internal/lands"
	"gios/internal/radio"
	"gios/internal/safety"
	"gios/internal/sources"
)

// Version is the release this program belongs to.
const Version = "4.1.0"

// This file holds what is fetched only when somebody opens it: one country's
// guide, one earthquake's assessment, one airport's forecast.

func (s *Server) more(m *http.ServeMux) {
	m.HandleFunc("GET /api/safety", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "max-age=3600")
		_, _ = w.Write(safety.JSON())
	})
	m.HandleFunc("GET /api/lands", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Encoding", "gzip") // every browser of the past twenty years reads it
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(lands.Packed())
	})
	m.HandleFunc("GET /api/commerce/{iso3}", func(w http.ResponseWriter, r *http.Request) {
		s.lookup(w, r, func(ctx context.Context) (any, time.Duration, error) {
			v, err := sources.FetchCommerce(ctx, s.Env, r.PathValue("iso3"))
			return v, 24 * time.Hour, err
		})
	})
	m.HandleFunc("GET /api/guide/{iso3}", s.guide)
	m.HandleFunc("GET /api/quake/{id}", s.quake)
	m.HandleFunc("GET /api/quake/{id}/map", s.shaking)
	m.HandleFunc("GET /api/taf/{icao}", s.outlook)
	m.HandleFunc("GET /api/gauge/{code}", s.gauge)
	m.HandleFunc("GET /api/epic/{id}", s.earth)
	m.HandleFunc("GET /api/camera/{code}/{at}", s.camera)
	m.HandleFunc("GET /api/radar", s.radar)
	m.HandleFunc("GET /api/radar/{frame}/{z}/{x}/{y}", s.radarTile)
	m.HandleFunc("GET /api/log", func(w http.ResponseWriter, _ *http.Request) { s.json(w, s.Hub.Journal.All()) })
	m.HandleFunc("GET /api/about", s.about)
	if s.Radio != nil {
		m.HandleFunc("GET /api/radio", func(w http.ResponseWriter, _ *http.Request) { s.json(w, radio.Own()) })
		m.HandleFunc("GET /api/radio/in/{iso3}", s.stations)
		m.HandleFunc("GET /api/radio/play/{id}", s.Radio.Play)
		m.HandleFunc("GET /api/radio/part/{token}/{name}", s.Radio.Part)
	}
}

// lookup answers from memory while the last answer is good, so opening and
// closing a panel costs the free services one request at most. The fetcher
// says how long its answer keeps.
func (s *Server) lookup(w http.ResponseWriter, r *http.Request, fetch func(context.Context) (any, time.Duration, error)) {
	send := func(b []byte) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(b)
	}
	key := r.URL.Path
	if v, ok := s.memo.Load(key); ok && time.Now().Before(v.(*remembered).until) {
		send(v.(*remembered).body)
		return
	}
	b, err := s.flight.do(key, func() ([]byte, error) {
		v, life, err := fetch(context.WithoutCancel(r.Context()))
		if err != nil {
			return nil, err
		}
		b, err := json.Marshal(v)
		if err == nil && life > 0 {
			s.remember(key, b, life)
		}
		return b, err
	})
	if err != nil {
		s.fail(w, http.StatusBadGateway, plain(err))
		return
	}
	send(b)
}

// plain puts the usual ways to get no answer into words a reader understands.
// What a service itself has said is passed on as it is.
func plain(err error) error {
	switch late := net.Error(nil); {
	case egress.Unreached(err):
		return errors.New("The service cannot be reached right now.")
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &late) && late.Timeout():
		return errors.New("The service took too long to answer.")
	}
	return err
}

// config tells what stands in gios.cfg, but for the keys themselves.
func (s *Server) config(w http.ResponseWriter, _ *http.Request) {
	s.json(w, map[string]any{"path": s.Env.Config.Path, "services": s.Env.Config.List()})
}

// key keeps a free key that the user has got from a service. No route ever
// gives it back.
func (s *Server) key(w http.ResponseWriter, r *http.Request) {
	s.change(w, r, s.Env.Config.SetKey)
}

// use switches such a service on or off without forgetting its key.
func (s *Server) use(w http.ResponseWriter, r *http.Request) {
	s.change(w, r, func(name, v string) error { return s.Env.Config.Use(name, v == "yes") })
}

func (s *Server) change(w http.ResponseWriter, r *http.Request, set func(name, value string) error) {
	name := r.PathValue("name")
	b, err := io.ReadAll(io.LimitReader(r.Body, 400))
	if err == nil {
		err = set(name, string(b))
	}
	if err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	s.Rekey([]string{name})
	s.config(w, r)
}

// Rekey lets the feeds of these services know that something has changed.
func (s *Server) Rekey(names []string) {
	for _, x := range config.Services {
		if slices.Contains(names, x.Name) {
			s.Hub.Wake(x.Feed)
		}
	}
}

// edit opens gios.cfg in the text editor of this computer. Which file it is,
// is not up to the request.
func (s *Server) edit(w http.ResponseWriter, _ *http.Request) {
	if err := s.Edit(s.Env.Config.Path); err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) guide(w http.ResponseWriter, r *http.Request) {
	iso := r.PathValue("iso3")
	c := s.Env.Geo.ByISO3(iso)
	if c == nil {
		s.fail(w, http.StatusNotFound, errors.New("no such country"))
		return
	}
	slug := ""
	if e := safety.All().Countries[iso]; e != nil {
		slug = e.Slug
	}
	s.lookup(w, r, func(ctx context.Context) (any, time.Duration, error) {
		g := sources.FetchGuide(ctx, s.Env, c.ISO2, slug)
		if len(g.Missing) > 0 {
			return g, 2 * time.Minute, nil // ask the missing one again soon
		}
		return g, 3 * time.Hour, nil
	})
}

// shakemaps remembers where the picture of an opened earthquake is.
var shakemaps sync.Map

func (s *Server) quake(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.lookup(w, r, func(ctx context.Context) (any, time.Duration, error) {
		q, err := sources.FetchQuake(ctx, s.Env, id)
		if err != nil {
			return nil, 0, err
		}
		shakemaps.Store(id, q.MapURL)
		return q, 10 * time.Minute, nil
	})
}

func (s *Server) shaking(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	v, _ := shakemaps.Load(id)
	u, _ := v.(string)
	if u == "" {
		http.NotFound(w, r)
		return
	}
	s.cached(w, r, "shaking/"+id, "image/jpeg", 6*time.Hour, func(context.Context) (string, error) { return u, nil })
}

func (s *Server) outlook(w http.ResponseWriter, r *http.Request) {
	s.lookup(w, r, func(ctx context.Context) (any, time.Duration, error) {
		t, err := sources.Outlook(ctx, s.Env, r.PathValue("icao"))
		return map[string]string{"raw": t}, 20 * time.Minute, err
	})
}

func (s *Server) gauge(w http.ResponseWriter, r *http.Request) {
	s.lookup(w, r, func(ctx context.Context) (any, time.Duration, error) {
		now := s.Env.Now().Unix()
		g, err := sources.FetchSeaLevel(ctx, s.Env, r.PathValue("code"), now-36*3600, now)
		return g, 10 * time.Minute, err
	})
}

const forever = 365 * 24 * time.Hour

func (s *Server) earth(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	u, ok := sources.EPICURL(id)
	if !ok {
		http.NotFound(w, r)
		return
	}
	s.cached(w, r, "earth/"+id, "image/jpeg", forever, func(context.Context) (string, error) { return u, nil })
}

// camera serves the newest picture of a volcano. The time it was listed with
// is part of the name, so an old picture can never pass for a new one.
func (s *Server) camera(w http.ResponseWriter, r *http.Request) {
	u, ok := sources.CameraURL(r.PathValue("code"))
	at := atoi(r.PathValue("at"), 0)
	if !ok || at <= 0 {
		http.NotFound(w, r)
		return
	}
	s.cached(w, r, fmt.Sprintf("cameras/%s_%d", r.PathValue("code"), at), "image/jpeg", forever, func(context.Context) (string, error) { return u, nil })
}

func (s *Server) radar(w http.ResponseWriter, r *http.Request) {
	s.lookup(w, r, func(ctx context.Context) (any, time.Duration, error) {
		v, err := sources.FetchRadar(ctx, s.Env)
		return v, 4 * time.Minute, err
	})
}

func (s *Server) radarTile(w http.ResponseWriter, r *http.Request) {
	frame, z, x, y := r.PathValue("frame"), int(atoi(r.PathValue("z"), -1)), int(atoi(r.PathValue("x"), -1)), int(atoi(r.PathValue("y"), -1))
	u, ok := sources.RadarURL(frame, z, x, y)
	if !ok {
		http.NotFound(w, r)
		return
	}
	s.cached(w, r, fmt.Sprintf("radar/%s/%d/%d_%d", frame, z, x, y), "image/png", forever, func(context.Context) (string, error) { return u, nil })
}

func (s *Server) stations(w http.ResponseWriter, r *http.Request) {
	iso := r.PathValue("iso3")
	if s.Env.Geo.ByISO3(iso) == nil {
		s.fail(w, http.StatusNotFound, errors.New("no such country"))
		return
	}
	s.lookup(w, r, func(ctx context.Context) (any, time.Duration, error) {
		l, note, err := s.Radio.Stations(ctx, iso)
		return map[string]any{"stations": l, "note": note}, 10 * time.Minute, err
	})
}

var begun = time.Now()

type part struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

var revision = regexp.MustCompile(`^[0-9a-f]{7,64}$`)

// about says what is running, for the About page and for bug reports. It names
// no folder and no user.
func (s *Server) about(w http.ResponseWriter, _ *http.Request) {
	out := map[string]any{"version": Version, "go": strings.TrimPrefix(runtime.Version(), "go"), "system": runtime.GOOS + "/" + runtime.GOARCH, "began": begun.Unix(), "db": size(s.DB) + size(s.DB+"-wal"), "tiles": folder(s.Cache), "layers": len(sources.Layers)}
	parts := []part{}
	if b, ok := debug.ReadBuildInfo(); ok {
		for _, d := range b.Deps {
			parts = append(parts, part{d.Path, d.Version})
		}
		for _, x := range b.Settings {
			switch {
			case x.Key == "vcs.revision" && revision.MatchString(x.Value):
				out["commit"] = x.Value[:7]
			case x.Key == "vcs.time":
				if t, err := time.Parse(time.RFC3339, x.Value); err == nil {
					out["built"] = t.Unix()
				}
			case x.Key == "vcs.modified":
				out["modified"] = x.Value == "true"
			}
		}
	}
	out["parts"] = parts
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	out["memory"] = m.Sys - m.HeapReleased
	s.json(w, out)
}

func size(file string) int64 {
	st, err := os.Stat(file)
	if err != nil {
		return 0
	}
	return st.Size()
}

func folder(dir string) (n int64) {
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if st, err := d.Info(); err == nil {
				n += st.Size()
			}
		}
		return nil
	})
	return n
}
