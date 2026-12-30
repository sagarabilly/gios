// Package api serves the interface and its data to this computer only.
package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"math"
	"net"
	"net/http"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"gios/internal/correlate"
	"gios/internal/geo"
	"gios/internal/hub"
	"gios/internal/model"
	"gios/internal/radio"
	"gios/internal/report"
	"gios/internal/sources"
	"gios/internal/store"
)

// Server answers the interface.
type Server struct {
	Hub    *hub.Hub
	Env    *sources.Env
	Desk   *report.Desk
	Radio  *radio.Radio
	UI     fs.FS
	Cache  string                  // directory for map and imagery tiles
	DB     string                  // the database file, for its size
	Build  string                  // tells a page or a second launch that this is another program
	Quit   func()                  // stops the program
	Edit   func(path string) error // opens a text file for the user
	Log    func(string, ...any)
	memo   sync.Map // short-lived answers
	flight flight
}

// Handler wires every route behind the same guard.
func (s *Server) Handler() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /api/boot", s.boot)
	m.HandleFunc("GET /api/snapshot", s.snapshot)
	m.HandleFunc("GET /api/stream", s.stream)
	m.HandleFunc("GET /api/event", s.event)
	m.HandleFunc("GET /api/analysis", s.analysis)
	m.HandleFunc("GET /api/blob/{name}", s.blob)
	m.HandleFunc("GET /api/series", s.series)
	m.HandleFunc("GET /api/country/{iso3}", s.country)
	m.HandleFunc("GET /api/city/{id}/forecast", s.city(30*time.Minute, sources.Forecast))
	m.HandleFunc("GET /api/city/{id}/traffic", s.city(9*time.Second, sources.Traffic))
	m.HandleFunc("GET /api/tile/{layer}/{date}/{z}/{row}/{col}", s.imagery)
	m.HandleFunc("GET /api/map/{z}/{x}/{y}", s.streets)
	m.HandleFunc("GET /api/sources", s.sources)
	m.HandleFunc("GET /api/config", s.config)
	m.HandleFunc("POST /api/config/edit", s.edit)
	m.HandleFunc("POST /api/key/{name}", s.key)
	m.HandleFunc("POST /api/use/{name}", s.use)
	m.HandleFunc("POST /api/watch", s.watch)
	m.HandleFunc("GET /api/reports", s.reports)
	m.HandleFunc("GET /api/report", s.report)
	m.HandleFunc("POST /api/report", s.write)
	m.HandleFunc("POST /api/quit", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
		s.Quit()
	})
	s.more(m)
	s.live(m)
	m.HandleFunc("GET /", s.static)
	return guard(m)
}

// guard keeps other websites out. A page elsewhere can make a browser send
// requests to localhost, so only our own origin and host name are accepted.
func guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		site := r.Header.Get("Sec-Fetch-Site")
		if (host != "127.0.0.1" && host != "localhost") || site == "cross-site" || site == "same-site" && strings.HasPrefix(r.URL.Path, "/api/") {
			http.Error(w, "GIOS only answers its own window.", http.StatusForbidden)
			return
		}
		if r.Method != http.MethodGet && r.Header.Get("X-GIOS") != "1" {
			http.Error(w, "Missing request header.", http.StatusForbidden)
			return
		}
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; media-src 'self' blob:; connect-src 'self'; worker-src 'self' blob:; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) json(w http.ResponseWriter, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(b)
}

func (s *Server) fail(w http.ResponseWriter, code int, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

// ---------------------------------------------------------------- data

type theatre struct {
	*geo.Country
	Polys  any        `json:"polys,omitempty"` // shapes are served on their own
	Cities []geo.City `json:"cities"`
	Added  bool       `json:"added,omitempty"` // by the reader
	G20    bool       `json:"g20,omitempty"`
}

func (s *Server) boot(w http.ResponseWriter, _ *http.Request) {
	var ts []theatre
	for i, iso := range s.Env.Geo.Watched() {
		ts = append(ts, theatre{Country: s.Env.Geo.ByISO3(iso), Cities: s.Env.Geo.CitiesOf(iso), Added: i >= len(geo.Theatres), G20: slices.Contains(geo.G20, iso)})
	}
	names, ids, twos := map[string]string{}, map[int]string{}, map[string]string{}
	spots := [][4]any{} // where the globe letters a country's name, and how soon
	for _, c := range s.Env.Geo.Countries {
		ids[c.ID] = c.ISO3
		if s.Env.Geo.ByISO3(c.ISO3) == c {
			names[c.ISO3] = c.Name
			if c.ISO2 != "" {
				twos[c.ISO2] = c.ISO3
			}
			spots = append(spots, [4]any{c.ISO3, math.Round(c.Lat*100) / 100, math.Round(c.Lon*100) / 100, c.Rank})
		}
	}
	layers := map[string]any{}
	for k, l := range sources.Layers {
		layers[k] = map[string]any{"max": l.Max, "step": l.Step, "lag": l.Lag}
	}
	s.json(w, map[string]any{"app": "gios", "version": Version, "build": s.Build, "now": s.Env.Now().Unix(), "theatres": ts, "countries": names, "zones": s.Env.Geo.Zones(), "spots": spots, "ids": ids, "iso2": twos, "kinds": model.Kinds, "outlets": sources.Outlets(), "layers": layers})
}

func (s *Server) snapshot(w http.ResponseWriter, _ *http.Request) {
	seq, ev := s.Hub.Snapshot()
	s.json(w, map[string]any{"seq": seq, "events": ev})
}

func (s *Server) stream(w http.ResponseWriter, r *http.Request) {
	rc := http.NewResponseController(w)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	c, stop := s.Hub.Subscribe()
	defer stop()
	seq, _ := s.Hub.Snapshot()
	fmt.Fprintf(w, "retry: 2500\nevent: hello\ndata: {\"seq\":%d}\n\n", seq)
	if rc.Flush() != nil {
		return
	}
	beat := time.NewTicker(20 * time.Second)
	defer beat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-beat.C:
			fmt.Fprint(w, ": still here\n\n")
		case m, ok := <-c:
			if !ok {
				return
			}
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", m.Kind, m.Data)
		}
		if rc.Flush() != nil {
			return
		}
	}
}

func (s *Server) event(w http.ResponseWriter, r *http.Request) {
	e, reports := s.Hub.Event(r.URL.Query().Get("id"))
	if e == nil {
		s.fail(w, http.StatusNotFound, fmt.Errorf("no such event"))
		return
	}
	rel := []correlate.Relation{}
	if a := s.Hub.Analysis(); a != nil {
		for _, x := range a.Relations {
			if x.A == e.ID || x.B == e.ID {
				rel = append(rel, x)
			}
		}
	}
	out := map[string]any{"event": e, "reports": reports, "relations": rel}
	if e.Geo {
		if c, km := s.Env.Geo.NearestCity(e.Lat, e.Lon); c != nil {
			out["city"] = map[string]any{"id": c.ID, "name": c.Name, "km": math.Round(km), "dir": geo.Compass(geo.Bearing(c.Lat, c.Lon, e.Lat, e.Lon)), "pop": c.Pop}
		}
	}
	s.json(w, out)
}

func (s *Server) analysis(w http.ResponseWriter, _ *http.Request) {
	a := s.Hub.Analysis()
	if a == nil {
		s.json(w, nil)
		return
	}
	s.json(w, a)
}

func (s *Server) blob(w http.ResponseWriter, r *http.Request) {
	b, ok := s.Hub.Blob(r.PathValue("name"))
	if !ok {
		if hub.Expected(r.PathValue("name")) {
			w.WriteHeader(http.StatusNoContent) // on its way
			return
		}
		s.fail(w, http.StatusNotFound, fmt.Errorf("no such data"))
		return
	}
	w.Header().Set("Content-Type", b.Type)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-At", strconv.FormatInt(b.At, 10))
	_, _ = w.Write(b.Data)
}

// maxSeries is enough for three series of every country that can be on the list.
const maxSeries = 128

// series returns one or more measurements, thinned to at most max points.
func (s *Server) series(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	names := strings.Split(q.Get("names"), ",")
	now := s.Env.Now().Unix()
	from, to := atoi(q.Get("from"), now-86400), atoi(q.Get("to"), now)
	most := int(min(4000, max(10, atoi(q.Get("max"), 600))))
	if len(names) > maxSeries {
		s.fail(w, http.StatusBadRequest, fmt.Errorf("ask for %d series or fewer", maxSeries))
		return
	}
	out := map[string][][2]float64{}
	for _, n := range names {
		p, err := s.Env.Store.Series(r.Context(), n, from, to)
		if err != nil {
			s.fail(w, http.StatusInternalServerError, err)
			return
		}
		out[n] = thin(p, most)
	}
	s.json(w, out)
}

// thin keeps the extremes of each stretch, so a short spike never vanishes
// from a chart just because the chart is narrow.
func thin(p []store.Point, most int) [][2]float64 {
	out := [][2]float64{}
	if len(p) <= most {
		for _, x := range p {
			out = append(out, [2]float64{float64(x.T), x.V})
		}
		return out
	}
	step := float64(len(p)) / float64(most/2)
	for i := 0.0; int(i) < len(p); i += step {
		part := p[int(i):min(len(p), max(int(i)+1, int(i+step)))]
		lo, hi := 0, 0
		for j := range part {
			if part[j].V < part[lo].V {
				lo = j
			}
			if part[j].V > part[hi].V {
				hi = j
			}
		}
		a, b := min(lo, hi), max(lo, hi)
		out = append(out, [2]float64{float64(part[a].T), part[a].V})
		if a != b {
			out = append(out, [2]float64{float64(part[b].T), part[b].V})
		}
	}
	return out
}

func atoi(s string, def int64) int64 {
	if v, err := strconv.ParseInt(s, 10, 64); err == nil {
		return v
	}
	return def
}

func (s *Server) country(w http.ResponseWriter, r *http.Request) {
	c := s.Env.Geo.ByISO3(r.PathValue("iso3"))
	if c == nil {
		s.fail(w, http.StatusNotFound, fmt.Errorf("no such country"))
		return
	}
	w.Header().Set("Cache-Control", "max-age=86400")
	w.Header().Set("Content-Type", "application/json")
	towns, first := s.Env.Geo.CitiesOf(c.ISO3), []geo.City{}
	if len(towns) > 0 {
		first = towns[:1]
	}
	_ = json.NewEncoder(w).Encode(struct {
		*geo.Country
		Towns int        `json:"towns"`
		First []geo.City `json:"first"` // the capital, whose clock stands for the country
	}{c, len(towns), first})
}

// watch changes which countries are followed besides the Theatres, and has
// the weather, the air and the sea trade of new ones looked up at once.
func (s *Server) watch(w http.ResponseWriter, r *http.Request) {
	var more []string
	err := json.NewDecoder(io.LimitReader(r.Body, 1000)).Decode(&more)
	if err == nil {
		err = s.Env.SetWatch(more)
	}
	if err != nil {
		s.fail(w, http.StatusBadRequest, err)
		return
	}
	for _, id := range []string{"openmeteo", "openmeteo-air", "trade"} {
		s.Hub.Wake(id)
	}
	s.Hub.Push("boot", len(more))
	s.json(w, map[string]int{"added": len(more)})
}

type remembered struct {
	until time.Time
	body  []byte
}

// remember keeps an answer for a while and drops those whose time is over.
// With live aircraft there is another one for every place that is looked at.
func (s *Server) remember(key string, body []byte, life time.Duration) {
	now := time.Now()
	s.memo.Range(func(k, v any) bool {
		if now.After(v.(*remembered).until) {
			s.memo.CompareAndDelete(k, v)
		}
		return true
	})
	s.memo.Store(key, &remembered{now.Add(life), body})
}

func (s *Server) city(life time.Duration, fetch func(context.Context, *sources.Env, geo.City) ([]byte, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c := s.Env.Geo.City(int(atoi(r.PathValue("id"), 0)))
		if c == nil {
			s.fail(w, http.StatusNotFound, fmt.Errorf("no such city"))
			return
		}
		s.lookup(w, r, func(ctx context.Context) (any, time.Duration, error) {
			b, err := fetch(ctx, s.Env, *c)
			return json.RawMessage(b), life, err
		})
	}
}

func (s *Server) sources(w http.ResponseWriter, _ *http.Request) {
	out := map[string]any{"feeds": s.Hub.Health(), "hosts": s.Env.HTTP.Usage(), "since": s.Hub.Since(), "cut": s.Hub.Cut()}
	// A damaged database that was set aside at the start took its history along.
	aside := []string{}
	old, _ := filepath.Glob(filepath.Join(filepath.Dir(s.Cache), "gios.db.damaged-*"))
	for _, f := range old {
		if !strings.HasSuffix(f, "-wal") && !strings.HasSuffix(f, "-shm") {
			aside = append(aside, filepath.Base(f))
		}
	}
	out["aside"] = aside
	s.json(w, out)
}

// ---------------------------------------------------------------- reports

func (s *Server) reports(w http.ResponseWriter, _ *http.Request) {
	days, err := s.Env.Store.ReportDays()
	if err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	s.json(w, map[string]any{"days": days, "desk": s.Desk.Status()})
}

func (s *Server) report(w http.ResponseWriter, r *http.Request) {
	b, err := s.Env.Store.Report(r.URL.Query().Get("day"))
	if err != nil {
		s.fail(w, http.StatusInternalServerError, err)
		return
	}
	if b == nil {
		s.fail(w, http.StatusNotFound, fmt.Errorf("no report for that day"))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(b)
}

func (s *Server) write(w http.ResponseWriter, _ *http.Request) {
	if !s.Desk.Request() {
		s.fail(w, http.StatusConflict, fmt.Errorf("a report is already being written"))
		return
	}
	s.json(w, s.Desk.Status())
}

// ---------------------------------------------------------------- files

func (s *Server) static(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if name == "" {
		name = "index.html"
	}
	if _, err := fs.Stat(s.UI, name); err != nil {
		http.NotFound(w, r)
		return
	}
	if strings.HasPrefix(name, "assets/") {
		w.Header().Set("Cache-Control", "max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	http.ServeFileFS(w, r, s.UI, name)
}
