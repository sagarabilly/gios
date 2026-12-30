// Package hub keeps the live picture. It schedules every feed, folds new
// reports into fused events, reruns the correlation engine and tells the
// interface what changed.
package hub

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"math"
	"runtime/debug"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"gios/internal/correlate"
	"gios/internal/fusion"
	"gios/internal/geo"
	"gios/internal/journal"
	"gios/internal/model"
	"gios/internal/sources"
)

type event = model.Event

const (
	day  = int64(86400)
	year = 366 * day // how much history stays in memory
)

// keep limits kinds that pile up quickly and lose interest just as fast.
var keep = map[model.Kind]int64{model.News: 10 * day, model.Weather: 45 * day, model.Unrest: 120 * day}

// Hub is the shared state. Raw events are never modified once stored, so
// readers may hold on to them.
type Hub struct {
	Journal *journal.Journal // the logbook that people read; may be nil
	env     *sources.Env
	log     func(string, ...any) // the log file

	mu       sync.RWMutex
	raw      map[model.Kind]map[string]*event
	sum      map[string]uint64 // content hash of each raw report
	latest   map[string]string // continuing spells: source and title -> report id
	fused    map[model.Kind][]*event
	byID     map[string]*event
	alias    map[string]string // report id -> the event it belongs to
	print    map[string]uint64 // content hash of each fused event
	dirty    map[model.Kind]bool
	blobs    map[string]sources.Blob
	grid     *sources.Grid
	analysis *correlate.Analysis
	stale    bool // events changed since the last analysis
	seq      int64

	health  map[string]*Health
	order   []string
	wake    map[string]chan struct{}
	deaf    int              // attempts in a row, over all feeds, that reached nobody
	cut     int64            // since when the connection is known to be lost, or 0
	runs    map[string]int64 // last success per source
	before  map[string]int64 // the same of those that a new release sends out again
	since   map[string]int64 // when each feed's record became complete
	viewers int
	subs    map[chan Message]struct{}
	kick    chan struct{}
	disk    sync.Mutex       // held while a data set is written
	saved   map[string]int64 // when each short-lived data set was last written to disk
	told    map[string]int64 // when the journal last mentioned something that comes and goes
	said    map[string]int   // how online services last said they were
}

// Message is one push to the interface.
type Message struct {
	Kind string // delta, blob, health or analysis
	Data []byte
}

// New prepares an empty hub.
func New(env *sources.Env, logf func(string, ...any)) *Hub {
	return &Hub{
		env: env, log: logf, raw: map[model.Kind]map[string]*event{}, sum: map[string]uint64{}, latest: map[string]string{}, fused: map[model.Kind][]*event{},
		byID: map[string]*event{}, alias: map[string]string{}, print: map[string]uint64{}, dirty: map[model.Kind]bool{}, blobs: map[string]sources.Blob{},
		health: map[string]*Health{}, wake: map[string]chan struct{}{}, runs: map[string]int64{}, before: map[string]int64{}, since: map[string]int64{}, subs: map[chan Message]struct{}{}, kick: make(chan struct{}, 1), saved: map[string]int64{}, told: map[string]int64{}, said: map[string]int{},
	}
}

func (h *Hub) now() int64 { return h.env.Now().Unix() }

// Load restores everything the last session knew, so the first screen is full
// before a single request has gone out.
func (h *Hub) Load(ctx context.Context) error {
	events, err := h.env.Store.Events(ctx, h.now()-year)
	if err != nil {
		return err
	}
	h.mu.Lock()
	for _, e := range events {
		if k := keep[e.Kind]; (k == 0 || max(e.T1, e.T0) > h.now()-k) && sources.Renew(h.env, e) {
			h.put(e)
		}
	}
	sources.Remember(h.env)
	h.restore("runs", &h.runs)
	h.restore("since", &h.since)
	for _, name := range blobNames {
		if b, at, err := h.env.Store.GetKV("blob:" + name); err == nil && b != nil {
			head, data, _ := strings.Cut(string(b), "\n")
			kind, _, _ := strings.Cut(head, "; form=")
			b := sources.Blob{Type: kind, Data: []byte(data), At: at}
			if head != Label(name, kind) { // stored by an older version in another form
				if forms[name].mend == nil {
					delete(h.runs, forms[name].feed)
					continue
				}
				b.Data = forms[name].mend(b.Data)
			}
			h.blobs[name] = b
		}
	}
	if b, ok := h.blobs["gfs"]; ok {
		h.grid = sources.UnpackGrid(b.Data)
	}
	h.mu.Unlock()
	h.fold()
	return nil
}

var blobNames = []string{"fires", "gfs", "aurora", "cities", "kp-forecast", "solar", "cme", "neo", "satellites", "stats", "fx", "flights", "clouds", "sun",
	"metar", "airports", "sigmet", "faa", "buoys", "gauges", "co2", "ch4", "ice", "nino", "warming", "volcanoes", "cameras", "epic", "launches", "outlook27", "regions", "kev", "wiki", "advice", "displaced",
	"quotes", "fxnow", "exchanges", "yields", "debt", "policy", "outlook", "months", "food", "supply", "business",
	"ships", "wxships", "straits", "ports", "trade", "disruptions", "portcalls", "borders", "waterways", "alarms", "military", "power", "services", "dsn",
	"leaders", "elections", "habits", "heritage", "harvests", "goods", "plants"}

// forms counts how often the form of a stored data set has changed. What an
// older version has stored is mended, if it can be. Otherwise it is left
// behind, because the interface would not understand it, and the feed that
// fills it runs at once.
var forms = map[string]struct {
	changed int
	feed    string
	mend    func([]byte) []byte
}{"flights": {1, "opensky", nil}, "fx": {1, "fx", nil}, "airports": {1, "stations", sources.NameAirports}}

// Label is the first line of a stored data set: the kind of data and its form.
func Label(name, kind string) string {
	if n := forms[name].changed; n > 0 {
		return fmt.Sprintf("%s; form=%d", kind, n)
	}
	return kind
}

// Expected reports whether a shared data set exists, even if it has not
// arrived yet.
func Expected(name string) bool { return slices.Contains(blobNames, name) }

func (h *Hub) restore(key string, v any) {
	if b, _, err := h.env.Store.GetKV(key); err == nil && b != nil {
		_ = json.Unmarshal(b, v)
	}
}

func (h *Hub) save(key string, v any) {
	b, err := json.Marshal(v)
	if err == nil {
		err = h.env.Store.SetKV(key, h.now(), b)
	}
	if err != nil {
		h.trouble("saving %s: %v", key, err)
	}
}

// ---------------------------------------------------------------- intake

func contentHash(e *event) uint64 {
	f := fnv.New64a()
	b, _ := json.Marshal(e)
	f.Write(b)
	return f.Sum64()
}

// spells are feeds that describe an ongoing state under a new identifier each
// time the window they look at moves.
var spells = map[string]bool{"nws": true, "wmo": true, "bmkgw": true, "openmeteo-air": true, "ioda": true}

// put stores one raw report and reports whether anything changed.
func (h *Hub) put(e *event) bool {
	e.Title = model.Tidy(e.Kind, e.Title)
	c := contentHash(e)
	if h.sum[e.ID] == c {
		return false
	}
	if h.raw[e.Kind] == nil {
		h.raw[e.Kind] = map[string]*event{}
	}
	h.raw[e.Kind][e.ID], h.sum[e.ID] = e, c
	h.dirty[e.Kind] = true
	if spells[e.Src] {
		key := e.Src + "|" + e.Title
		if old := h.raw[e.Kind][h.latest[key]]; old == nil || old.T1 <= e.T1 {
			h.latest[key] = e.ID
		}
	}
	return true
}

func gap(a, b *event) int64 {
	return max(0, max(a.T0, b.T0)-min(max(a.T1, a.T0), max(b.T1, b.T0)))
}

// adopt recognises a new report as the continuation of an earlier one, so a
// long fire or outage stays one event with one history.
func (h *Hub) adopt(e *event, taken map[string]bool) (keep, archive *event) {
	pool := h.raw[e.Kind]
	join := func(old *event) *event {
		if max(old.T1, old.T0) > max(e.T1, e.T0) { // history arriving late only extends the start
			c := *old
			c.T0 = min(old.T0, e.T0)
			return &c
		}
		c := *e
		c.ID, c.T0 = old.ID, min(old.T0, e.T0)
		return &c
	}
	switch {
	case e.Src == "gvp" || e.Src == "hans":
		if old := pool[e.ID]; old != nil {
			return fusion.Continue(old, e)
		}
	case e.Src == "nhc":
		// Each advisory gives one position. Strung together they are the track.
		if old := pool[e.ID]; old != nil && old.T1 <= e.T1 && len(e.Track) > 0 {
			c := *e
			c.T0, c.Mag, c.Track = min(old.T0, e.T0), math.Max(old.Mag, e.Mag), slices.Clone(old.Track)
			if n := len(c.Track); n > 0 && c.Track[n-1].T >= e.Track[0].T {
				c.Track = c.Track[:n-1]
			}
			c.Track = append(c.Track, e.Track...)
			return &c, nil
		}
	case spells[e.Src]:
		if old := pool[h.latest[e.Src+"|"+e.Title]]; old != nil && old.ID != e.ID && gap(old, e) <= 6*3600 {
			return join(old), nil
		}
	case e.Src == "gdelt":
		// Events are grouped by day, and a download may hold only part of one.
		// The fuller count stands.
		if old := pool[e.ID]; old != nil && old.Mag > e.Mag {
			c := *old
			c.T0, c.T1 = min(old.T0, e.T0), max(old.T1, e.T1)
			return &c, nil
		}
	case e.Src == "firms":
		var best *event
		near := 15.0
		for _, old := range pool {
			if old.Src != "firms" || taken[old.ID] || math.Abs(old.Lat-e.Lat) > 0.14 || gap(old, e) > 36*3600 {
				continue
			}
			if d := geo.Km(old.Lat, old.Lon, e.Lat, e.Lon); d < near || (d == near && best != nil && old.ID < best.ID) {
				best, near = old, d
			}
		}
		if best != nil {
			return join(best), nil
		}
	}
	return e, nil
}

// lapsed tells whether an event that is officially still open has gone without
// news for so long that it must be over. NASA's EONET, for one, still lists
// wildfires from last spring as open.
func lapsed(e *event, now int64) bool {
	quiet, heard := int64(14*day), max(e.T0, e.T1, e.Upd)
	switch e.Kind {
	case model.Drought:
		quiet = 45 * day
	case model.Storm: // while one lasts, its place is told every 6 to 12 hours
		quiet, heard = 2*day, max(e.T0, e.T1)
	}
	return e.Open && heard < now-quiet
}

// ingest folds one fetch result into the picture and onto disk, and counts the
// events that are new or different.
func (h *Hub) ingest(s *sources.Source, r *sources.Result) int {
	now := h.now()
	var changed []*event
	present := map[string]bool{}
	sort.SliceStable(r.Events, func(i, j int) bool { return r.Events[i].T0 < r.Events[j].T0 })
	h.mu.Lock()
	for _, e := range r.Events {
		e, past := h.adopt(e, present)
		if lapsed(e, now) {
			e.Open = false
		}
		present[e.ID] = true
		for _, x := range []*event{past, e} {
			if x != nil && h.put(x) {
				changed = append(changed, x)
			}
		}
	}
	// Some feeds are a full list of what is in force now. Anything that has
	// dropped off it has ended, whatever expiry it once carried.
	if s.Snapshot && !r.Same {
		for _, pool := range h.raw {
			for id, e := range pool {
				if e.Src == s.ID && e.Open && !present[id] {
					c := *e
					c.Open, c.T1 = false, max(c.T0, min(c.T1, now))
					if h.put(&c) {
						changed = append(changed, &c)
					}
				}
			}
		}
	}
	was := map[string][]byte{}
	for name, b := range r.Blobs {
		old := h.blobs[name]
		if b.Turn > 0 && b.Turn < old.Turn { // overtaken by another feed's version, which has all of this
			delete(r.Blobs, name)
			continue
		}
		was[name], h.blobs[name] = old.Data, b
	}
	if r.Grid != nil {
		h.grid = r.Grid
		h.stale = true
	}
	h.mu.Unlock()

	if err := h.env.Store.PutEvents(changed); err != nil {
		h.trouble("storing events from %s: %v", s.ID, err)
	}
	if err := h.env.Store.PutSamples(r.Samples); err != nil {
		h.trouble("storing samples from %s: %v", s.ID, err)
	}
	for name, b := range r.Blobs {
		if b.Brief && s.Every < seldom {
			h.shelve(name, now)
		} else {
			h.write(name)
		}
		h.push("blob", map[string]any{"name": name, "at": b.At})
		h.remark(name, was[name], b.Data)
	}
	if len(r.Ticks) > 0 {
		h.push("tick", map[string]any{"t": now, "q": r.Ticks})
	}
	if len(changed) > 0 {
		select {
		case h.kick <- struct{}{}:
		default:
		}
	}
	return len(changed)
}

// A data set that keeps changing goes to disk once in a while, unless it has
// just got something from a feed that comes seldom: after a restart that would
// be missing until its next time.
const (
	brief  = 900 // seconds
	seldom = 30 * time.Minute
)

// shelve writes a data set to disk, or holds it back if that was just done.
func (h *Hub) shelve(name string, now int64) {
	h.mu.Lock()
	wait := now-h.saved[name] < brief
	if !wait {
		h.saved[name] = now
	}
	h.mu.Unlock()
	if !wait {
		h.write(name)
	}
}

// write keeps a data set for the next start: one at a time and always as it is
// now, so that the last version on disk is never an older one.
func (h *Hub) write(name string) {
	h.disk.Lock()
	defer h.disk.Unlock()
	h.mu.RLock()
	b := h.blobs[name]
	h.mu.RUnlock()
	if err := h.env.Store.SetKV("blob:"+name, b.At, append([]byte(Label(name, b.Type)+"\n"), b.Data...)); err != nil {
		h.trouble("storing %s: %v", name, err)
	}
}

// flush writes what has been held back for so many seconds.
func (h *Hub) flush(held int64) {
	late := []string{}
	now := h.now()
	h.mu.Lock()
	for name, at := range h.saved {
		if now-at >= held && h.blobs[name].At >= at { // it may have changed in the second in which it was written
			late, h.saved[name] = append(late, name), now
		}
	}
	h.mu.Unlock()
	for _, name := range late {
		h.write(name)
	}
}

// ---------------------------------------------------------------- folding

// fold merges the kinds that changed and pushes the difference.
func (h *Hub) fold() {
	h.mu.Lock()
	work := map[model.Kind][]*event{}
	for k := range h.dirty {
		l := make([]*event, 0, len(h.raw[k]))
		for _, e := range h.raw[k] {
			l = append(l, e)
		}
		work[k] = l
	}
	h.dirty = map[model.Kind]bool{}
	h.mu.Unlock()
	if len(work) == 0 {
		return
	}
	merged := map[model.Kind][]*event{}
	for k, l := range work {
		sort.Slice(l, func(i, j int) bool { return l[i].ID < l[j].ID })
		if err := model.Guard(func() error {
			all := fusion.Merge(k, l)
			for _, e := range all {
				fusion.Grade(e, h.env.Geo)
			}
			merged[k] = all
			return nil
		}); err != nil {
			h.trouble("events of the kind %s stay as they were: %v", k, err)
		}
	}

	h.mu.Lock()
	up, gone := []*event{}, []string{}
	levels := map[string]model.Level{}
	for k, l := range merged {
		h.keepIDs(l)
		before := map[string]bool{}
		for _, e := range h.fused[k] {
			before[e.ID], levels[e.ID] = true, e.Level
			delete(h.byID, e.ID)
		}
		for _, e := range l {
			h.byID[e.ID] = e
			for _, r := range e.Reports {
				h.alias[r] = e.ID
			}
			// The fused event is a pure function of its reports.
			f := fnv.New64a()
			for _, r := range e.Reports {
				f.Write(binary.LittleEndian.AppendUint64(nil, h.sum[r]))
			}
			if p := f.Sum64(); h.print[e.ID] != p || !before[e.ID] {
				h.print[e.ID] = p
				up = append(up, e)
			}
			delete(before, e.ID)
		}
		for id := range before {
			gone = append(gone, id)
			delete(h.print, id)
		}
		h.fused[k] = l
	}
	if len(up)+len(gone) == 0 { // the count moves only with what is sent, or every page would reload
		h.mu.Unlock()
		return
	}
	h.stale = true
	h.seq++
	seq := h.seq
	h.mu.Unlock()
	h.push("delta", map[string]any{"seq": seq, "up": lights(up), "gone": gone})
	if seq > 1 { // the first round is the memory of the last session
		h.tell(up, levels)
	}
}

// keepIDs gives a fused event the identifier it had before, even if a better
// source has since taken over its description.
func (h *Hub) keepIDs(l []*event) {
	taken := map[string]bool{}
	var rest []*event
	for _, e := range l {
		kept := false
		for _, r := range e.Reports {
			if h.alias[r] == r && !taken[r] {
				e.ID, kept = r, true
				taken[r] = true
				break
			}
		}
		if !kept {
			rest = append(rest, e)
		}
	}
	for _, e := range rest {
		if taken[e.ID] {
			for _, r := range e.Reports {
				if !taken[r] {
					e.ID = r
					break
				}
			}
		}
		taken[e.ID] = true
	}
}

// Light is what the interface needs to draw and list an event. The rest is
// fetched when someone opens it.
type Light struct {
	ID    string             `json:"id"`
	Src   string             `json:"src"`
	N     int                `json:"n,omitempty"` // reports, when more than one
	Kind  model.Kind         `json:"kind"`
	Sub   string             `json:"sub,omitempty"`
	Title string             `json:"title"`
	T0    int64              `json:"t0"`
	T1    int64              `json:"t1"`
	Open  bool               `json:"open,omitempty"`
	Geo   bool               `json:"geo,omitempty"`
	Lat   float64            `json:"lat"`
	Lon   float64            `json:"lon"`
	R     float64            `json:"r,omitempty"`
	ISO3  string             `json:"iso3,omitempty"`
	Mag   float64            `json:"mag,omitempty"`
	Now   float64            `json:"now,omitempty"`
	Unit  string             `json:"unit,omitempty"`
	Depth float64            `json:"depth,omitempty"`
	Level model.Level        `json:"level"`
	Why   string             `json:"why,omitempty"`
	Worst *Worst             `json:"worst,omitempty"`
	Tag   string             `json:"tag,omitempty"` // newsroom or issuing centre
	Track []model.TrackPoint `json:"track,omitempty"`
}

// Worst is how an ongoing event was graded at its strongest, where that differs.
type Worst struct {
	Level model.Level `json:"level"`
	Why   string      `json:"why"`
}

func light(e *event) Light {
	l := Light{ID: e.ID, Src: e.Src, Kind: e.Kind, Title: e.Title, T0: e.T0, T1: e.T1, Open: e.Open, Geo: e.Geo, Lat: e.Lat, Lon: e.Lon, R: e.Radius, ISO3: e.ISO3,
		Mag: e.Mag, Now: e.Now, Unit: e.Unit, Depth: e.Depth, Level: e.Level, Why: e.Why, Track: e.Track}
	if e.Now > 0 {
		if level, why := fusion.AtWorst(e); level != e.Level || why != e.Why {
			l.Worst = &Worst{level, why}
		}
	}
	if len(e.Reports) > 1 {
		l.N = len(e.Reports)
	}
	l.Sub, _ = e.Props["sub"].(string)
	l.Tag, _ = e.Props["outlet"].(string)
	return l
}

func lights(l []*event) []Light {
	out := make([]Light, len(l))
	for i, e := range l {
		out[i] = light(e)
	}
	return out
}

// tidy closes events nobody has updated in a long time and forgets what has
// aged out of memory.
func (h *Hub) tidy() {
	now := h.now()
	var changed []*event
	h.mu.Lock()
	for k, pool := range h.raw {
		limit := year
		if n := keep[k]; n > 0 {
			limit = n
		}
		for id, e := range pool {
			switch {
			case max(e.T1, e.T0) < now-limit:
				delete(pool, id)
				delete(h.sum, id)
				h.dirty[k] = true
			case lapsed(e, now):
				c := *e
				c.Open = false
				if h.put(&c) {
					changed = append(changed, &c)
				}
			}
		}
	}
	h.mu.Unlock()
	if err := h.env.Store.PutEvents(changed); err != nil {
		h.trouble("closing stale events: %v", err)
	}
	if err := h.env.Store.Prune(h.env.Now(), 400); err != nil {
		h.trouble("pruning: %v", err)
	}
}

// ---------------------------------------------------------------- analysis

func (h *Hub) analyse() {
	h.mu.Lock()
	if !h.stale {
		h.mu.Unlock()
		return
	}
	h.stale = false
	in := correlate.Input{Now: h.now(), Geo: h.env.Geo, Since: map[string]int64{}}
	for _, l := range h.fused {
		in.Events = append(in.Events, l...)
	}
	for f, t := range h.since {
		in.Since[f] = max(t, in.Now-year+day)
	}
	if h.grid != nil {
		in.Wind, in.WindAt = h.grid.Wind, h.grid.T
	}
	h.mu.Unlock()
	var a *correlate.Analysis
	if err := model.Guard(func() error { a = correlate.Run(in); return nil }); err != nil {
		h.trouble("the links stay as they were: %v", err)
		return
	}
	h.mu.Lock()
	was := h.analysis
	h.analysis = a
	h.mu.Unlock()
	h.links(a, was)
	h.push("analysis", map[string]any{"at": a.At, "shown": a.Audit.Shown, "tests": a.Audit.Tests})
}

// ---------------------------------------------------------------- reading

// Snapshot is every event in memory with the sequence number deltas follow.
func (h *Hub) Snapshot() (int64, []Light) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := []Light{} // a list even when empty, as on a first launch
	for _, k := range model.Kinds {
		out = append(out, lights(h.fused[k.Kind])...)
	}
	return h.seq, append(out, lights(h.fused[model.News])...)
}

// Events returns the fused events that pass the filter.
func (h *Hub) Events(pick func(*event) bool) []*event {
	h.mu.RLock()
	defer h.mu.RUnlock()
	var out []*event
	for _, l := range h.fused {
		for _, e := range l {
			if pick(e) {
				out = append(out, e)
			}
		}
	}
	return out
}

// Event finds an event by its own identifier or that of any report inside it.
func (h *Hub) Event(id string) (*event, []*event) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	e := h.byID[id]
	if e == nil {
		e = h.byID[h.alias[id]]
	}
	if e == nil {
		return nil, nil
	}
	var reports []*event
	for _, r := range e.Reports {
		if x := h.raw[e.Kind][r]; x != nil {
			reports = append(reports, x)
		}
	}
	return e, reports
}

// Analysis is the latest engine run, or nil before the first.
func (h *Hub) Analysis() *correlate.Analysis {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.analysis
}

// Blob returns a prepared payload.
func (h *Hub) Blob(name string) (sources.Blob, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	b, ok := h.blobs[name]
	return b, ok
}

// Since lists when each feed's record became complete.
func (h *Hub) Since() map[string]int64 {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := map[string]int64{}
	for k, v := range h.since {
		out[k] = v
	}
	return out
}

// ---------------------------------------------------------------- subscribers

// Subscribe registers a viewer. Feeds that only matter on screen wake up with
// the first one and rest after the last.
func (h *Hub) Subscribe() (<-chan Message, func()) {
	c := make(chan Message, 64)
	h.mu.Lock()
	h.subs[c] = struct{}{}
	h.viewers++
	first := h.viewers == 1
	h.mu.Unlock()
	if first {
		h.wakeIdle()
	}
	return c, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if _, ok := h.subs[c]; ok {
			delete(h.subs, c)
			close(c)
		}
		h.viewers--
	}
}

// Push sends a message to every open window.
func (h *Hub) Push(kind string, v any) { h.push(kind, v) }

func (h *Hub) push(kind string, v any) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.subs) == 0 {
		return
	}
	b, err := json.Marshal(v)
	if err != nil {
		h.log("encoding %s: %v", kind, err) // not the journal, which is pushed as well
		return
	}
	for c := range h.subs {
		select {
		case c <- Message{kind, b}:
		default: // too slow: drop the connection, the page reconnects and resyncs
			delete(h.subs, c)
			close(c)
		}
	}
}

// Run starts every feed and blocks until the context ends.
func (h *Hub) Run(ctx context.Context) {
	h.analyse()
	var wg sync.WaitGroup
	h.start(ctx, &wg)
	folds, thinks, tidies, saves := time.NewTicker(1500*time.Millisecond), time.NewTicker(40*time.Second), time.NewTicker(2*time.Hour), time.NewTicker(time.Minute)
	settled := time.After(4 * time.Minute) // once the history downloads are in
	pending, first := false, true
	for {
		select {
		case <-ctx.Done():
			wg.Wait()
			h.flush(0)
			h.persist()
			return
		case <-h.kick:
			pending = true
		case <-folds.C:
			if pending {
				pending = false
				h.fold()
				if first && time.Since(started) > 20*time.Second { // do not make the first screen wait
					first = false
					go h.analyse()
				}
			}
		case <-thinks.C:
			h.analyse()
		case <-settled:
			h.tidy()
			pending = true
			go debug.FreeOSMemory() // a first launch has just read months of history
		case <-tidies.C:
			h.tidy()
			pending = true
		case <-saves.C:
			h.persist()
		}
	}
}

var started = time.Now()
