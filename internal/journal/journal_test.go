package journal

import (
	"path/filepath"
	"testing"
	"time"

	"gios/internal/store"
)

func TestLogbookSurvivesARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "j.db")
	clock := time.Date(2026, 12, 25, 8, 0, 0, 0, time.UTC)
	now := func() time.Time { return clock }
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	j, err := Open(st, now)
	if err != nil {
		t.Fatal(err)
	}
	j.Add("feed", Routine, "usgs", "", "231 items")
	j.Add("event", Fault, "", "usgs:1", "M 7.1")
	j.Addf("system", Note, "", "", "port %d", 4600)
	if got := j.take(); len(got) != 3 {
		t.Fatalf("%d lines passed on", len(got))
	}
	if len(j.take()) != 0 {
		t.Error("lines were passed on twice")
	}
	st.Close()

	st, _ = store.Open(path)
	defer st.Close()
	j, err = Open(st, now)
	if err != nil {
		t.Fatal(err)
	}
	old := j.All()
	if len(old) != 2 || old[0].Text != "M 7.1" || old[0].Ref != "usgs:1" || old[1].Text != "port 4600" {
		t.Fatalf("kept %+v", old)
	}
	j.Add("feed", Routine, "", "", "next")
	if l := j.All(); l[len(l)-1].ID <= old[1].ID {
		t.Error("numbering started again")
	}
	if err := st.TrimLines(clock.Add(time.Hour).UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if l, _ := st.Lines(10); len(l) != 0 {
		t.Errorf("%d old lines were kept", len(l))
	}
}

func TestMemoryIsBounded(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "j.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	j, _ := Open(st, time.Now)
	for range size * 2 {
		j.Add("feed", Routine, "", "", "x")
	}
	l := j.All()
	if len(l) > size || l[len(l)-1].ID != size*2 {
		t.Errorf("%d lines, last %d", len(l), l[len(l)-1].ID)
	}
	var none *Journal
	none.Add("feed", Note, "", "", "x")
	if len(none.All()) != 0 {
		t.Error("a missing journal answered")
	}
}
