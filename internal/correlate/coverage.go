package correlate

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"gios/internal/geo"
	"gios/internal/model"
)

// topics recognises what a headline is about.
var topics = []struct {
	kind model.Kind
	re   *regexp.Regexp
}{
	{model.Tsunami, regexp.MustCompile(`(?i)\btsunami\b`)},
	{model.Quake, regexp.MustCompile(`(?i)\b(earthquakes?|quakes?|tremors?|aftershocks?|seismic)\b`)},
	{model.Volcano, regexp.MustCompile(`(?i)\b(volcan\w*|erupts?|eruption|lava)\b`)},
	{model.Storm, regexp.MustCompile(`(?i)\b(cyclone|hurricane|typhoon|tropical storm|storm)\b`)},
	{model.Flood, regexp.MustCompile(`(?i)\b(floods?|flooding|flooded|floodwaters?|deluge)\b`)},
	{model.Fire, regexp.MustCompile(`(?i)\b(wildfires?|bushfires?|forest fires?)\b`)},
	{model.Air, regexp.MustCompile(`(?i)\b(smog|air (?:quality|pollution)|haze)\b`)},
	{model.Outage, regexp.MustCompile(`(?i)\b(internet (?:blackout|shutdown|outage|cut|disruption)|communications? blackout)\b`)},
	{model.Health, regexp.MustCompile(`(?i)\b(outbreak|cholera|ebola|marburg|measles|mpox|dengue|nipah|mers|polio|avian influenza|bird flu)\b`)},
	{model.Space, regexp.MustCompile(`(?i)\b(solar (?:flare|storm)|geomagnetic|aurora|northern lights)\b`)},
	{model.Drought, regexp.MustCompile(`(?i)\bdroughts?\b`)},
}

var headlineMag = regexp.MustCompile(`(?i)(?:magnitude|\bM)[ -]?(\d(?:\.\d)?)\b|(\d\.\d)[ -]?magnitude`)

// Topic names what a headline is about, or "" when nothing matches.
func Topic(headline string) model.Kind {
	for _, t := range topics {
		if t.re.MatchString(headline) {
			return t.kind
		}
	}
	return ""
}

// coverage pairs headlines with the event they seem to describe. This is a
// link between a report and its subject, not between two happenings.
func (en *engine) coverage() []Relation {
	var out []Relation
	for _, n := range en.kinds[model.News] {
		if n.T0 < en.Now-7*86400 {
			continue
		}
		kind := Topic(n.Title)
		if kind == "" || (!n.Geo && kind != model.Space) {
			continue
		}
		specific := false
		if l, ok := n.Props["places"].([]geo.Mention); ok && len(l) > 0 {
			specific = l[0].Specific
		} else if l, ok := n.Props["places"].([]any); ok && len(l) > 0 {
			m, _ := l[0].(map[string]any)
			specific, _ = m["specific"].(bool)
		}
		said := math.NaN()
		if m := headlineMag.FindStringSubmatch(n.Title); m != nil {
			said, _ = strconv.ParseFloat(m[1]+m[2], 64)
		}
		var best *E
		bestScore := 0.0
		var why []string
		for _, e := range en.kinds[kind] {
			lag := n.T0 - e.T0
			if lag < -3600 || n.T0 > max(e.T1, e.T0)+3*86400 {
				continue
			}
			var reasons []string
			score := 0.0
			if kind != model.Space {
				d := geo.Km(n.Lat, n.Lon, e.Lat, e.Lon)
				switch {
				case specific && d <= 350+e.Radius:
					score += 3 - d/350
					reasons = append(reasons, fmt.Sprintf("The headline names a place %.0f km from the event.", d))
				case !specific && n.ISO3 != "" && n.ISO3 == e.ISO3:
					score++
					reasons = append(reasons, "The headline names the same country.")
				default:
					continue
				}
			} else {
				score++
				reasons = append(reasons, "The headline and the event share a topic and a date.")
			}
			if !math.IsNaN(said) && kind == model.Quake {
				if math.Abs(said-e.Mag) > 0.6 {
					continue
				}
				score += 3
				reasons = append(reasons, fmt.Sprintf("It quotes magnitude %.1f; the measured value is %.1f.", said, e.Mag))
			} else if kind == model.Quake && e.Mag < 4 {
				continue // nobody writes headlines about these
			}
			score += float64(e.Level) + math.Max(0, 1-float64(lag)/(3*86400))
			if score > bestScore {
				best, bestScore, why = e, score, reasons
			}
		}
		if best == nil {
			continue
		}
		outlet, _ := n.Props["outlet"].(string)
		r := Relation{ID: "news|" + best.ID + "|" + n.ID, A: best.ID, B: n.ID, Grade: Coverage, Lag: n.T0 - best.T0, Km: -1, T: n.T0,
			Statement: strings.TrimSpace(outlet+" headline") + " that appears to report on this event.", For: why, Against: []string{}}
		if bestScore < 3.5 {
			r.Against = append(r.Against, "The match rests on topic, country and date, so it could be a different event.")
		}
		out = append(out, r)
	}
	return out
}
