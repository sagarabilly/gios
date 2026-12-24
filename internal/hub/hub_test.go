package hub

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"path/filepath"
	"testing"
	"time"

	"gios/internal/egress"
	"gios/internal/geo"
	"gios/internal/model"
	"gios/internal/sources"
	"gios/internal/store"
)

const t0 = int64(1_798_136_000)

var world = func() *geo.DB {
	g, err := geo.Load()
	if err != nil {
		panic(err)
	}
	return g
}()

type rig struct {
	*Hub
	t     *testing.T
	clock int64
	path  string
}

func newRig(t *testing.T) *rig {
	r := &rig{t: t, clock: t0, path: filepath.Join(t.TempDir(), "gios.db")}
	r.open()
	return r
}

func (r *rig) open() {
	st, err := store.Open(r.path)
	if err != nil {
		r.t.Fatal(err)
	}
	r.t.Cleanup(func() { st.Close() })
	r.Hub = New(&sources.Env{HTTP: egress.New(), Geo: world, Store: st, Now: func() time.Time { return time.Unix(r.clock, 0) }}, r.t.Logf)
	if err := r.Load(context.Background()); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) feed(src string, snapshot bool, events ...*event) {
	r.ingest(&sources.Source{ID: src, Snapshot: snapshot}, &sources.Result{Events: events})
	r.fold()
}

func quake(src, id string, mag float64) *event {
	return &event{ID: src + ":" + id, Src: src, Kind: model.Quake, Title: src, T0: t0, T1: t0, Geo: true, Lat: 38, Lon: 142, Mag: mag, Depth: 20}
}

func TestLateSourceKeepsTheIdentifier(t *testing.T) {
	r := newRig(t)
	c, stop := r.Subscribe()
	defer stop()
	r.feed("emsc", false, quake("emsc", "a", 6.0))
	r.feed("usgs", false, quake("usgs", "b", 6.2))
	var last struct {
		Up   []Light
		Gone []string
	}
	for range 2 {
		m := <-c
		if m.Kind != "delta" {
			t.Fatal(m.Kind)
		}
		last.Up, last.Gone = nil, nil
		if err := json.Unmarshal(m.Data, &last); err != nil {
			t.Fatal(err)
		}
	}
	if len(last.Up) != 1 || len(last.Gone) != 0 || last.Up[0].ID != "emsc:a" || last.Up[0].Src != "usgs" || last.Up[0].N != 2 || last.Up[0].Level != model.Caution {
		t.Errorf("delta %+v", last)
	}
	for _, id := range []string{"emsc:a", "usgs:b"} {
		if e, reports := r.Event(id); e == nil || e.ID != "emsc:a" || len(reports) != 2 {
			t.Errorf("%s resolves to %+v with %d reports", id, e, len(reports))
		}
	}
	// Nothing new: no delta.
	r.feed("usgs", false, quake("usgs", "b", 6.2))
	select {
	case m := <-c:
		t.Errorf("pushed an unchanged event: %s", m.Data)
	default:
	}
}

func TestMemorySurvivesRestart(t *testing.T) {
	r := newRig(t)
	r.feed("usgs", false, quake("usgs", "b", 6.2))
	r.ingest(&sources.Source{ID: "x"}, &sources.Result{Blobs: map[string]sources.Blob{"fires": {Type: "application/octet-stream", Data: []byte("a\nb"), At: 7}}})
	r.succeeded(&sources.Source{ID: "usgs", Feeds: []string{"usgs"}, Look: time.Hour, Every: time.Minute})
	r.persist()
	r.Store().Close()
	r.open()
	r.fold()
	if e, _ := r.Event("usgs:b"); e == nil || e.Level != model.Caution {
		t.Errorf("lost the event: %+v", e)
	}
	if b, ok := r.Blob("fires"); !ok || string(b.Data) != "a\nb" || b.At != 7 || b.Type != "application/octet-stream" {
		t.Errorf("blob came back as %+v", b)
	}
	if r.lastRun("usgs") != t0 || r.Since()["usgs"] != t0-3600 {
		t.Error("lost the schedule")
	}
}

func (r *rig) Store() *store.Store { return r.env.Store }

func TestFireKeepsBurningAsOneEvent(t *testing.T) {
	r := newRig(t)
	fire := func(id string, from, to int64, lat, mw float64) *event {
		return &event{ID: "firms:" + id, Src: "firms", Kind: model.Fire, Title: "Fire", Geo: true, Lat: lat, Lon: 20, T0: from, T1: to, Mag: mw, Unit: "MW"}
	}
	r.feed("firms", false, fire("d1", t0, t0+20*3600, 10, 900))
	r.feed("firms", false, fire("d2", t0+26*3600, t0+40*3600, 10.05, 2000), fire("other", t0+26*3600, t0+40*3600, 12, 500))
	r.feed("firms", false, fire("d0", t0-20*3600, t0-9*3600, 10.02, 300)) // history arriving late
	all := r.Events(func(e *event) bool { return e.Kind == model.Fire })
	if len(all) != 2 {
		t.Fatalf("%d fires, want 2", len(all))
	}
	e, _ := r.Event("firms:d1")
	if e == nil || e.T0 != t0-20*3600 || e.T1 != t0+40*3600 || e.Mag != 2000 {
		t.Errorf("%+v", e)
	}
}

func TestWarningsEndWhenDropped(t *testing.T) {
	r := newRig(t)
	w := func(id, title string, from, to int64) *event {
		return &event{ID: "nws:" + id, Src: "nws", Kind: model.Weather, Title: title, Geo: true, Lat: 40, Lon: -100, T0: from, T1: to, Open: true}
	}
	r.feed("nws", true, w("1", "Blizzard Warning, Iowa", t0-3600, t0+36000), w("2", "High Wind Warning, Utah", t0-3600, t0+36000))
	r.clock += 7200
	r.feed("nws", true, w("3", "Blizzard Warning, Iowa", t0+3600, t0+72000)) // same warning, new window
	all := r.Events(func(*event) bool { return true })
	if len(all) != 2 {
		t.Fatalf("%d warnings, want 2", len(all))
	}
	iowa, _ := r.Event("nws:1")
	utah, _ := r.Event("nws:2")
	if iowa == nil || !iowa.Open || iowa.T0 != t0-3600 || iowa.T1 != t0+72000 {
		t.Errorf("continuing warning: %+v", iowa)
	}
	if utah == nil || utah.Open || utah.T1 != r.clock {
		t.Errorf("dropped warning: %+v", utah)
	}
}

// NASA's event list still calls many fires from months ago open.
func TestLongSilentEventsAreOver(t *testing.T) {
	r := newRig(t)
	e := func(id string, kind model.Kind, silent int64) *event {
		return &event{ID: "eonet:" + id, Src: "eonet", Kind: kind, Title: id, Geo: true, Lat: 40, Lon: -100, T0: t0 - 90*day, T1: t0 - silent*day, Open: true}
	}
	for range 2 { // and each new delivery says so again
		r.feed("eonet", false, e("old fire", model.Fire, 20), e("fire", model.Fire, 3), e("drought", model.Drought, 20))
		for id, open := range map[string]bool{"old fire": false, "fire": true, "drought": true} {
			if got, _ := r.Event("eonet:" + id); got == nil || got.Open != open {
				t.Errorf("%s: %+v", id, got)
			}
		}
	}
}

func TestPartialDayNeverOverwritesAFullerOne(t *testing.T) {
	r := newRig(t)
	e := func(n float64, to int64) *event {
		return &event{ID: "gdelt:x", Src: "gdelt", Kind: model.Unrest, Title: "Protest", Geo: true, Lat: 1, Lon: 1, T0: t0, T1: to, Mag: n}
	}
	r.feed("gdelt", false, e(9, t0+100))
	r.feed("gdelt", false, e(4, t0+900))
	if got, _ := r.Event("gdelt:x"); got.Mag != 9 || got.T1 != t0+900 {
		t.Errorf("%+v", got)
	}
}

// TestCoverageBooks follows a feed through a history download, normal running
// and a long outage.
func TestCoverageBooks(t *testing.T) {
	r := newRig(t)
	live := &sources.Source{ID: "ioda", Feeds: []string{"ioda"}, Look: 72 * time.Hour, Every: 15 * time.Minute}
	past := &sources.Source{ID: "ioda-month", Feeds: []string{"ioda"}, Look: 30 * 24 * time.Hour, Once: true}
	since := func() int64 { return (r.clock - r.Since()["ioda"]) / 3600 }
	r.succeeded(live)
	if since() != 72 || !r.hole(past) {
		t.Errorf("first fetch: complete for %d h, history needed %v", since(), r.hole(past))
	}
	r.succeeded(past)
	if since() != 720 || r.hole(past) {
		t.Errorf("after history: %d h, needed %v", since(), r.hole(past))
	}
	for range 5 {
		r.clock += 15 * 60
		r.succeeded(live)
	}
	if since() != 721 || r.hole(past) {
		t.Errorf("running normally: %d h, needed %v", since(), r.hole(past))
	}
	r.clock += 6 * day // the computer was off for six days
	r.succeeded(live)
	if since() != 72 || !r.hole(past) {
		t.Errorf("after a gap: %d h, history needed %v", since(), r.hole(past))
	}
	r.succeeded(past)
	if since() != 720 || r.hole(past) {
		t.Errorf("after healing: %d h, needed %v", since(), r.hole(past))
	}
}

// TestAdvisoriesBecomeATrack: the hurricane centre only gives the current
// position. The path, the start and the peak have to be remembered here.
func TestAdvisoriesBecomeATrack(t *testing.T) {
	r := newRig(t)
	fix := func(at int64, lat, wind float64) *event {
		return &event{ID: "nhc:al012027", Src: "nhc", Kind: model.Storm, Title: "Hurricane Ana", T0: at, T1: at, Open: true, Geo: true, Lat: lat, Lon: -60, Mag: wind, Now: wind,
			Track: []model.TrackPoint{{T: at, Lat: lat, Lon: -60, Wind: wind}}}
	}
	r.feed("nhc", true, fix(t0, 15, 70))
	r.feed("nhc", true, fix(t0+6*3600, 16, 110))
	r.feed("nhc", true, fix(t0+6*3600, 16.1, 112)) // the same advisory, corrected
	r.feed("nhc", true, fix(t0+12*3600, 17, 60))
	r.open() // and it survives a restart
	r.fold()
	storms := func() []*event { return r.Events(func(e *event) bool { return e.Kind == model.Storm }) }
	if l := storms(); len(l) != 1 {
		t.Fatalf("%d storms", len(l))
	}
	e := storms()[0]
	if len(e.Track) != 3 || e.T0 != t0 || e.Mag != 112 || e.Now != 60 || e.Level != model.Advisory || e.Lat != 17 {
		t.Errorf("got %d fixes, start %d, peak %v, now %v, %v", len(e.Track), e.T0-t0, e.Mag, e.Now, e.Level)
	}
	if x := light(e); x.Worst == nil || x.Worst.Level != model.Warning || x.Now != 60 {
		t.Errorf("the interface is not told about the peak: %+v", x)
	}
	r.feed("nhc", true) // dropped from the list: it is over
	if e := storms()[0]; e.Open || e.Now != 0 || e.Level != model.Warning {
		t.Errorf("after the end: %+v", e)
	}
}

// TestHealthSurvivesARestart makes sure a restart neither forgets what a feed
// last reported nor calls a feed healthy that has been silent too long.
// TestLostConnection: without internet every feed asks again each minute, so
// GIOS is back a minute after the connection. One dead host changes nothing.
func TestLostConnection(t *testing.T) {
	r := newRig(t)
	dial := &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("no route")}
	fail := map[string]error{}
	var list []sources.Source
	for _, id := range []string{"a", "b", "c", "d"} {
		list = append(list, sources.Source{ID: id, Name: id, Every: time.Minute, Fetch: func(context.Context, *sources.Env) (*sources.Result, error) {
			return &sources.Result{}, fail[id]
		}})
	}
	r.enrol(list)
	round := func() {
		for i := range list {
			r.fetch(context.Background(), &list[i])
		}
	}
	fail["a"] = dial // one host is down for a long time
	for range 20 {
		round()
	}
	if r.offline() {
		t.Error("one dead host is not a lost connection")
	}
	for _, s := range list {
		fail[s.ID] = dial
	}
	round()
	if round(); !r.offline() {
		t.Error("nothing was reached twice over, which is a lost connection")
	}
	fail["b"] = errors.New("b answered HTTP 500") // even a bad answer proves the line works
	r.fetch(context.Background(), &list[1])
	if r.offline() {
		t.Error("a host answered, so the connection is back")
	}
}

func TestHealthSurvivesARestart(t *testing.T) {
	r := newRig(t)
	list := []sources.Source{{ID: "usgs", Name: "USGS", Every: time.Minute}, {ID: "firms", Name: "FIRMS", Every: time.Hour}, {ID: "who", Name: "WHO", Every: time.Hour}}
	r.enrol(list)
	r.succeeded(&list[0])
	r.succeeded(&list[1])
	r.note("usgs", func(x *Health) { x.Count, x.Took, x.Note = 42, 300, "a note" })
	r.persist()
	r.clock += 20 * 60
	r.open()
	r.enrol(list)
	by := map[string]Health{}
	for _, x := range r.Health() {
		by[x.ID] = x
	}
	if x := by["usgs"]; x.State != "waiting" || x.Last != t0 || x.Count != 42 || x.Note != "a note" {
		t.Errorf("a minute-by-minute feed after 20 minutes: %+v", x)
	}
	if x := by["firms"]; x.State != "ok" || x.Last != t0 {
		t.Errorf("an hourly feed after 20 minutes: %+v", x)
	}
	if x := by["who"]; x.State != "waiting" || x.Last != 0 {
		t.Errorf("a feed never read: %+v", x)
	}
}
