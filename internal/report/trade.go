package report

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	"gios/internal/model"
	"gios/internal/sources"
)

// told unpacks a data set, but only if the feeds it depends on are fresh.
func told[T any](p *pack, name string, feeds ...string) (v T, ok bool) {
	b, ok := p.h.Blob(name)
	if ok = ok && p.heard(feeds...); ok {
		ok = json.Unmarshal(b.Data, &v) == nil
	}
	return v, ok
}

// trade covers what moves all the time without being an event: ships, prices,
// interest rates, aircraft and the online services people rely on.
func (p *pack) trade() {
	p.straits()
	p.prices()
	p.currencies()
	p.traffic()
	p.services()
}

func (p *pack) straits() {
	all, ok := told[sources.Passages](p, "straits", "straits")
	if !ok || len(all.Of) == 0 {
		return
	}
	imf := []string{"IMF PortWatch"}
	week := time.Unix(all.T1, 0).UTC().Format("2 January")
	name := map[string]string{}
	var few []sources.Strait
	for _, s := range all.Of {
		if name[s.ID] = "the " + s.Name; s.Empty() {
			few = append(few, s)
		}
	}
	slices.SortFunc(few, func(a, b sources.Strait) int { // the one that lacks most ships first
		x, _ := a.Lately()
		y, _ := b.Lately()
		return cmp.Or(cmp.Compare(b.Usual-y, a.Usual-x), cmp.Compare(a.ID, b.ID))
	})
	var more []string
	for i, s := range few {
		if aDay, _ := s.Lately(); i == 0 {
			p.add("trade", model.Caution, true, "", imf, "On average %.1f ships a day passed %s in the week to %s, against %.0f usually.", aDay, name[s.ID], week, s.Usual)
		} else {
			more = append(more, fmt.Sprintf("%s (%.1f a day, usually %.0f)", name[s.ID], aDay, s.Usual))
		}
	}
	if len(more) > 0 {
		p.add("trade", model.Advisory, false, "", imf, "Fewer than half of the usual ships also passed %s.", join(more))
	}
	if len(few) == 0 {
		p.add("trade", model.Info, false, "", imf, "Each of the %d straits and canals under watch had more than half of its usual ships in the week to %s.", len(all.Of), week)
	}
	list, ok := told[[]sources.Disruption](p, "disruptions", "disruptions")
	if !ok {
		return
	}
	var where []string
	for _, d := range list {
		var at []string
		for _, id := range d.Ports {
			if name[id] != "" {
				at = append(at, name[id])
			}
		}
		if len(at) > 0 && (d.To == 0 || d.To > p.now) {
			where = append(where, fmt.Sprintf("%s since %s", join(at), time.Unix(d.From, 0).UTC().Format("2 January 2006")))
		}
	}
	if len(where) > 0 {
		p.add("trade", model.Advisory, false, "", imf, "IMF PortWatch lists disruptions of sea trade that last: %s.", strings.Join(where, "; "))
	}
}

// went says which way a price moved, in percent over a day.
func went(d float64) string {
	if math.Abs(d) < 0.05 {
		return "unchanged"
	}
	return fmt.Sprintf("%s %.1f%%", pick(d > 0, "up", "down"), math.Abs(d))
}

func (p *pack) prices() {
	b, ok := p.h.Blob("quotes")
	var all []sources.Quote
	if !ok || json.Unmarshal(b.Data, &all) != nil {
		return
	}
	at := map[string]sources.Quote{}
	var firm []sources.Quote // companies whose price someone has really paid lately
	for _, q := range all {
		if q.Day == nil || q.Thin || q.Shut || p.now-q.At > 2*3600 {
			continue
		}
		at[q.ID] = q
		if q.Group == "share" {
			firm = append(firm, q)
		}
	}
	say := func(srcs []string, start string, ids ...[2]string) {
		var l []string
		for _, id := range ids {
			if q, ok := at[id[0]]; ok {
				s := id[1] + " " + went(*q.Day)
				if q.Group != "index" {
					s += " at $" + pick(q.Price >= 1000, group(q.Price), fmt.Sprintf("%.2f", q.Price))
				}
				l = append(l, s)
			}
		}
		if len(l) > 0 {
			p.add("trade", model.Info, false, "", srcs, "%s: %s.", start, join(l))
		}
	}
	say([]string{"Kraken", "CoinGecko"}, "Share funds within 24 hours, by the price of their tokens", [2]string{"SPY", "S&P 500"}, [2]string{"QQQ", "Nasdaq 100"}, [2]string{"FXI", "China"}, [2]string{"EWJ", "Japan"}, [2]string{"INDA", "India"}, [2]string{"EWZ", "Brazil"})
	say([]string{"Kraken"}, "Goods and coins within 24 hours", [2]string{"GOLD", "an ounce of gold"}, [2]string{"BRENT", "a barrel of Brent oil"}, [2]string{"GAS", "US natural gas"}, [2]string{"BTC", "Bitcoin"})
	if len(firm) >= 20 {
		top := slices.MaxFunc(firm, func(a, b sources.Quote) int { return cmp.Compare(math.Abs(*a.Day), math.Abs(*b.Day)) })
		p.add("trade", model.Info, false, "", []string{"Kraken", "CoinGecko"}, "Among %d large companies %s moved most: %s within 24 hours.", len(firm), top.Name, went(*top.Day))
	}
}

func (p *pack) currencies() {
	if all, ok := told[map[string]sources.Policy](p, "policy", "policy"); ok {
		var l []string
		for _, iso := range slices.Sorted(maps.Keys(all)) {
			x, c := all[iso], p.env.Geo.ByISO3(iso)
			if c == nil || x.Rate == x.Was || p.now-x.Since > 7*86400 || slices.Contains(sources.Euro, iso) && iso != sources.Euro[0] {
				continue
			}
			l = append(l, fmt.Sprintf("%s from %v%% to %v%%", pick(iso == sources.Euro[0], "the euro area", the(c.Name)), x.Was, x.Rate))
		}
		if len(l) > 0 {
			p.add("trade", model.Info, false, "", []string{"BIS"}, "Central banks that changed their interest rate in the past week: %s.", strings.Join(l, ", "))
		}
	}
	all, ok := told[map[string]sources.Money](p, "fx", "fx")
	if !ok {
		return
	}
	var top sources.Money
	most, seen := 0.0, map[string]bool{}
	for _, iso := range slices.Sorted(maps.Keys(all)) {
		if x := all[iso]; x.Day > 0 && x.Rate > 0 && !seen[x.Code] {
			seen[x.Code] = true
			if move := 100 * (x.Day/x.Rate - 1); math.Abs(move) > math.Abs(most) {
				top, most = x, move
			}
		}
	}
	if len(seen) == 0 {
		return
	}
	if math.Abs(most) < 1 {
		p.add("trade", model.Info, false, "", []string{"central banks"}, "Each of %d currencies stayed within 1%% of its value in US dollars the day before.", len(seen))
		return
	}
	p.add("trade", pick(math.Abs(most) >= 5, model.Advisory, model.Info), false, "", []string{"central banks"}, "Of %d currencies the %s moved most within a day: %s against the US dollar.", len(seen), top.Name, went(most))
}

func (p *pack) traffic() {
	sky, ok := told[struct {
		T   int64
		Hex []string
	}](p, "flights", "opensky")
	if ok && len(sky.Hex) > 0 && p.now-sky.T < 3*3600 {
		p.add("trade", model.Info, false, "", []string{"OpenSky Network"}, "%s aircraft were in the air within reach of a receiver at %s.", group(float64(len(sky.Hex))), p.at(sky.T))
	}
}

func (p *pack) services() {
	all, ok := told[[]sources.Service](p, "services", "services")
	if !ok {
		return
	}
	well, level := 0, model.Info
	var bad []string
	for _, s := range all {
		switch s.State {
		case "ok":
			well++
		case "minor", "major", "critical":
			bad = append(bad, fmt.Sprintf("%s (\"%s\")", s.Name, strings.TrimSuffix(s.Text, ".")))
			level = max(level, pick(s.State == "minor", model.Info, pick(s.State == "major", model.Advisory, model.Caution)))
		}
	}
	srcs := []string{"their status pages"}
	switch {
	case len(bad) > 0:
		p.add("trade", level, level >= model.Caution, "", srcs, "Online services that report trouble of their own: %s. %s that all is well.", join(bad), count(well, "other reports", "others report"))
	case well > 0:
		p.add("trade", model.Info, false, "", srcs, "%s that all is well.", count(well, "online service reports", "online services report"))
	}
}
