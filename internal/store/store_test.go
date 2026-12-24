package store

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"gios/internal/model"
)

func open(t *testing.T) *Store {
	s, err := Open(filepath.Join(t.TempDir(), "sub dir", "..", "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// TestAwkwardFolders: some characters that a folder name may hold mean
// something else in the address of a database, which would put it elsewhere.
func TestAwkwardFolders(t *testing.T) {
	top := t.TempDir()
	dir := filepath.Join(top, "C# 100% é 日本 %41")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	s, err := Open(filepath.Join(dir, "gios.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.PutEvents([]*model.Event{{ID: "a", Kind: model.Fire, T0: 1, T1: 2}}); err != nil {
		t.Error(err)
	}
	s.Close()
	if st, err := os.Stat(filepath.Join(dir, "gios.db")); err != nil || st.Size() == 0 {
		t.Errorf("the database is not where it belongs: %v", err)
	}
	if l, _ := os.ReadDir(top); len(l) != 1 {
		t.Errorf("stray files next to the folder: %v", l)
	}
}

func TestEventsRoundTrip(t *testing.T) {
	s, ctx := open(t), context.Background()
	e := &model.Event{ID: "usgs:1", Kind: model.Quake, Title: "M 6.0, somewhere \"quoted\"", T0: 100, T1: 200, Mag: 6, Props: map[string]any{"felt": 3}, Track: []model.TrackPoint{{T: 1, Lat: 2, Lon: 3}}}
	if err := s.PutEvents([]*model.Event{e, {ID: "old", Kind: model.Fire, T0: 1, T1: 2}}); err != nil {
		t.Fatal(err)
	}
	e.Mag, e.T1 = 6.1, 300
	if err := s.PutEvents([]*model.Event{e}); err != nil {
		t.Fatal(err)
	}
	got, err := s.Events(ctx, 250)
	if err != nil || len(got) != 1 || got[0].Mag != 6.1 || got[0].Title != e.Title || len(got[0].Track) != 1 {
		t.Fatalf("%v %+v", err, got)
	}
}

func TestSamplesReplaceAndSkipJunk(t *testing.T) {
	s, ctx := open(t), context.Background()
	if err := s.PutSamples([]model.Sample{{Series: "kp", T: 10, V: 1}, {Series: "kp", T: 20, V: 2}, {Series: "kp", T: 20, V: 2.33}, {Series: "kp", T: 30, V: math.NaN()}, {Series: "dst", T: 20, V: 9}}); err != nil {
		t.Fatal(err)
	}
	p, err := s.Series(ctx, "kp", 0, 100)
	if err != nil || len(p) != 2 || p[1].V != 2.33 {
		t.Fatalf("%v %v", err, p)
	}
}

func TestReportsAndPrune(t *testing.T) {
	s := open(t)
	now := time.Unix(1_798_136_000, 0)
	if b, err := s.Report(""); b != nil || err != nil {
		t.Fatalf("empty archive gave %q %v", b, err)
	}
	for _, d := range []string{"2026-12-23", "2026-12-24"} {
		if err := s.PutReport(d, 1, []byte(d)); err != nil {
			t.Fatal(err)
		}
	}
	if b, _ := s.Report(""); string(b) != "2026-12-24" {
		t.Errorf("latest is %s", b)
	}
	if d, _ := s.ReportDays(); len(d) != 2 || d[0] != "2026-12-24" {
		t.Errorf("days %v", d)
	}
	old, fresh := now.AddDate(0, 0, -100).Unix(), now.Unix()
	s.PutSamples([]model.Sample{{Series: "kp", T: old, V: 1}, {Series: "sw.bz", T: old, V: 1}, {Series: "sw.bz", T: fresh, V: 1}})
	s.PutEvents([]*model.Event{{ID: "a", T1: old}, {ID: "b", T1: fresh}})
	if err := s.Prune(now, 60); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	kp, _ := s.Series(ctx, "kp", 0, fresh)
	bz, _ := s.Series(ctx, "sw.bz", 0, fresh)
	ev, _ := s.Events(ctx, 0)
	if len(kp) != 1 || len(bz) != 1 || len(ev) != 1 {
		t.Errorf("kept %d kp, %d bz, %d events", len(kp), len(bz), len(ev))
	}
}

func TestConcurrentUse(t *testing.T) {
	s := open(t)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			for j := range 25 {
				if err := s.PutSamples([]model.Sample{{Series: "x", T: int64(i*100 + j + 1), V: 1}}); err != nil {
					t.Error(err)
				}
				if _, err := s.Series(context.Background(), "x", 0, 1000); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
	if p, _ := s.Series(context.Background(), "x", 0, 1000); len(p) != 200 {
		t.Errorf("%d of 200 samples kept", len(p))
	}
}
