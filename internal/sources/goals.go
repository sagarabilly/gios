package sources

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	"gios/internal/egress"
	"gios/internal/geo"
)

// ---------------------------------------------------------------- where ships say they go

// Goal is where a ship says she is going, as far as that can be understood.
type Goal struct {
	Name string      `json:"name"`
	ISO3 string      `json:"iso3,omitempty"` // empty for places at sea, such as oil fields
	At   *[2]float64 `json:"at,omitempty"`   // latitude and longitude, where the register tells them
}

// haven is one line of the register that Finland's traffic agency publishes:
// a code of five letters that is the same all over the world, and a name.
type haven struct {
	Code string      `json:"c"`
	Name string      `json:"n"`
	Also string      `json:"a,omitempty"` // another name, in brackets
	At   *[2]float64 `json:"p,omitempty"`
}

// register knows the ports, harbours and oil fields of the world.
type register struct {
	code map[string]*haven
	name map[string][]*haven
	seen map[string]guess // what has been typed before
}

type guess struct {
	of     []*haven
	byName bool
}

func newRegister(l []haven) *register {
	r := &register{code: make(map[string]*haven, len(l)), name: map[string][]*haven{}, seen: map[string]guess{}}
	for i := range l {
		h := &l[i]
		r.code[h.Code] = h
		for n := range strings.SplitSeq(h.Name+"/"+strings.TrimPrefix(h.Also, "ex "), "/") {
			if k := bare(n); len(k) > 2 && !everyday[k] && (len(r.name[k]) == 0 || r.name[k][len(r.name[k])-1] != h) {
				r.name[k] = append(r.name[k], h)
			}
		}
	}
	return r
}

func parseRegister(body []byte) ([]haven, error) {
	var d struct {
		Places struct {
			Features []struct {
				Locode     string
				Geometry   *struct{ Coordinates []float64 }
				Properties struct{ LocationName string }
			}
		} `json:"ssnLocations"`
	}
	if err := readJSON(body, &d); err != nil {
		return nil, err
	}
	var out []haven
	for _, f := range d.Places.Features {
		name, also, _ := strings.Cut(plain(f.Properties.LocationName, 80), "(")
		name, _, _ = strings.Cut(name, ",")
		h := haven{Code: strings.ToUpper(f.Locode), Name: strings.ReplaceAll(strings.TrimSpace(name), "'", ""), Also: strings.Trim(also, " ()")}
		if len(h.Code) != 5 || h.Name == "" {
			continue
		}
		if g := f.Geometry; g != nil && len(g.Coordinates) > 1 && validPoint(g.Coordinates[1], g.Coordinates[0]) {
			h.At = &[2]float64{round(g.Coordinates[1], 3), round(g.Coordinates[0], 3)}
		}
		out = append(out, h)
	}
	return out, nil
}

// fetchRegister reads the list of ports once a month.
func (s *sea) fetchRegister(ctx context.Context, env *Env) (*Result, error) {
	r, err := env.HTTP.Get(ctx, egress.Req{URL: digitraffic + "port-call/v1/ports", Fresh: true, Timeout: 40 * time.Second})
	if err != nil {
		return nil, err
	}
	l, err := parseRegister(r.Body)
	if err == nil && len(l) < 1000 {
		err = errors.New("unexpected format: too few ports")
	}
	if err != nil {
		return nil, err
	}
	out, err := jsonBlob("havens", l, env.Now().Unix(), len(l))
	s.mu.Lock()
	s.reg = newRegister(l)
	s.mu.Unlock()
	return out, err
}

// learn takes the register from the last time it was read.
func (s *sea) learn(env *Env) {
	now := env.Now().Unix()
	if s.reg != nil || env.Store == nil || now-s.asked < 300 {
		return
	}
	s.asked = now
	if b, _, err := env.Store.GetKV("blob:havens"); err == nil && b != nil {
		_, data, _ := bytes.Cut(b, []byte("\n"))
		var l []haven
		if json.Unmarshal(data, &l) == nil && len(l) > 0 {
			s.reg = newRegister(l)
		}
	}
}

var (
	codeTyped = regexp.MustCompile(`\b([A-Z]{2})[ .-]?([A-Z2-9]{3})\b`)
	legs      = regexp.MustCompile(`=>|->|>|<| TO | - `)
	trimmings = regexp.MustCompile(`\b(PORT OF|ROADS?|ANCH|ANCHORAGE|PILOT|PILOT STATION|ETA .*|VIA .*)\b`)
	twins     = strings.NewReplacer("aa", "a", "oe", "o", "ae", "a")
)

// Words that crews type for other reasons, although a place has that name or
// that code: DEPOT would be Potsdam, and FISKE is Norwegian for fishing.
var everyday = func() map[string]bool {
	out := map[string]bool{}
	for w := range strings.FieldsSeq("test port sea coast home anchor orders order depot fiske fishing seven tours india china italy spain beach north south east west trawl patrol info none base work local exploring harbour harbor yard field transit") {
		out[w] = true
	}
	return out
}()

// bare spells a name the way it is typed on a ship's bridge: AALESUND,
// ALESUND and Ålesund are the same.
func bare(s string) string {
	return twins.Replace(strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' {
			return r
		}
		return -1
	}, geo.Fold(s)))
}

// look finds what a crew may have meant. NL RTM>NO MON leads to Mongstad in
// Norway: two codes with an arrow between, of which the second counts.
func (r *register) look(typed string) guess {
	if g, ok := r.seen[typed]; ok {
		return g
	}
	if len(r.seen) > 50000 {
		clear(r.seen)
	}
	g := func() guess {
		parts := legs.Split(strings.ToUpper(typed), -1)
		last := strings.TrimSpace(parts[len(parts)-1])
		if k := bare(trimmings.ReplaceAllString(last, " ")); !everyday[k] && len(r.name[k]) > 0 {
			return guess{r.name[k], true}
		}
		codes := codeTyped.FindAllStringSubmatch(last, -1)
		for i := len(codes) - 1; i >= 0; i-- {
			if h := r.code[codes[i][1]+codes[i][2]]; h != nil && !everyday[strings.ToLower(codes[i][0])] {
				return guess{of: []*haven{h}}
			}
		}
		return guess{}
	}()
	r.seen[typed] = g
	return g
}

const nearby = 2500 // km

// goal chooses among the places a crew may have meant. Many places share a
// name; the nearest counts, unless even that is so far that it would be a
// guess. Only large ships are believed to cross an ocean.
func (r *register) goal(x *ship) *haven {
	if r == nil || x.dest == "" {
		return nil
	}
	g := r.look(x.dest)
	if len(g.of) == 1 && (!g.byName || x.length >= 100 || g.of[0].At == nil) {
		return g.of[0]
	}
	var best *haven
	least := float64(nearby)
	for _, h := range g.of {
		if h.At == nil {
			continue
		}
		if km := geo.Km(x.lat, x.lon, h.At[0], h.At[1]); km < least {
			best, least = h, km
		}
	}
	return best
}

// name puts a place of the register into words.
func (h *haven) goal(env *Env) Goal {
	g := Goal{Name: h.Name, At: h.At}
	if c := env.Geo.ByISO2(h.Code[:2]); c != nil {
		g.ISO3 = c.ISO3
	}
	return g
}
