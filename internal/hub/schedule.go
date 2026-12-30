package hub

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"sync"
	"time"

	"gios/internal/egress"
	"gios/internal/journal"
	"gios/internal/model"
	"gios/internal/sources"
)

// Health is how one feed is doing.
type Health struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Org   string `json:"org"`
	Class string `json:"class"`
	Home  string `json:"home"`
	Terms string `json:"terms"`
	Every int64  `json:"every"`          // seconds; 0 for one-off history and for open connections
	Live  bool   `json:"live,omitempty"` // an open connection, not a question now and then
	Key   string `json:"key,omitempty"`  // the free key it needs
	Own   bool   `json:"own,omitempty"`  // kept inside the program
	State string `json:"state"`          // waiting, running, ok, failing, idle, resting, done, or off for want of a key
	Last  int64  `json:"last"`           // last success
	Next  int64  `json:"next"`
	Took  int64  `json:"took"` // ms
	Count int    `json:"count"`
	Fails int    `json:"fails"`
	Err   string `json:"err,omitempty"`
	Note  string `json:"note,omitempty"`
}

// enrol lists every feed and picks up what was known before the last stop.
func (h *Hub) enrol(list []sources.Source) {
	was := map[string]Health{}
	h.restore("health", &was)
	h.mu.Lock()
	for _, s := range list {
		if h.runs["rev:"+s.ID] != s.Rev { // it runs at once, though its record goes on from there
			h.before[s.ID] = h.runs[s.ID]
			delete(h.runs, s.ID)
		}
		h.order = append(h.order, s.ID)
		h.wake[s.ID] = make(chan struct{}, 1)
		h.health[s.ID] = &Health{ID: s.ID, Name: s.Name, Org: s.Org, Class: s.Class, Home: s.Home, Terms: s.Terms, Every: int64(s.Every.Seconds()), Live: s.Stream != nil, Key: s.Key, Own: s.Own, State: "waiting", Last: h.runs[s.ID]}
		// A restart does not make fresh data stale: carry on from the last visit.
		if x, old := h.health[s.ID], was[s.ID]; x.Last > 0 {
			x.Count, x.Took, x.Note = old.Count, old.Took, old.Note
			if h.now()-x.Last < 2*x.Every+300 {
				x.State = "ok"
			}
		}
	}
	h.mu.Unlock()
}

func (h *Hub) start(ctx context.Context, wg *sync.WaitGroup) {
	list := sources.All()
	h.enrol(list)
	// Two lanes, so a slow history download never delays a live alert.
	live, back := make(chan struct{}, 8), make(chan struct{}, 2)
	for _, s := range list {
		if s.Stream != nil {
			wg.Go(func() { h.listen(ctx, &s) })
			continue
		}
		lane := live
		if s.Once {
			lane = back
		}
		wg.Go(func() { h.loop(ctx, &s, lane) })
	}
}

// listen keeps a live connection open, or only while somebody is looking if
// the feed is of no use otherwise.
func (h *Hub) listen(ctx context.Context, s *sources.Source) {
	told := int64(0)
	rest := func(state string) {
		h.note(s.ID, func(x *Health) { x.State, x.Err = state, "" })
		select {
		case <-h.wake[s.ID]:
		case <-ctx.Done():
		}
	}
	for ctx.Err() == nil {
		key := ""
		if s.Key != "" {
			if key = h.env.Key(s.Key); key == "" {
				rest("off")
				continue
			}
		}
		if s.Demand && !h.Watched() {
			rest("idle")
			continue
		}
		run, stop := context.WithCancel(ctx)
		if s.Demand || s.Key != "" {
			go func() {
				defer stop()
				for alone := 0; alone < 4; { // a page that reloads is back within seconds
					select {
					case <-run.Done():
						return
					case <-h.wake[s.ID]:
					case <-time.After(15 * time.Second):
						alone++
					}
					if s.Key != "" && h.env.Key(s.Key) != key {
						return // another key, or none any more
					}
					if !s.Demand || h.Watched() {
						alone = 0
					}
				}
			}()
		}
		err := model.Guard(func() error {
			s.Stream(run, h.env, func(r *sources.Result) {
				h.ingest(s, r)
				// Prices move every second, which is not worth a message each time.
				if now := h.now(); len(r.Ticks) == 0 || now-told >= 15 {
					told = now
					h.note(s.ID, func(x *Health) { x.State, x.Err, x.Last, x.Count = "ok", "", now, x.Count+r.Count })
				}
			}, func(up bool, note string) {
				h.note(s.ID, func(x *Health) {
					if x.State, x.Err = "ok", ""; !up {
						x.State, x.Err = "failing", clip(note)
					}
				})
			})
			return nil
		})
		stop()
		if err != nil {
			h.log("%s: %v", s.ID, err)
			h.note(s.ID, func(x *Health) { x.State, x.Err = "failing", clip(err.Error()) })
			select {
			case <-ctx.Done():
			case <-time.After(time.Minute):
			}
		}
	}
}

func (h *Hub) note(id string, f func(*Health)) {
	h.mu.Lock()
	x := h.health[id]
	f(x)
	c := *x
	h.mu.Unlock()
	h.push("health", c)
}

// Health lists every feed in display order.
func (h *Hub) Health() []Health {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := make([]Health, 0, len(h.order))
	for _, id := range h.order {
		out = append(out, *h.health[id])
	}
	return out
}

func (h *Hub) lastRun(id string) int64 {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.runs[id]
}

// Watched tells whether a window is open.
func (h *Hub) Watched() bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.viewers > 0
}

// Wake makes a feed look at once whether it has something to do.
func (h *Hub) Wake(id string) {
	if c := h.wake[id]; c != nil {
		poke(c)
	}
}

func (h *Hub) wakeIdle() {
	for id, x := range h.wake {
		h.mu.RLock()
		idle := h.health[id].State == "idle"
		h.mu.RUnlock()
		if idle {
			poke(x)
		}
	}
}

func poke(c chan struct{}) {
	select {
	case c <- struct{}{}:
	default:
	}
}

// sleep waits until a wall-clock time. Checking in short steps means a laptop
// waking from sleep catches up at once.
func sleep(ctx context.Context, until time.Time, wake <-chan struct{}) bool {
	for {
		left := time.Until(until)
		if left <= 0 {
			return ctx.Err() == nil
		}
		select {
		case <-ctx.Done():
			return false
		case <-wake:
			return true
		case <-time.After(min(left, 15*time.Second)):
		}
	}
}

func (h *Hub) loop(ctx context.Context, s *sources.Source, lane chan struct{}) {
	wake := h.wake[s.ID]
	next := time.Now()
	if last := h.lastRun(s.ID); last > 0 && !s.Once {
		next = time.Unix(last, 0).Add(s.Every) // resume the rhythm across restarts
	}
	if s.Once {
		if !sleep(ctx, time.Now().Add(3*time.Second), nil) {
			return
		}
	}
	for {
		if s.Key != "" && h.env.Key(s.Key) == "" {
			h.note(s.ID, func(x *Health) { x.State, x.Next, x.Err, x.Fails = "off", 0, "", 0 })
			select {
			case <-wake:
			case <-ctx.Done():
				return
			}
			next = time.Now()
			continue
		}
		if s.Once && !h.hole(s) {
			h.note(s.ID, func(x *Health) { x.State, x.Next = "done", 0 })
			if !sleep(ctx, time.Now().Add(10*time.Minute), wake) {
				return
			}
			continue
		}
		h.note(s.ID, func(x *Health) { x.Next = next.Unix() })
		if !sleep(ctx, next, wake) {
			return
		}
		if s.Key != "" && h.env.Key(s.Key) == "" { // taken away while it waited
			continue
		}
		if s.Demand && !h.Watched() {
			h.note(s.ID, func(x *Health) { x.State, x.Next = "idle", 0 })
			select {
			case <-wake:
			case <-ctx.Done():
				return
			}
			next = time.Now()
			if last := h.lastRun(s.ID); last > 0 {
				next = time.Unix(last, 0).Add(s.Every)
			}
			h.note(s.ID, func(x *Health) { x.State = "waiting" })
			continue
		}
		select {
		case lane <- struct{}{}:
		case <-ctx.Done():
			return
		}
		fails, retry := h.fetch(ctx, s)
		<-lane
		if ctx.Err() != nil {
			return
		}
		// Spread requests out a little, and back off when a service struggles.
		wait := time.Duration(float64(s.Every) * (0.97 + 0.06*rand.Float64()))
		if fails > 0 {
			wait = patience(s.Every, fails)
			if h.offline() { // nobody is reached, so nobody is bothered
				wait = time.Minute
			}
		} else if retry > 0 {
			wait = retry
		} else if s.Once {
			wait = 0
		}
		next = time.Now().Add(wait)
	}
}

// patience is how long to wait after failed tries. One broken answer is often
// gone half a minute later, such as a file read while it was being replaced.
func patience(every time.Duration, fails int) time.Duration {
	if fails == 1 {
		return 30 * time.Second
	}
	return min(max(every, time.Hour), time.Minute<<min(fails-1, 10))
}

// offline guesses whether this computer has lost its connection: no feed, of
// whatever host, was reached in the last several attempts.
func (h *Hub) offline() bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.deaf >= lost
}

const lost = 6

// Cut tells since when the connection is known to be lost, or 0.
func (h *Hub) Cut() int64 {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.cut
}

// reached keeps count for offline, and logs the change rather than every try.
func (h *Hub) reached(ok bool) (quiet bool) {
	h.mu.Lock()
	was := h.deaf
	if h.deaf++; ok {
		h.deaf = 0
	}
	is := h.deaf
	if is < lost {
		h.cut = 0
	} else if was < lost {
		h.cut = h.now()
	}
	cut := h.cut
	h.mu.Unlock()
	if (was >= lost) != (is >= lost) {
		h.push("line", map[string]int64{"cut": cut})
	}
	if was < lost && is >= lost {
		h.trouble("nothing can be reached; every feed tries again each minute")
	} else if was >= lost && is == 0 {
		h.log("the connection is back")
		h.Journal.Add("system", journal.Note, "", "", "the connection is back")
	}
	return is >= lost
}

func clip(s string) string {
	if len(s) > 180 {
		return s[:180] + "…"
	}
	return s
}

func (h *Hub) fetch(ctx context.Context, s *sources.Source) (fails int, retry time.Duration) {
	h.note(s.ID, func(x *Health) { x.State = "running" })
	began := time.Now()
	var r *sources.Result
	err := model.Guard(func() (err error) { // a feed that changes shape must not take the system down
		r, err = s.Fetch(ctx, h.env)
		return err
	})
	if ctx.Err() != nil {
		return 0, 0
	}
	took := time.Since(began).Milliseconds()
	if p := (*egress.Pause)(nil); errors.As(err, &p) {
		again := false
		h.note(s.ID, func(x *Health) {
			again = x.Err != "" && x.Fails == 0 // one pause after another is no news
			x.State, x.Err, x.Took = "resting", clip(err.Error()), took
		})
		if !again {
			h.log("%s: %v", s.ID, err)
			h.Journal.Addf("feed", journal.Note, s.ID, "page:system", "%s rests: %s", s.Name, clip(err.Error()))
		}
		return 0, time.Until(p.Until) + time.Duration(5+rand.IntN(60))*time.Second
	}
	if err != nil {
		h.note(s.ID, func(x *Health) {
			x.Fails++
			x.State, x.Err, x.Took, fails = "failing", clip(err.Error()), took, x.Fails
		})
		if !h.reached(!egress.Unreached(err)) {
			h.log("%s: %v", s.ID, err)
			// The second failure in a row is news. The first may be a slip, and the later ones repeat it.
			level, how := journal.Routine, fmt.Sprintf("failed %d times in a row", fails)
			switch fails {
			case 1:
				how = "gave no usable answer and is asked again"
			case 2:
				level, how = journal.Caution, "failed twice"
			}
			h.Journal.Addf("feed", level, s.ID, "page:system", "%s %s: %s", s.Name, how, clip(err.Error()))
		}
		return fails, 0
	}
	if !s.Own {
		h.reached(true)
	}
	changed := h.ingest(s, r)
	if r.Retry == 0 {
		h.succeeded(s, max(s.Look, r.Reach))
	}
	h.note(s.ID, func(x *Health) {
		fails = x.Fails
		x.State, x.Err, x.Fails, x.Took, x.Last = "ok", "", 0, took, h.now()
		if s.Once {
			x.State = "done"
		}
		if !r.Same {
			x.Count, x.Note = r.Count, r.Note
		}
	})
	h.delivered(s, r, changed, time.Duration(took)*time.Millisecond, fails)
	if then := cmp.Or(r.Then, s.Then); then != "" {
		poke(h.wake[then])
	}
	return 0, r.Retry
}

// succeeded keeps the books on how far back each feed's record is complete.
// Statistics may only use stretches with no holes, because a gap in coverage
// looks exactly like a quiet spell.
func (h *Hub) succeeded(s *sources.Source, look time.Duration) {
	now := h.now()
	h.mu.Lock()
	defer h.mu.Unlock()
	from := now - int64(look.Seconds())
	for _, f := range s.Feeds {
		at, known := h.since[f]
		// Until when it was complete, thanks to this feed or to the download of
		// its history, which may be there before the feed answers for the first time.
		last := max(h.runs[s.ID], h.before[s.ID], h.runs["upto:"+f])
		h.runs["upto:"+f] = now
		switch {
		case s.Once: // a backfill reaches back from now without holes
			if !known || from < at {
				h.since[f] = from
			}
		case !known || last == 0 || now-last > int64((look+3*s.Every).Seconds()):
			h.since[f] = from
		}
	}
	h.runs[s.ID] = now
	if s.Rev > 0 {
		h.runs["rev:"+s.ID] = s.Rev
	}
}

// hole reports whether a history download is needed: never done, or the live
// feed was off for longer than it can look back.
func (h *Hub) hole(s *sources.Source) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	last := h.runs[s.ID]
	if last == 0 {
		return true
	}
	for _, f := range s.Feeds {
		if at, ok := h.since[f]; ok && at > last {
			return true // the live feed had to start its record afresh
		}
	}
	return false
}

// persist saves the bookkeeping that must survive a restart.
func (h *Hub) persist() {
	h.mu.RLock()
	runs, since := map[string]int64{}, map[string]int64{}
	for k, v := range h.runs {
		runs[k] = v
	}
	for k, v := range h.since {
		since[k] = v
	}
	health := map[string]Health{}
	for k, v := range h.health {
		health[k] = *v
	}
	h.mu.RUnlock()
	h.flush(brief)
	h.save("health", health)
	h.save("runs", runs)
	h.save("since", since)
	now := h.now()
	spent := map[string]egress.Usage{}
	for _, u := range h.env.HTTP.Usage() {
		if u.Requests > 0 || u.Quiet > now {
			spent[u.Host] = u
		}
	}
	h.save("egress:"+strings.Split(h.env.Now().UTC().Format(time.RFC3339), "T")[0], spent)
}

// RestoreBudget reloads today's spending, and pauses that began yesterday.
func (h *Hub) RestoreBudget() {
	for _, back := range []int{1, 0} {
		day := h.env.Now().UTC().AddDate(0, 0, -back).Format(time.DateOnly)
		spent := map[string]egress.Usage{}
		h.restore("egress:"+day, &spent)
		h.env.HTTP.Restore(day, spent)
	}
}
