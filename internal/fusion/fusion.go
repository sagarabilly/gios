// Package fusion turns raw reports into one entry per physical event.
//
// Four agencies locating one earthquake is still one earthquake. Counting it
// four times would clutter the display and poison every statistic downstream,
// so reports are merged first and compared for relationships afterwards.
package fusion

import (
	"maps"
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"

	"gios/internal/geo"
	"gios/internal/model"
)

type event = model.Event

// matcher decides which reports of one kind describe the same thing.
type matcher struct {
	priority []string                  // whose description wins, best first
	km       float64                   // widest separation worth comparing
	gap      int64                     // widest silence between two active spells, seconds
	many     bool                      // one source may contribute several reports
	score    func(a, b *event) float64 // 1 or less means the same event
}

const day = 86400

var matchers = map[model.Kind]matcher{
	model.Quake:   {[]string{"usgs", "emsc", "bmkg", "jma", "gdacs"}, 300, 135, false, quakeScore},
	model.Tsunami: {[]string{"tsunami"}, 100, 6 * 3600, true, func(a, b *event) float64 { return km(a, b) / 100 }},
	model.Volcano: {[]string{"hans", "gvp", "gdacs", "eonet"}, 100, 21 * day, false, volcanoScore},
	model.Storm:   {[]string{"nhc", "gdacs", "eonet"}, 1500, 2 * day, false, stormScore},
	model.Flood:   {[]string{"gdacs", "eonet"}, 200, 3 * day, false, floodScore},
	model.Fire:    {[]string{"gdacs", "eonet", "firms"}, 60, 2 * day, false, fireScore},
	model.Drought: {[]string{"gdacs", "eonet"}, 600, 30 * day, false, func(a, b *event) float64 { return km(a, b) / 600 }},
	model.Space:   {[]string{"swpc", "gfz", "donki"}, 0, 6 * 3600, true, spaceScore},
}

func km(a, b *event) float64 { return geo.Km(a.Lat, a.Lon, b.Lat, b.Lon) }

// quakeScore allows for the usual disagreement between networks: seconds in
// origin time, tens of kilometres in place, a few tenths in magnitude. JMA
// publishes times to the minute.
func quakeScore(a, b *event) float64 {
	st, sd := 12.0, 60.0
	if a.Src == "jma" || b.Src == "jma" {
		st = 45
	}
	if math.Max(a.Mag, b.Mag) >= 6 {
		sd = 100
	}
	dt, dd, dm := float64(a.T0-b.T0)/st, km(a, b)/sd, (a.Mag-b.Mag)/0.5
	return (dt*dt + dd*dd + dm*dm) / 9
}

func volcanoScore(a, b *event) float64 {
	na, nb := volcanoName(a), volcanoName(b)
	if na != "" && na == nb {
		return 0.1
	}
	return km(a, b) / 30
}

func volcanoName(e *event) string {
	if n, ok := e.Props["volcano"].(string); ok {
		return n
	}
	n, _, ok := strings.Cut(geo.Fold(e.Title), " volcano")
	if !ok {
		return ""
	}
	return n
}

func floodScore(a, b *event) float64 {
	if a.ISO3 != b.ISO3 {
		return 9
	}
	return km(a, b) / 200
}

func fireScore(a, b *event) float64 { return km(a, b) / (25 + math.Max(a.Radius, b.Radius)) }

func spaceScore(a, b *event) float64 {
	if a.Props["sub"] != b.Props["sub"] {
		return 9
	}
	switch a.Props["sub"] {
	case "geomag":
		return 0.5
	case "flare": // begin times agree to within minutes
		return math.Abs(float64(a.T0-b.T0)) / 1200
	}
	return 9
}

var (
	stormKind   = regexp.MustCompile(`(?i)^(super |major |severe |very |extremely |intense |post-|sub)*(typhoon|hurricane|tropical (cyclone|storm|depression)|cyclonic storm|cyclone|storm|depression)\s+`)
	stormYear   = regexp.MustCompile(`-\d\d$`)
	stormNumber = regexp.MustCompile(`\d|^(one|two|three|four|five|six|seven|eight|nine|ten|eleven|twelve|(thir|four|fif|six|seven|eigh|nine)teen|(twen|thir)ty(-\w+)?)(-[a-z])?$`)
)

// StormName returns a cyclone's given name in lower case, or "" while it has
// only a number.
func StormName(title string) string {
	n := strings.TrimSpace(stormYear.ReplaceAllString(stormKind.ReplaceAllString(strings.TrimSpace(title), ""), ""))
	n = geo.Fold(n)
	if stormNumber.MatchString(n) {
		return ""
	}
	return n
}

func stormScore(a, b *event) float64 {
	na, nb := StormName(a.Title), StormName(b.Title)
	switch {
	case na != "" && na == nb:
		return 0.05
	case na != "" && nb != "":
		return 9 // two named storms are two storms, however close
	}
	best := math.Inf(1)
	for _, p := range fixes(a) {
		for _, q := range fixes(b) {
			if dt := p.T - q.T; dt <= 18*3600 && dt >= -18*3600 {
				best = math.Min(best, geo.Km(p.Lat, p.Lon, q.Lat, q.Lon))
			}
		}
	}
	return best / 300
}

func fixes(e *event) []model.TrackPoint {
	if len(e.Track) > 0 {
		return e.Track
	}
	return []model.TrackPoint{{T: e.T1, Lat: e.Lat, Lon: e.Lon}}
}

// apart is the silence between two active spells; zero when they overlap.
func apart(a, b *event) int64 {
	return max(0, max(a.T0, b.T0)-min(max(a.T1, a.T0), max(b.T1, b.T0)))
}

type pair struct {
	i, j  int
	score float64
}

// candidates lists the pairs close enough to be one event. Sorting by time or
// latitude first keeps this from comparing everything with everything.
func (m matcher) candidates(kind model.Kind, l []*event) []pair {
	var out []pair
	try := func(i, j int) {
		a, b := l[i], l[j]
		if (a.Src == b.Src && !m.many) || apart(a, b) > m.gap {
			return
		}
		if s := m.score(a, b); s <= 1 {
			out = append(out, pair{i, j, s})
		}
	}
	order := make([]int, len(l))
	for i := range order {
		order[i] = i
	}
	switch kind {
	case model.Quake:
		sort.Slice(order, func(x, y int) bool { return l[order[x]].T0 < l[order[y]].T0 })
		for x := range order {
			for y := x + 1; y < len(order) && l[order[y]].T0-l[order[x]].T0 <= m.gap; y++ {
				try(order[x], order[y])
			}
		}
	case model.Storm, model.Space: // few, and storms move
		for x := range order {
			for y := x + 1; y < len(order); y++ {
				try(x, y)
			}
		}
	default:
		sort.Slice(order, func(x, y int) bool { return l[order[x]].Lat < l[order[y]].Lat })
		for x := range order {
			for y := x + 1; y < len(order) && (l[order[y]].Lat-l[order[x]].Lat)*110 <= m.km; y++ {
				try(order[x], order[y])
			}
		}
	}
	sort.Slice(out, func(x, y int) bool {
		if out[x].score != out[y].score {
			return out[x].score < out[y].score
		}
		return l[out[x].i].ID+l[out[x].j].ID < l[out[y].i].ID+l[out[y].j].ID
	})
	return out
}

// Merge fuses the reports of one kind. The input is never modified.
func Merge(kind model.Kind, reports []*event) []*event {
	m, ok := matchers[kind]
	out := make([]*event, 0, len(reports))
	if !ok {
		for _, r := range reports {
			e := *r
			e.Reports = []string{r.ID}
			out = append(out, &e)
		}
		return out
	}
	// Join the closest pairs first. A report joins a group only if it fits
	// every member, so A~B and B~C never drag in an A and C that disagree.
	group := make([][]int, len(reports))
	home := make([]int, len(reports))
	for i := range reports {
		group[i], home[i] = []int{i}, i
	}
	for _, p := range m.candidates(kind, reports) {
		a, b := home[p.i], home[p.j]
		if a == b || !m.compatible(reports, group[a], group[b]) {
			continue
		}
		for _, x := range group[b] {
			home[x] = a
		}
		group[a], group[b] = append(group[a], group[b]...), nil
	}
	for _, g := range group {
		if g != nil {
			members := make([]*event, len(g))
			for i, x := range g {
				members[i] = reports[x]
			}
			out = append(out, m.fuse(kind, members))
		}
	}
	return out
}

func (m matcher) compatible(l []*event, a, b []int) bool {
	for _, i := range a {
		for _, j := range b {
			if l[i].Src == l[j].Src && !m.many {
				return false
			}
			if !m.many && (apart(l[i], l[j]) > m.gap || m.score(l[i], l[j]) > 1.8) {
				return false
			}
		}
	}
	return true
}

// Agency is one network's own measurement of an earthquake.
type Agency struct {
	Src   string  `json:"src"`
	Mag   float64 `json:"mag"`
	Unit  string  `json:"unit"`
	Depth float64 `json:"depth"`
	Km    float64 `json:"km"` // from the adopted epicentre
	DT    int64   `json:"dt"` // seconds from the adopted origin time
}

// Link is where one of the merged reports can be read.
type Link struct {
	Src string `json:"src"`
	URL string `json:"url"`
}

func (m matcher) fuse(kind model.Kind, l []*event) *event {
	rank := func(e *event) int {
		if i := slices.Index(m.priority, e.Src); i >= 0 {
			return i
		}
		return len(m.priority)
	}
	sort.Slice(l, func(i, j int) bool {
		if a, b := rank(l[i]), rank(l[j]); a != b {
			return a < b
		}
		if kind == model.Tsunami { // the newest bulletin replaces the ones before
			return l[i].T0 > l[j].T0
		}
		return l[i].T0 < l[j].T0 || (l[i].T0 == l[j].T0 && l[i].ID < l[j].ID)
	})
	e := *l[0]
	e.Reports = nil
	e.Props = map[string]any{}
	var links []Link
	for _, r := range l {
		e.Reports = append(e.Reports, r.ID)
		for k, v := range r.Props {
			if _, taken := e.Props[k]; !taken {
				e.Props[k] = v
			}
		}
		if r.URL != "" && !slices.ContainsFunc(links, func(x Link) bool { return x.URL == r.URL }) {
			links = append(links, Link{r.Src, r.URL})
		}
		if e.Note == "" {
			e.Note = r.Note
		}
		if e.ISO3 == "" {
			e.ISO3 = r.ISO3
		}
		if len(r.Track) > len(e.Track) {
			e.Track = r.Track
		}
		e.Upd = max(e.Upd, r.Upd)
	}
	if len(links) > 1 {
		e.Props["links"] = links
	}
	switch kind {
	case model.Quake:
		var agencies []Agency
		for _, r := range l {
			if r.Src != "gdacs" { // GDACS reuses the USGS solution, so it is not a second opinion
				agencies = append(agencies, Agency{r.Src, r.Mag, r.Unit, r.Depth, math.Round(km(&e, r)), r.T0 - e.T0})
			}
		}
		if len(agencies) > 1 {
			e.Props["agencies"] = agencies
		}
		return &e
	case model.Tsunami:
		best := 0
		for _, r := range l {
			c, _ := r.Props["category"].(string)
			if s := tsunamiRank(c); s > best {
				best, e.Props["peak"] = s, c
			}
		}
	case model.Fire:
		for _, r := range l {
			if _, have := e.Props[r.Unit]; !have && r.Unit != "" {
				e.Props[r.Unit] = r.Mag // "MW" from satellites, "ha" from ground reports
			}
		}
	case model.Storm:
		e.Now = winds(l)
		for _, r := range l {
			e.Mag = math.Max(e.Mag, r.Mag)
		}
	}
	for _, r := range l {
		e.T0, e.T1, e.Open = min(e.T0, r.T0), max(e.T1, r.T1), e.Open || r.Open
	}
	if !e.Open {
		e.Now = 0
	}
	return &e
}

// winds finds how strong a storm is now: the newest fix that carries a wind.
// It returns 0 when that cannot be told, because the fix is old, or because
// another agency reports stronger winds than the whole track shows, so the
// storm may have grown since.
func winds(l []*event) float64 {
	var now, top, claimed float64
	var fix, last int64
	official := false
	for _, r := range l {
		claimed, last = math.Max(claimed, r.Mag), max(last, r.T1)
		if n := len(r.Track); n > 0 && r.Track[n-1].Wind > 0 && r.Track[n-1].T > fix {
			fix, now, top, official = r.Track[n-1].T, r.Track[n-1].Wind, 0, r.Src == "nhc"
			for _, p := range r.Track {
				top = math.Max(top, p.Wind)
			}
		}
	}
	if last-fix > 36*3600 || !official && claimed > top+5 {
		return 0
	}
	return now
}

func tsunamiRank(category string) int {
	switch strings.ToLower(category) {
	case "warning", "threat":
		return 3
	case "watch", "advisory":
		return 2
	case "information":
		return 1
	}
	return 0
}

// Continue joins a new report to an earlier one of the same thing, for feeds
// whose identifiers change from one download to the next. It returns the
// report to store and, if the earlier one describes a separate, finished
// episode, a renamed copy of it to keep.
func Continue(old, now *event) (keep, archive *event) {
	const pause = 14 * day
	if max(old.T1, old.T0)+pause < now.T0 {
		past := *old
		past.ID, past.Open = old.ID+":"+itoa(old.T0), false
		return now, &past
	}
	e := *now
	if old.T0 < e.T0 {
		e.T0 = old.T0
		// The start is only as well known as it was the first time.
		if v, ok := old.Props["onset"]; ok || e.Props["onset"] != nil {
			e.Props = maps.Clone(e.Props)
			delete(e.Props, "onset")
			if ok {
				e.Props["onset"] = v
			}
		}
	}
	return &e, nil
}

func itoa(v int64) string {
	var b [20]byte
	i := len(b)
	for ; v > 0; v /= 10 {
		i--
		b[i] = byte('0' + v%10)
	}
	return string(b[i:])
}
