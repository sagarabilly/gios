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
	"sort"
	"strings"
	"time"

	"gios/internal/correlate"
	"gios/internal/geo"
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
	facts []Fact
	n     map[string]int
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

func gather(ctx context.Context, h *hub.Hub, env *sources.Env, now int64) []Fact {
	p := &pack{h: h, env: env, now: now, from: now - 86400, n: map[string]int{}}
	p.seismic()
	p.storms()
	p.fires(ctx)
	p.space(ctx)
	p.society()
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
	if days := float64(p.now-oldest) / 86400; days > 60 {
		p.add("seismic", model.Info, true, "", []string{"USGS", "EMSC"}, "%s of magnitude 4.5 or more in the past 24 hours. The daily average over the past year is %.0f.",
			count(len(today), "earthquake", "earthquakes"), float64(len(year))/days)
	} else {
		p.add("seismic", model.Info, true, "", []string{"USGS", "EMSC"}, "%s of magnitude 4.5 or more in the past 24 hours.", count(len(today), "earthquake", "earthquakes"))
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
		p.add("seismic", e.Level, true, e.ID, srcsOf(e), "Magnitude %.1f earthquake at %s, %s, depth %.0f km.%s", e.Mag, p.at(e.T0), e.Place, e.Depth, note)
	}
	tsu := p.events(model.Tsunami, p.from, nil)
	for _, e := range tsu[:min(3, len(tsu))] {
		c, _ := e.Props["category"].(string)
		p.add("seismic", e.Level, e.Level >= model.Caution, e.ID, []string{"NOAA"}, "NOAA tsunami bulletin at %s for %s, category: %s.", p.at(e.T0), e.Place, strings.ToLower(c))
	}
	if len(tsu) == 0 {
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
			s += " Elevated aviation colour codes: " + join(hot) + "."
		}
		p.add("seismic", level, len(hot) > 0, first, []string{"Smithsonian", "USGS"}, "%s", s)
	}
}

func (p *pack) storms() {
	cyc := p.events(model.Storm, p.from, func(e *event) bool { return e.Open || e.T1 > p.from })
	for _, e := range cyc[:min(5, len(cyc))] {
		where := fmt.Sprintf("%.1f°%s %.1f°%s", math.Abs(e.Lat), pick(e.Lat >= 0, "N", "S"), math.Abs(e.Lon), pick(e.Lon >= 0, "E", "W"))
		if c := p.env.Geo.ByISO3(e.ISO3); c != nil {
			where += ", nearest land " + c.Name
		}
		p.add("storms", e.Level, true, e.ID, srcsOf(e), "%s, winds of %.0f knots, reported at %s at %s.", e.Title, e.Mag, p.at(min(p.now, max(e.T1, e.T0))), where)
	}
	if len(cyc) == 0 {
		p.add("storms", model.Info, false, "", []string{"GDACS", "NOAA NHC"}, "No active tropical cyclone is listed.")
	}
	fl := p.events(model.Flood, p.from, func(e *event) bool { return e.Src == "gdacs" && e.Level >= model.Caution })
	for _, e := range fl[:min(4, len(fl))] {
		p.add("storms", e.Level, true, e.ID, []string{"GDACS"}, "%s since %s. %s.", e.Title, time.Unix(e.T0, 0).UTC().Format("2 Jan"), e.Why)
	}
	w := p.events(model.Weather, p.now, func(e *event) bool { return e.Level >= model.Caution })
	for _, e := range w[:min(5, len(w))] {
		p.add("storms", e.Level, e.Level == model.Warning, e.ID, srcsOf(e), "%s. %s.", e.Title, e.Why)
	}
	by := map[string]int{}
	for _, e := range p.events(model.Weather, p.now, func(e *event) bool { return e.Level >= model.Advisory }) {
		by[e.ISO3]++
	}
	var isos []string
	for iso := range by {
		if p.env.Geo.ByISO3(iso) != nil {
			isos = append(isos, iso)
		}
	}
	sort.Slice(isos, func(i, j int) bool {
		return by[isos[i]] > by[isos[j]] || (by[isos[i]] == by[isos[j]] && isos[i] < isos[j])
	})
	if len(isos) > 0 {
		var top []string
		for _, iso := range isos[:min(4, len(isos))] {
			top = append(top, fmt.Sprintf("%s (%d)", p.env.Geo.ByISO3(iso).Name, by[iso]))
		}
		p.add("storms", model.Advisory, false, "", []string{"WMO", "US NWS", "BMKG"}, "Severe weather warnings are in force in %s, most of them in %s.", count(len(isos), "country", "countries"), join(top))
	}
}

func pick[T any](ok bool, a, b T) T {
	if ok {
		return a
	}
	return b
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
	for _, e := range f[:min(3, len(f))] {
		size := ""
		if v, _ := e.Props["MW"].(float64); v > 0 {
			size = fmt.Sprintf(", %.0f MW", v)
		} else if v, _ := e.Props["ha"].(float64); v > 0 {
			size = fmt.Sprintf(", %.0f hectares", v)
		}
		p.add("fire", e.Level, e.Level >= model.Caution, e.ID, srcsOf(e), "%s%s. %s.", e.Title, size, e.Why)
	}
	b, ok := p.h.Blob("cities")
	if !ok {
		return
	}
	var cities []*sources.CityNow
	if json.Unmarshal(b.Data, &cities) != nil {
		return
	}
	sort.Slice(cities, func(i, j int) bool { return val(cities[i].AQI) > val(cities[j].AQI) })
	bad := 0
	for _, c := range cities {
		if val(c.AQI) > 150 {
			bad++
		}
	}
	p.add("fire", pick(bad > 0, model.Advisory, model.Info), bad > 0, "", []string{"Copernicus CAMS"}, "%d of the %d monitored cities %s above the unhealthy air threshold (US AQI 150).", bad, len(cities), pick(bad == 1, "is", "are"))
	for _, c := range cities[:min(3, len(cities))] {
		g := p.env.Geo.City(c.ID)
		if g == nil || val(c.AQI) <= 150 {
			continue
		}
		usual := ""
		if c.AQNorm != nil {
			usual = fmt.Sprintf(" The 30-day median there is %.0f.", *c.AQNorm)
		}
		p.add("fire", pick(val(c.AQI) > 200, model.Caution, model.Advisory), val(c.AQI) > 300, "", []string{"Copernicus CAMS"}, "%s, %s: modelled US AQI of %.0f.%s", g.Name, p.env.Geo.ByISO3(g.ISO3).Name, *c.AQI, usual)
	}
	hot := append([]*sources.CityNow(nil), cities...)
	sort.Slice(hot, func(i, j int) bool { return math.Abs(anomaly(hot[i])) > math.Abs(anomaly(hot[j])) })
	if len(hot) > 0 && math.Abs(anomaly(hot[0])) >= 6 {
		if g := p.env.Geo.City(hot[0].ID); g != nil {
			d := anomaly(hot[0])
			p.add("fire", model.Info, false, "", []string{"Open-Meteo"}, "The largest temperature departure is in %s, %.0f°C %s than its 30-day average for this hour.", g.Name, math.Abs(d), pick(d > 0, "warmer", "colder"))
		}
	}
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
		p.add("space", model.Info, false, "", []string{"NOAA SWPC"}, "Solar wind reached %.0f km/s and is now %.0f km/s.", v, last)
	}
	fl := p.events(model.Space, p.from, func(e *event) bool { return e.Props["sub"] == "flare" })
	if len(fl) > 0 {
		p.add("space", fl[0].Level, fl[0].Level >= model.Advisory, fl[0].ID, []string{"NOAA SWPC"}, "%s of class C5 or stronger. The largest was class %v at %s.", count(len(fl), "solar flare", "solar flares"), fl[0].Props["class"], p.at(fl[0].T0))
	}
}

func (p *pack) society() {
	o := p.events(model.Outage, p.from, func(e *event) bool { return e.Props["corroborated"] == true })
	for _, e := range o[:min(4, len(o))] {
		p.add("society", e.Level, e.Level >= model.Caution, e.ID, []string{"IODA"}, "%s from %s%s. %s.", e.Title, p.at(e.T0), pick(e.Open, ", still under way", " to "+p.at(e.T1)), e.Why)
	}
	if len(o) == 0 {
		p.add("society", model.Info, false, "", []string{"IODA"}, "No country-level internet disruption was confirmed by two independent signals.")
	}
	u := p.events(model.Unrest, p.from, nil)
	sort.SliceStable(u, func(i, j int) bool { return u[i].Mag > u[j].Mag })
	for _, e := range u[:min(4, len(u))] {
		if e.Mag >= 5 {
			p.add("society", e.Level, false, e.ID, []string{"GDELT"}, "%s, in %.0f outlets. Software placed these reports, so the location may be wrong.", e.Title, e.Mag)
		}
	}
	for _, e := range p.events(model.Health, p.now-7*86400, nil) {
		p.add("society", e.Level, e.T0 > p.from-86400, e.ID, []string{"WHO"}, "WHO outbreak notice of %s: \"%s\".", time.Unix(e.T0, 0).UTC().Format("2 Jan"), e.Title)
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
			top = append(top, fmt.Sprintf("%s (%d)", p.env.Geo.ByISO3(iso).Name, len(by[iso])))
		}
		p.add("society", model.Info, false, "", []string{"news outlets"}, "Places named by the most of the %d monitored newsrooms: %s.", len(sources.Outlets()), join(top))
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
	if b, ok := p.h.Blob("kp-forecast"); ok {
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
	if b, ok := p.h.Blob("neo"); ok {
		var l []struct {
			Name  string
			T     int64
			LD, M float64
		}
		if json.Unmarshal(b.Data, &l) == nil {
			sort.Slice(l, func(i, j int) bool { return l[i].LD < l[j].LD })
			for _, x := range l {
				if x.T > p.now && x.T < p.now+3*86400 {
					p.add("ahead", model.Info, false, "", []string{"NASA JPL"}, "The closest asteroid pass in the next three days is %s at %.1f lunar distances on %s. It poses no danger.", x.Name, x.LD, time.Unix(x.T, 0).UTC().Format("2 Jan 15:04 UTC"))
					break
				}
			}
		}
	}
	for _, e := range p.events(model.Storm, p.now-86400, func(e *event) bool { return e.Open && e.Mag >= 34 }) {
		p.add("ahead", e.Level, false, e.ID, srcsOf(e), "%s remains active. Follow the responsible warning centre for its forecast track.", e.Title)
	}
}

func (p *pack) gaps() {
	var down []string
	for _, f := range p.h.Health() {
		if f.State == "failing" && f.Every > 0 && (f.Last == 0 || p.now-f.Last > 4*f.Every) {
			down = append(down, f.Name)
		}
	}
	sort.Strings(down)
	if len(down) > 0 {
		p.add("gaps", model.Advisory, false, "", []string{"GIOS"}, "%s not answering: %s.", count(len(down), "feed is", "feeds are"), join(down[:min(6, len(down))]))
	} else {
		p.add("gaps", model.Info, false, "", []string{"GIOS"}, "Every feed has answered on schedule.")
	}
	for _, f := range p.h.Health() {
		if f.Note != "" {
			p.add("gaps", model.Info, false, "", []string{f.Org}, "%s: %s", f.Name, f.Note)
		}
	}
	seen := map[string]bool{"USA": true, "IDN": true}
	for _, e := range p.events(model.Weather, p.now-7*86400, nil) {
		seen[e.ISO3] = true
	}
	var dark []string
	for _, iso := range geo.Theatres {
		if !seen[iso] {
			dark = append(dark, p.env.Geo.ByISO3(iso).Name)
		}
	}
	if len(dark) > 0 {
		p.add("gaps", model.Info, false, "", []string{"WMO"}, "No weather warnings were received from %s in the past week. The service may be quiet or simply not sharing them.", join(dark))
	}
	p.add("gaps", model.Info, false, "", []string{"GIOS"}, "Air quality is modelled, unrest is coded by software from news text, and satellites miss fires under cloud.")
}
