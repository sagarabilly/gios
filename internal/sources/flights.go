package sources

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"gios/internal/aero"
	"gios/internal/egress"
	"gios/internal/geo"
	"gios/internal/model"
)

// ---------------------------------------------------------------- every aircraft in the air

// Fleet is a column-oriented snapshot of aircraft, which is a third the size
// of a list of objects.
type Fleet struct {
	T     int64      `json:"t"`
	Hex   []string   `json:"hex"` // the address of its transponder
	Call  []string   `json:"call"`
	From  []string   `json:"from"` // country of registration
	Lat   []float64  `json:"lat"`
	Lon   []float64  `json:"lon"`
	Alt   []*float64 `json:"alt"` // metres, null where a plane does not tell
	Speed []*float64 `json:"spd"` // m/s
	Track []float64  `json:"trk"`
	Climb []float64  `json:"vs"` // m/s
	Age   []int64    `json:"age"`
	Code  []string   `json:"sq"`  // 7500, 7600 or 7700, and nothing for any other code
	Org   []string   `json:"org"` // where the flight begins and ends, by the table of known routes
	Dst   []string   `json:"dst"`

	Ports map[string]*aero.Airport `json:"ports"` // the airports named above
	Lines map[string]string        `json:"lines"` // airlines by the first three letters of a call sign
}

// Alarms are the transponder codes that ask for attention.
var Alarms = map[string]string{"7500": "unlawful interference", "7600": "radio failure", "7700": "emergency"}

// sent returns the first of these values that a plane has sent. No height or
// speed is below zero: heights are worked out from the air pressure of an
// average day, and when the pressure is high, a plane that is about to land
// says that it is below the sea.
func sent(values ...any) *float64 {
	for _, v := range values {
		if n, ok := v.(float64); ok {
			n = max(0, n)
			return &n
		}
	}
	return nil
}

// scaled gives a value in another unit, in whole numbers. What is unknown stays
// unknown.
func scaled(v *float64, by float64) *float64 {
	if v == nil {
		return nil
	}
	return ptr(whole(*v * by))
}

// flies tells whether a plane is in the air that does not say so by a height.
// At the gate the height is often missing too.
func flies(height, metresPerSecond *float64) bool {
	return height != nil || metresPerSecond != nil && *metresPerSecond > 30
}

// lost tells that a plane does not know where it is. Where GPS is jammed or
// faked, jets report that they stand still at 11 km, often several of them at
// the same spot. Only balloons are that slow, and they are higher up.
func lost(height, metresPerSecond *float64) bool {
	return height != nil && *height > 6000 && *height < 16000 && metresPerSecond != nil && *metresPerSecond < 50
}

// leg looks up where a flight is going and keeps the airports for the reader.
func leg(ports map[string]*aero.Airport, call string, lat, lon, track float64) (from, to string) {
	a, b := aero.Get().Leg(call, lat, lon, track)
	if a == nil || b == nil {
		return "", ""
	}
	ports[a.ICAO], ports[b.ICAO] = a, b
	return a.ICAO, b.ICAO
}

// ParseOpenSky reads state vectors, keeping aircraft that are airborne and
// were heard from in the last minute.
func ParseOpenSky(b []byte) (*Fleet, error) {
	var d struct {
		Time   int64
		States [][]any
	}
	if err := json.Unmarshal(b, &d); err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	f := &Fleet{T: d.Time, Ports: map[string]*aero.Airport{}, Lines: map[string]string{}}
	str := func(v any) string { s, _ := v.(string); return strings.TrimSpace(s) }
	val := func(v any) float64 { n, _ := v.(float64); return n }
	for _, s := range d.States {
		if len(s) < 14 || s[5] == nil || s[6] == nil {
			continue
		}
		grounded, _ := s[8].(bool)
		age := d.Time - int64(val(s[3]))
		if grounded || age > 60 {
			continue
		}
		alt, speed := sent(s[7], s[13]), sent(s[9])
		if !flies(alt, speed) || lost(alt, speed) {
			continue
		}
		if alt != nil && *alt > 22000 && speed != nil && *speed > 60 {
			alt = nil // misread: nothing but a balloon is up there
		}
		call, code := str(s[1]), ""
		if len(s) > 14 && Alarms[str(s[14])] != "" {
			code = str(s[14])
		}
		from, to := leg(f.Ports, call, val(s[6]), val(s[5]), val(s[10]))
		if l := aero.Get().Airline(call); l != nil {
			f.Lines[l.ICAO] = l.Name
		}
		f.Hex, f.Call, f.From = append(f.Hex, str(s[0])), append(f.Call, call), append(f.From, str(s[2]))
		f.Lat, f.Lon = append(f.Lat, round(val(s[6]), 3)), append(f.Lon, round(val(s[5]), 3))
		f.Alt, f.Speed = append(f.Alt, scaled(alt, 1)), append(f.Speed, scaled(speed, 1))
		f.Track, f.Climb = append(f.Track, math.Round(val(s[10]))), append(f.Climb, round(val(s[11]), 1))
		f.Age, f.Code = append(f.Age, age), append(f.Code, code)
		f.Org, f.Dst = append(f.Org, from), append(f.Dst, to)
	}
	return f, nil
}

func fetchOpenSky(ctx context.Context, env *Env) (*Result, error) {
	// A worldwide snapshot costs 4 of the 400 anonymous credits per day.
	r, err := env.HTTP.Get(ctx, egress.Req{URL: "https://opensky-network.org/api/states/all", Cost: 4, Fresh: true, Timeout: 40 * time.Second})
	if err != nil {
		return nil, err
	}
	f, err := ParseOpenSky(r.Body)
	if err != nil {
		return nil, err
	}
	res, err := jsonBlob("flights", f, f.T, len(f.Lat))
	if err != nil {
		return nil, err
	}
	res.Samples = append(res.Samples, model.Sample{Series: "flights", T: f.T, V: float64(len(f.Lat))})
	over := map[string]int{}
	for i := range f.Lat {
		if c := env.Geo.At(f.Lat[i], f.Lon[i]); c != nil {
			over[c.ISO3]++
		}
	}
	for _, iso := range env.Geo.Watched() {
		res.Samples = append(res.Samples, model.Sample{Series: "flights." + iso, T: f.T, V: float64(over[iso])})
	}
	return res, nil
}

// fetchRoutes renews the table of routes when it is a month old.
func fetchRoutes(ctx context.Context, env *Env) (*Result, error) {
	t := aero.Get()
	note := "Kept inside GIOS, published %s. A newer table is fetched when this one is a month old."
	if t.Age(env.Now()) > 30*days {
		r, err := env.HTTP.Get(ctx, egress.Req{URL: aero.Archive, Fresh: true, Timeout: 3 * time.Minute})
		if err != nil {
			return nil, err
		}
		if t, err = aero.Build(bytes.NewReader(r.Body)); err != nil {
			return nil, err
		}
		b, err := t.Pack()
		if err != nil {
			return nil, err
		}
		if err := aero.Use(b); err != nil {
			return nil, err
		}
		if err := env.Store.SetKV("aero", t.Built, b); err != nil {
			return nil, err
		}
	}
	return &Result{Count: t.Len(), Note: fmt.Sprintf(note, time.Unix(t.Built, 0).UTC().Format("2 January 2006"))}, nil
}

// Remember brings back what was learnt before the last stop and does not fit
// in an ordinary data set.
func Remember(env *Env) {
	if b, _, err := env.Store.GetKV("aero"); err == nil && len(b) > 0 {
		_ = aero.Use(b)
	}
}

// ---------------------------------------------------------------- aircraft near a place, second by second

const adsbfi = "https://opendata.adsb.fi/api/"

type heard struct {
	Hex      string   `json:"hex"`
	Flight   string   `json:"flight"`
	Type     string   `json:"t"`
	About    string   `json:"desc"`
	Reg      string   `json:"r"`
	Year     string   `json:"year"`
	Alt      any      `json:"alt_baro"` // feet, or "ground"
	AltGPS   any      `json:"alt_geom"`
	GS       *float64 `json:"gs"`
	Mach     *float64 `json:"mach"`
	Track    *float64 `json:"track"`
	VS       *float64 `json:"baro_rate"`
	VSGeo    *float64 `json:"geom_rate"`
	Lat      *float64 `json:"lat"`
	Lon      *float64 `json:"lon"`
	Last     *struct{ Lat, Lon float64 }
	Set      *float64 `json:"nav_altitude_mcp"`
	Wind     *float64 `json:"ws"`
	WindFrom *float64 `json:"wd"`
	Out      *float64 `json:"oat"`
	Code     string   `json:"squawk"`
	Emerg    string   `json:"emergency"`
	Seen     float64  `json:"seen_pos"`
	Flags    int      `json:"dbFlags"`
}

// height is in feet, and nil where the plane does not tell.
func (a heard) height() (ft *float64, ground bool) {
	if a.Alt == "ground" {
		return nil, true
	}
	return sent(a.Alt, a.AltGPS), false
}

func (a heard) climb() *float64 { return cmp.Or(a.VS, a.VSGeo) }

func (a heard) alarmed() bool {
	return a.Emerg != "" && a.Emerg != "none" || Alarms[a.Code] != ""
}

func parseHeard(body []byte) ([]heard, error) {
	var d struct{ AC []heard }
	if err := readJSON(body, &d); err != nil {
		return nil, err
	}
	return d.AC, nil
}

type craft struct {
	Hex   string   `json:"hex"`
	Call  string   `json:"call"`
	Type  string   `json:"type"`
	Reg   string   `json:"reg"`
	FL    *float64 `json:"fl"` // hundreds of feet
	GS    *float64 `json:"gs"`
	Track *float64 `json:"trk"`
	VS    *float64 `json:"vs"`
	Lat   float64  `json:"lat"`
	Lon   float64  `json:"lon"`
	Age   float64  `json:"age"`
	Emerg bool     `json:"emerg,omitempty"`
	Mil   bool     `json:"mil,omitempty"`
	Code  string   `json:"sq,omitempty"`
	Org   string   `json:"org,omitempty"`
	Dst   string   `json:"dst,omitempty"`
}

// Sky is the aircraft in one part of the sky.
type Sky struct {
	T     int64                    `json:"t"`
	AC    []craft                  `json:"ac"`
	Ports map[string]*aero.Airport `json:"ports"`
}

func skyOf(list []heard, t int64) *Sky {
	out := &Sky{T: t, AC: []craft{}, Ports: map[string]*aero.Airport{}}
	for _, a := range list {
		alt, ground := a.height()
		if a.Lat == nil || a.Lon == nil || ground || !flies(alt, scaled(a.GS, 0.5144)) {
			continue
		}
		c := craft{Hex: a.Hex, Call: strings.TrimSpace(a.Flight), Type: a.Type, Reg: a.Reg, FL: scaled(alt, 0.01), GS: a.GS, Track: a.Track, VS: a.climb(), Lat: *a.Lat, Lon: *a.Lon, Age: round(a.Seen, 1), Emerg: a.alarmed(), Mil: a.Flags&1 == 1}
		if a.alarmed() {
			c.Code = a.Code
		}
		if a.Track != nil {
			c.Org, c.Dst = leg(out.Ports, c.Call, c.Lat, c.Lon, *a.Track)
		}
		out.AC = append(out.AC, c)
	}
	return out
}

// Near returns live aircraft around a point, at most 250 nautical miles away.
func Near(ctx context.Context, env *Env, lat, lon float64, miles int) (*Sky, error) {
	if !validPoint(lat, lon) {
		return nil, errors.New("no such place")
	}
	r, err := env.HTTP.Get(ctx, egress.Req{URL: fmt.Sprintf("%sv3/lat/%.3f/lon/%.3f/dist/%d", adsbfi, lat, lon, max(5, min(miles, 250))), Fresh: true, Timeout: 15 * time.Second})
	if err != nil {
		return nil, err
	}
	l, err := parseHeard(r.Body)
	if err != nil {
		return nil, err
	}
	return skyOf(l, env.Now().Unix()), nil
}

// Traffic returns live aircraft within 250 nautical miles of a city.
func Traffic(ctx context.Context, env *Env, c geo.City) ([]byte, error) {
	s, err := Near(ctx, env, c.Lat, c.Lon, 250)
	if err != nil {
		return nil, err
	}
	return json.Marshal(s)
}

// ---------------------------------------------------------------- one aircraft

// Plane is all that is known about one aircraft right now.
type Plane struct {
	T       int64           `json:"t"`
	Hex     string          `json:"hex"`
	Heard   bool            `json:"heard"` // whether a receiver of adsb.fi hears it now
	Call    string          `json:"call"`
	Type    string          `json:"type"`
	About   string          `json:"about"`
	Reg     string          `json:"reg"`
	Year    string          `json:"year,omitempty"`
	Ground  bool            `json:"ground,omitempty"`
	Feet    *float64        `json:"ft"`
	Set     *float64        `json:"set,omitempty"` // the height the autopilot is told to hold
	GS      *float64        `json:"gs"`
	Mach    *float64        `json:"mach,omitempty"`
	Track   *float64        `json:"trk"`
	VS      *float64        `json:"vs"`
	Wind    *float64        `json:"wind,omitempty"` // knots, as the aircraft works it out
	From    *float64        `json:"dir,omitempty"`
	Out     *float64        `json:"out,omitempty"` // °C outside
	Lat     *float64        `json:"lat"`
	Lon     *float64        `json:"lon"`
	Age     float64         `json:"age"`
	Code    string          `json:"sq,omitempty"`
	Alarm   string          `json:"alarm,omitempty"`
	Mil     bool            `json:"mil,omitempty"`
	Airline *aero.Airline   `json:"airline,omitempty"`
	Route   []*aero.Airport `json:"route"` // every stop of the flight, by the table of known routes
	Org     string          `json:"org,omitempty"`
	Dst     string          `json:"dst,omitempty"`
	Rough   bool            `json:"rough,omitempty"` // speed and direction are worked out from the way flown
}

func planeOf(a heard, t int64) *Plane {
	ft, ground := a.height()
	p := &Plane{T: t, Hex: a.Hex, Heard: true, Call: strings.TrimSpace(a.Flight), Type: a.Type, About: plain(a.About, 60), Reg: a.Reg, Year: a.Year, Ground: ground, Feet: ft, Set: a.Set, GS: a.GS, Mach: a.Mach, Track: a.Track, VS: a.climb(),
		Wind: a.Wind, From: a.WindFrom, Out: a.Out, Lat: a.Lat, Lon: a.Lon, Age: a.Seen, Code: a.Code, Alarm: Alarms[a.Code], Mil: a.Flags&1 == 1}
	if p.Lat == nil && a.Last != nil {
		p.Lat, p.Lon = &a.Last.Lat, &a.Last.Lon
	}
	p.known()
	return p
}

// known adds what the call sign tells.
func (p *Plane) known() {
	t := aero.Get()
	p.Airline, p.Route = t.Airline(p.Call), t.Route(p.Call)
	if p.Route == nil {
		p.Route = []*aero.Airport{}
	}
	if p.Lat != nil && p.Lon != nil && p.Track != nil {
		if a, b := t.Leg(p.Call, *p.Lat, *p.Lon, *p.Track); a != nil && b != nil {
			p.Org, p.Dst = a.ICAO, b.ICAO
		}
	}
}

// at is when it was heard.
func (p *Plane) at() int64 { return p.T - int64(p.Age) }

// memory keeps what was last heard of the aircraft that people follow, by one
// network or the other. In much of the world a receiver hears one only now and
// then, and not every message tells everything.
type memory struct {
	sync.Mutex
	last  map[string]*Plane
	whole map[string]*Plane // with speed and direction
}

var followed = memory{last: map[string]*Plane{}, whole: map[string]*Plane{}}

// add takes what was heard now, or nothing, and returns what is known.
func (m *memory) add(hex string, p *Plane, now int64) *Plane {
	m.Lock()
	defer m.Unlock()
	for _, l := range []map[string]*Plane{m.last, m.whole} {
		maps.DeleteFunc(l, func(_ string, o *Plane) bool { return now-o.at() > 6*3600 }) // an ocean can take that long
	}
	if p == nil {
		old := m.last[hex]
		if old == nil {
			return &Plane{T: now, Hex: hex, Route: []*aero.Airport{}}
		}
		o := *old
		o.Heard, o.T, o.Age = false, now, float64(now-old.at())
		return &o
	}
	if p.GS != nil && p.Track != nil {
		m.whole[hex] = p
	} else if w := m.whole[hex]; w != nil && !p.Ground && p.at()-w.at() < 180 { // these change slowly
		p.GS, p.Track, p.Call = cmp.Or(p.GS, w.GS), cmp.Or(p.Track, w.Track), cmp.Or(p.Call, w.Call)
		p.known()
	}
	m.last[hex] = p
	return p
}

// trace adds the end of the way flown, if that is news.
func (m *memory) trace(w *Path, now int64) {
	n := len(w.Line)
	if n == 0 {
		return
	}
	b := w.Line[n-1]
	p := &Plane{T: now, Age: float64(now) - b[0], Hex: w.Hex, Call: w.Call, Ground: b[4] == 1, Lat: &b[1], Lon: &b[2], Rough: true}
	if !p.Ground {
		feet := math.Round(b[3]/0.3048/100) * 100
		p.Feet = &feet
	}
	for i := n - 2; i >= 0 && b[0]-w.Line[i][0] <= 900; i-- {
		if a := w.Line[i]; b[0]-a[0] >= 60 {
			if km := geo.Km(a[1], a[2], b[1], b[2]); km > 1 {
				knots, to := km*1000/(b[0]-a[0])/0.514444, geo.Bearing(a[1], a[2], b[1], b[2])
				p.GS, p.Track = &knots, &to
			}
			break
		}
	}
	m.Lock()
	defer m.Unlock()
	if old := m.last[w.Hex]; old != nil {
		if old.at() >= p.at() {
			return
		}
		p.Call, p.Type, p.About, p.Reg, p.Year, p.Mil = cmp.Or(p.Call, old.Call), old.Type, old.About, old.Reg, old.Year, old.Mil
	}
	p.known()
	m.last[w.Hex] = p
}

var hexShape = regexp.MustCompile(`^[0-9a-f]{6}$`)

// FetchPlane asks where one aircraft is at this second. If nobody hears it now,
// the answer is what was heard last.
func FetchPlane(ctx context.Context, env *Env, hex string) (*Plane, error) {
	if !hexShape.MatchString(hex) {
		return nil, errors.New("no such aircraft")
	}
	r, err := env.HTTP.Get(ctx, egress.Req{URL: adsbfi + "v2/hex/" + hex, Fresh: true, Timeout: 12 * time.Second})
	if err != nil {
		return nil, err
	}
	l, err := parseHeard(r.Body)
	if err != nil {
		return nil, err
	}
	now := env.Now().Unix()
	if len(l) == 0 {
		return followed.add(hex, nil, now), nil
	}
	return followed.add(hex, planeOf(l[0], now), now), nil
}

// Path is the way an aircraft has flown since it took off.
type Path struct {
	Hex  string       `json:"hex"`
	Call string       `json:"call"`
	Line [][5]float64 `json:"line"` // time, latitude, longitude, metres, 1 on the ground
}

func parsePath(body []byte) (*Path, error) {
	var d struct {
		ICAO24, Callsign string
		Path             [][]any
	}
	if err := readJSON(body, &d); err != nil {
		return nil, err
	}
	out := &Path{Hex: d.ICAO24, Call: strings.TrimSpace(d.Callsign), Line: [][5]float64{}}
	for _, p := range d.Path {
		if len(p) < 6 {
			continue
		}
		t, ok1 := p[0].(float64)
		lat, ok2 := p[1].(float64)
		lon, ok3 := p[2].(float64)
		alt, ground := sent(p[3]), 0.0
		if g, _ := p[5].(bool); g {
			ground = 1
		}
		if ok1 && ok2 && ok3 && alt != nil {
			out.Line = append(out.Line, [5]float64{t, lat, lon, *alt, ground})
		}
	}
	out.Line = steady(out.Line)
	return out, nil
}

// steady leaves out heights that no aircraft could have reached since the
// report before. A single wrong one would draw a fall of five kilometres.
func steady(l [][5]float64) [][5]float64 {
	rate := func(a, b [5]float64) float64 { return math.Abs(b[3]-a[3]) / math.Max(1, b[0]-a[0]) }
	const most = 60 // metres a second, more than twice the fastest descent of an airliner
	out := make([][5]float64, 0, len(l))
	for i, p := range l {
		if n := len(out); n > 0 && i+1 < len(l) {
			a, b := out[n-1], l[i+1]
			if math.Abs(p[3]-a[3]) > 900 && math.Abs(p[3]-b[3]) > 900 && (rate(a, p) > most || rate(p, b) > most) && rate(a, b) < most {
				continue
			}
		}
		out = append(out, p)
	}
	return out
}

// FetchPath asks OpenSky for the way flown so far. It keeps a second purse of
// 400 credits a day for this, and one answer costs 4.
func FetchPath(ctx context.Context, env *Env, hex string) (*Path, error) {
	if !hexShape.MatchString(hex) {
		return nil, errors.New("no such aircraft")
	}
	r, err := env.HTTP.Get(ctx, egress.Req{URL: "https://opensky-network.org/api/tracks/all?icao24=" + hex + "&time=0", Purse: "paths flown", Cost: 4, Fresh: true, Timeout: 15 * time.Second})
	if err != nil {
		return nil, err
	}
	w, err := parsePath(r.Body)
	if err == nil {
		w.Hex = hex
		followed.trace(w, env.Now().Unix())
	}
	return w, err
}

// Flight is what a flight number leads to.
type Flight struct {
	Call    string          `json:"call"`
	Airline *aero.Airline   `json:"airline,omitempty"`
	Route   []*aero.Airport `json:"route"`
	Plane   *Plane          `json:"plane,omitempty"` // when it is in the air and heard
}

var flightShape = regexp.MustCompile(`^[A-Z0-9]{3,8}$`)

// FindFlight looks for a flight by what is printed on the ticket or by its
// call sign.
func FindFlight(ctx context.Context, env *Env, number string) ([]Flight, error) {
	t, out := aero.Get(), []Flight{}
	for _, call := range t.CallsFor(number) {
		f := Flight{Call: call, Airline: t.Airline(call), Route: t.Route(call)}
		if !flightShape.MatchString(call) || f.Airline == nil && f.Route == nil || len(out) == 3 {
			continue
		}
		if f.Route == nil {
			f.Route = []*aero.Airport{}
		}
		if len(out) < 2 {
			r, err := env.HTTP.Get(ctx, egress.Req{URL: adsbfi + "v2/callsign/" + call, Fresh: true, Timeout: 12 * time.Second})
			if err == nil {
				if l, err := parseHeard(r.Body); err == nil && len(l) > 0 {
					f.Plane = planeOf(l[0], env.Now().Unix())
				}
			}
		}
		out = append(out, f)
	}
	return out, nil
}

// ---------------------------------------------------------------- aircraft that stand out

// fetchAlarms looks for the three codes that ask for attention.
func fetchAlarms(ctx context.Context, env *Env) (*Result, error) {
	var all []heard
	for _, code := range []string{"7700", "7600", "7500"} {
		r, err := env.HTTP.Get(ctx, egress.Req{URL: adsbfi + "v2/sqk/" + code, Fresh: true, Timeout: 15 * time.Second})
		if err != nil {
			return nil, err
		}
		l, err := parseHeard(r.Body)
		if err != nil {
			return nil, err
		}
		all = append(all, l...)
	}
	return standOut("alarms", all, env, func(a heard) bool { return Alarms[a.Code] != "" })
}

func standOut(name string, all []heard, env *Env, fits func(heard) bool) (*Result, error) {
	l := slices.DeleteFunc(all, func(a heard) bool { return !fits(a) || a.Seen > 180 })
	s := skyOf(l, env.Now().Unix())
	r, err := jsonBlob(name, s, s.T, len(s.AC))
	if err == nil {
		b := r.Blobs[name]
		b.Brief = true
		r.Blobs[name] = b
	}
	return r, err
}

func parseMilitary(body []byte, env *Env) (*Result, error) {
	l, err := parseHeard(body)
	if err != nil {
		return nil, err
	}
	return standOut("military", l, env, func(a heard) bool { return a.Flags&1 == 1 && a.Type != "TWR" })
}

// ---------------------------------------------------------------- boards of airports

// Slot is one line on an airport's board.
type Slot struct {
	T     int64    `json:"t"`           // by the timetable
	Now   int64    `json:"e,omitempty"` // expected, or when it happened
	No    []string `json:"no"`          // flight numbers; several airlines may sell one flight
	Call  string   `json:"call"`        // its likely call sign, to find it in the air
	Line  string   `json:"line"`
	Place []string `json:"place"` // airports by three letters
	City  string   `json:"city"`
	State string   `json:"state"` // due, expected, late, boarding, left, landed, arrived or cancelled
	Gate  string   `json:"gate,omitempty"`
	Hall  string   `json:"hall,omitempty"`
	Belt  string   `json:"belt,omitempty"`
	Type  string   `json:"type,omitempty"`
}

// Board is what an airport itself says about its flights.
type Board struct {
	Code string `json:"code"`
	Org  string `json:"org"`
	Home string `json:"home"`
	T    int64  `json:"t"`
	In   []Slot `json:"in"`
	Out  []Slot `json:"out"`
}

// norwegian are the larger airports that Avinor runs or reports on.
var norwegian = strings.Fields("OSL BGO TRD SVG TOS BOO AES KRS HAU EVE ALF KKN LYR MOL TRF BDU")

// BoardAirports lists the airports that publish their board freely.
func BoardAirports() []string { return append([]string{"HKG", "TPE"}, norwegian...) }

func cityOf(code string) string {
	if a := aero.Get().Airport(code); a != nil {
		return cmp.Or(a.City, a.Name)
	}
	return code
}

// ticket turns a flight number into a likely call sign and the airline's name.
func ticket(number string) (call, line string) {
	t := aero.Get()
	for _, c := range t.CallsFor(number) {
		if a := t.Airline(c); a != nil {
			return c, a.Name
		}
	}
	return "", ""
}

var hkStatus = regexp.MustCompile(`^([A-Za-z ]+?)\s*(\d\d:\d\d)?\s*(?:\((\d\d/\d\d/\d{4})\))?$`)

func parseHongKongBoard(body []byte) ([]Slot, error) {
	var d []struct {
		Date string
		List []struct {
			Time        string
			Flight      []struct{ No, Airline string }
			Status      string
			Origin      []string
			Destination []string
			Baggage     string
			Terminal    string
			Gate        string
		}
	}
	if err := readJSON(body, &d); err != nil {
		return nil, err
	}
	at := func(day, clock string) int64 {
		for _, f := range []string{"2006-01-02 15:04", "02/01/2006 15:04"} {
			if t, err := time.ParseInLocation(f, day+" "+clock, hongkong); err == nil {
				return t.Unix()
			}
		}
		return 0
	}
	out := []Slot{}
	for _, day := range d {
		for _, r := range day.List {
			s := Slot{T: at(day.Date, r.Time), Place: append(append([]string{}, r.Origin...), r.Destination...), State: "due", Gate: r.Gate, Hall: r.Terminal, Belt: r.Baggage}
			if s.T == 0 || len(r.Flight) == 0 || len(s.Place) == 0 {
				continue
			}
			for _, f := range r.Flight {
				s.No = append(s.No, f.No)
			}
			s.Call = r.Flight[0].Airline + strings.TrimLeft(strings.TrimSpace(strings.TrimLeft(r.Flight[0].No, "ABCDEFGHIJKLMNOPQRSTUVWXYZ")), "0")
			if _, number, ok := strings.Cut(r.Flight[0].No, " "); ok { // some airlines have a digit in their two letters
				s.Call = r.Flight[0].Airline + strings.TrimLeft(number, "0")
			}
			if a := aero.Get().Airline(s.Call); a != nil {
				s.Line = a.Name
			}
			s.City = cityOf(s.Place[len(s.Place)-1])
			if len(r.Origin) > 0 {
				s.City = cityOf(r.Origin[0])
			}
			m := hkStatus.FindStringSubmatch(strings.TrimSpace(r.Status))
			if m != nil {
				s.Now = at(cmp.Or(m[3], day.Date), m[2])
				switch what := strings.ToLower(m[1]); {
				case strings.HasPrefix(what, "at gate"):
					s.State = "arrived"
				case strings.HasPrefix(what, "landed"):
					s.State = "landed"
				case strings.HasPrefix(what, "dep"):
					s.State = "left"
				case strings.HasPrefix(what, "est"):
					s.State = "expected"
				case strings.HasPrefix(what, "cancel"):
					s.State = "cancelled"
				case strings.HasPrefix(what, "delay"):
					s.State = "late"
				case strings.HasPrefix(what, "board"), strings.HasPrefix(what, "final"), strings.HasPrefix(what, "gate"):
					s.State = "boarding"
				}
			}
			out = append(out, s)
		}
	}
	return out, nil
}

func parseAvinor(body []byte) (in, out []Slot, err error) {
	var a struct {
		Flights []struct {
			Airline  string `xml:"airline"`
			No       string `xml:"flight_id"`
			Planned  string `xml:"schedule_time"`
			Way      string `xml:"arr_dep"`
			Airport  string `xml:"airport"`
			Gate     string `xml:"gate"`
			Belt     string `xml:"belt"`
			Delayed  string `xml:"delayed"`
			Happened struct {
				Code string `xml:"code,attr"`
				Time string `xml:"time,attr"`
			} `xml:"status"`
		} `xml:"flights>flight"`
	}
	d := xml.NewDecoder(bytes.NewReader(body))
	d.CharsetReader = latin1
	if err := d.Decode(&a); err != nil {
		return nil, nil, fmt.Errorf("unexpected format: %w", err)
	}
	for _, r := range a.Flights {
		s := Slot{T: unix(r.Planned), Now: unix(r.Happened.Time), No: []string{r.No}, Place: []string{r.Airport}, City: cityOf(r.Airport), State: "due", Gate: r.Gate, Belt: r.Belt}
		s.Call, s.Line = ticket(r.No)
		switch r.Happened.Code {
		case "A":
			s.State = "landed"
		case "D":
			s.State = "left"
		case "E":
			s.State = "expected"
		case "C":
			s.State = "cancelled"
		default:
			if r.Delayed == "Y" {
				s.State = "late"
			}
		}
		if s.T == 0 {
			continue
		}
		if r.Way == "A" {
			in = append(in, s)
		} else {
			out = append(out, s)
		}
	}
	return in, out, nil
}

// latin drops everything that is not plain ASCII from a Big5 text, in which
// some letters are two bytes long and the second may look like a letter.
func latin(b []byte) string {
	out := []byte{}
	for i := 0; i < len(b); i++ {
		if b[i] >= 0x81 {
			i++
		} else if b[i] >= ' ' {
			out = append(out, b[i])
		}
	}
	return strings.TrimSpace(string(out))
}

func parseTaoyuan(body []byte, now int64) (in, out []Slot) {
	seen := map[string]int{} // flights that several airlines sell are listed once for each
	for line := range bytes.Lines(body) {
		raw := bytes.Split(line, []byte(","))
		if len(raw) < 14 {
			continue
		}
		f := make([]string, len(raw))
		for i, x := range raw {
			f[i] = latin(x)
		}
		at := func(day, clock string) int64 {
			t, err := time.ParseInLocation("2006/01/02 15:04:05", day+" "+clock, hongkong) // Taipei keeps the same time
			if err != nil {
				return 0
			}
			return t.Unix()
		}
		s := Slot{T: at(f[6], f[7]), Now: at(f[8], f[9]), No: []string{f[2] + " " + f[4]}, Place: []string{f[10]}, City: cmp.Or(f[11], cityOf(f[10])), State: "due", Gate: f[5], Hall: "T" + f[0]}
		if s.T < now-3*3600 || s.T > now+14*3600 {
			continue
		}
		if len(f) > 14 {
			s.Type = f[14]
		}
		if len(f) > 18 {
			s.Belt = strings.TrimLeft(f[18], "0")
		}
		switch what := strings.ToUpper(f[13]); {
		case strings.Contains(what, "ARRIVED"):
			s.State = "arrived"
		case strings.Contains(what, "DEPARTED"):
			s.State = "left"
		case strings.Contains(what, "CANCEL"):
			s.State = "cancelled"
		case strings.Contains(what, "BOARD"), strings.Contains(what, "CALL"), strings.Contains(what, "CLOSED"):
			s.State = "boarding"
		case strings.Contains(what, "CHANGE"), strings.Contains(what, "DELAY"):
			s.State = "late"
		case s.Now != s.T && s.Now > 0:
			s.State = "expected"
		}
		s.Call, s.Line = ticket(f[2] + f[4])
		list := &out
		if f[1] == "A" {
			list = &in
		}
		key := fmt.Sprintf("%s|%d|%s|%s", f[1], s.T, f[10], f[5])
		if i, twice := seen[key]; twice && f[5] != "" {
			(*list)[i].No = append((*list)[i].No, s.No...)
			continue
		}
		seen[key] = len(*list)
		*list = append(*list, s)
	}
	return in, out
}

// FetchBoard gets the arrivals and departures that an airport publishes.
func FetchBoard(ctx context.Context, env *Env, code string) (*Board, error) {
	b := &Board{Code: code, T: env.Now().Unix()}
	get := func(url string) ([]byte, error) {
		r, err := env.HTTP.Get(ctx, egress.Req{URL: url, Fresh: true, Timeout: 25 * time.Second})
		if err != nil {
			return nil, err
		}
		return r.Body, nil
	}
	switch {
	case code == "HKG":
		b.Org, b.Home = "Hong Kong International Airport", "https://www.hongkongairport.com/"
		for _, way := range []string{"true", "false"} {
			body, err := get("https://www.hongkongairport.com/flightinfo-rest/rest/flights?span=1&lang=en&cargo=false&arrival=" + way + "&date=" + env.Now().In(hongkong).Format(time.DateOnly))
			if err != nil {
				return nil, err
			}
			l, err := parseHongKongBoard(body)
			if err != nil {
				return nil, err
			}
			if way == "true" {
				b.In = l
			} else {
				b.Out = l
			}
		}
	case code == "TPE":
		b.Org, b.Home = "Taoyuan International Airport", "https://www.taoyuan-airport.com/"
		body, err := get("https://www.taoyuan-airport.com/uploads/flightx/a_flight_v4.txt")
		if err != nil {
			return nil, err
		}
		b.In, b.Out = parseTaoyuan(body, b.T)
	case slices.Contains(norwegian, code):
		b.Org, b.Home = "Avinor", "https://avinor.no/"
		body, err := get("https://asrv.avinor.no/XmlFeed/v1.0?TimeFrom=2&TimeTo=12&airport=" + code)
		if err != nil {
			return nil, err
		}
		if b.In, b.Out, err = parseAvinor(body); err != nil {
			return nil, err
		}
	default:
		return nil, errors.New("this airport does not publish its board freely")
	}
	for _, l := range []*[]Slot{&b.In, &b.Out} {
		*l = slices.DeleteFunc(*l, func(s Slot) bool { // what is over and done leaves the board
			last := max(s.T, s.Now)
			return last < b.T-2*3600 || s.T > b.T+14*3600
		})
		slices.SortStableFunc(*l, func(x, y Slot) int { return cmp.Compare(x.T, y.T) })
		if *l == nil {
			*l = []Slot{}
		}
	}
	return b, nil
}

func flightFeeds() []Source {
	const fi = "adsb.fi"
	const home, terms = "https://adsb.fi/", "Personal, non-commercial; credit adsb.fi"
	return []Source{
		{ID: "opensky", Name: "Aircraft in flight", Org: "OpenSky Network", Class: "academic", Home: "https://opensky-network.org/", Terms: "Research and non-commercial", Every: 16 * time.Minute, Demand: true, Rev: 2, Fetch: fetchOpenSky},
		{ID: "routes", Name: "Which flight goes where", Org: "Virtual Radar Server community", Class: "open", Home: "https://github.com/vradarserver/standing-data", Terms: "CC0", Every: 2 * days, Own: true, Fetch: fetchRoutes},
		{ID: "alarms", Name: "Aircraft with an alarm code", Org: fi, Class: "open", Home: home, Terms: terms, Every: 3 * time.Minute, Demand: true, Fetch: fetchAlarms},
		{ID: "military", Name: "Military aircraft that show themselves", Org: fi, Class: "open", Home: home, Terms: terms, Every: 5 * time.Minute, Demand: true, Fetch: simple(adsbfi+"v2/mil", parseMilitary)},
	}
}
