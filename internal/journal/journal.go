// Package journal is the system's own logbook: what GIOS did, what it noticed
// and what went wrong, in plain words. Routine lines live in memory; the ones
// worth reading later are kept on disk for a fortnight.
package journal

import (
	"context"
	"fmt"
	"sync"
	"time"

	"gios/internal/store"
)

// How much a line matters.
const (
	Routine = iota // the machinery at work
	Note           // something changed
	Caution        // something needs a look
	Fault          // something is wrong
)

const (
	size = 3000                // lines in memory
	life = 14 * 24 * time.Hour // on disk
)

// Entry is one line.
type Entry = store.Line

// Journal collects lines from every part of the program. A nil Journal
// swallows them, so tests need none.
type Journal struct {
	mu   sync.Mutex
	ring []Entry
	next int64
	wait []Entry // not yet stored or shown
	st   *store.Store
	now  func() time.Time
}

// Open continues the logbook of the last session.
func Open(st *store.Store, now func() time.Time) (*Journal, error) {
	j := &Journal{st: st, now: now}
	old, err := st.Lines(size / 2)
	if err != nil {
		return nil, err
	}
	j.ring = old
	if len(old) > 0 {
		j.next = old[len(old)-1].ID
	}
	return j, nil
}

// Add writes one line. ref names an event or a page the line is about.
func (j *Journal) Add(cat string, level int, src, ref, text string) {
	if j == nil || text == "" {
		return
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	j.next++
	e := Entry{ID: j.next, T: j.now().UnixMilli(), Level: level, Cat: cat, Src: src, Text: text, Ref: ref}
	if len(j.ring) >= size {
		j.ring = append(j.ring[:0], j.ring[size/10:]...)
	}
	j.ring = append(j.ring, e)
	j.wait = append(j.wait, e)
}

// Addf is Add with a format.
func (j *Journal) Addf(cat string, level int, src, ref, format string, args ...any) {
	j.Add(cat, level, src, ref, fmt.Sprintf(format, args...))
}

// All returns every line in memory, oldest first.
func (j *Journal) All() []Entry {
	if j == nil {
		return []Entry{}
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	return append([]Entry{}, j.ring...)
}

// Run passes new lines on in small batches until the context ends.
func (j *Journal) Run(ctx context.Context, show func([]Entry)) {
	if j == nil {
		return
	}
	tick := time.NewTicker(800 * time.Millisecond)
	defer tick.Stop()
	trim := time.NewTicker(6 * time.Hour)
	defer trim.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if l := j.take(); len(l) > 0 {
				show(l)
			}
		case <-trim.C:
			_ = j.st.TrimLines(j.now().Add(-life).UnixMilli())
		}
	}
}

// Flush stores what is still waiting, on the way out.
func (j *Journal) Flush() { j.take() }

func (j *Journal) take() []Entry {
	if j == nil {
		return nil
	}
	j.mu.Lock()
	l := j.wait
	j.wait = nil
	j.mu.Unlock()
	var keep []Entry
	for _, e := range l {
		if e.Level > Routine {
			keep = append(keep, e)
		}
	}
	if j.st != nil {
		_ = j.st.PutLines(keep) // a full disk must not stop the instruments
	}
	return l
}
