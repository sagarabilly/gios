// Package report writes the daily situation report.
//
// It works from a numbered list of facts drawn from the live picture. A plain
// rule-based writer can always turn those into a report. If a local language
// model is installed it may write the prose instead, but every sentence it
// produces is checked against the facts it cites and dropped if it fails.
package report

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"gios/internal/correlate"
	"gios/internal/hub"
	"gios/internal/model"
	"gios/internal/sources"
	"gios/internal/store"
)

// Fact is one checkable statement and where it came from.
type Fact struct {
	ID    string      `json:"id"`
	Topic string      `json:"topic"`
	Text  string      `json:"text"`
	Level model.Level `json:"level"`
	Event string      `json:"event,omitempty"`
	Srcs  []string    `json:"srcs"`
	key   bool        // worth a place in the opening summary
}

// Topics are the report's sections in reading order.
var Topics = []struct{ ID, Code, Title string }{
	{"seismic", "S", "Earthquakes, tsunamis and volcanoes"},
	{"storms", "W", "Storms, floods and warnings"},
	{"fire", "F", "Fires and air quality"},
	{"space", "K", "Space weather"},
	{"society", "N", "Networks, unrest, health and news"},
	{"trade", "M", "Markets, trade and traffic"},
	{"links", "L", "Relationships under watch"},
	{"ahead", "A", "The next three days"},
	{"gaps", "G", "What this report cannot see"},
}

type event = model.Event

// pack gathers the facts for the day ending at now.
type pack struct {
	h     *hub.Hub
	env   *sources.Env
	now   int64
	from  int64
	feeds []hub.Health
	facts []Fact
	n     map[string]int
}

// fresh says whether a feed has delivered lately enough to speak for today.
func fresh(f hub.Health, now int64) bool {
	return f.Last > 0 && now-f.Last <= max(4*f.Every, 3600)
}

// heard reports whether all of these feeds are fresh. Nothing may be called
// absent, quiet or current on the word of a feed that has fallen silent.
func (p *pack) heard(ids ...string) bool {
	n := 0
	for _, f := range p.feeds {
		if slices.Contains(ids, f.ID) && fresh(f, p.now) {
			n++
		}
	}
	return n == len(ids)
}

func (p *pack) add(topic string, level model.Level, key bool, ev string, srcs []string, format string, a ...any) {
	code := ""
	for _, t := range Topics {
		if t.ID == topic {
			code = t.Code
		}
	}
	p.n[topic]++
	p.facts = append(p.facts, Fact{ID: fmt.Sprintf("%s%d", code, p.n[topic]), Topic: topic, Text: fmt.Sprintf(format, a...), Level: level, Event: ev, Srcs: srcs, key: key})
}

func (p *pack) at(t int64) string {
	f := "15:04 UTC"
	if time.Unix(t, 0).UTC().YearDay() != time.Unix(p.now, 0).UTC().YearDay() {
		f = "2 Jan 15:04 UTC"
	}
	return time.Unix(t, 0).UTC().Format(f)
}

// events lists one kind's events active in the window, most serious first.
func (p *pack) events(k model.Kind, from int64, pick func(*event) bool) []*event {
	l := p.h.Events(func(e *event) bool { return e.Kind == k && e.Overlaps(from, p.now) && (pick == nil || pick(e)) })
	sort.Slice(l, func(i, j int) bool {
		if l[i].Level != l[j].Level {
			return l[i].Level > l[j].Level
		}
		if l[i].Mag != l[j].Mag {
			return l[i].Mag > l[j].Mag
		}
		return l[i].ID < l[j].ID
	})
	return l
}

var names = map[string]string{
	"usgs": "USGS", "emsc": "EMSC", "bmkg": "BMKG", "jma": "JMA", "gdacs": "GDACS", "eonet": "NASA EONET", "gvp": "Smithsonian", "hans": "USGS", "nhc": "NOAA NHC", "firms": "NASA FIRMS",
	"nws": "US NWS", "wmo": "WMO", "bmkgw": "BMKG", "openmeteo-air": "Copernicus CAMS", "swpc": "NOAA SWPC", "gfz": "GFZ", "donki": "NASA DONKI", "ioda": "IODA", "gdelt": "GDELT", "who": "WHO",
	"tsunami": "NOAA", "cad": "NASA JPL", "fireball": "NASA JPL", "news": "news outlets",
}

// SourceName is the public name behind a source id.
func SourceName(id string) string {
	if n := names[id]; n != "" {
		return n
	}
	return id
}

func srcsOf(e *event) []string {
	out := []string{SourceName(e.Src)}
	if a, ok := e.Props["agencies"].([]agency); ok {
		for _, x := range a[1:] {
			out = append(out, SourceName(x.Src))
		}
	}
	return out
}

func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%s %s", group(float64(n)), many)
}

// count2 is count with a verb in front: "was 1 earthquake".
func count2(n int, is, are, one, many string) string {
	return pick(n == 1, is, are) + " " + count(n, one, many)
}

// group writes a whole number with thousands separators.
func group(v float64) string {
	s := fmt.Sprintf("%.0f", math.Abs(v))
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	if v < 0 {
		return "-" + s
	}
	return s
}

func join(l []string) string {
	switch len(l) {
	case 0:
		return ""
	case 1:
		return l[0]
	}
	return strings.Join(l[:len(l)-1], ", ") + " and " + l[len(l)-1]
}

// the adds an article to the country names that take one.
func the(name string) string {
	for _, p := range []string{"United ", "British ", "French Southern", "Netherlands", "Philippines", "Bahamas", "Maldives", "Central African", "Dominican Rep", "Dem. Rep", "Democratic Rep", "Republic of", "Comoros", "Seychelles", "Gambia", "Isle of", "Vatican"} {
		if strings.HasPrefix(name, p) {
			return "the " + name
		}
	}
	if strings.Contains(name, " Islands") && !strings.HasPrefix(name, "South Georgia") {
		return "the " + name
	}
	return name
}

func lower(s string) string { return strings.ToLower(s[:min(1, len(s))]) + s[min(1, len(s)):] }

// a puts the right article before a noun.
func a(noun string) string {
	if noun != "" && strings.ContainsRune("AEIOUaeiou", rune(noun[0])) {
		return "An " + noun
	}
	return "A " + noun
}

func gather(ctx context.Context, h *hub.Hub, env *sources.Env, now int64) []Fact {
	p := &pack{h: h, env: env, now: now, from: now - 86400, feeds: h.Health(), n: map[string]int{}}
	p.seismic()
	p.storms()
	p.fires(ctx)
	p.space(ctx)
	p.society()
	p.governments()
	p.trade()
	p.links()
	p.ahead()
	p.gaps()
	return p.facts
}

func (p *pack) seismic() {
	year := p.h.Events(func(e *event) bool { return e.Kind == model.Quake && e.Mag >= 4.5 })
	today := p.events(model.Quake, p.from, func(e *event) bool { return e.Mag >= 4.5 })
	sort.Slice(today, func(i, j int) bool { return today[i].Mag > today[j].Mag })
	oldest := p.now
	for _, e := range year {
		oldest = min(oldest, e.T0)
	}
	if !p.heard("usgs") && !p.heard("emsc") {
		// Without either, a small number of earthquakes would mean nothing.
	} else if days := float64(p.now-oldest) / 86400; days > 60 {
		usual := float64(len(year)) / days
		how := "close to"
		if d := float64(len(today)) - usual; math.Abs(d) > 1.5*math.Sqrt(usual) { // more than chance alone would give
			how = pick(d > 0, "above", "below")
		}
		p.add("seismic", model.Info, true, "", []string{"USGS", "EMSC"}, "There %s of magnitude 4.5 or more in the past 24 hours, %s the daily average of %.0f over the past year.",
			count2(len(today), "was", "were", "earthquake", "earthquakes"), how, usual)
	} else {
		p.add("seismic", model.Info, true, "", []string{"USGS", "EMSC"}, "There %s of magnitude 4.5 or more in the past 24 hours.", count2(len(today), "was", "were", "earthquake", "earthquakes"))
	}
	sort.SliceStable(today, func(i, j int) bool { return today[i].Level > today[j].Level })
	for _, e := range today[:min(5, len(today))] {
		if e.Level < model.Caution && e.Mag < 5.5 {
			continue
		}
		note := ""
		if e.Level >= model.Caution {
			note = " " + e.Why + "."
		}
		where := "at a depth of %.0f km. Location: " + strings.ReplaceAll(e.Place, "%", "")
		if strings.HasPrefix(e.Place, "Close to ") || e.Place != "" && e.Place[0] >= '0' && e.Place[0] <= '9' { // "78 km WSW of Tuapejat, Indonesia"
			where = lower(strings.ReplaceAll(e.Place, "%", "")) + ", at a depth of %.0f km"
		}
		p.add("seismic", e.Level, true, e.ID, srcsOf(e), "A magnitude %.1f earthquake struck at %s, "+where+".%s", e.Mag, p.at(e.T0), e.Depth, note)
	}
	tsu := p.events(model.Tsunami, p.from, nil)
	for _, e := range tsu[:min(3, len(tsu))] {
		c, _ := e.Props["category"].(string)
		p.add("seismic", e.Level, e.Level >= model.Caution, e.ID, []string{"NOAA"}, "NOAA tsunami bulletin at %s for %s, category: %s.", p.at(e.T0), e.Place, strings.ToLower(c))
	}
	if len(tsu) == 0 && p.heard("tsu-pac", "tsu-us") {
		p.add("seismic", model.Info, false, "", []string{"NOAA"}, "The two US tsunami warning centres issued no bulletins in the past 24 hours.")
	}
	vol := p.events(model.Volcano, p.now-9*86400, func(e *event) bool { return e.Open || e.T1 > p.from })
	var hot []string
	level := model.Info
	first := ""
	for _, e := range vol {
		if c, _ := e.Props["color"].(string); (c == "red" || c == "orange") && len(hot) < 6 {
			hot = append(hot, fmt.Sprintf("%s (%s)", strings.SplitN(e.Title, " volcano", 2)[0], c))
			if level = max(level, e.Level); first == "" {
				first = e.ID
			}
		}
	}
	if len(vol) > 0 {
		s := fmt.Sprintf("%s listed as active or restless.", count(len(vol), "volcano is", "volcanoes are"))
		if len(hot) > 0 {
			s += " The highest aviation colour codes are at " + join(hot) + "."
		}
		p.add("seismic", level, len(hot) > 0, first, []string{"Smithsonian", "USGS"}, "%s", s)
	}
}

func winds(e *event) string {
	switch {
	case e.Now > 0 && e.Mag >= e.Now+10:
		return fmt.Sprintf("has winds of %.0f knots, after a peak of %.0f", e.Now, e.Mag)
	case e.Now > 0:
		return fmt.Sprintf("has winds of %.0f knots", e.Now)
	case e.Open:
		return fmt.Sprintf("has had winds of up to %.0f knots", e.Mag)
	}
	return fmt.Sprintf("had winds of up to %.0f knots", e.Mag)
}

func (p *pack) storms() {
	// What is still open counts, even if the last bulletin is more than a day old.
	cyc := p.events(model.Storm, p.now-2*86400, func(e *event) bool { return e.Open || e.T1 > p.from })
	for _, e := range cyc[:min(5, len(cyc))] {
		p.add("storms", e.Level, true, e.ID, srcsOf(e), "%s %s. It was last reported at %s, %s.", e.Title, winds(e), p.at(min(p.now, max(e.T1, e.T0))), p.env.Geo.Whereabouts(e.Lat, e.Lon))
	}
	if len(cyc) == 0 && p.heard("gdacs") {
		p.add("storms", model.Info, false, "", []string{"GDACS", "NOAA NHC"}, "No active tropical cyclone is listed.")
	}
	fl := p.events(model.Flood, p.now-14*86400, func(e *event) bool { return e.Src == "gdacs" && e.Level >= model.Caution && (e.Open || e.T1 > p.from) })
	for _, e := range fl[:min(4, len(fl))] {
		p.add("storms", e.Level, true, e.ID, []string{"GDACS"}, "%s since %s. %s.", e.Title, time.Unix(e.T0, 0).UTC().Format("2 Jan"), e.Why)
	}
	p.warnings()
}

// warnings tells which official warnings are in force, grouped by subject.
func (p *pack) warnings() {
	official := func(e *event) bool {
		return e.Level >= model.Advisory && (e.Src == "nws" || e.Src == "wmo" || e.Src == "bmkgw")
	}
	all := append(p.events(model.Weather, p.now, official), p.events(model.Flood, p.now, official)...)
	type group struct {
		first  *event
		places []spot
		areas  float64 // counted only while every rating names a number of areas
		why    string
	}
	by := map[string]*group{}
	var order []*group
	countries := map[string]int{}
	for _, e := range all {
		if p.env.Geo.ByISO3(e.ISO3) != nil {
			countries[e.ISO3]++
		}
		what, where, ok := strings.Cut(e.Title, ", ")
		if e.Level < model.Caution || !ok {
			continue
		}
		g := by[what]
		if g == nil {
			g = &group{first: e, why: e.Why}
			by[what] = g
			order = append(order, g)
		}
		if e.Level > g.first.Level {
			g.first = e
		}
		var n float64
		if _, err := fmt.Sscanf(e.Why, "Rated severe across %f areas", &n); err != nil {
			n = math.Inf(-1)
		}
		g.areas += n
		if g.why != e.Why {
			g.why = "Rated severe or extreme"
		}
		at := spot{name: where}
		if c := p.env.Geo.ByISO3(e.ISO3); c != nil {
			if where == c.Name {
				at = spot{land: c.Name}
			} else if part, ok := strings.CutSuffix(where, ", "+c.Name); ok {
				at = spot{part, c.Name}
			} else if strings.Contains(where, c.Name) { // Western Australia
				at = spot{where, c.Name}
			}
		}
		g.places = append(g.places, at)
	}
	sort.SliceStable(order, func(i, j int) bool {
		a, b := order[i], order[j]
		if a.first.Level != b.first.Level {
			return a.first.Level > b.first.Level
		}
		return len(a.places) > len(b.places)
	})
	for _, g := range order[:min(7, len(order))] {
		what, _, _ := strings.Cut(g.first.Title, ", ")
		named := false
		for _, w := range []string{"Warning", "Watch", "Advisory", "Alert"} {
			named = named || strings.HasSuffix(what, " "+w)
		}
		why := lower(g.why)
		if g.areas > 0 && !math.IsInf(g.areas, 0) {
			why = fmt.Sprintf("rated severe across %.0f areas", g.areas)
		}
		places := spots(g.places)
		if n := len(places) - 6; n > 0 {
			places = append(places[:6:6], fmt.Sprintf("%d more places", n))
		}
		subject := ""
		switch many := len(g.places) > 1; {
		case named && many:
			subject = strings.TrimSuffix(strings.TrimSuffix(what, "y"), "Watch") + pick(strings.HasSuffix(what, "y"), "ies", pick(strings.HasSuffix(what, "Watch"), "Watches", "s")) + " are"
		case named:
			subject = a(what) + " is"
		case many:
			subject = "Warnings for " + lower(what) + " are"
		default:
			subject = "A warning for " + lower(what) + " is"
		}
		p.add("storms", g.first.Level, g.first.Level == model.Warning, g.first.ID, srcsOf(g.first), "%s in force in %s, %s.", subject, join(places), why)
	}
	var isos []string
	for iso := range countries {
		isos = append(isos, iso)
	}
	sort.Slice(isos, func(i, j int) bool {
		return countries[isos[i]] > countries[isos[j]] || (countries[isos[i]] == countries[isos[j]] && isos[i] < isos[j])
	})
	if len(isos) > 0 {
		var top []string
		for _, iso := range isos[:min(4, len(isos))] {
			top = append(top, fmt.Sprintf("%s (%d)", the(p.env.Geo.ByISO3(iso).Name), countries[iso]))
		}
		p.add("storms", model.Advisory, false, "", []string{"WMO", "US NWS", "BMKG"}, "Severe weather warnings are in force in %s, most of them in %s.", count(len(isos), "country", "countries"), join(top))
	}
}

// spot is a place that a warning is for, and its country if the title names it.
type spot struct{ name, land string }

// spots names the places of several warnings, and each country only once:
// "Queensland, Australia" but "Saudi Arabia (Mecca, Tabuk and elsewhere)".
func spots(l []spot) (out []string) {
	parts, whole, done := map[string][]string{}, map[string]bool{}, map[string]bool{}
	for _, x := range l {
		if x.name == "" {
			whole[x.land] = true
		} else if !slices.Contains(parts[x.land], x.name) {
			parts[x.land] = append(parts[x.land], x.name)
		}
	}
	for _, x := range l {
		if x.land == "" {
			if !done[", "+x.name] {
				done[", "+x.name] = true
				out = append(out, the(x.name))
			}
			continue
		}
		if done[x.land] {
			continue
		}
		done[x.land] = true
		switch in := parts[x.land]; {
		case len(in) == 0:
			out = append(out, the(x.land))
		case len(in) == 1 && !whole[x.land]:
			out = append(out, in[0]+pick(strings.Contains(in[0], x.land), "", ", "+x.land))
		default:
			if n := len(in) - 6; n > 0 {
				in = append(in[:6:6], fmt.Sprintf("%d more places", n))
			} else if whole[x.land] {
				in = append(in, "elsewhere")
			}
			out = append(out, the(x.land)+" ("+join(in)+")")
		}
	}
	return out
}

func pick[T any](ok bool, a, b T) T {
	if ok {
		return a
	}
	return b
}

// theFire begins a sentence with a fire: "Fire cluster, 40 km N of Tamale,
// Ghana", "Wildfire in Togo" or the name that a large fire was given.
func theFire(title string) string {
	for _, what := range []string{"Fire cluster", "Wildfire"} {
		where, ok := strings.CutPrefix(title, what)
		if !ok {
			continue
		}
		if in, ok := strings.CutPrefix(where, " in "); ok {
			return "A " + strings.ToLower(what) + " in " + the(in)
		}
		if at, ok := strings.CutPrefix(where, ", "); ok {
			if !strings.Contains(at, ", ") { // a country alone
				return "A " + strings.ToLower(what) + " in " + the(at)
			}
			return "A " + strings.ToLower(what) + " " + at + ","
		}
	}
	return "The " + strings.TrimPrefix(title, "The ")
}

func (p *pack) fires(ctx context.Context) {
	f := p.events(model.Fire, p.from, func(e *event) bool { return e.Level >= model.Advisory })
	big := 0
	for _, e := range f {
		if v, _ := e.Props["MW"].(float64); v >= 1000 {
			big++
		}
	}
	if len(f) > 0 {
		p.add("fire", model.Info, false, "", []string{"NASA FIRMS", "GDACS"}, "%s more than 1,000 MW in a single satellite pass within the past 24 hours.", count(big, "fire cluster radiated", "fire clusters radiated"))
	}
	size := func(e *event) string {
		if v, _ := e.Props["MW"].(float64); v > 0 {
			return group(v) + " MW"
		} else if v, _ := e.Props["ha"].(float64); v > 0 {
			return group(v) + " hectares"
		}
		return ""
	}
	country := func(e *event) string {
		if c := p.env.Geo.ByISO3(e.ISO3); c != nil {
			return the(c.Name)
		}
		return "open water"
	}
	var rest []string
	seen := map[string]bool{}
	for _, e := range f {
		switch {
		case e.Level >= model.Caution && p.n["fire"] < 5:
			seen[country(e)] = true
			who := theFire(e.Title)
			p.add("fire", e.Level, true, e.ID, srcsOf(e), "%s%s, %s.", who, pick(size(e) == "", " is burning", pick(strings.HasSuffix(size(e), "MW"), " radiated ", " covers ")+size(e)), lower(e.Why))
		case size(e) != "" && !seen[country(e)] && len(rest) < 4:
			seen[country(e)] = true
			rest = append(rest, fmt.Sprintf("%s (%s)", country(e), size(e)))
		}
	}
	if len(rest) > 0 {
		p.add("fire", model.Advisory, false, "", []string{"NASA FIRMS", "NASA EONET"}, "Other intense fires were seen in %s.", join(rest))
	}
	b, ok := p.h.Blob("cities")
	var cities []*sources.CityNow
	if !ok || json.Unmarshal(b.Data, &cities) != nil {
		return
	}
	if p.heard("openmeteo-air") {
		p.air(cities)
	}
	hot := append([]*sources.CityNow(nil), cities...)
	sort.Slice(hot, func(i, j int) bool { return math.Abs(anomaly(hot[i])) > math.Abs(anomaly(hot[j])) })
	if len(hot) > 0 && math.Abs(anomaly(hot[0])) >= 6 && p.heard("openmeteo") {
		if g := p.env.Geo.City(hot[0].ID); g != nil {
			d := anomaly(hot[0])
			p.add("fire", model.Info, false, "", []string{"Open-Meteo"}, "The largest temperature departure is in %s, %s, %.0f°C %s than its 30-day average for this hour.", g.Name, p.env.Geo.ByISO3(g.ISO3).Name, math.Abs(d), pick(d > 0, "warmer", "colder"))
		}
	}
}

// air tells how the monitored cities stand by the Copernicus model.
func (p *pack) air(cities []*sources.CityNow) {
	cities = slices.Clone(cities) // some are taken out below, and the caller goes on with all of them
	sort.Slice(cities, func(i, j int) bool { return val(cities[i].AQI) > val(cities[j].AQI) })
	named := func(c *sources.CityNow) string {
		if g := p.env.Geo.City(c.ID); g != nil {
			return g.Name + ", " + p.env.Geo.ByISO3(g.ISO3).Name
		}
		return ""
	}
	var unsure []string
	cities = slices.DeleteFunc(cities, func(c *sources.CityNow) bool {
		no := c.Doubt != nil && val(c.AQI) > 150
		if no && named(c) != "" {
			unsure = append(unsure, named(c))
		}
		return no
	})
	if len(cities) == 0 {
		return
	}
	bad := 0
	for _, c := range cities {
		if val(c.AQI) > 150 {
			bad++
		}
	}
	p.add("fire", pick(bad > 0, model.Advisory, model.Info), bad > 0, "", []string{"Copernicus CAMS"}, "%d of the %d monitored cities %s above the unhealthy air threshold (US AQI 150).", bad, len(cities), pick(bad == 1, "is", "are"))
	if len(unsure) > 0 {
		p.add("fire", model.Info, false, "", []string{"Copernicus CAMS", "NOAA Aviation Weather Center"}, "The air of %s is not counted: the model has it thick with dust or smoke, but an airport nearby sees too far for that.", join(unsure))
	}
	var worst []string
	for _, c := range cities[:min(4, len(cities))] {
		if named(c) != "" && val(c.AQI) > 200 {
			worst = append(worst, fmt.Sprintf("%s (%s)", named(c), index(*c.AQI)))
		}
	}
	if len(worst) > 0 {
		p.add("fire", model.Caution, val(cities[0].AQI) > 300, "", []string{"Copernicus CAMS"}, "At the time of writing, the highest modelled US AQI %s in %s.", pick(len(worst) == 1, "value is", "values are"), join(worst))
	}
	var odd []string
	level := model.Info
	for _, e := range p.events(model.Air, p.from, func(e *event) bool { return e.Now > 200 && e.Level >= model.Caution }) {
		norm, _ := e.Props["norm"].(float64)
		if c := p.env.Geo.ByISO3(e.ISO3); c != nil && norm > 0 && norm <= 500 && e.Now >= 1.5*norm && len(odd) < 5 {
			odd = append(odd, fmt.Sprintf("%s, %s (%s against %.0f)", e.Place, c.Name, index(e.Now), norm))
			level = max(level, e.Level)
		}
	}
	if len(odd) > 0 {
		p.add("fire", level, true, "", []string{"Copernicus CAMS"}, "The air is well above the city's own 30-day norm in %s.", join(odd))
	}
}

// index writes an air quality index. The official scale ends at 500, though the
// model goes on.
func index(v float64) string {
	if v > 500 {
		return "over 500"
	}
	return fmt.Sprintf("%.0f", v)
}

func val(f *float64) float64 {
	if f == nil {
		return 0
	}
	return *f
}

func anomaly(c *sources.CityNow) float64 {
	if c.Temp == nil || c.Norm == nil {
		return 0
	}
	return *c.Temp - *c.Norm
}

func (p *pack) space(ctx context.Context) {
	peak := func(series string, better func(a, b float64) bool) (v float64, last float64, n int) {
		pts, err := p.env.Store.Series(ctx, series, p.from, p.now)
		if err != nil || len(pts) == 0 {
			return 0, 0, 0
		}
		v = pts[0].V
		for _, x := range pts {
			if better(x.V, v) {
				v = x.V
			}
		}
		return v, pts[len(pts)-1].V, len(pts)
	}
	up := func(a, b float64) bool { return a > b }
	if v, _, n := peak("kp", up); n > 0 {
		g := sources.GScale(v)
		s := "below storm level"
		if g > 0 {
			s = fmt.Sprintf("a G%d geomagnetic storm on the NOAA scale", g)
		}
		p.add("space", pick(g >= 3, model.Caution, pick(g > 0, model.Advisory, model.Info)), g > 0, "", []string{"NOAA SWPC"}, "The planetary Kp index peaked at %.1f, %s.", v, s)
	}
	if v, last, n := peak("sw.speed", up); n > 0 {
		p.add("space", model.Info, false, "", []string{"NOAA SWPC"}, "Solar wind speed peaked at %.0f km/s%s.", v, pick(p.heard("swpc-wind"), fmt.Sprintf(" and is now %.0f km/s", last), ""))
	}
	fl := p.events(model.Space, p.from, func(e *event) bool { return e.Props["sub"] == "flare" })
	if len(fl) > 0 {
		p.add("space", fl[0].Level, fl[0].Level >= model.Advisory, fl[0].ID, []string{"NOAA SWPC"}, "%s of class C5 or stronger. The largest was class %v at %s.", count(len(fl), "solar flare", "solar flares"), fl[0].Props["class"], p.at(fl[0].T0))
	}
}

// busiest names up to four places from a list that starts with the most widely
// covered report. Each place counts once, on its busiest day.
func busiest(list []*event, title string) (places []string, first string) {
	named := map[string]bool{}
	for _, e := range list {
		if where, ok := strings.CutPrefix(e.Title, title); ok && len(places) < 4 && !named[where] {
			named[where] = true
			places = append(places, fmt.Sprintf("%s (%.0f outlets)", where, e.Mag))
			first = pick(first == "", e.ID, first)
		}
	}
	return places, first
}

func (p *pack) society() {
	o := p.events(model.Outage, p.from, func(e *event) bool { return e.Props["corroborated"] == true || e.Level >= model.Caution })
	for _, e := range o[:min(4, len(o))] {
		seen := pick(e.Props["corroborated"] == true, "seen on independent signals at the same time", "seen on one signal only")
		when := pick(e.Open, "has been down %.0f%% on average since "+p.at(e.T0), "was down %.0f%% on average from "+p.at(e.T0)+" to "+p.at(e.T1))
		p.add("society", e.Level, e.Level >= model.Caution, e.ID, []string{"IODA"}, "Internet connectivity in %s "+when+", %s.", the(e.Place), e.Mag, seen)
	}
	if len(o) == 0 && p.heard("ioda") {
		p.add("society", model.Info, false, "", []string{"IODA"}, "No large country-level internet disruption was seen in the past 24 hours.")
	}
	u := p.events(model.Unrest, p.from, func(e *event) bool { return e.Mag >= 5 })
	sort.SliceStable(u, func(i, j int) bool { return u[i].Mag > u[j].Mag })
	for _, t := range [][2]string{{"Armed violence reports, ", "armed violence"}, {"Protest reports, ", "protests"}} {
		if l, first := busiest(u, t[0]); len(l) > 0 {
			p.add("society", model.Advisory, false, first, []string{"GDELT"}, "Software reading the news placed the most widely covered reports of %s in %s.", t[1], join(l))
		}
	}
	var others []string
	for _, e := range p.events(model.Health, p.now-7*86400, nil) {
		date := time.Unix(e.T0, 0).UTC().Format("2 Jan")
		if e.Level >= model.Caution {
			p.add("society", e.Level, e.T0 > p.from-86400, e.ID, []string{"WHO"}, "WHO published an outbreak notice on %s: \"%s\".", date, e.Title)
		} else if len(others) < 6 {
			others = append(others, fmt.Sprintf("\"%s\" (%s)", e.Title, date))
		}
	}
	if len(others) > 0 {
		p.add("society", model.Advisory, false, "", []string{"WHO"}, "Other WHO outbreak notices of the past week: %s.", join(others))
	}
	// What the newsrooms are covering, by country.
	by := map[string]map[string]bool{}
	for _, e := range p.events(model.News, p.from, func(e *event) bool { return e.ISO3 != "" && e.Geo }) {
		out, _ := e.Props["outlet"].(string)
		if by[e.ISO3] == nil {
			by[e.ISO3] = map[string]bool{}
		}
		by[e.ISO3][out] = true
	}
	var isos []string
	for iso := range by {
		if p.env.Geo.ByISO3(iso) != nil {
			isos = append(isos, iso)
		}
	}
	sort.Slice(isos, func(i, j int) bool {
		a, b := len(by[isos[i]]), len(by[isos[j]])
		return a > b || (a == b && isos[i] < isos[j])
	})
	if len(isos) >= 3 {
		var top []string
		for _, iso := range isos[:min(5, len(isos))] {
			top = append(top, fmt.Sprintf("%s (%d)", the(p.env.Geo.ByISO3(iso).Name), len(by[iso])))
		}
		p.add("society", model.Info, false, "", []string{"news outlets"}, "The countries named by the most newsrooms, out of %d monitored, are %s.", len(sources.Outlets()), join(top))
	}
}

func (p *pack) links() {
	a := p.h.Analysis()
	if a == nil {
		return
	}
	title := func(id string) string {
		if e, _ := p.h.Event(id); e != nil {
			return e.Title
		}
		return "an earlier event"
	}
	n := 0
	for _, r := range a.Relations {
		if r.T < p.from || n >= 6 || (r.Grade != correlate.Stated && r.Grade != correlate.Consistent) {
			continue
		}
		n++
		level := model.Info
		if e, _ := p.h.Event(r.B); e != nil {
			level = e.Level
		}
		p.add("links", level, r.Grade == correlate.Consistent, r.B, []string{pick(r.Grade == correlate.Stated, "authority statement", "GIOS engine")}, "%s, then %s. %s", title(r.A), title(r.B), r.Statement)
	}
	p.add("links", model.Info, false, "", []string{"GIOS engine"}, "The engine tested %s and set aside %s as consistent with chance. %s", count(a.Audit.Tests, "possible relationship", "possible relationships"), count(a.Audit.Rejected, "overlap", "overlaps"), a.Audit.Note)
}

func (p *pack) ahead() {
	if b, ok := p.h.Blob("kp-forecast"); ok && p.heard("swpc-kp") {
		var fc []store.Point
		if json.Unmarshal(b.Data, &fc) == nil && len(fc) > 0 {
			var top store.Point
			for _, x := range fc { // each value covers three hours
				if x.T+3*3600 > p.now && x.V > top.V {
					top = x
				}
			}
			g := sources.GScale(top.V)
			p.add("ahead", pick(g >= 3, model.Caution, model.Info), g > 0, "", []string{"NOAA SWPC"}, "NOAA forecasts a peak Kp of %.1f in the three hours from %s, %s.", top.V, time.Unix(top.T, 0).UTC().Format("2 Jan 15:04 UTC"), pick(g > 0, fmt.Sprintf("a G%d storm", g), "below storm level"))
		}
	}
	if b, ok := p.h.Blob("neo"); ok && p.heard("cad") {
		var l []struct {
			Name  string
			T     int64
			LD, M float64
		}
		if json.Unmarshal(b.Data, &l) == nil {
			sort.Slice(l, func(i, j int) bool { return l[i].LD < l[j].LD })
			for _, x := range l {
				if x.T > p.now && x.T < p.now+3*86400 {
					p.add("ahead", model.Info, false, "", []string{"NASA JPL"}, "The closest asteroid pass in the next three days is %s, at %.1f lunar distances on %s. It poses no danger.", x.Name, x.LD, time.Unix(x.T, 0).UTC().Format("2 Jan 15:04 UTC"))
					break
				}
			}
		}
	}
	for _, e := range p.events(model.Storm, p.now-86400, func(e *event) bool { return e.Open && (e.Now >= 34 || e.Now == 0 && e.Mag >= 34) }) {
		p.add("ahead", e.Level, false, e.ID, srcsOf(e), "%s remains active. Follow the responsible warning centre for its forecast track.", e.Title)
	}
}

func (p *pack) gaps() {
	var down []string
	asked, heard := answering(p.feeds, p.now)
	for _, f := range p.feeds {
		if f.Every > 0 && f.State != "idle" && !fresh(f, p.now) {
			down = append(down, f.Name)
		}
	}
	sort.Strings(down)
	switch {
	case heard == 0:
		p.add("gaps", model.Caution, true, "", []string{"GIOS"}, "No feed has answered lately, so this report cannot say how things stand.")
	case len(down) > 0: // a large failure belongs at the top
		names := down
		if n := len(down) - 6; n > 0 {
			names = append(names[:6:6], fmt.Sprintf("%d more", n))
		}
		p.add("gaps", pick(4*len(down) > asked, model.Caution, model.Advisory), 4*len(down) > asked, "", []string{"GIOS"}, "%s no fresh data: %s.", count(len(down), "feed has", "feeds have"), join(names))
	default:
		p.add("gaps", model.Info, false, "", []string{"GIOS"}, "Every feed has answered on schedule.")
	}
	for _, f := range p.feeds {
		if f.Note != "" && f.Every > 0 && !f.Own {
			p.add("gaps", model.Info, false, "", []string{f.Org}, "%s: %s", f.Name, f.Note)
		}
	}
	seen := map[string]bool{"USA": true, "IDN": true}
	for _, e := range p.events(model.Weather, p.now-7*86400, nil) {
		seen[e.ISO3] = true
	}
	var dark []string
	for _, iso := range p.env.Geo.Watched() {
		if !seen[iso] {
			dark = append(dark, p.env.Geo.ByISO3(iso).Name)
		}
	}
	if len(dark) > 0 && p.heard("wmo") {
		p.add("gaps", model.Info, false, "", []string{"WMO"}, "No weather warnings were received from %s in the past week. The service may be quiet or simply not sharing them.", join(dark))
	}
	p.add("gaps", model.Info, false, "", []string{"GIOS"}, "Air quality is modelled, unrest is coded by software from news text, and satellites miss fires under cloud.")
}
