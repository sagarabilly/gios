package hub

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"gios/internal/correlate"
	"gios/internal/journal"
	"gios/internal/model"
	"gios/internal/sources"
)

// The journal must stay readable, so one round of news may fill only a few
// lines; the rest is counted.
const (
	mostEvents = 12
	mostLinks  = 6
	mostBlob   = 8
	recent     = 12 * 3600 // older events are history arriving late, not news
)

// trouble goes into the log file and the journal.
func (h *Hub) trouble(format string, args ...any) {
	h.log(format, args...)
	h.Journal.Addf("system", journal.Fault, "", "", format, args...)
}

// worth tells whether an event deserves a line. Weather services issue
// hundreds of cautions a day, so there only the strongest level counts.
func worth(e *event) bool {
	switch e.Kind {
	case model.News:
		return false
	case model.Weather:
		return e.Level >= model.Warning
	case model.Quake:
		return e.Level >= model.Caution || e.Mag >= 5.5
	}
	return e.Level >= model.Caution
}

// tell writes about events that are new, or have become more serious.
func (h *Hub) tell(up []*event, before map[string]model.Level) {
	now := h.now()
	var news []*event
	for _, e := range up {
		was, known := before[e.ID]
		if !worth(e) || known && e.Level <= was || max(e.T0, e.T1, e.Upd) < now-recent || !known && e.T0 < now-10*day {
			continue
		}
		news = append(news, e)
	}
	sort.SliceStable(news, func(i, j int) bool { return news[i].Level > news[j].Level })
	for i, e := range news {
		if i == mostEvents {
			h.Journal.Addf("event", journal.Note, "", "page:alerts", "and %d more events of note", len(news)-i)
			break
		}
		text := e.Title
		if was, known := before[e.ID]; known {
			text += ": raised from " + strings.ToLower(was.String()) + " to " + strings.ToLower(e.Level.String())
		} else if e.Why != "" {
			text += " · " + e.Why
		}
		h.Journal.Add("event", max(journal.Note, int(e.Level)), string(e.Kind), e.ID, text)
	}
}

// links writes about relations that the engine shows for the first time, and
// about its tests when they come out differently. They run every minute or so.
func (h *Hub) links(a, was *correlate.Analysis) {
	result := func(a *correlate.Analysis) string {
		strong := 0
		for _, r := range a.Relations {
			if r.Grade == correlate.Stated || r.Grade == correlate.Consistent {
				strong++
			}
		}
		return fmt.Sprintf("%d beyond coincidence, %d everyday ones, %d set aside as chance, %d of %d controls fired",
			strong, a.Audit.Shown-strong, a.Audit.Rejected, a.Audit.ControlsFired, a.Audit.Controls)
	}
	if now := result(a); was == nil || now != result(was) {
		h.Journal.Addf("engine", journal.Routine, "", "page:links", "%s tests: %s", thousands(a.Audit.Tests), now)
	}
	if was == nil {
		return
	}
	known := map[string]bool{}
	for _, r := range was.Relations {
		known[r.ID] = true
	}
	n := 0
	for _, r := range a.Relations {
		// Pairs that chance explains, and everyday sequences, are on the Links page only.
		if known[r.ID] || r.Grade != correlate.Stated && r.Grade != correlate.Consistent {
			continue
		}
		if n++; n <= mostLinks {
			h.Journal.Add("engine", journal.Note, "", "rel:"+r.ID, "New link: "+r.Statement)
		}
	}
	if n > mostLinks {
		h.Journal.Addf("engine", journal.Note, "", "page:links", "and %d more new links", n-mostLinks)
	}
}

func thousands(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

type notice struct {
	level    int
	ref      string
	text     string
	priority int
}

// compare finds what a reader would want to know about in the new version of a
// data set that is not made of events.
func (h *Hub) compare(name string, old, new []byte) []notice {
	switch name {
	case "advice":
		return h.adviceNews(old, new)
	case "kev":
		return flawNews(old, new)
	case "launches":
		return launchNews(old, new, h.now())
	case "sigmet":
		return skyNews(old, new)
	case "faa":
		return stopNews(old, new)
	case "alarms":
		return h.alarmNews(old, new)
	case "services":
		return h.serviceNews(old, new)
	case "policy":
		return h.rateNews(old, new)
	case "fx":
		return moneyNews(old, new)
	case "quotes":
		return h.priceNews(old, new)
	case "straits":
		return straitNews(old, new)
	case "disruptions":
		return routeNews(old, new, h.now())
	case "waterways":
		return levelNews(old, new)
	}
	return nil
}

// both decodes the two versions; a first version has nothing to compare with.
func both[T any](old, new []byte) (a, b T, ok bool) {
	ok = len(old) > 0 && json.Unmarshal(old, &a) == nil && json.Unmarshal(new, &b) == nil
	return
}

func (h *Hub) remark(name string, old, new []byte) {
	l := h.compare(name, old, new)
	sort.SliceStable(l, func(i, j int) bool {
		if l[i].priority != l[j].priority {
			return l[i].priority > l[j].priority
		}
		return l[i].text < l[j].text
	})
	for i, n := range l {
		if i == mostBlob {
			h.Journal.Addf("notice", journal.Note, name, n.ref, "and %d more changes", len(l)-i)
			break
		}
		h.Journal.Add("notice", n.level, name, n.ref, n.text)
	}
}

func (h *Hub) adviceNews(old, new []byte) (out []notice) {
	a, b, ok := both[map[string]sources.Advice](old, new)
	if !ok {
		return nil
	}
	pages := map[string]bool{} // one GOV.UK page may cover several countries
	for iso, x := range b {
		c := h.env.Geo.ByISO3(iso)
		was, known := a[iso]
		if c == nil || !known {
			continue
		}
		if x.Level > 0 && was.Level > 0 && x.Level != was.Level {
			way, level := "lowered", journal.Note
			if x.Level > was.Level {
				way = "raised"
				if x.Level >= 3 {
					level = journal.Caution
				}
			}
			out = append(out, notice{level, "guide:" + iso, fmt.Sprintf("The US State Department %s its travel advice for %s from level %d to %d", way, c.Name, was.Level, x.Level), 9})
		}
		if x.UKT > was.UKT && was.UKT > 0 && !pages[x.UKSlug] {
			pages[x.UKSlug] = true
			text := "GOV.UK updated its travel advice for " + c.Name
			if x.UKWhat != "" {
				text += ": " + x.UKWhat
			}
			out = append(out, notice{journal.Note, "guide:" + iso, text, 1})
		}
	}
	return out
}

func flawNews(old, new []byte) (out []notice) {
	type list struct {
		Latest []struct {
			CVE, What, Name string
			Ransom          bool
		}
	}
	a, b, ok := both[list](old, new)
	if !ok {
		return nil
	}
	known := map[string]bool{}
	for _, x := range a.Latest {
		known[x.CVE] = true
	}
	for _, x := range b.Latest {
		if known[x.CVE] {
			break // newest first: from here on nothing is new
		}
		n := notice{journal.Note, "page:networks", "Exploited in the wild, says CISA: " + x.What + ", " + x.CVE, 1}
		if x.Ransom {
			n.text += ", used by ransomware"
			n.priority = 2
		}
		out = append(out, n)
	}
	return out
}

func launchNews(old, new []byte, now int64) (out []notice) {
	a, b, ok := both[[]sources.Launch](old, new)
	if !ok {
		return nil
	}
	was := map[string]string{}
	for _, x := range a {
		was[x.ID] = x.Status
	}
	for _, x := range b {
		if s, known := was[x.ID]; !known || s == x.Status || x.T > now+day {
			continue
		}
		n := notice{journal.Note, "page:space", x.Rocket, 1}
		if x.Load != "" {
			n.text += " with " + x.Load
		}
		switch x.Status {
		case "Success":
			n.text += ": launch successful"
		case "Failure", "Partial Failure":
			n.level, n.priority = journal.Caution, 3
			n.text += ": launch " + map[string]string{"Failure": "failed", "Partial Failure": "partly failed"}[x.Status]
		case "In Flight":
			n.text += ": lifted off"
		case "Hold":
			n.text += ": countdown on hold"
		default:
			continue
		}
		out = append(out, n)
	}
	return out
}

// skyNews reports the two hazards that close airspace over whole regions.
func skyNews(old, new []byte) (out []notice) {
	a, b, ok := both[[]sources.Sigmet](old, new)
	if !ok {
		return nil
	}
	what := map[string]string{"VA": "Volcanic ash", "TC": "Tropical cyclone"}
	known := map[string]bool{}
	for _, x := range a {
		known[x.Region+x.Hazard] = true // a renewed warning is not a new one
	}
	for _, x := range b {
		if what[x.Hazard] == "" || known[x.Region+x.Hazard] {
			continue
		}
		known[x.Region+x.Hazard] = true
		out = append(out, notice{journal.Caution, "page:flying", what[x.Hazard] + " warning for aircraft, " + x.Region, 2})
	}
	return out
}

func stopNews(old, new []byte) (out []notice) {
	a, b, ok := both[[]sources.Delay](old, new)
	if !ok {
		return nil
	}
	known := map[string]bool{}
	for _, x := range a {
		known[x.Airport+x.Kind] = true
	}
	for _, x := range b {
		if known[x.Airport+x.Kind] || !strings.Contains(strings.ToLower(x.Kind), "stop") {
			continue
		}
		text := x.Kind + " at " + x.Airport
		if x.Why != "" {
			text += ": " + x.Why
		}
		out = append(out, notice{journal.Note, "page:flying", text, 1})
	}
	return out
}

// delivered describes one successful visit to a source.
func (h *Hub) delivered(s *sources.Source, r *sources.Result, changed int, took time.Duration, fails int) {
	text := s.Name + ": "
	items := thousands(r.Count) + " items"
	if r.Count == 1 {
		items = "1 item"
	}
	switch {
	case r.Same:
		text += "nothing new"
	case len(r.Events) == 0:
		text += items
	case changed == 0:
		text += items + ", nothing new"
	default:
		text += items + ", " + thousands(changed) + " new or changed"
	}
	text += fmt.Sprintf(" (%.1f s)", took.Seconds())
	level := journal.Routine
	if fails > 1 { // a single failure was not reported as one
		level, text = journal.Note, fmt.Sprintf("%s answers again after %d failed tries", s.Name, fails)
	}
	h.Journal.Add("feed", level, s.ID, "page:system", text)
}
