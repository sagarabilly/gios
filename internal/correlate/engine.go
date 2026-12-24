// Package correlate looks for relationships between events from independent
// sources and says how much, or how little, each one means.
//
// It never claims that one event caused another. What it can establish is
// that two reports describe the same thing, that an authority has stated a
// link, or that a coincidence is rarer than chance allows while a documented
// mechanism exists. Everything else is reported as what it probably is: luck.
package correlate

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"sort"
	"strings"
	"time"

	"gios/internal/geo"
	"gios/internal/model"
)

// Grade is how strong a relationship is, weakest first.
type Grade string

const (
	Chance     Grade = "chance"     // in range, but expected here anyway
	Consistent Grade = "consistent" // rare overlap that fits a documented mechanism
	Coverage   Grade = "coverage"   // a headline that appears to be about the event
	Sequence   Grade = "sequence"   // inside a mainshock's conventional aftershock window
	Stated     Grade = "stated"     // an authority says these are linked
)

// Relation is one assessed link. A always starts no later than B.
type Relation struct {
	ID        string   `json:"id"`
	A         string   `json:"a"`
	B         string   `json:"b"`
	Grade     Grade    `json:"grade"`
	Rule      string   `json:"rule,omitempty"` // hypothesis id
	Lag       int64    `json:"lag"`            // seconds from A to B
	Km        float64  `json:"km"`             // -1 when distance means nothing
	Statement string   `json:"statement"`
	For       []string `json:"for"`
	Against   []string `json:"against"`
	Seen      int      `json:"seen,omitempty"`
	Expected  float64  `json:"expected,omitempty"`
	P         float64  `json:"p,omitempty"`
	Q         float64  `json:"q,omitempty"`
	Drivers   []string `json:"drivers,omitempty"` // events that could stand behind both
	T         int64    `json:"t"`                 // when B began
}

// Verdict is the pattern-level result for one hypothesis: across all of
// history, does B follow A more than chance allows?
type Verdict struct {
	Hypothesis
	Status    string  `json:"status"` // supported, not-seen, too-little-data, clean, false-alarm
	Anchors   int     `json:"anchors"`
	Hits      int     `json:"hits"`
	Expected  float64 `json:"expected"`
	Low       float64 `json:"low"`
	High      float64 `json:"high"`
	P         float64 `json:"p"`
	Q         float64 `json:"q"`
	BackHits  int     `json:"backHits"` // same test run backwards in time
	BackP     float64 `json:"backP"`
	Days      float64 `json:"days"` // history both feeds share
	Placebo   float64 `json:"placebo"`
	Placebos  int     `json:"placebos"`
	Statement string  `json:"statement"`

	window int64 // how long B may take to follow A, in seconds
	absent bool  // the record holds no event of the second kind at all
}

// Cell is one square of the exploratory matrix.
type Cell struct {
	A       model.Kind `json:"a"`
	B       model.Kind `json:"b"`
	Lift    float64    `json:"lift"`
	Hits    int        `json:"hits"`
	Anchors int        `json:"anchors"`
	P       float64    `json:"p"`
	Q       float64    `json:"q"`
	Known   bool       `json:"known,omitempty"`
}

// Audit is the engine's report on its own reliability.
type Audit struct {
	Trust         string      `json:"trust"` // nominal or degraded
	Note          string      `json:"note"`
	Tests         int         `json:"tests"`
	Shown         int         `json:"shown"`
	Rejected      int         `json:"rejected"`
	Controls      int         `json:"controls"`
	ControlsFired int         `json:"controlsFired"`
	PlaceboTests  int         `json:"placeboTests"`
	PlaceboRate   float64     `json:"placeboRate"` // share of random dates flagged at 5%
	Curve         [21]float64 `json:"curve"`       // share of placebo p-values below 0, 5, ... 100%
	Limit         float64     `json:"limit"`       // false discovery limit in force
	Millis        int64       `json:"millis"`
}

// Situation is a group of events tied together by assessed links, at least two
// of them recent. One small quake near last year's big one is not a situation.
type Situation struct {
	ID     string       `json:"id"`
	Title  string       `json:"title"`
	Level  model.Level  `json:"level"`
	Events []string     `json:"events"`
	Kinds  []model.Kind `json:"kinds"`
	T0     int64        `json:"t0"`
	T1     int64        `json:"t1"`
	ISO3   string       `json:"iso3"`
}

// Analysis is everything one run produces.
type Analysis struct {
	At         int64       `json:"at"`
	Relations  []Relation  `json:"relations"`
	Verdicts   []Verdict   `json:"verdicts"`
	Matrix     []Cell      `json:"matrix"`
	Situations []Situation `json:"situations"`
	Audit      Audit       `json:"audit"`
}

// list turns "no list" into an empty one.
func list[T any](l []T) []T {
	if l == nil {
		return []T{}
	}
	return l
}

// Input is what a run needs.
type Input struct {
	Events []*model.Event   // fused, any order
	Since  map[string]int64 // when each feed's record becomes complete
	Now    int64
	Geo    *geo.DB
	Wind   func(lat, lon float64) (speed, toward float64) // nil when unknown
	WindAt int64
}

const (
	baseLimit = 0.10              // false discovery limit for pair-level links
	recent    = int64(14 * 86400) // links are assessed for anchors this fresh
)

type engine struct {
	Input
	rng   *rand.Rand
	kinds map[model.Kind][]*E
	after map[string]string // aftershock id -> mainshock id
}

// Run performs a full analysis. The random source is seeded from the day, so
// the same data gives the same answer all day.
func Run(in Input) *Analysis {
	began := time.Now()
	en := &engine{Input: in, rng: rand.New(rand.NewPCG(uint64(in.Now/86400), 0x6105)), kinds: map[model.Kind][]*E{}, after: map[string]string{}}
	for _, e := range in.Events {
		en.kinds[e.Kind] = append(en.kinds[e.Kind], e)
	}
	for _, l := range en.kinds {
		sort.Slice(l, func(i, j int) bool { return l[i].T0 < l[j].T0 || (l[i].T0 == l[j].T0 && l[i].ID < l[j].ID) })
	}
	out := &Analysis{At: in.Now}
	sequence := en.sequences()
	tests, placebo := en.hypotheses(out)
	en.audit(out, placebo)
	out.Relations = append(en.grade(out, tests), sequence...)
	out.Relations = append(out.Relations, en.stated()...)
	out.Relations = append(out.Relations, en.coverage()...)
	sort.Slice(out.Relations, func(i, j int) bool {
		a, b := &out.Relations[i], &out.Relations[j]
		if rank(a.Grade) != rank(b.Grade) {
			return rank(a.Grade) > rank(b.Grade)
		}
		return a.T > b.T || (a.T == b.T && a.ID < b.ID)
	})
	for i := range out.Relations {
		if out.Relations[i].Grade != Chance {
			out.Audit.Shown++
		} else {
			out.Audit.Rejected++
		}
	}
	out.Matrix = en.matrix()
	out.Situations = en.situations(out.Relations)
	// The page expects lists, however little there is to tell.
	out.Relations, out.Verdicts, out.Matrix, out.Situations = list(out.Relations), list(out.Verdicts), list(out.Matrix), list(out.Situations)
	for i := range out.Relations {
		r := &out.Relations[i]
		r.For, r.Against = list(r.For), list(r.Against)
	}
	out.Audit.Millis = time.Since(began).Milliseconds()
	return out
}

func rank(g Grade) int {
	return map[Grade]int{Stated: 5, Consistent: 4, Sequence: 3, Coverage: 2, Chance: 1}[g]
}

// ---------------------------------------------------------------- geometry

// distance is how far b is from a, following a's track when it moves.
func distance(a, b *E) float64 {
	if !a.Geo || !b.Geo {
		return math.Inf(1)
	}
	d := geo.Km(a.Lat, a.Lon, b.Lat, b.Lon)
	for _, p := range a.Track {
		if p.T <= b.T0+12*3600 && math.Abs(p.Lat-b.Lat)*110 < d { // where the storm had already been
			d = math.Min(d, geo.Km(p.Lat, p.Lon, b.Lat, b.Lon))
		}
	}
	return d
}

func (h *Hypothesis) covers(a, b *E) bool {
	switch h.Reach {
	case Global:
		return true
	case Country:
		return a.ISO3 != "" && a.ISO3 == b.ISO3
	}
	r := h.footprint(a)
	if len(a.Track) == 0 && farApart(a.Lat, a.Lon, b.Lat, b.Lon, r) {
		return false
	}
	return distance(a, b) <= r
}

// farApart rejects most pairs with arithmetic instead of trigonometry. It may
// miss a distant pair but never rejects a close one.
func farApart(lat1, lon1, lat2, lon2, km float64) bool {
	const perDegree = 110.0
	if math.Abs(lat1-lat2)*perDegree > km {
		return true
	}
	if math.Abs(lat1) > 60 || math.Abs(lat2) > 60 || km > 3000 {
		return false
	}
	d := math.Abs(lon1 - lon2)
	if d > 180 {
		d = 360 - d
	}
	return d*perDegree*0.45 > km // a degree of longitude at 60 N is half its width at the equator
}

// span is when B may begin for an anchor. Long-lived anchors such as storms
// keep the window open while they last.
func (h *Hypothesis) span(a *E) window {
	return window{a.T0 + int64(h.Hours[0]*3600), max(a.T1, a.T0) + int64(h.Hours[1]*3600)}
}

// mirror is the same window reflected to before the anchor began.
func (h *Hypothesis) mirror(a *E) window {
	w := h.span(a)
	return window{a.T0 - (w.to - a.T0), a.T0 - (w.from - a.T0) - 1}
}

func (en *engine) pick(k model.Kind, f func(*E) bool) []*E {
	var out []*E
	for _, e := range en.kinds[k] {
		if f == nil || f(e) {
			out = append(out, e)
		}
	}
	return out
}

// ---------------------------------------------------------------- testing

type pairTest struct {
	h        *Hypothesis
	a        *E
	bs       []*E
	expected float64
	usual    float64 // chance of finding such an A before B on any day
	p, q     float64
	verdict  int
}

// hypotheses runs every pre-registered question: once across all history, and
// once for each recent anchor.
func (en *engine) hypotheses(out *Analysis) (tests []pairTest, placebo []float64) {
	for i := range Hypotheses {
		h := &Hypotheses[i]
		v := Verdict{Hypothesis: *h, Status: "too-little-data", P: 1, Q: 1, BackP: 1, window: int64((h.Hours[1] - h.Hours[0]) * 3600)}
		feedsA, feedsB := h.feeds()
		// Judging one anchor needs only B's record; judging the pattern needs both.
		startB := en.since(feedsB)
		start := max(en.since(feedsA), startB)
		v.Days = math.Max(0, float64(en.Now-start)/86400)
		var bs []*E
		for _, b := range en.pick(h.B, h.PickB) {
			if b.T0 >= startB && inRecord(b, feedsB) {
				bs = append(bs, b)
			}
		}
		var counted, fresh, everyA []*E
		for _, a := range en.pick(h.A, h.PickA) {
			if inRecord(a, feedsA) {
				everyA = append(everyA, a)
			}
			// An aftershock is not fresh evidence; only its mainshock counts.
			if a.T0 < startB || en.after[a.ID] != "" || a.Props["onset"] == "unknown" {
				continue
			}
			if a.T0 >= start && inRecord(a, feedsA) {
				counted = append(counted, a)
			}
			if !h.Control && max(a.T1, a.T0) >= en.Now-recent {
				fresh = append(fresh, a)
			}
		}
		counted, fresh = strongest(counted, 600), strongest(fresh, 300)
		v.Anchors, v.absent = len(counted), len(bs) == 0
		span := en.Now - startB
		if span < 3*v.window || len(counted)+len(fresh) == 0 || len(bs) == 0 {
			v.Statement = en.verdictText(&v)
			out.Verdicts = append(out.Verdicts, v)
			continue
		}
		reach := func(a *E) (near []*E, times []int64) {
			for _, b := range bs {
				if b.ID != a.ID && h.covers(a, b) {
					near, times = append(near, b), append(times, b.T0)
				}
			}
			return
		}

		// The pattern. Only anchors whose whole window has been observed can be
		// compared fairly with shifted ones.
		var fwd, rev []window
		var fwdNear, revNear [][]int64
		for _, a := range counted {
			_, times := reach(a)
			from, _ := slices.BinarySearch(times, start)
			if w := h.span(a); w.to <= en.Now {
				fwd, fwdNear = append(fwd, w), append(fwdNear, times[from:])
			}
			if w := h.mirror(a); w.from >= start {
				rev, revNear = append(rev, w), append(revNear, times[from:])
			}
		}
		if v.Anchors = len(fwd); len(fwd) >= 8 && en.Now-start >= 3*v.window {
			f := shiftTest(fwdNear, fwd, start, en.Now)
			r := shiftTest(revNear, rev, start, en.Now)
			v.Hits, v.Expected, v.Low, v.High, v.P = f.Hits, f.Expected, f.Low, f.High, f.P
			v.BackHits, v.BackP = r.Hits, r.P
			if f.Tested && r.Tested {
				v.Status = "tested"
			}
		}
		if v.Status != "tested" {
			v.Statement = en.verdictText(&v)
		}

		// One anchor at a time. The prior is the average worldwide rate for an
		// area this size.
		places := append(append([]*E{}, counted...), fresh...)
		near, times := make([][]*E, len(places)), make([][]int64, len(places))
		wins := make([]window, len(places))
		for j, a := range places {
			near[j], times[j] = reach(a)
			wins[j] = h.span(a)
		}
		prior := func(a *E) float64 {
			share := 1.0
			if h.Reach == Radius {
				share = geo.CapShare(h.footprint(a)) * float64(max(1, len(a.Track)/4))
			} else if h.Reach == Country {
				share = 1.0 / 200
			}
			return float64(len(bs)) * math.Min(1, share) / float64(span)
		}
		score := func(j int, w window) (n int, exp, p float64) {
			w.from, w.to = max(w.from, startB), min(w.to, en.Now)
			n = countIn(times[j], w)
			p, exp = en.unusual(times[j], w, n, startB, prior(places[j]))
			return n, exp, p
		}

		// The other direction: were A events rare there too? Where they happen
		// every day, one is always found before whatever comes next, and the
		// match means nothing. Both sides must be unusual.
		startA := en.since(feedsA)
		rarity := func(b *E, extra int) float64 {
			look := window{b.T0 - int64(h.Hours[1]*3600), b.T0 - int64(h.Hours[0]*3600)}
			n := extra
			share, widest := 1.0, 0.0
			var ts []int64
			for _, a := range everyA { // in time order
				if !h.covers(a, b) {
					continue
				}
				widest = math.Max(widest, h.footprint(a))
				ts = append(ts, a.T0)
				if inside(look, a.T0) || (a.T1 > look.from && a.T0 <= look.to) {
					n++
				}
			}
			switch h.Reach {
			case Radius:
				share = geo.CapShare(math.Max(widest, h.Km))
			case Country:
				share = 1.0 / 200
			}
			look.from = max(look.from, startA)
			p, _ := en.unusual(ts, look, max(1, n), startA, math.Max(1, float64(len(everyA)))*share/float64(max(86400, en.Now-startA)))
			return p
		}

		// Placebo: the same places on random dates. A sound test flags about
		// 5% of these at the 5% level; the measured curve recalibrates it.
		var mine []float64
		for range min(3000, 200*len(places)) {
			j := en.rng.IntN(len(places))
			length := min(wins[j].to-wins[j].from, span/3)
			at := startB + en.rng.Int64N(max(1, span-length))
			if at <= wins[j].to && at+length >= wins[j].from {
				continue
			}
			w := window{at, at + length}
			n, _, p := score(j, w)
			if n == 0 {
				p = 1
			} else if p < 0.2 { // the pretend anchor counts as one more A
				for _, b := range near[j] {
					if inside(w, b.T0) {
						p = math.Max(p, rarity(b, 1))
						break
					}
				}
			}
			mine = append(mine, p)
		}
		sort.Float64s(mine)
		v.Placebos = len(mine)
		if len(mine) > 0 {
			v.Placebo = float64(sort.SearchFloat64s(mine, 0.05+1e-12)) / float64(len(mine))
		}
		placebo = append(placebo, mine...)

		for j := len(counted); j < len(places); j++ {
			_, exp, p := score(j, wins[j])
			pt := pairTest{h: h, a: places[j], expected: exp, verdict: len(out.Verdicts)}
			for _, b := range near[j] {
				if inside(wins[j], b.T0) {
					pt.bs = append(pt.bs, b)
				}
			}
			if len(pt.bs) == 0 {
				p = 1 // looked and found nothing, which still counts as a look
			} else {
				pt.usual = rarity(pt.bs[0], 0)
				p = math.Max(p, pt.usual)
			}
			if len(mine) >= 100 {
				below := sort.SearchFloat64s(mine, p+1e-12)
				p = math.Max(p, float64(below+1)/float64(len(mine)+1))
			}
			pt.p = p
			tests = append(tests, pt)
		}
		out.Verdicts = append(out.Verdicts, v)
	}

	// Correct both families for how many questions were asked.
	ps := make([]float64, len(tests))
	for i := range tests {
		ps[i] = tests[i].p
	}
	for i, q := range benjaminiHochberg(ps) {
		tests[i].q = q
	}
	var idx []int
	ps = ps[:0]
	for i, v := range out.Verdicts {
		if v.Status == "tested" && !v.Control {
			idx = append(idx, i)
			ps = append(ps, v.P)
		}
	}
	for i, q := range benjaminiHochberg(ps) {
		out.Verdicts[idx[i]].Q = q
	}
	for i := range out.Verdicts {
		v := &out.Verdicts[i]
		if v.Status != "tested" {
			continue
		}
		switch {
		case v.Control && v.P <= 0.05:
			v.Status = "false-alarm"
		case v.Control:
			v.Status = "clean"
		case v.Q <= 0.05 && v.BackP > 0.05:
			v.Status = "supported"
		case v.Q <= 0.05:
			v.Status = "two-way" // B is just as common before A, so order carries no signal
		default:
			v.Status = "not-seen"
		}
		v.Statement = en.verdictText(v)
	}
	out.Audit.Tests = len(tests)
	return tests, placebo
}

// unusual is the chance of n or more events in a window at one place. The
// normal rate comes from everything outside the window. Where the surrounding
// two months were busier than the record as a whole, as in a storm season or
// a crisis, that local rate is the fair comparison.
func (en *engine) unusual(times []int64, w window, n int, start int64, prior float64) (p, expected float64) {
	length := float64(w.to - w.from)
	if length <= 0 {
		return 1, 0
	}
	outside := func(b window) (int, float64) {
		return countIn(times, b) - countIn(times, w), math.Max(86400, float64(b.to-b.from)-length)
	}
	k, exposure := outside(window{start, en.Now})
	p, expected = surprise(n, k, exposure, length, prior)
	const around = 30 * 86400
	near, nearby := outside(window{max(start, w.from-around), min(en.Now, w.to+around)})
	if float64(near)/nearby > float64(k)/exposure {
		if q, x := surprise(n, near, nearby, length, prior); q > p {
			return q, x
		}
	}
	return p, expected
}

// since is when the record made of these feeds became complete: the latest
// start among them, because until then part of the picture was missing.
func (en *engine) since(feeds []string) int64 {
	at := int64(0)
	for _, f := range feeds {
		t, ok := en.Since[f]
		if !ok {
			return en.Now
		}
		at = max(at, t)
	}
	return at
}

// inRecord reports whether one of these feeds observed the event, and knows
// when it began.
func inRecord(e *E, feeds []string) bool {
	if e.Props["onset"] == "unknown" {
		return false
	}
	seen := func(id string) bool {
		f, _, _ := strings.Cut(id, ":")
		return slices.Contains(feeds, f)
	}
	return seen(e.ID) || slices.ContainsFunc(e.Reports, seen)
}

func strongest(l []*E, n int) []*E {
	if len(l) > n {
		sort.SliceStable(l, func(i, j int) bool { return l[i].Mag > l[j].Mag })
		l = l[:n]
	}
	return l
}

// audit decides whether the engine should trust itself today.
func (en *engine) audit(out *Analysis, placebo []float64) {
	a := &out.Audit
	for _, v := range out.Verdicts {
		if v.Control && (v.Status == "clean" || v.Status == "false-alarm") {
			a.Controls++
			if v.Status == "false-alarm" {
				a.ControlsFired++
			}
		}
	}
	sort.Float64s(placebo)
	a.PlaceboTests = len(placebo)
	for i := range a.Curve {
		if len(placebo) > 0 {
			a.Curve[i] = float64(sort.SearchFloat64s(placebo, float64(i)*0.05+1e-12)) / float64(len(placebo))
		}
	}
	a.PlaceboRate = a.Curve[1]
	a.Trust, a.Limit = "nominal", baseLimit
	switch {
	case a.ControlsFired > 0 && binomialTail(a.ControlsFired, a.Controls, 0.05) < 0.05:
		a.Trust, a.Limit = "degraded", baseLimit/10
		a.Note = fmt.Sprintf("%d of %d negative controls fired, more than luck allows. Links now need ten times stronger evidence.", a.ControlsFired, a.Controls)
	case a.PlaceboTests >= 200 && a.PlaceboRate > 0.10:
		a.Trust, a.Limit = "degraded", baseLimit/10
		a.Note = fmt.Sprintf("Random dates were flagged %.0f%% of the time instead of 5%%. Links now need ten times stronger evidence.", a.PlaceboRate*100)
	case a.Controls == 0:
		a.Note = "Not enough history yet to run the negative controls."
	default:
		a.Note = fmt.Sprintf("%d of %d negative controls fired. Random dates were flagged %.1f%% of the time at the 5%% level.", a.ControlsFired, a.Controls, a.PlaceboRate*100)
	}
}

// ---------------------------------------------------------------- grading

func (en *engine) grade(out *Analysis, tests []pairTest) []Relation {
	var rels []Relation
	shownFor := map[string]int{}
	sort.SliceStable(tests, func(i, j int) bool { return tests[i].a.T0 > tests[j].a.T0 })
	for i := range tests {
		t := &tests[i]
		if len(t.bs) == 0 {
			continue
		}
		v := &out.Verdicts[t.verdict]
		sort.Slice(t.bs, func(i, j int) bool { return t.bs[i].T0 < t.bs[j].T0 })
		shown := t.bs[:min(3, len(t.bs))]
		for _, b := range shown {
			if k := t.h.ID + "|" + b.ID; shownFor[k] >= 3 {
				continue
			} else {
				shownFor[k]++
			}
			r := Relation{ID: t.h.ID + "|" + t.a.ID + "|" + b.ID, A: t.a.ID, B: b.ID, Rule: t.h.ID, Lag: b.T0 - t.a.T0, Km: -1, T: b.T0,
				Seen: len(t.bs), Expected: t.expected, P: t.p, Q: t.q, For: []string{}, Against: []string{}}
			if t.h.Reach == Radius {
				r.Km = math.Round(distance(t.a, b))
			}
			rare := t.q <= out.Audit.Limit
			against := 0
			if t.h.Downwind {
				if note, toward, ok := en.downwind(t.a, b); ok {
					if toward {
						r.For = append(r.For, note)
					} else {
						r.Against = append(r.Against, note)
						against++
					}
				}
			}
			r.Drivers = en.drivers(t.a, b, t.h)
			switch {
			case rare && against == 0:
				r.Grade = Consistent
			default:
				r.Grade = Chance
			}
			en.explain(&r, t, v, b, rare)
			rels = append(rels, r)
		}
	}
	return rels
}

// explain writes the case for and against, in words the guard has approved.
func (en *engine) explain(r *Relation, t *pairTest, v *Verdict, b *E, rare bool) {
	where := "in the same country"
	if r.Km >= 0 {
		where = fmt.Sprintf("%.0f km away", r.Km)
	} else if t.h.Reach == Global {
		where = "with no location to compare"
	}
	exp := fewer(t.expected)
	if r.Grade == Consistent {
		r.Statement = fmt.Sprintf("Began %s later, %s. That fits a documented process and is rare here by chance. It does not show that one produced the other.", ago(r.Lag), where)
	} else {
		r.Statement = fmt.Sprintf("Began %s later, %s. Overlaps like this are common enough here that chance is the simplest reading.", ago(r.Lag), where)
	}
	r.For = append(r.For, t.h.Mechanism+" ("+t.h.Ref.Title+")")
	if rare {
		r.For = append(r.For, fmt.Sprintf("%d seen where %s would be expected by chance (q = %s).", r.Seen, exp, prob(r.Q)))
	} else if t.usual > 0.2 {
		r.Against = append(r.Against, fmt.Sprintf("Events like the first are so frequent here that one precedes any later event %.0f%% of the time.", t.usual*100))
	} else {
		r.Against = append(r.Against, fmt.Sprintf("%d seen where %s would be expected by chance, which is not unusual once every other pair checked is counted (q = %s).", r.Seen, exp, prob(r.Q)))
	}
	switch v.Status {
	case "supported":
		r.For = append(r.For, fmt.Sprintf("Across %.0f days the same order occurred after %d of %d such events, against %.1f expected.", v.Days, v.Hits, v.Anchors, v.Expected))
	case "two-way":
		r.Against = append(r.Against, "Historically the second kind is just as common before the first, which points to a shared background rather than a sequence.")
	case "not-seen":
		r.Against = append(r.Against, fmt.Sprintf("Across %.0f days this pattern has not stood out: %d of %d, against %.1f expected.", v.Days, v.Hits, v.Anchors, v.Expected))
	default:
		r.Against = append(r.Against, "There is too little shared history to test the pattern as a whole.")
	}
	if t.h.Debated {
		r.Against = append(r.Against, "Scientists disagree on how often this mechanism operates.")
	}
	if len(r.Drivers) > 0 {
		r.Against = append(r.Against, fmt.Sprintf("%d other event could stand behind both.", len(r.Drivers)))
		if len(r.Drivers) > 1 {
			r.Against[len(r.Against)-1] = fmt.Sprintf("%d other events could stand behind both.", len(r.Drivers))
		}
	}
	if b.Kind == model.Outage && b.Props["corroborated"] != true {
		r.Against = append(r.Against, "Only one of IODA's independent signals dropped, so the outage itself is uncertain.")
	}
	if t.a.Kind == model.Unrest || b.Kind == model.Unrest {
		r.Against = append(r.Against, "The unrest report was coded by software from news text and may be misplaced.")
	}
}

// drivers looks for a third event that a documented mechanism connects to
// both, the classic way two unrelated things come to move together.
func (en *engine) drivers(a, b *E, used *Hypothesis) []string {
	var out []string
	for i := range Hypotheses {
		h1 := &Hypotheses[i]
		if h1.Control || h1.B != a.Kind || h1.ID == used.ID {
			continue
		}
		for _, c := range en.kinds[h1.A] {
			if c.ID == a.ID || c.ID == b.ID || (h1.PickA != nil && !h1.PickA(c)) || (h1.PickB != nil && !h1.PickB(a)) || !inside(h1.span(c), a.T0) || !h1.covers(c, a) {
				continue
			}
			for j := range Hypotheses {
				h2 := &Hypotheses[j]
				if !h2.Control && h2.A == c.Kind && h2.B == b.Kind && (h2.PickA == nil || h2.PickA(c)) && inside(h2.span(c), b.T0) && h2.covers(c, b) {
					out = append(out, c.ID)
					break
				}
			}
			if len(out) == 5 {
				return out
			}
		}
	}
	return out
}

func inside(w window, t int64) bool { return t >= w.from && t <= w.to }

// downwind compares the model wind at a source of smoke or ash with the
// direction of the place where the air got worse.
func (en *engine) downwind(a, b *E) (note string, toward, ok bool) {
	if en.Wind == nil || max(b.T1, b.T0) < en.WindAt-24*3600 {
		return "", false, false
	}
	speed, to := en.Wind(a.Lat, a.Lon)
	if speed < 1.5 {
		return "", false, false
	}
	bearing := geo.Bearing(a.Lat, a.Lon, b.Lat, b.Lon)
	off := geo.AngleDiff(to, bearing)
	if off <= 60 {
		return fmt.Sprintf("Surface wind blows toward the %s and %s lies to the %s, so drift is possible.", geo.Compass(to), b.Place, geo.Compass(bearing)), true, true
	}
	if off >= 100 {
		return fmt.Sprintf("Surface wind blows toward the %s but %s lies to the %s, so drift is unlikely.", geo.Compass(to), b.Place, geo.Compass(bearing)), false, true
	}
	return "", false, false
}

// ---------------------------------------------------------------- sequences

// sequences assigns earthquakes to larger ones that opened an aftershock
// window over them. Besides being useful to see, this stops one big sequence
// from counting as hundreds of independent pieces of evidence.
func (en *engine) sequences() []Relation {
	quakes := en.pick(model.Quake, magAtLeast(4.5))
	bySize := append([]*E(nil), quakes...)
	sort.Slice(bySize, func(i, j int) bool {
		return bySize[i].Mag > bySize[j].Mag || (bySize[i].Mag == bySize[j].Mag && bySize[i].ID < bySize[j].ID)
	})
	var out []Relation
	for _, m := range bySize {
		if m.Mag < 5.5 || en.after[m.ID] != "" {
			continue
		}
		km, days := aftershockWindow(m.Mag)
		end := m.T0 + int64(days*86400)
		i := sort.Search(len(quakes), func(i int) bool { return quakes[i].T0 > m.T0 })
		for ; i < len(quakes) && quakes[i].T0 <= end; i++ {
			q := quakes[i]
			if q.ID == m.ID || q.Mag >= m.Mag || en.after[q.ID] != "" || math.Abs(q.Lat-m.Lat)*110 > km {
				continue
			}
			d := geo.Km(m.Lat, m.Lon, q.Lat, q.Lon)
			if d > km {
				continue
			}
			en.after[q.ID] = m.ID
			if q.T0 < en.Now-recent {
				continue
			}
			doubt := []string{"Independent earthquakes also fall inside such windows, more so in very active regions."}
			if q.T0-m.T0 > 60*86400 {
				doubt = append([]string{fmt.Sprintf("Aftershocks thin out quickly. After %s, ordinary activity of the region fits just as well.", ago(q.T0-m.T0))}, doubt...)
			}
			out = append(out, Relation{ID: "seq|" + m.ID + "|" + q.ID, A: m.ID, B: q.ID, Grade: Sequence, Lag: q.T0 - m.T0, Km: math.Round(d), T: q.T0,
				Statement: fmt.Sprintf("Falls inside the standard aftershock window of the M %.1f earthquake %s earlier, %.0f km away. This is a convention for grouping; no single quake can be proven to be an aftershock.", m.Mag, ago(q.T0-m.T0), d),
				For:       []string{fmt.Sprintf("Within %.0f km and %.0f days of a larger earthquake (Gardner and Knopoff, 1974).", km, days)},
				Against:   doubt})
		}
	}
	return out
}

// ---------------------------------------------------------------- statements

// stated collects links that a responsible authority has itself published.
func (en *engine) stated() []Relation {
	var out []Relation
	byID := map[string]*E{}
	for _, e := range en.Events {
		byID[e.ID] = e
		for _, r := range e.Reports {
			byID[r] = e
		}
	}
	for _, s := range en.kinds[model.Space] {
		for _, id := range strings2(s.Props["linked"]) {
			c := byID[id]
			if c == nil || c.ID == s.ID || c.T0 > s.T0 {
				continue
			}
			out = append(out, Relation{ID: "stated|" + c.ID + "|" + s.ID, A: c.ID, B: s.ID, Grade: Stated, Rule: "donki", Lag: s.T0 - c.T0, Km: -1, T: s.T0,
				Statement: "NASA's space weather analysts list these as linked activities in the DONKI database.",
				For:       []string{"Recorded as a linked event by NASA DONKI."}, Against: []string{"Analyst records can be revised."}})
		}
	}
	for _, t := range en.kinds[model.Tsunami] {
		qlat, ok1 := t.Props["qlat"].(float64)
		qlon, ok2 := t.Props["qlon"].(float64)
		if !ok1 || !ok2 {
			continue
		}
		var best *E
		bestKm := 150.0
		for _, q := range en.kinds[model.Quake] {
			if d := t.T0 - q.T0; d < 0 || d > 4*3600 || q.Mag < 4.5 {
				continue
			}
			if d := geo.Km(qlat, qlon, q.Lat, q.Lon); d < bestKm {
				best, bestKm = q, d
			}
		}
		if best != nil {
			out = append(out, Relation{ID: "stated|" + best.ID + "|" + t.ID, A: best.ID, B: t.ID, Grade: Stated, Rule: "tsunami", Lag: t.T0 - best.T0, Km: math.Round(bestKm), T: t.T0,
				Statement: "The warning centre issued this bulletin about this earthquake.",
				For:       []string{"The bulletin gives this earthquake's position and magnitude."},
				Against:   []string{"A bulletin is an assessment of risk. Most earthquakes it covers are followed by no destructive wave."}})
		}
	}
	return out
}

func strings2(v any) []string {
	switch l := v.(type) {
	case []string:
		return l
	case []any: // the same list after a trip through the database
		out := make([]string, 0, len(l))
		for _, x := range l {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// ---------------------------------------------------------------- matrix

// matrix scans every ordered pair of kinds with one fixed window (72 hours,
// same country) to surface patterns nobody registered in advance. These are
// prompts for a closer look, never findings.
func (en *engine) matrix() []Cell {
	known := map[[2]model.Kind]bool{}
	for _, h := range Hypotheses {
		if !h.Control {
			known[[2]model.Kind{h.A, h.B}] = true
		}
	}
	h := Hypothesis{Hours: [2]float64{0, 72}, Reach: Country}
	usable := func(k model.Kind) []*E {
		return en.pick(k, func(e *E) bool {
			return e.ISO3 != "" && en.after[e.ID] == "" && (k != model.Quake || e.Mag >= 4.5) && inRecord(e, Records[k])
		})
	}
	lists := map[model.Kind][]*E{}
	for _, k := range model.Kinds {
		lists[k.Kind] = usable(k.Kind)
	}
	var cells []Cell
	var ps []float64
	for _, ka := range model.Kinds {
		for _, kb := range model.Kinds {
			c := Cell{A: ka.Kind, B: kb.Kind, P: 1, Q: 1, Lift: -1, Known: known[[2]model.Kind{ka.Kind, kb.Kind}]}
			start := max(en.since(Records[ka.Kind]), en.since(Records[kb.Kind]))
			byCountry := map[string][]int64{}
			for _, b := range lists[kb.Kind] {
				if b.T0 >= start {
					byCountry[b.ISO3] = append(byCountry[b.ISO3], b.T0)
				}
			}
			var near [][]int64
			var wins []window
			for _, a := range lists[ka.Kind] {
				if a.T0 < start || ka.Kind == kb.Kind {
					continue
				}
				near = append(near, byCountry[a.ISO3])
				wins = append(wins, window{a.T0 + 1, a.T0 + int64(h.Hours[1]*3600)})
			}
			if len(wins) > 500 {
				near, wins = near[len(near)-500:], wins[len(wins)-500:]
			}
			c.Anchors = len(wins)
			if len(wins) >= 10 && len(byCountry) > 0 && en.Now-start >= 9*86400 {
				r := shiftTest(near, wins, start, en.Now)
				if c.Hits = r.Hits; r.Tested && r.Expected > 0.5 {
					c.Lift, c.P = float64(r.Hits)/r.Expected, r.P
					ps = append(ps, r.P)
				}
			}
			cells = append(cells, c)
		}
	}
	q := benjaminiHochberg(ps)
	i := 0
	for j := range cells {
		if cells[j].Lift >= 0 {
			cells[j].Q = q[i]
			i++
		}
	}
	return cells
}

// ---------------------------------------------------------------- situations

// situations joins events connected by anything stronger than chance.
func (en *engine) situations(rels []Relation) []Situation {
	parent := map[string]string{}
	var find func(string) string
	find = func(x string) string {
		if p, ok := parent[x]; ok && p != x {
			parent[x] = find(p)
			return parent[x]
		}
		parent[x] = x
		return x
	}
	for _, r := range rels {
		if r.Grade != Chance {
			parent[find(r.A)] = find(r.B)
		}
	}
	byID := map[string]*E{}
	for _, e := range en.Events {
		byID[e.ID] = e
	}
	groups := map[string][]*E{}
	for id := range parent {
		if e := byID[id]; e != nil {
			groups[find(id)] = append(groups[find(id)], e)
		}
	}
	var out []Situation
	for _, g := range groups {
		var lead *E
		for _, e := range g {
			if e.Kind == model.News {
				continue
			}
			if lead == nil || e.Level > lead.Level || (e.Level == lead.Level && (e.Mag > lead.Mag && e.Kind == lead.Kind || e.T0 < lead.T0)) {
				lead = e
			}
		}
		current := 0
		for _, e := range g {
			if max(e.T0, e.T1) >= en.Now-14*86400 {
				current++
			}
		}
		if lead == nil || current < 2 {
			continue
		}
		sort.Slice(g, func(i, j int) bool { return g[i].T0 < g[j].T0 || (g[i].T0 == g[j].T0 && g[i].ID < g[j].ID) })
		s := Situation{ID: "sit:" + lead.ID, Title: lead.Title, T0: g[0].T0, ISO3: lead.ISO3}
		for _, e := range g {
			if max(e.T0, e.T1) >= en.Now-3*86400 {
				s.Level = max(s.Level, e.Level)
			}
		}
		seen := map[model.Kind]bool{}
		for _, e := range g {
			s.Events = append(s.Events, e.ID)
			s.T1 = max(s.T1, e.T1)
			if !seen[e.Kind] {
				seen[e.Kind] = true
				s.Kinds = append(s.Kinds, e.Kind)
			}
		}
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Level != b.Level {
			return a.Level > b.Level
		}
		if a.T1 != b.T1 {
			return a.T1 > b.T1
		}
		return a.ID < b.ID
	})
	return out
}

// ---------------------------------------------------------------- wording

func (en *engine) verdictText(v *Verdict) string {
	switch v.Status {
	case "supported":
		return fmt.Sprintf("Followed %d of %d times, against %.1f expected by chance. The order matters: run backwards, the pattern fades. This supports an association, not proof of a mechanism.", v.Hits, v.Anchors, v.Expected)
	case "two-way":
		return fmt.Sprintf("Followed %d of %d times, against %.1f expected, but the reverse order is just as common. A shared season, region or reporting habit fits as well as any sequence.", v.Hits, v.Anchors, v.Expected)
	case "not-seen":
		return fmt.Sprintf("Followed %d of %d times, against %.1f expected by chance. No pattern beyond luck so far.", v.Hits, v.Anchors, v.Expected)
	case "clean":
		return fmt.Sprintf("Followed %d of %d times, against %.1f expected by chance. Correctly finds nothing.", v.Hits, v.Anchors, v.Expected)
	case "false-alarm":
		return fmt.Sprintf("Followed %d of %d times, against %.1f expected. No accepted mechanism exists, so this is the engine fooling itself, and the count feeds its self-check.", v.Hits, v.Anchors, v.Expected)
	}
	// Not testable yet, and why.
	switch need := float64(3*v.window) / 86400; {
	case v.Days < need:
		return fmt.Sprintf("Both feeds have been recorded together for %.1f days. The test needs %.0f, three times the length of its window.", v.Days, math.Ceil(need))
	case v.absent:
		return fmt.Sprintf("No event of the second kind in the %.0f days both feeds cover.", v.Days)
	case v.Anchors == 0:
		return fmt.Sprintf("No finished case in the %.0f days both feeds cover. The test needs at least 8.", v.Days)
	case v.Anchors < 8:
		return fmt.Sprintf("Only %d finished %s in the %.0f days both feeds cover. The test needs at least 8.", v.Anchors, map[bool]string{true: "case", false: "cases"}[v.Anchors == 1], v.Days)
	}
	return fmt.Sprintf("%d finished cases, but the window is %.0f days long, and %.0f days of history hold too few separate periods of that length to compare with.", v.Anchors, float64(v.window)/86400, v.Days)
}

// ago words a duration at a sensible precision.
func ago(s int64) string {
	switch {
	case s < 90:
		return "about a minute"
	case s < 5400:
		return fmt.Sprintf("%d minutes", (s+30)/60)
	case s < 36*3600:
		return fmt.Sprintf("%d hours", (s+1800)/3600)
	}
	return fmt.Sprintf("%d days", (s+43200)/86400)
}

func fewer(x float64) string {
	if x < 0.01 {
		return "fewer than 0.01"
	}
	return strings.TrimSuffix(fmt.Sprintf("%.2f", x), "0")
}

func prob(p float64) string {
	if p < 0.001 {
		return "under 0.001"
	}
	return fmt.Sprintf("%.3f", p)
}
