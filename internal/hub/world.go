package hub

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	"gios/internal/aero"
	"gios/internal/journal"
	"gios/internal/sources"
)

// Notices about traffic in the air and at sea, about money, and about the
// online services people rely on. They say what has changed and never why.

const hour = 3600

// once lets a thing be told, unless that was done less than so many seconds
// ago: an aircraft at the edge of reception, or a price at the edge of being
// remarkable, comes and goes.
func (h *Hub) once(key string, gap int64) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.now()
	maps.DeleteFunc(h.told, func(_ string, t int64) bool { return now-t > 2*day })
	if t, ok := h.told[key]; ok && now-t < gap {
		return false
	}
	h.told[key] = now
	return true
}

// alarmNews tells of aircraft that have started to send a code for help.
func (h *Hub) alarmNews(old, new []byte) (out []notice) {
	a, b, ok := both[sources.Sky](old, new)
	if !ok {
		return nil
	}
	was := map[string]string{}
	for _, x := range a.AC {
		was[x.Hex] = x.Code
	}
	for _, x := range b.AC {
		what := sources.Alarms[x.Code]
		if what == "" || was[x.Hex] == x.Code || !h.once("plane:"+x.Hex+x.Code, 6*hour) {
			continue
		}
		if x.Code == "7700" {
			what = "an " + what
		}
		who := cmp.Or(x.Call, x.Reg, "An aircraft")
		if line := aero.Get().Airline(x.Call); line != nil {
			who = line.Name + " flight " + x.Call
		}
		n := notice{journal.Caution, "plane:" + x.Hex, fmt.Sprintf("%s has set its transponder to %s, the code for %s, %s", who, x.Code, what, h.env.Geo.Whereabouts(x.Lat, x.Lon)), 2}
		switch x.Code {
		case "7600":
			n.level, n.priority = journal.Note, 1
		case "7500":
			n.text += ". It can be set by mistake"
		}
		out = append(out, n)
	}
	return out
}

// serviceNews compares what online services say about themselves. One whose
// page does not answer is skipped: that says nothing about the service, and
// what it said last is remembered until it speaks again.
func (h *Hub) serviceNews(old, new []byte) (out []notice) {
	a, b, ok := both[[]sources.Service](old, new)
	if !ok {
		return nil
	}
	rank := map[string]int{"ok": 1, "minor": 2, "major": 3, "critical": 4}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, x := range a {
		if r := rank[x.State]; r > 0 && h.said[x.ID] == 0 {
			h.said[x.ID] = r
		}
	}
	for _, x := range b {
		r, was := rank[x.State], h.said[x.ID]
		if r == 0 {
			continue
		}
		h.said[x.ID] = r
		if r == was || was == 0 {
			continue
		}
		n := notice{journal.Note, "page:networks", "", 1}
		switch {
		case r >= 3 && was < 3:
			n.level, n.priority = journal.Caution, 3
			n.text = x.Name + " reports serious trouble: " + x.Text
		case r == 1 && was >= 3:
			n.text, n.priority = x.Name+" reports that all is well again", 2
		case r == 2 && was == 1:
			n.text = x.Name + " reports trouble: " + x.Text
		default:
			continue
		}
		if r > 1 && len(x.Open) > 0 {
			n.text += ". " + x.Open[0]
		}
		out = append(out, n)
	}
	return out
}

// rateNews tells of central banks that changed what money costs. The record
// arrives some days late, so the day of the change is part of the message.
func (h *Hub) rateNews(old, new []byte) (out []notice) {
	a, b, ok := both[map[string]sources.Policy](old, new)
	if !ok {
		return nil
	}
	for iso, x := range b {
		was, known := a[iso]
		where := ""
		if c := h.env.Geo.ByISO3(iso); c != nil {
			where = c.Name
		}
		if slices.Contains(sources.Euro, iso) { // one bank for all of them
			if where = "euro area"; iso != sources.Euro[0] {
				continue
			}
		}
		if !known || where == "" || x.Since <= was.Since || x.Rate == x.Was || x.Since < h.now()-60*day {
			continue
		}
		way := "raised"
		if x.Rate < x.Was {
			way = "lowered"
		}
		out = append(out, notice{journal.Note, "land:" + iso, fmt.Sprintf("Central bank interest rate, %s: %s from %v%% to %v%% on %s", where, way, x.Was, x.Rate, time.Unix(x.Since, 0).UTC().Format("2 January")), 1})
	}
	return out
}

// moneyNews tells of currencies that have gained or lost much in a day.
func moneyNews(old, new []byte) (out []notice) {
	const much = 0.03
	a, b, ok := both[map[string]sources.Money](old, new)
	if !ok {
		return nil
	}
	seen := map[string]bool{} // several countries share some currencies
	for _, iso := range slices.Sorted(maps.Keys(b)) {
		x := b[iso]
		if x.Date == a[iso].Date || x.Day <= 0 || x.Rate <= 0 || seen[x.Code] {
			continue
		}
		seen[x.Code] = true
		way, move := "gained", x.Day/x.Rate-1 // the rate says how many are paid for a dollar
		if move < 0 {
			way = "lost"
		}
		if math.Abs(move) >= much {
			out = append(out, notice{journal.Note, "money:" + x.Code, fmt.Sprintf("%s (%s) %s %.1f%% against the US dollar within a day", cmp.Or(x.Name, "A currency"), x.Code, way, 100*math.Abs(move)), 1})
		}
	}
	return out
}

// The change within a day that is worth a line, in percent. Single companies
// and coins jump more often than whole markets do.
var leap = map[string]float64{"index": 2.5, "share": 8, "material": 5, "coin": 8, "fx": 2}

func (h *Hub) priceNews(old, new []byte) (out []notice) {
	a, b, ok := both[[]sources.Quote](old, new)
	if !ok {
		return nil
	}
	was := map[string]float64{}
	for _, x := range a {
		if x.Day != nil {
			was[x.ID] = *x.Day
		}
	}
	for _, x := range b {
		if x.Day == nil || x.Thin || x.Shut || leap[x.Group] == 0 {
			continue // hardly traded: such a price proves little
		}
		far := func(d float64) bool { return math.Abs(d) >= leap[x.Group] && (d > 0) == (*x.Day > 0) }
		if !far(*x.Day) || far(was[x.ID]) || !h.once(fmt.Sprint("price:", x.ID, *x.Day > 0), 12*hour) {
			continue
		}
		way := "up"
		if *x.Day < 0 {
			way = "down"
		}
		out = append(out, notice{journal.Note, "price:" + x.ID, fmt.Sprintf("%s: %s %.1f%% within 24 hours", x.Name, way, math.Abs(*x.Day)), 1})
	}
	return out
}

func straitNews(old, new []byte) (out []notice) {
	a, b, ok := both[sources.Passages](old, new)
	if !ok || b.T1 <= a.T1 {
		return nil
	}
	was := map[string]sources.Strait{}
	for _, s := range a.Of {
		was[s.ID] = s
	}
	week := time.Unix(b.T1, 0).UTC().Format("2 January")
	for _, s := range b.Of {
		w, known := was[s.ID]
		few := s.Empty()
		if !known || few == w.Empty() {
			continue
		}
		if aDay, _ := s.Lately(); few {
			out = append(out, notice{journal.Caution, "strait:" + s.ID, fmt.Sprintf("The %s has lost most of its traffic: %.1f ships a day in the week to %s, usually %.0f", s.Name, aDay, week, s.Usual), 2})
		} else {
			out = append(out, notice{journal.Note, "strait:" + s.ID, fmt.Sprintf("More ships in the %s again: %.0f a day in the week to %s, usually %.0f", s.Name, aDay, week, s.Usual), 1})
		}
	}
	return out
}

// routeNews tells of new and ended disruptions of sea trade.
func routeNews(old, new []byte, now int64) (out []notice) {
	a, b, ok := both[[]sources.Disruption](old, new)
	if !ok {
		return nil
	}
	lasting := func(l []sources.Disruption) map[int64]sources.Disruption {
		m := map[int64]sources.Disruption{}
		for _, d := range l {
			if d.To == 0 || d.To > now {
				m[d.ID] = d
			}
		}
		return m
	}
	tell := func(d sources.Disruption, level int, text string) {
		ref := "page:shipping"
		if i := slices.IndexFunc(d.Ports, func(p string) bool { return strings.HasPrefix(p, "chokepoint") }); i >= 0 {
			ref = "strait:" + d.Ports[i]
		}
		out = append(out, notice{level, ref, text + strings.TrimSuffix(cmp.Or(d.Text, d.Name), "."), level})
	}
	was, is := lasting(a), lasting(b)
	for id, d := range is {
		if _, known := was[id]; !known {
			tell(d, journal.Caution, "IMF PortWatch reports: ")
		}
	}
	for id, d := range was {
		if _, still := is[id]; !still {
			tell(d, journal.Note, "IMF PortWatch no longer lists: ")
		}
	}
	return out
}

// levelNews tells when a river or lake that freight depends on passes the mark
// below which ships have to load less.
func levelNews(old, new []byte) (out []notice) {
	a, b, ok := both[[]sources.Waterway](old, new)
	if !ok {
		return nil
	}
	was := map[string]float64{}
	for _, w := range a {
		if v, ok := w.Last(); ok {
			was[w.ID] = v
		}
	}
	for _, w := range b {
		now, ok := w.Last()
		before, known := was[w.ID]
		if !ok || !known || w.Low <= 0 || (now < w.Low) == (before < w.Low) {
			continue
		}
		n := notice{journal.Caution, "page:shipping", fmt.Sprintf("%s has fallen to %v %s. Below %v %s ships load less", w.Name, now, w.Unit, w.Low, w.Unit), 2}
		if now >= w.Low {
			n = notice{journal.Note, "page:shipping", fmt.Sprintf("%s is back at %v %s. Below %v %s ships load less", w.Name, now, w.Unit, w.Low, w.Unit), 1}
		}
		out = append(out, n)
	}
	return out
}
