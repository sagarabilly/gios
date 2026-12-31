package hub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"gios/internal/correlate"
	"gios/internal/egress"
	"gios/internal/geo"
	"gios/internal/journal"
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
	r.done(&sources.Source{ID: "usgs", Feeds: []string{"usgs"}, Look: time.Hour, Every: time.Minute})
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

// done books a visit that brought no more than the feed always brings.
func (r *rig) done(s *sources.Source) { r.succeeded(s, s.Look) }

// TestOldFormsAreLeftBehind: after an update the disk still holds what the
// older version stored. A data set whose form has changed must not reach the
// interface, which would look for columns that are not there.
func TestOldFormsAreLeftBehind(t *testing.T) {
	r := newRig(t)
	put := func(name, text string) {
		if err := r.Store().SetKV("blob:"+name, r.clock-60, []byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	put("flights", "application/json\n{\"t\":1,\"call\":[\"KLM1\"]}") // as an early build wrote it
	put("power", "application/json\n{\"form\":\"as ever\"}")
	put("airports", "application/json\n{\"WIII\":[\"Jakarta, Hatta International\",\"CGK\",\"IDN\"]}")
	r.done(&sources.Source{ID: "opensky", Every: time.Hour, Rev: 2}) // yet the feed has run, as when someone went back to that build for a while
	r.done(&sources.Source{ID: "power-gb", Every: time.Hour})
	r.save("runs", r.runs)
	r.Store().Close()
	r.open()
	if b, ok := r.Blob("flights"); ok {
		t.Errorf("hands out an old form: %s", b.Data)
	}
	if r.lastRun("opensky") != 0 || r.lastRun("power-gb") == 0 {
		t.Errorf("last runs %d and %d: only the feed of what was left behind must run again", r.lastRun("opensky"), r.lastRun("power-gb"))
	}
	if b, ok := r.Blob("power"); !ok || b.Type != "application/json" || string(b.Data) != `{"form":"as ever"}` {
		t.Errorf("lost what has not changed: %v %s %q", ok, b.Type, b.Data)
	}
	if b, ok := r.Blob("airports"); !ok || string(b.Data) != `{"WIII":["Jakarta, Soekarno-Hatta International","CGK","IDN"]}` {
		t.Errorf("did not mend what could be mended: %v %q", ok, b.Data)
	}

	// What this version stores comes back after a restart, with its plain type.
	src := &sources.Source{ID: "opensky", Every: time.Hour}
	r.ingest(src, &sources.Result{Blobs: map[string]sources.Blob{"flights": {Type: "application/json", Data: []byte(`{"dst":[]}`), At: r.clock}}})
	r.Store().Close()
	r.open()
	if b, ok := r.Blob("flights"); !ok || b.Type != "application/json" || string(b.Data) != `{"dst":[]}` {
		t.Errorf("lost its own: %v %s %q", ok, b.Type, b.Data)
	}
	for name, f := range forms {
		if !slices.Contains(blobNames, name) || !slices.ContainsFunc(sources.All(), func(s sources.Source) bool { return s.ID == f.feed }) {
			t.Errorf("%s has a form but is never loaded, or no feed is called %s", name, f.feed)
		}
	}
}

// TestFastDataOutlivesARestart: what changes every minute is not written every
// minute, yet neither a pause nor a slow feed's share of it may be lost.
func TestFastDataOutlivesARestart(t *testing.T) {
	r := newRig(t)
	fast, slow := &sources.Source{ID: "fast", Every: time.Minute}, &sources.Source{ID: "slow", Every: time.Hour}
	say := func(s *sources.Source, words string) {
		r.clock += 60
		r.ingest(s, &sources.Result{Blobs: map[string]sources.Blob{"power": {Type: "text/plain", Data: []byte(words), At: r.clock, Brief: true}}})
	}
	kept := func() string {
		b, _, _ := r.Store().GetKV("blob:power")
		_, words, _ := strings.Cut(string(b), "\n")
		return words
	}
	say(fast, "one")
	say(fast, "two")
	if kept() != "one" {
		t.Errorf("on disk after two minutes: %q", kept())
	}
	say(slow, "three, with what comes every hour")
	if kept() != "three, with what comes every hour" {
		t.Errorf("a slow feed's word is not on disk: %q", kept())
	}
	say(fast, "four")
	r.flush(brief)
	if strings.HasPrefix(kept(), "four") {
		t.Error("written again after a minute")
	}
	r.flush(0) // as when GIOS closes
	if kept() != "four" {
		t.Errorf("lost at the end: %q", kept())
	}
}

// TestTheNewestVersionWins: two feeds that fill the same data set may be ready
// at the same moment, and then the version made first arrives last.
func TestTheNewestVersionWins(t *testing.T) {
	r := newRig(t)
	fast, slow := &sources.Source{ID: "fast", Every: time.Minute}, &sources.Source{ID: "slow", Every: time.Hour}
	say := func(s *sources.Source, words string, turn int64) {
		r.ingest(s, &sources.Result{Blobs: map[string]sources.Blob{"power": {Type: "text/plain", Data: []byte(words), At: r.clock, Brief: true, Turn: turn}}})
	}
	holds := func(want string) {
		t.Helper()
		b, _ := r.Blob("power")
		kept, _, _ := r.Store().GetKV("blob:power")
		if _, disk, _ := strings.Cut(string(kept), "\n"); string(b.Data) != want || disk != want {
			t.Errorf("%q in memory and %q on disk, not %q", b.Data, disk, want)
		}
	}
	say(slow, "France and Norway", 2)
	say(slow, "France", 1)
	holds("France and Norway")
	say(fast, "France", 1)
	holds("France and Norway")
	r.Store().Close()
	r.open() // what is read back from disk has no turn, and gives way to anything new
	say(slow, "Norway", 1)
	holds("Norway")
	// Everything within the second in which it was last written is written at the end.
	say(fast, "Norway and Spain", 2)
	say(fast, "Norway, Spain and Japan", 3)
	r.flush(0)
	holds("Norway, Spain and Japan")
}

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
		r.feed("eonet", false, e("old fire", model.Fire, 20), e("fire", model.Fire, 3), e("drought", model.Drought, 20), e("storm", model.Storm, 1), e("old storm", model.Storm, 3))
		for id, open := range map[string]bool{"old fire": false, "fire": true, "drought": true, "storm": true, "old storm": false} {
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
	r.done(live)
	if since() != 72 || !r.hole(past) {
		t.Errorf("first fetch: complete for %d h, history needed %v", since(), r.hole(past))
	}
	r.done(past)
	if since() != 720 || r.hole(past) {
		t.Errorf("after history: %d h, needed %v", since(), r.hole(past))
	}
	for range 5 {
		r.clock += 15 * 60
		r.done(live)
	}
	if since() != 721 || r.hole(past) {
		t.Errorf("running normally: %d h, needed %v", since(), r.hole(past))
	}
	r.clock += 6 * day // the computer was off for six days
	r.done(live)
	if since() != 72 || !r.hole(past) {
		t.Errorf("after a gap: %d h, history needed %v", since(), r.hole(past))
	}
	r.done(past)
	if since() != 720 || r.hole(past) {
		t.Errorf("after healing: %d h, needed %v", since(), r.hole(past))
	}
	r.clock += 6 * day // off again, but now the answer itself reaches back to where the record ends
	r.succeeded(live, 6*24*time.Hour)
	if since() != 720+6*24 || r.hole(past) {
		t.Errorf("after a gap that was filled: %d h, history needed %v", since(), r.hole(past))
	}
	for late, want := range map[int64]int64{60: 720, 6 * day: 72} { // the history is there before the feed answers for the first time
		r = newRig(t)
		r.done(past)
		r.persist()
		r.clock += late
		r.open()
		r.done(live)
		if since() != want || r.hole(past) != (want == 72) {
			t.Errorf("first answer %d s after the history: %d h, needed %v", late, since(), r.hole(past))
		}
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
	for _, id := range []string{"a", "b", "own", "c", "d"} {
		list = append(list, sources.Source{ID: id, Name: id, Every: time.Minute, Own: id == "own", Fetch: func(context.Context, *sources.Env) (*sources.Result, error) {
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
		if !s.Own { // what is kept inside the program always answers, and proves nothing
			fail[s.ID] = dial
		}
	}
	round()
	told, stop := r.Subscribe()
	defer stop()
	line := func() (cut int64) { // what the window was told last about the line
		cut = -1
		for {
			select {
			case m := <-told:
				if x := (map[string]int64{}); m.Kind == "line" && json.Unmarshal(m.Data, &x) == nil {
					cut = x["cut"]
				}
			default:
				return cut
			}
		}
	}
	if round(); !r.offline() {
		t.Error("nothing was reached twice over, which is a lost connection")
	}
	if c := line(); c != r.clock || r.Cut() != c {
		t.Errorf("the window heard %d, the hub says %d, want %d", c, r.Cut(), r.clock)
	}
	fail["b"] = errors.New("b answered HTTP 500") // even a bad answer proves the line works
	r.fetch(context.Background(), &list[1])
	if r.offline() {
		t.Error("a host answered, so the connection is back")
	}
	if c := line(); c != 0 || r.Cut() != 0 {
		t.Errorf("the line is mended, but the window heard %d and the hub says %d", c, r.Cut())
	}
}

func TestOneBrokenAnswerIsNoAlarm(t *testing.T) {
	r := newRig(t)
	r.keepJournal()
	var bad error
	list := []sources.Source{{ID: "a", Name: "A", Every: time.Minute, Fetch: func(context.Context, *sources.Env) (*sources.Result, error) { return &sources.Result{}, bad }}}
	r.enrol(list)
	try := func(err error) { bad = err; r.fetch(context.Background(), &list[0]) }
	loud := func() (out []string) {
		for _, e := range r.Journal.All() {
			if e.Level > journal.Routine {
				out = append(out, e.Text)
			}
		}
		return out
	}
	broken := errors.New("unexpected end of JSON input")
	try(broken)
	try(nil)
	if l := loud(); len(l) != 0 {
		t.Errorf("one slip was reported: %q", l)
	}
	for range 3 {
		try(broken)
	}
	try(nil)
	if l := loud(); !slices.Equal(l, []string{"A failed twice: unexpected end of JSON input", "A answers again after 3 failed tries"}) {
		t.Errorf("%q", l)
	}
	if a, b, c := patience(time.Minute, 1), patience(time.Minute, 2), patience(time.Minute, 20); a != 30*time.Second || b != 2*time.Minute || c != time.Hour {
		t.Errorf("waits %v, %v, %v", a, b, c)
	}
}

// TestOneFeedRunsAnother: always, or because of what one answer says.
func TestOneFeedRunsAnother(t *testing.T) {
	r := newRig(t)
	then := ""
	answer := func(context.Context, *sources.Env) (*sources.Result, error) { return &sources.Result{Then: then}, nil }
	list := []sources.Source{{ID: "a", Every: time.Minute, Fetch: answer}, {ID: "b", Every: time.Minute, Then: "c", Fetch: answer}, {ID: "c", Every: time.Minute}}
	r.enrol(list)
	for _, c := range []struct {
		runs       int
		says, want string
	}{{0, "", ""}, {0, "c", "c"}, {0, "nobody", ""}, {1, "", "c"}} {
		then = c.says
		r.fetch(context.Background(), &list[c.runs])
		woken := ""
		for id, w := range r.wake {
			select {
			case <-w:
				woken += id
			default:
			}
		}
		if woken != c.want {
			t.Errorf("%s says %q: %q runs, want %q", list[c.runs].ID, c.says, woken, c.want)
		}
	}
}

func TestHealthSurvivesARestart(t *testing.T) {
	r := newRig(t)
	list := []sources.Source{{ID: "usgs", Name: "USGS", Every: time.Minute}, {ID: "firms", Name: "FIRMS", Every: time.Hour}, {ID: "who", Name: "WHO", Every: time.Hour}}
	r.enrol(list)
	r.done(&list[0])
	r.done(&list[1])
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

// lines is what the journal says, one string per entry.
func (r *rig) lines(cat string) (out []string) {
	for _, e := range r.Journal.All() {
		if e.Cat == cat {
			out = append(out, e.Text)
		}
	}
	return out
}

func (r *rig) keepJournal() {
	r.t.Helper()
	j, err := journal.Open(r.env.Store, r.env.Now)
	if err != nil {
		r.t.Fatal(err)
	}
	r.Journal = j
}

func TestJournalTellsOnlyOfLinksBeyondCoincidence(t *testing.T) {
	r := newRig(t)
	r.keepJournal()
	rel := func(id string, g correlate.Grade) correlate.Relation {
		return correlate.Relation{ID: id, Grade: g, Statement: id}
	}
	first := &correlate.Analysis{Relations: []correlate.Relation{rel("known", correlate.Stated)}}
	next := &correlate.Analysis{Relations: append(first.Relations, rel("luck", correlate.Chance), rel("aftershock", correlate.Sequence), rel("headline", correlate.Coverage), rel("shock", correlate.Stated), rel("flood", correlate.Consistent))}
	r.links(first, nil)
	r.links(next, first)
	r.links(next, next)
	if l := r.lines("engine"); len(l) != 4 || l[2] != "New link: shock" || l[3] != "New link: flood" {
		t.Errorf("%q", l)
	}
}

func TestJournalTellsOfNewAndWorseEvents(t *testing.T) {
	r := newRig(t)
	r.keepJournal()
	r.feed("usgs", false, quake("usgs", "old", 6.5)) // the first round is memory
	if l := r.lines("event"); len(l) != 0 {
		t.Fatalf("the memory of the last session was told as news: %q", l)
	}
	small, big, late := quake("usgs", "small", 4.1), quake("usgs", "big", 5.7), quake("usgs", "late", 7)
	small.Lat, big.Lat, late.Lat = 10, -20, 50
	late.T0, late.T1 = t0-2*day, t0-2*day
	r.feed("usgs", false, small, big, late)
	if l := r.lines("event"); len(l) != 1 {
		t.Fatalf("want only the big one: %q", l)
	}
	r.feed("usgs", false, big)
	if l := r.lines("event"); len(l) != 1 {
		t.Errorf("told twice: %q", l)
	}
	worse := *big
	worse.Mag = 7.9
	r.feed("usgs", false, &worse)
	l := r.lines("event")
	if len(l) != 2 || !strings.Contains(l[1], "raised from") {
		t.Errorf("the revision was not told: %q", l)
	}
	var many []*event
	for i := range 40 {
		q := quake("usgs", fmt.Sprintf("m%d", i), 6.1)
		q.Lat, q.Lon = float64(i*2-40), float64(i*7-140)
		many = append(many, q)
	}
	r.feed("usgs", false, many...)
	if l := r.lines("event"); len(l) != 2+mostEvents+1 || !strings.HasPrefix(l[len(l)-1], "and 28 more") {
		t.Errorf("%d lines, last %q", len(l), l[len(l)-1])
	}
}

func TestJournalTellsWhatChangedInDataSets(t *testing.T) {
	r := newRig(t)
	r.keepJournal()
	send := func(name, body string) {
		r.ingest(&sources.Source{ID: name}, &sources.Result{Blobs: map[string]sources.Blob{name: {Type: "application/json", Data: []byte(body), At: t0}}})
	}
	first := map[string]string{
		"advice":   `{"IDN":{"level":2,"slug":"indonesia","ukt":100},"JPN":{"level":1,"slug":"japan","ukt":100}}`,
		"kev":      `{"latest":[{"cve":"CVE-2026-1","what":"A"}]}`,
		"launches": `[{"id":"a","rocket":"Falcon 9","load":"Starlink","status":"Go","t":1798136000}]`,
		"sigmet":   `[{"id":"1","fir":"WIIF Jakarta","haz":"TS"}]`,
		"faa":      `[]`,
	}
	for name, body := range first {
		send(name, body)
	}
	if l := r.lines("notice"); len(l) != 0 {
		t.Fatalf("a first copy has nothing to compare with: %q", l)
	}
	send("advice", `{"IDN":{"level":3,"slug":"indonesia","ukt":100},"JPN":{"level":1,"slug":"japan","ukt":200,"ukwhat":"New entry rules."}}`)
	send("kev", `{"latest":[{"cve":"CVE-2026-2","what":"B Server","ransom":true},{"cve":"CVE-2026-1","what":"A"}]}`)
	send("launches", `[{"id":"a","rocket":"Falcon 9","load":"Starlink","status":"Success","t":1798136000}]`)
	send("sigmet", `[{"id":"2","fir":"WIIF Jakarta","haz":"VA"},{"id":"1","fir":"WIIF Jakarta","haz":"TS"}]`)
	send("faa", `[{"apt":"JFK","kind":"Ground stop","why":"thunderstorms"},{"apt":"LGA","kind":"Arrival delay","why":"wind"}]`)
	want := []string{
		"The US State Department raised its travel advice for Indonesia from level 2 to 3",
		"GOV.UK updated its travel advice for Japan: New entry rules.",
		"Exploited in the wild, says CISA: B Server, CVE-2026-2, used by ransomware",
		"Falcon 9 with Starlink: launch successful",
		"Volcanic ash warning for aircraft, WIIF Jakarta",
		"Ground stop at JFK: thunderstorms",
	}
	if got := r.lines("notice"); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s", strings.Join(got, "\n"))
	}
	send("advice", `not json`)
	send("kev", `[]`)
}

func TestNewReleaseAsksASlowFeedAgain(t *testing.T) {
	r := newRig(t)
	s := sources.Source{ID: "slow", Feeds: []string{"slow"}, Look: time.Hour, Every: 7 * 24 * time.Hour}
	r.enrol([]sources.Source{s})
	r.done(&s)
	r.persist()
	r.open()
	r.enrol([]sources.Source{s})
	if r.lastRun("slow") == 0 {
		t.Fatal("a plain restart forgot the last visit")
	}
	began := r.Since()["slow"]
	r.clock += 2 * day
	s.Rev = 1
	r.open()
	r.enrol([]sources.Source{s})
	if r.lastRun("slow") != 0 {
		t.Fatal("the new release did not ask again")
	}
	r.done(&s)
	r.persist()
	r.open()
	r.enrol([]sources.Source{s})
	if r.lastRun("slow") == 0 {
		t.Error("it asks again at every start")
	}
	if since := r.Since()["slow"]; since != began {
		t.Errorf("the record begins %d s later than it did, though nothing is missing", since-began)
	}
}

// TestEveryDataSetIsKept: what a feed stores has to be read again at the next
// start. A set that is missing here would be gone until its feed runs again,
// which can take a month.
func TestEveryDataSetIsKept(t *testing.T) {
	files, _ := filepath.Glob("../sources/*.go")
	n := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		code, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range regexp.MustCompile(`jsonBlob\("([\w-]+)"`).FindAllSubmatch(code, -1) {
			n++
			if string(m[1]) != "havens" && !Expected(string(m[1])) { // the codes of ports stay inside the program
				t.Errorf("%s stores %q, which is not read at the start", filepath.Base(f), m[1])
			}
		}
	}
	if n < 30 {
		t.Errorf("only %d data sets found", n)
	}
}
