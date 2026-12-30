package sources

import (
	"bytes"
	"cmp"
	"context"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/coder/websocket"

	"gios/internal/egress"
)

// ---------------------------------------------------------------- ships, live

// flags are the countries behind the first three digits of a ship's radio
// number, as the International Telecommunication Union gave them out.
var flags = func() map[int]string {
	out := map[int]string{}
	for f := range strings.FieldsSeq(`
ALB201 AND202 AUT203 PRT204 BEL205 BLR206 BGR207 VAT208 CYP209-210 DEU211 CYP212 GEO213 MDA214 MLT215 ARM216 DEU218 DNK219-220 ESP224-225 FRA226-228 MLT229 FIN230
FRO231 GBR232-235 GIB236 GRC237 HRV238 GRC239-241 MAR242 HUN243 NLD244-246 ITA247 MLT248-249 IRL250 ISL251 LIE252 LUX253 MCO254 PRT255 MLT256 NOR257-259 POL261
MNE262 PRT263 ROU264 SWE265-266 SVK267 SMR268 CHE269 CZE270 TUR271 UKR272 RUS273 MKD274 LVA275 EST276 LTU277 SVN278 SRB279
AIA301 USA303 ATG304-305 CUW306 ABW307 BHS308-309 BMU310 BHS311 BLZ312 BRB314 CAN316 CYM319 CRI321 CUB323 DMA325 DOM327 GLP329 GRD330 GRL331 GTM332 HND334 HTI336
USA338 JAM339 KNA341 LCA343 MEX345 MTQ347 MSR348 NIC350 PAN351-357 PRI358 SLV359 SPM361 TTO362 TCA364 USA366-369 PAN370-374 VCT375-377 VGB378 VIR379
AFG401 SAU403 BGD405 BHR408 BTN410 CHN412-414 TWN416 LKA417 IND419 IRN422 AZE423 IRQ425 ISR428 JPN431-432 TKM434 KAZ436 UZB437 JOR438 KOR440-441 PSE443 PRK445 KWT447
LBN450 KGZ451 MAC453 MDV455 MNG457 NPL459 OMN461 PAK463 QAT466 SYR468 ARE470-471 TJK472 YEM473 YEM475 HKG477 BIH478
ATF501 AUS503 MMR506 BRN508 FSM510 PLW511 NZL512 KHM514-515 CXR516 COK518 FJI520 CCK523 IDN525 KIR529 LAO531 MYS533 MNP536 MHL538 NCL540 NIU542 NRU544 PYF546 PHL548
TLS550 PNG553 PCN555 SLB557 ASM559 WSM561 SGP563-566 THA567 TON570 TUV572 VNM574 VUT576-577 WLF578
ZAF601 AGO603 DZA605 ATF607 SHN608 BDI609 BEN610 BWA611 CAF612 CMR613 COG615 COM616 CPV617 ATF618 CIV619 COM620 DJI621 EGY622 ETH624 ERI625 GAB626 GHA627 GMB629 GNB630
GNQ631 GIN632 BFA633 KEN634 ATF635 LBR636-637 SSD638 LBY642 LSO644 MUS645 MDG647 MLI649 MOZ650 MRT654 MWI655 NER656 NGA657 NAM659 REU660 RWA661 SDN662 SEN663 SYC664
SHN665 SOM666 SLE667 STP668 SWZ669 TCD670 TGO671 TUN672 TZA674 UGA675 COD676 TZA677 ZMB678 ZWE679
ARG701 BRA710 BOL720 CHL725 COL730 ECU735 FLK740 GUF745 GUY750 PRY755 PER760 SUR765 URY770 VEN775`) {
		from, to, ok := strings.Cut(f[3:], "-")
		a, _ := strconv.Atoi(from)
		b := a
		if ok {
			b, _ = strconv.Atoi(to)
		}
		for ; a <= b; a++ {
			out[a] = f[:3]
		}
	}
	return out
}()

// Flag is the country a ship is registered in, or nothing for numbers that no
// ship carries, such as those of buoys and coast stations.
func Flag(mmsi int64) string {
	if mmsi < 200000000 || mmsi > 799999999 {
		return ""
	}
	return flags[int(mmsi/1000000)]
}

type ship struct {
	id                     int64
	name, call, dest, eta  string
	kind, nav, from        int
	imo                    int64
	lat, lon               float64
	speed, course, heading float64 // knots and degrees
	length, width, draught float64
	at                     int64
}

// Who the positions come from.
var watchers = []string{"Fintraffic", "Norwegian Coastal Administration", "aisstream.io"}

// sea is every ship heard of lately, whoever heard it.
type sea struct {
	mu    sync.Mutex
	ships map[int64]*ship
	names int64 // when Finland's list of names was read
	told  int64
	reg   *register // the ports of the world by code and name
	asked int64     // when it was looked for in the store
}

func newSea() *sea { return &sea{ships: map[int64]*ship{}} }

// private craft are left out: where a family sails is nobody's business.
func private(kind int) bool { return kind == 36 || kind == 37 }

// see notes where a ship is, unless something newer is known.
func (s *sea) see(id int64, at int64, from int, f func(*ship)) bool {
	if Flag(id) == "" {
		return false
	}
	x := s.ships[id]
	if x == nil {
		x = &ship{id: id, heading: 511, nav: 15}
		s.ships[id] = x
	}
	if at < x.at {
		return false
	}
	x.at, x.from = at, from
	f(x)
	return true
}

// Ships is a snapshot in columns, like Fleet.
type Ships struct {
	T       int64     `json:"t"`
	Src     []string  `json:"src"`
	ID      []int64   `json:"id"`
	Name    []string  `json:"name"`
	Call    []string  `json:"call"`
	IMO     []int64   `json:"imo"`
	Flag    []string  `json:"flag"`
	Kind    []int     `json:"kind"` // the code of the Automatic Identification System
	Lat     []float64 `json:"lat"`
	Lon     []float64 `json:"lon"`
	Speed   []float64 `json:"spd"` // knots
	Course  []float64 `json:"trk"`
	Heading []float64 `json:"hdg"` // 511 when not told
	Nav     []int     `json:"nav"`
	Dest    []string  `json:"dest"` // as the crew typed it
	ETA     []string  `json:"eta"`
	Length  []float64 `json:"len"`
	Width   []float64 `json:"wid"`
	Draught []float64 `json:"dr"`
	Age     []int64   `json:"age"`
	From    []int     `json:"from"`
	To      []int     `json:"to"`    // the row of Goals, or -1 where nobody can tell
	Goals   []Goal    `json:"goals"` // the places that all those goals mean
}

const mostShips = 25000

// result makes a picture of the sea. The caller holds the lock.
func (s *sea) result(env *Env, n int, note string) (*Result, error) {
	now := env.Now().Unix()
	list := make([]*ship, 0, len(s.ships))
	for id, x := range s.ships {
		if now-x.at > 3600 {
			delete(s.ships, id)
		} else if !private(x.kind) && validPoint(x.lat, x.lon) {
			list = append(list, x)
		}
	}
	if len(list) > mostShips {
		slices.SortFunc(list, func(a, b *ship) int { return cmp.Compare(b.at, a.at) })
		list = list[:mostShips]
	}
	slices.SortFunc(list, func(a, b *ship) int { return cmp.Compare(a.id, b.id) })
	o := Ships{T: now, Src: watchers, ID: []int64{}, Goals: []Goal{}}
	s.learn(env)
	rows := map[*haven]int{}
	for _, x := range list {
		to := -1
		if h := s.reg.goal(x); h != nil {
			row, ok := rows[h]
			if !ok {
				row = len(o.Goals)
				rows[h], o.Goals = row, append(o.Goals, h.goal(env))
			}
			to = row
		}
		o.To = append(o.To, to)
		o.ID, o.Name, o.Call, o.IMO = append(o.ID, x.id), append(o.Name, x.name), append(o.Call, x.call), append(o.IMO, x.imo)
		o.Flag, o.Kind = append(o.Flag, Flag(x.id)), append(o.Kind, x.kind)
		o.Lat, o.Lon = append(o.Lat, round(x.lat, 4)), append(o.Lon, round(x.lon, 4))
		o.Speed, o.Course, o.Heading = append(o.Speed, round(x.speed, 1)), append(o.Course, math.Round(x.course)), append(o.Heading, x.heading)
		o.Nav, o.Dest, o.ETA = append(o.Nav, x.nav), append(o.Dest, x.dest), append(o.ETA, x.eta)
		o.Length, o.Width, o.Draught = append(o.Length, x.length), append(o.Width, x.width), append(o.Draught, x.draught)
		o.Age, o.From = append(o.Age, max(0, now-x.at)), append(o.From, x.from)
	}
	r, err := jsonBlob("ships", o, now, n)
	if err != nil {
		return nil, err
	}
	b := r.Blobs["ships"]
	b.Brief = true
	r.Blobs["ships"], r.Note = b, note
	return r, nil
}

// typed tidies what a crew has typed into a transponder: capitals, padded
// with @ signs or spaces.
func typed(s string) string {
	s, _, _ = strings.Cut(s, "@")
	return plain(s, 40)
}

// known drops the values that stand for "not known".
func known(v, unknown float64) float64 {
	if v >= unknown || v < 0 || math.IsNaN(v) {
		return 0
	}
	return v
}

// arrival unpacks the four small numbers a transponder sends as a time.
func arrival(v int64) string {
	month, day, hour, minute := v>>16&15, v>>11&31, v>>6&31, v&63
	if month < 1 || month > 12 || day < 1 || hour > 23 || minute > 59 {
		return ""
	}
	return fmt.Sprintf("%02d-%02d %02d:%02d", month, day, hour, minute)
}

func (s *sea) parseFinland(body []byte) (int, error) {
	var d struct {
		Features []struct {
			Geometry   struct{ Coordinates []float64 }
			Properties struct {
				MMSI    int64
				Sog     float64
				Cog     float64
				NavStat int
				Heading float64
				At      int64 `json:"timestampExternal"`
			}
		}
	}
	if err := readJSON(body, &d); err != nil {
		return 0, err
	}
	n := 0
	for _, f := range d.Features {
		p := f.Properties
		if len(f.Geometry.Coordinates) < 2 {
			continue
		}
		if s.see(p.MMSI, p.At/1000, 0, func(x *ship) {
			x.lon, x.lat = f.Geometry.Coordinates[0], f.Geometry.Coordinates[1]
			x.speed, x.course, x.heading, x.nav = known(p.Sog, 102.3), known(p.Cog, 360), p.Heading, p.NavStat
		}) {
			n++
		}
	}
	return n, nil
}

func (s *sea) parseFinnishNames(body []byte) error {
	var d []struct {
		MMSI, IMO, ETA              int64
		Name, CallSign, Destination string
		Draught                     float64
		ShipType                    int
		A                           float64 `json:"referencePointA"`
		B                           float64 `json:"referencePointB"`
		C                           float64 `json:"referencePointC"`
		D                           float64 `json:"referencePointD"`
	}
	if err := readJSON(body, &d); err != nil {
		return err
	}
	for _, r := range d {
		if x := s.ships[r.MMSI]; x != nil {
			x.name, x.call, x.dest, x.eta, x.imo, x.kind = typed(r.Name), typed(r.CallSign), typed(r.Destination), arrival(r.ETA), r.IMO, r.ShipType
			x.draught, x.length, x.width = r.Draught/10, r.A+r.B, r.C+r.D
		}
	}
	return nil
}

const digitraffic = "https://meri.digitraffic.fi/api/"

func (s *sea) fetchFinland(ctx context.Context, env *Env) (*Result, error) {
	r, err := env.HTTP.Get(ctx, egress.Req{URL: digitraffic + "ais/v1/locations", Fresh: true, Timeout: 30 * time.Second})
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	n, err := s.parseFinland(r.Body)
	if err != nil {
		return nil, err
	}
	// Names and destinations change rarely; the list is asked for now and then.
	if now := env.Now().Unix(); now-s.names > 1200 {
		s.mu.Unlock()
		r, err := env.HTTP.Get(ctx, egress.Req{URL: digitraffic + "ais/v1/vessels", Fresh: true, Timeout: 30 * time.Second})
		s.mu.Lock()
		if err == nil && s.parseFinnishNames(r.Body) == nil {
			s.names = now
		}
	}
	return s.result(env, n, "")
}

func (s *sea) parseNorway(body []byte) (int, error) {
	var d struct {
		Features []struct {
			Geometry   struct{ Coordinates [][]float64 }
			Properties struct {
				MMSI, IMO                int64
				COG, Speed               *float64
				Length, Breadth, Draught *float64
				Status                   *int
				Callsign, Destination    string
				Name                     string   `json:"ship_name"`
				Type                     *int     `json:"ship_type"`
				Heading                  *float64 `json:"true_heading"`
				At                       string   `json:"date_time_utc"`
			}
		}
	}
	if err := readJSON(body, &d); err != nil {
		return 0, err
	}
	val := func(p *float64, def float64) float64 {
		if p == nil {
			return def
		}
		return *p
	}
	n := 0
	for _, f := range d.Features {
		p, c := f.Properties, f.Geometry.Coordinates
		if len(c) == 0 || len(c[len(c)-1]) < 2 {
			continue
		}
		at := c[len(c)-1]
		if s.see(p.MMSI, unix(p.At), 1, func(x *ship) {
			x.lon, x.lat = at[0], at[1]
			x.speed, x.course, x.heading = known(val(p.Speed, 0), 102.3), known(val(p.COG, 0), 360), val(p.Heading, 511)
			x.name, x.call, x.dest, x.imo = typed(p.Name), typed(p.Callsign), typed(p.Destination), p.IMO
			x.length, x.width, x.draught = val(p.Length, 0), val(p.Breadth, 0), val(p.Draught, 0)
			if p.Type != nil {
				x.kind = *p.Type
			}
			if p.Status != nil {
				x.nav = *p.Status
			}
		}) {
			n++
		}
	}
	return n, nil
}

func (s *sea) fetchNorway(ctx context.Context, env *Env) (*Result, error) {
	r, err := env.HTTP.Get(ctx, egress.Req{URL: "https://kystdatahuset.kystverket.no/ws/api/ais/realtime/geojson", Fresh: true, Timeout: 45 * time.Second})
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	n, err := s.parseNorway(r.Body)
	if err != nil {
		return nil, err
	}
	return s.result(env, n, "")
}

// The third watcher is a volunteer network that covers most coasts of the
// world. It wants a key, which is free, so it stays off until there is one.

func (s *sea) streamMessage(body []byte, now int64) error {
	var m struct {
		Error       string `json:"error"`
		MessageType string
		MetaData    struct {
			MMSI     int64
			ShipName string
		}
		Message struct {
			PositionReport *struct {
				Latitude, Longitude, Sog, Cog, TrueHeading float64
				NavigationalStatus                         int
			}
			StandardClassBPositionReport *struct {
				Latitude, Longitude, Sog, Cog, TrueHeading float64
			}
			ShipStaticData *struct {
				CallSign, Destination, Name string
				ImoNumber                   int64
				MaximumStaticDraught        float64
				Type                        int
				Dimension                   struct{ A, B, C, D float64 }
				Eta                         struct{ Month, Day, Hour, Minute int64 }
			}
		}
	}
	if json.Unmarshal(body, &m) != nil {
		return nil
	}
	if m.Error != "" {
		return errors.New("aisstream.io says: " + plain(m.Error, 120))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	id := m.MetaData.MMSI
	place := func(lat, lon, sog, cog, heading float64, nav int) {
		s.see(id, now, 2, func(x *ship) {
			x.lat, x.lon, x.speed, x.course, x.heading, x.nav = lat, lon, known(sog, 102.3), known(cog, 360), heading, nav
			if x.name == "" {
				x.name = typed(m.MetaData.ShipName)
			}
		})
	}
	if p := m.Message.PositionReport; p != nil {
		place(p.Latitude, p.Longitude, p.Sog, p.Cog, p.TrueHeading, p.NavigationalStatus)
	} else if p := m.Message.StandardClassBPositionReport; p != nil {
		place(p.Latitude, p.Longitude, p.Sog, p.Cog, p.TrueHeading, 15)
	} else if d := m.Message.ShipStaticData; d != nil {
		if x := s.ships[id]; x != nil {
			x.name, x.call, x.dest, x.imo, x.kind = typed(d.Name), typed(d.CallSign), typed(d.Destination), d.ImoNumber, d.Type
			x.length, x.width, x.draught = d.Dimension.A+d.Dimension.B, d.Dimension.C+d.Dimension.D, d.MaximumStaticDraught
			x.eta = arrival(d.Eta.Month<<16 | d.Eta.Day<<11 | d.Eta.Hour<<6 | d.Eta.Minute)
		}
	}
	return nil
}

func (s *sea) stream(ctx context.Context, env *Env, deliver func(*Result), status func(bool, string)) {
	hello, _ := json.Marshal(map[string]any{"APIKey": env.Key("aisstream"), "BoundingBoxes": [][][]float64{{{-90, -180}, {90, 180}}},
		"FilterMessageTypes": []string{"PositionReport", "ShipStaticData", "StandardClassBPositionReport"}})
	listen(ctx, env, "wss://stream.aisstream.io/v0/stream", hello, status, func(ctx context.Context, _ *websocket.Conn) {
		wait := 20 * time.Second // the first picture soon, then one a minute
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
			wait = time.Minute
			s.mu.Lock()
			n := 0
			for _, x := range s.ships {
				if x.from == 2 {
					n++
				}
			}
			r, err := s.result(env, n, "")
			s.mu.Unlock()
			if err == nil {
				deliver(r)
			}
		}
	}, func(body []byte) error { return s.streamMessage(body, env.Now().Unix()) })
}

// ---------------------------------------------------------------- ships that watch the weather

// WeatherShips are the ships that sent a weather report at one hour. They do
// not say who they are.
type WeatherShips struct {
	T     int64      `json:"t"`
	Lat   []float64  `json:"lat"`
	Lon   []float64  `json:"lon"`
	Wind  []*float64 `json:"wind"` // m/s
	From  []*float64 `json:"dir"`
	Wave  []*float64 `json:"wave"` // m
	Press []*float64 `json:"hpa"`
	Air   []*float64 `json:"air"`
	Water []*float64 `json:"sea"`
}

func parseWeatherShips(body []byte, env *Env) (*Result, error) {
	hours := map[int64][][]string{}
	for line := range strings.Lines(string(body)) {
		f := strings.Fields(line)
		if len(f) < 18 || f[0] != "SHIP" {
			continue
		}
		t, err := time.Parse("2006 01 02 15", strings.Join(f[1:5], " "))
		if age := env.Now().Unix() - t.Unix(); err == nil && age > -3600 && age <= 8*3600 {
			hours[t.Unix()] = append(hours[t.Unix()], f)
		}
	}
	// Every ship reports at the main hours, and only some in between.
	best := int64(0)
	for t, l := range hours {
		if len(l) > len(hours[best]) || len(l) == len(hours[best]) && t > best {
			best = t
		}
	}
	if best == 0 {
		return nil, errors.New("no ship has reported in the last eight hours")
	}
	val := func(s string) *float64 {
		if v := num(s); !math.IsNaN(v) {
			return &v
		}
		return nil
	}
	o := WeatherShips{T: best}
	for _, f := range hours[best] {
		lat, lon := num(f[5]), num(f[6])
		if !validPoint(lat, lon) {
			continue
		}
		o.Lat, o.Lon = append(o.Lat, lat), append(o.Lon, lon)
		o.From, o.Wind, o.Wave = append(o.From, val(f[7])), append(o.Wind, val(f[8])), append(o.Wave, val(f[10]))
		o.Press, o.Air, o.Water = append(o.Press, val(f[14])), append(o.Air, val(f[15])), append(o.Water, val(f[16]))
	}
	return jsonBlob("wxships", o, best, len(o.Lat))
}

// ---------------------------------------------------------------- the IMF's watch on sea trade

const portwatch = "https://services9.arcgis.com/weJ1QsnbMYJlCHdG/arcgis/rest/services/"

// talk is one download that takes several questions. PortWatch answers so many
// a minute for all the world together and refuses the others, however few of
// them were ours. So its answers are kept until the last one is in.
type talk struct {
	env  *Env
	from time.Time
	said map[string][]byte
	get  func(ctx context.Context, link string) ([]byte, error)
}

// patient makes a download go on where it was refused.
func patient(fetch func(context.Context, *talk) (*Result, error)) func(context.Context, *Env) (*Result, error) {
	var t talk
	return func(ctx context.Context, env *Env) (*Result, error) {
		if now := env.Now(); t.said == nil || now.Sub(t.from) > 3*time.Hour {
			t = talk{env, now, map[string][]byte{}, func(ctx context.Context, link string) ([]byte, error) {
				r, err := env.HTTP.Get(ctx, egress.Req{URL: link, Fresh: true, Timeout: 40 * time.Second})
				if err != nil {
					return nil, err
				}
				return r.Body, nil
			}}
		}
		r, err := fetch(ctx, &t)
		if p := (*egress.Pause)(nil); err == nil || !errors.As(err, &p) && !egress.Unreached(err) {
			t.said = nil
		}
		return r, err
	}
}

// ask gets every row that answers a question to PortWatch, page by page.
func ask[T any](ctx context.Context, t *talk, table string, q url.Values, order string) ([]T, error) {
	q.Set("f", "json")
	q.Set("returnGeometry", "false")
	// Every GIOS asks the same on the same day. What the server may keep for
	// the next one it hardly ever refuses, and 5,000 rows at once take fewer
	// questions.
	q.Set("cacheHint", "true")
	q.Set("maxRecordCountFactor", "5")
	if order != "" { // pages only fit together in a fixed order
		q.Set("orderByFields", order)
	}
	var out []T
	for page := 0; page < 12; page++ {
		q.Set("resultOffset", strconv.Itoa(len(out)))
		link := portwatch + table + "/FeatureServer/0/query?" + q.Encode()
		body := t.said[link]
		if body == nil {
			var err error
			if body, err = t.get(ctx, link); err != nil {
				return nil, err
			}
		}
		l, more, err := rows[T](body, t.env.Now())
		if err != nil {
			return nil, err
		}
		t.said[link] = body
		out = append(out, l...)
		if !more || len(l) == 0 {
			break
		}
	}
	return out, nil
}

var inSeconds = regexp.MustCompile(`(?i)retry after (\d{1,3}) sec`)

func rows[T any](body []byte, now time.Time) (out []T, more bool, err error) {
	var d struct {
		Error *struct {
			Code    int
			Message string
			Details []string
		}
		More     bool `json:"exceededTransferLimit"`
		Features []struct{ Attributes T }
	}
	if err := readJSON(body, &d); err != nil {
		return nil, false, err
	}
	if d.Error != nil {
		text := d.Error.Message + " " + strings.Join(d.Error.Details, " ")
		if d.Error.Code == http.StatusTooManyRequests {
			wait := 60.0
			if m := inSeconds.FindStringSubmatch(text); m != nil {
				wait = max(num(m[1]), 30)
			}
			return nil, false, &egress.Pause{Host: "PortWatch", Until: now.Add(time.Duration(wait) * time.Second)}
		}
		return nil, false, errors.New("PortWatch says: " + plain(text, 120))
	}
	for _, f := range d.Features {
		out = append(out, f.Attributes)
	}
	return out, d.More, nil
}

// sums asks for totals or averages per group instead of single rows.
func sums(where, by string, of map[string]string) url.Values {
	type stat struct {
		Type string `json:"statisticType"`
		On   string `json:"onStatisticField"`
		As   string `json:"outStatisticFieldName"`
	}
	l := []stat{}
	for as, what := range of {
		kind, field, _ := strings.Cut(what, " ")
		l = append(l, stat{kind, field, as})
	}
	slices.SortFunc(l, func(a, b stat) int { return cmp.Compare(a.As, b.As) })
	b, _ := json.Marshal(l)
	return url.Values{"where": {where}, "outStatistics": {string(b)}, "groupByFieldsForStatistics": {by}}
}

func within(from, to time.Time) string {
	return fmt.Sprintf("date >= DATE '%s' AND date <= DATE '%s'", from.Format(time.DateOnly), to.Format(time.DateOnly))
}

type place struct {
	ID    string   `json:"portid"`
	Name  string   `json:"portname"`
	ISO3  string   `json:"ISO3"`
	Lat   float64  `json:"lat"`
	Lon   float64  `json:"lon"`
	Total float64  `json:"vessel_count_total"`
	Box   float64  `json:"vessel_count_container"`
	Bulk  float64  `json:"vessel_count_dry_bulk"`
	Goods float64  `json:"vessel_count_general_cargo"`
	Roro  float64  `json:"vessel_count_RoRo"`
	Tank  float64  `json:"vessel_count_tanker"`
	Top1  string   `json:"industry_top1"`
	Top2  string   `json:"industry_top2"`
	Top3  string   `json:"industry_top3"`
	In    *float64 `json:"share_country_maritime_import"`
	Out   *float64 `json:"share_country_maritime_export"`
	Code  string   `json:"LOCODE"`
}

func (p place) goods() []string {
	out := []string{}
	for _, g := range []string{p.Top1, p.Top2, p.Top3} {
		if g = plain(g, 60); g != "" {
			out = append(out, g)
		}
	}
	return out
}

// Strait is one of the narrow waters that world trade squeezes through.
type Strait struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Lat     float64  `json:"lat"`
	Lon     float64  `json:"lon"`
	N       []int    `json:"n"`    // ships on each day
	Tank    []int    `json:"tank"` // of which tankers
	Box     []int    `json:"box"`  // of which container ships
	Tonnes  []int64  `json:"cap"`  // what they can carry
	Then    float64  `json:"then"` // ships a day in the same week a year earlier
	ThenCap float64  `json:"thencap"`
	Usual   float64  `json:"usual"` // ships a day over a whole year
	Goods   []string `json:"goods"`
}

// Passages is the count of ships through all of them, day by day.
type Passages struct {
	T0 int64    `json:"t0"`
	T1 int64    `json:"t1"`
	Of []Strait `json:"of"`
}

// Lately tells how many ships a day passed in the last week that was counted,
// and what share of the usual number that is.
func (s Strait) Lately() (aDay, share float64) {
	l := s.N[max(0, len(s.N)-7):]
	if len(l) == 0 || s.Usual <= 0 {
		return 0, 1
	}
	for _, n := range l {
		aDay += float64(n) / float64(len(l))
	}
	return aDay, aDay / s.Usual
}

// Empty marks a passage that has lost most of its traffic. One that never had
// much cannot tell.
func (s Strait) Empty() bool {
	_, share := s.Lately()
	return s.Usual >= 3 && share < 0.5
}

type passage struct {
	Date string  `json:"date"`
	ID   string  `json:"portid"`
	N    float64 `json:"n_total"`
	Box  float64 `json:"n_container"`
	Tank float64 `json:"n_tanker"`
	Cap  float64 `json:"capacity"`
}

type tally struct {
	ID   string  `json:"portid"`
	ISO3 string  `json:"ISO3"`
	N    float64 `json:"n"`
	In   float64 `json:"i"`
	Out  float64 `json:"e"`
	Box  float64 `json:"b"`
	Tank float64 `json:"k"`
	Cap  float64 `json:"c"`
	Last string  `json:"d"`
}

func straitsOf(list []place, days []passage, then []tally) (*Result, error) {
	first, last := "9", ""
	for _, d := range days {
		first, last = min(first, d.Date), max(last, d.Date)
	}
	t0, t1 := unix(first), unix(last)
	if t0 == 0 || t1 < t0 || len(list) == 0 {
		return nil, errors.New("unexpected format: no ships counted")
	}
	n := int((t1-t0)/86400) + 1
	out := []Strait{}
	slices.SortFunc(list, func(a, b place) int { return cmp.Compare(b.Total, a.Total) })
	for _, p := range list {
		s := Strait{ID: p.ID, Name: plain(p.Name, 60), Lat: round(p.Lat, 3), Lon: round(p.Lon, 3), N: make([]int, n), Tank: make([]int, n), Box: make([]int, n), Tonnes: make([]int64, n), Usual: round(p.Total/365, 1), Goods: p.goods()}
		for _, d := range days {
			if d.ID == p.ID {
				i := (unix(d.Date) - t0) / 86400
				s.N[i], s.Tank[i], s.Box[i], s.Tonnes[i] = int(d.N), int(d.Tank), int(d.Box), int64(d.Cap)
			}
		}
		for _, x := range then {
			if x.ID == p.ID {
				s.Then, s.ThenCap = round(x.N, 1), math.Round(x.Cap)
			}
		}
		out = append(out, s)
	}
	return jsonBlob("straits", Passages{t0, t1, out}, t1, len(out))
}

func fetchStraits(ctx context.Context, t *talk) (*Result, error) {
	list, err := ask[place](ctx, t, "PortWatch_chokepoints_database", url.Values{"where": {"1=1"}, "outFields": {"*"}}, "")
	if err != nil {
		return nil, err
	}
	from := t.env.Now().UTC().AddDate(0, 0, -100)
	days, err := ask[passage](ctx, t, "Daily_Chokepoints_Data", url.Values{"where": {"date >= DATE '" + from.Format(time.DateOnly) + "'"}, "outFields": {"date,portid,n_total,n_container,n_tanker,capacity"}}, "ObjectId")
	if err != nil {
		return nil, err
	}
	last := ""
	for _, d := range days {
		last = max(last, d.Date)
	}
	end, err := time.Parse(time.DateOnly, last)
	if err != nil {
		return nil, errors.New("unexpected format: no ships counted")
	}
	end = end.AddDate(0, 0, -364) // the same days of the week
	then, err := ask[tally](ctx, t, "Daily_Chokepoints_Data", sums(within(end.AddDate(0, 0, -6), end), "portid", map[string]string{"n": "avg n_total", "c": "avg capacity"}), "portid")
	if err != nil {
		return nil, err
	}
	return straitsOf(list, days, then)
}

// Ports is every seaport that satellites and antennas watch, in columns.
type Ports struct {
	T0    int64      `json:"t0"` // the week that was counted
	T1    int64      `json:"t1"`
	ID    []string   `json:"id"`
	Name  []string   `json:"name"`
	ISO3  []string   `json:"iso3"`
	Code  []string   `json:"code"`
	Lat   []float64  `json:"lat"`
	Lon   []float64  `json:"lon"`
	Year  []int      `json:"year"` // ships in a usual year
	Mix   [][5]int   `json:"mix"`  // in percent: containers, bulk, general cargo, vehicles, tankers
	Goods [][]string `json:"goods"`
	In    []float64  `json:"in"` // percent of the country's imports by sea
	Out   []float64  `json:"out"`
	Week  []int      `json:"week"`  // ships in the week that was counted
	Usual []float64  `json:"usual"` // ships a week over the eight weeks before
	Tin   []int64    `json:"tin"`   // tonnes brought in that week
	Tout  []int64    `json:"tout"`
}

func portsOf(list []place, week, before []tally, t0, t1 int64) (*Result, error) {
	index := func(l []tally) map[string]tally {
		m := map[string]tally{}
		for _, x := range l {
			m[x.ID] = x
		}
		return m
	}
	now, was := index(week), index(before)
	o := Ports{T0: t0, T1: t1}
	slices.SortFunc(list, func(a, b place) int { return cmp.Compare(b.Total, a.Total) })
	for _, p := range list {
		if !validPoint(p.Lat, p.Lon) || p.Total <= 0 {
			continue
		}
		pc := func(v float64) int { return int(math.Round(100 * v / p.Total)) }
		share := func(v *float64) float64 {
			if v == nil {
				return 0
			}
			return round(*v, 2)
		}
		o.ID, o.Name, o.ISO3, o.Code = append(o.ID, p.ID), append(o.Name, plain(p.Name, 60)), append(o.ISO3, p.ISO3), append(o.Code, plain(p.Code, 8))
		o.Lat, o.Lon, o.Year = append(o.Lat, round(p.Lat, 3)), append(o.Lon, round(p.Lon, 3)), append(o.Year, int(p.Total))
		o.Mix, o.Goods = append(o.Mix, [5]int{pc(p.Box), pc(p.Bulk), pc(p.Goods), pc(p.Roro), pc(p.Tank)}), append(o.Goods, p.goods())
		o.In, o.Out = append(o.In, share(p.In)), append(o.Out, share(p.Out))
		x := now[p.ID]
		o.Week, o.Usual = append(o.Week, int(x.N)), append(o.Usual, round(was[p.ID].N/8, 1))
		o.Tin, o.Tout = append(o.Tin, int64(x.In)), append(o.Tout, int64(x.Out))
	}
	if len(o.ID) == 0 {
		return nil, errors.New("unexpected format: no ports")
	}
	return jsonBlob("ports", o, t1, len(o.ID))
}

// lastDay finds how far PortWatch has counted.
func lastDay(ctx context.Context, t *talk, table, iso string) (time.Time, error) {
	since := t.env.Now().UTC().AddDate(0, 0, -30).Format(time.DateOnly)
	l, err := ask[tally](ctx, t, table, sums("date >= DATE '"+since+"' AND ISO3 = '"+iso+"'", "ISO3", map[string]string{"d": "max date"}), "")
	if err != nil {
		return time.Time{}, err
	}
	if len(l) > 0 && len(l[0].Last) >= 10 {
		if t, err := time.Parse(time.DateOnly, l[0].Last[:10]); err == nil {
			return t, nil
		}
	}
	return time.Time{}, errors.New("unexpected format: no last day")
}

func fetchPorts(ctx context.Context, t *talk) (*Result, error) {
	list, err := ask[place](ctx, t, "PortWatch_ports_database", url.Values{"where": {"1=1"}, "outFields": {"*"}}, "ObjectId")
	if err != nil {
		return nil, err
	}
	const table = "Daily_Ports_Data"
	end, err := lastDay(ctx, t, table, "SGP")
	if err != nil {
		return nil, err
	}
	start := end.AddDate(0, 0, -6)
	of := map[string]string{"n": "sum portcalls", "i": "sum import", "e": "sum export"}
	week, err := ask[tally](ctx, t, table, sums(within(start, end), "portid", of), "portid")
	if err != nil {
		return nil, err
	}
	before, err := ask[tally](ctx, t, table, sums(within(start.AddDate(0, 0, -56), start.AddDate(0, 0, -1)), "portid", map[string]string{"n": "sum portcalls"}), "portid")
	if err != nil {
		return nil, err
	}
	return portsOf(list, week, before, start.Unix(), end.Unix())
}

// SeaTrade is what ships carry to and from one country.
type SeaTrade struct {
	Calls float64 `json:"calls"` // ships a day over the last 30 days
	In    float64 `json:"in"`    // tonnes a day
	Out   float64 `json:"out"`
	Then  struct {
		Calls float64 `json:"calls"`
		In    float64 `json:"in"`
		Out   float64 `json:"out"`
	} `json:"then"` // the same 30 days a year earlier
	Days []int   `json:"days,omitempty"` // ships on each day, for the monitored countries
	Tin  []int64 `json:"tin,omitempty"`
	Tout []int64 `json:"tout,omitempty"`
}

type tradeDay struct {
	ISO3 string  `json:"ISO3"`
	Date string  `json:"date"`
	N    float64 `json:"portcalls"`
	In   float64 `json:"import"`
	Out  float64 `json:"export"`
}

func tradeOf(env *Env, now, then []tally, days []tradeDay, t0, t1 int64) (*Result, error) {
	out := map[string]*SeaTrade{}
	for _, x := range now {
		if env.Geo.ByISO3(x.ISO3) != nil && x.N > 0 {
			out[x.ISO3] = &SeaTrade{Calls: round(x.N, 1), In: math.Round(x.In), Out: math.Round(x.Out)}
		}
	}
	for _, x := range then {
		if s := out[x.ISO3]; s != nil {
			s.Then.Calls, s.Then.In, s.Then.Out = round(x.N, 1), math.Round(x.In), math.Round(x.Out)
		}
	}
	n := int((t1-t0)/86400) + 1
	for _, d := range days {
		s, i := out[d.ISO3], int((unix(d.Date)-t0)/86400)
		if s == nil || i < 0 || i >= n {
			continue
		}
		if s.Days == nil {
			s.Days, s.Tin, s.Tout = make([]int, n), make([]int64, n), make([]int64, n)
		}
		s.Days[i], s.Tin[i], s.Tout[i] = int(d.N), int64(d.In), int64(d.Out)
	}
	if len(out) < 5 {
		return nil, errors.New("unexpected format: no trade")
	}
	return jsonBlob("trade", map[string]any{"t0": t0, "t1": t1, "of": out}, t1, len(out))
}

func fetchTrade(ctx context.Context, t *talk) (*Result, error) {
	const table = "Daily_Trade_Data_REG"
	end, err := lastDay(ctx, t, table, "USA")
	if err != nil {
		return nil, err
	}
	of := map[string]string{"n": "avg portcalls", "i": "avg import", "e": "avg export"}
	now, err := ask[tally](ctx, t, table, sums(within(end.AddDate(0, 0, -29), end), "ISO3", of), "ISO3")
	if err != nil {
		return nil, err
	}
	old := end.AddDate(-1, 0, 0)
	then, err := ask[tally](ctx, t, table, sums(within(old.AddDate(0, 0, -29), old), "ISO3", of), "ISO3")
	if err != nil {
		return nil, err
	}
	start := end.AddDate(0, 0, -89)
	days, err := ask[tradeDay](ctx, t, table, url.Values{"where": {within(start, end) + " AND ISO3 IN ('" + strings.Join(t.env.Geo.Watched(), "','") + "')"}, "outFields": {"ISO3,date,portcalls,import,export"}}, "ObjectId")
	if err != nil {
		return nil, err
	}
	return tradeOf(t.env, now, then, days, start.Unix(), end.Unix())
}

// Disruption is something that keeps ships from their usual way.
type Disruption struct {
	ID    int64    `json:"id"`
	Kind  string   `json:"kind"`
	Name  string   `json:"name"`
	Text  string   `json:"text"`
	Level string   `json:"level"`
	From  int64    `json:"from"`
	To    int64    `json:"to"` // 0 while it lasts
	Lat   float64  `json:"lat"`
	Lon   float64  `json:"lon"`
	Ports []string `json:"ports"`
}

type trouble struct {
	ID    int64  `json:"eventid"`
	Kind  string `json:"eventtype"`
	Name  string `json:"eventname"`
	Text  string `json:"htmldescription"`
	Level string `json:"alertlevel"`
	From  int64  `json:"fromdate"`
	To    int64  `json:"todate"`
	Lat   float64
	Long  float64
	Ports string `json:"affectedports"`
}

func disruptionsOf(l []trouble, env *Env) (*Result, error) {
	out := []Disruption{}
	for _, r := range l {
		d := Disruption{r.ID, r.Kind, plain(r.Name, 80), plain(r.Text, 300), strings.ToLower(plain(r.Level, 12)), r.From / 1000, r.To / 1000, round(r.Lat, 3), round(r.Long, 3), []string{}}
		for p := range strings.SplitSeq(r.Ports, ";") {
			if p = strings.TrimSpace(p); p != "" {
				d.Ports = append(d.Ports, p)
			}
		}
		out = append(out, d)
	}
	slices.SortFunc(out, func(a, b Disruption) int {
		switch {
		case a.To == 0 && b.To > 0: // what still lasts comes first
			return -1
		case b.To == 0 && a.To > 0:
			return 1
		}
		return cmp.Compare(b.From, a.From)
	})
	return jsonBlob("disruptions", out, env.Now().Unix(), len(out))
}

func fetchDisruptions(ctx context.Context, t *talk) (*Result, error) {
	since := t.env.Now().UTC().AddDate(0, 0, -120).Format(time.DateOnly)
	l, err := ask[trouble](ctx, t, "portwatch_disruptions_database", url.Values{"where": {"todate IS NULL OR todate >= DATE '" + since + "'"},
		"outFields": {"eventid,eventtype,eventname,htmldescription,alertlevel,fromdate,todate,lat,long,affectedports"}}, "ObjectId")
	if err != nil {
		return nil, err
	}
	return disruptionsOf(l, t.env)
}

// ---------------------------------------------------------------- arrivals and departures of ships

// PortCall is one ship's visit to one port.
type PortCall struct {
	Port  string `json:"port"`
	ISO3  string `json:"iso3"`
	Ship  string `json:"ship"`
	MMSI  int64  `json:"mmsi,omitempty"`
	Call  string `json:"call,omitempty"`
	Kind  string `json:"kind,omitempty"`
	From  string `json:"from,omitempty"`
	To    string `json:"to,omitempty"`
	Berth string `json:"berth,omitempty"`
	State string `json:"state"` // due, in or left
	T     int64  `json:"t"`     // when it is due, came or left
	Until int64  `json:"until,omitempty"`
}

// parseFinnishCalls reads who visits the ports of Finland.
func parseFinnishCalls(body []byte, now int64) ([]PortCall, error) {
	var d []struct {
		VesselName, MMSI, ShipCallSign, PortName, PreviousPortName, NextPortName, BerthName, Status string
		ETA, ETD, ATA, ATD                                                                          string
	}
	if err := readJSON(body, &d); err != nil {
		return nil, err
	}
	out := []PortCall{}
	for _, r := range d {
		id, _ := strconv.ParseInt(r.MMSI, 10, 64)
		c := PortCall{Port: plain(r.PortName, 50), ISO3: "FIN", Ship: plain(r.VesselName, 50), MMSI: id, Call: plain(r.ShipCallSign, 12), From: plain(r.PreviousPortName, 50), To: plain(r.NextPortName, 50), Berth: plain(r.BerthName, 50)}
		switch r.Status {
		case "Expected to Arrive":
			c.State, c.T, c.Until = "due", unix(r.ETA), unix(r.ETD)
		case "Arrived":
			c.State, c.T, c.Until = "in", unix(r.ATA), unix(r.ETD)
		case "Departed":
			c.State, c.T = "left", unix(r.ATD)
		default:
			continue
		}
		if c.Ship != "" && (c.State == "in" || c.T > now-86400 && c.T < now+3*86400) {
			out = append(out, c)
		}
	}
	return out, nil
}

var hongkong = time.FixedZone("HKT", 8*3600)

// parseHongKongCalls reads the lists of Hong Kong's Marine Department.
func parseHongKongCalls(body []byte, state string) ([]PortCall, error) {
	var d struct {
		Rows []struct {
			Call     string `xml:"CALL_SIGN"`
			Ship     string `xml:"VESSEL_NAME"`
			Kind     string `xml:"SHIP_TYPE"`
			From     string `xml:"LAST_PORT"`
			ETA      string `xml:"ETA"`
			Arrived  string `xml:"ARRIVAL_TIME"`
			Left     string `xml:"ATD_TIME"`
			Now      string `xml:"CURRENT_LOCATION"`
			LastSeen string `xml:"LAST_BERTH"`
			Remark   string `xml:"REMARK"`
		} `xml:"G_SQL1"`
	}
	if err := xml.Unmarshal(body, &d); err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	when := func(s string) int64 {
		for _, f := range []string{"2006/01/02 15:04", "02-Jan-2006 15:04"} {
			if t, err := time.ParseInLocation(f, strings.TrimSpace(s), hongkong); err == nil {
				return t.Unix()
			}
		}
		return 0
	}
	out := []PortCall{}
	for _, r := range d.Rows {
		c := PortCall{Port: "Hong Kong", ISO3: "HKG", Ship: plain(r.Ship, 50), Call: plain(r.Call, 12), Kind: sentence(plain(r.Kind, 60)), From: titleCase(plain(r.From, 50)), Berth: titleCase(plain(cmp.Or(r.Now, r.LastSeen), 60)), State: state, T: when(cmp.Or(r.ETA, r.Arrived, r.Left))}
		if c.Ship != "" && c.T > 0 && !(state == "in" && strings.EqualFold(strings.TrimSpace(r.Remark), "departed")) {
			out = append(out, c)
		}
	}
	return out, nil
}

func fetchPortCalls(ctx context.Context, env *Env) (*Result, error) {
	now := env.Now().Unix()
	all, silent := []PortCall{}, []string{}
	var last error
	take := func(who, address string, parse func([]byte) ([]PortCall, error)) {
		r, err := env.HTTP.Get(ctx, egress.Req{URL: address, Fresh: true, Timeout: 30 * time.Second})
		var l []PortCall
		if err == nil {
			l, err = parse(r.Body)
		}
		if err != nil {
			last = err
			if !slices.Contains(silent, who) {
				silent = append(silent, who)
			}
			return
		}
		all = append(all, l...)
	}
	take("Finland", digitraffic+"port-call/v2/visits?fromDateTime="+url.QueryEscape(env.Now().UTC().Add(-24*time.Hour).Format("2006-01-02T15:04:05Z")), func(b []byte) ([]PortCall, error) { return parseFinnishCalls(b, now) })
	const mardep = "https://www.mardep.gov.hk/e_files/en/opendata/"
	for _, l := range []struct{ file, state string }{{"RP04005i.XML", "due"}, {"RP05005i.XML", "in"}, {"RP05505i.XML", "left"}} {
		take("Hong Kong", mardep+l.file, func(b []byte) ([]PortCall, error) { return parseHongKongCalls(b, l.state) })
	}
	if len(all) == 0 {
		return nil, cmp.Or(last, errors.New("no port answered"))
	}
	slices.SortFunc(all, func(a, b PortCall) int { return cmp.Compare(a.T, b.T) })
	r, err := jsonBlob("portcalls", all, now, len(all))
	if err == nil && len(silent) > 0 {
		r.Note = "No list came from " + strings.Join(silent, " and ") + "."
	}
	return r, err
}

// ---------------------------------------------------------------- land borders

// Crossing is the wait at one gate between the United States and a neighbour.
type Crossing struct {
	Name   string `json:"name"`
	Bridge string `json:"bridge,omitempty"`
	ISO3   string `json:"iso3"` // the neighbour
	Open   bool   `json:"open"`
	Truck  *int   `json:"truck"` // minutes
	Lanes  int    `json:"lanes"` // lanes open for trucks
	Car    *int   `json:"car"`
	Cars   int    `json:"cars"`
	Foot   *int   `json:"foot"`
}

// signpost writes the name of a crossing as a sign would: HIDALGO/PHARR and
// "Douglas (raul Hector Castro)" both come from the same list.
func signpost(s string) string {
	if s == strings.ToUpper(s) {
		s = titleCase(s)
	}
	start := true
	return strings.Map(func(r rune) rune {
		if start {
			r = unicode.ToUpper(r)
		}
		start = r == '/' || r == '(' || r == '.' || start && r == ' '
		return r
	}, s)
}

func parseBorders(body []byte, env *Env) (*Result, error) {
	type lane struct {
		Minutes string `json:"delay_minutes"`
		Open    string `json:"lanes_open"`
	}
	type side struct {
		Standard lane `json:"standard_lanes"`
	}
	var d []struct {
		Border   string
		Port     string `json:"port_name"`
		Crossing string `json:"crossing_name"`
		Status   string `json:"port_status"`
		Truck    side   `json:"commercial_vehicle_lanes"`
		Car      side   `json:"passenger_vehicle_lanes"`
		Foot     side   `json:"pedestrian_lanes"`
	}
	if err := readJSON(body, &d); err != nil {
		return nil, err
	}
	wait := func(s side) (*int, int) {
		lanes := int(numOr(s.Standard.Open, 0))
		if v := num(s.Standard.Minutes); !math.IsNaN(v) && v >= 0 {
			m := int(v)
			return &m, lanes
		}
		return nil, lanes
	}
	out := []Crossing{}
	for _, r := range d {
		c := Crossing{Name: signpost(plain(r.Port, 50)), Bridge: signpost(plain(r.Crossing, 50)), ISO3: "MEX", Open: strings.EqualFold(r.Status, "open")}
		if strings.HasPrefix(r.Border, "Can") {
			c.ISO3 = "CAN"
		}
		c.Truck, c.Lanes = wait(r.Truck)
		c.Car, c.Cars = wait(r.Car)
		c.Foot, _ = wait(r.Foot)
		if c.Truck != nil || c.Car != nil || c.Foot != nil {
			out = append(out, c)
		}
	}
	if len(d) == 0 {
		return nil, errors.New("unexpected format: no crossings")
	}
	return jsonBlob("borders", out, env.Now().Unix(), len(out))
}

// ---------------------------------------------------------------- waterways that carry freight

// Waterway is how deep a river or lake is that ships depend on.
type Waterway struct {
	ID    string       `json:"id"`
	Name  string       `json:"name"`
	ISO3  string       `json:"iso3"`
	Lat   float64      `json:"lat"`
	Lon   float64      `json:"lon"`
	Unit  string       `json:"unit"`
	Org   string       `json:"org"`
	About string       `json:"about"`
	Mean  float64      `json:"mean,omitempty"` // the usual level, where the agency gives one
	Low   float64      `json:"low,omitempty"`  // the level at which big ships load less
	Line  [][2]float64 `json:"line"`
}

// Last is the newest reading.
func (w Waterway) Last() (float64, bool) {
	if len(w.Line) == 0 {
		return 0, false
	}
	return w.Line[len(w.Line)-1][1], true
}

// everySo keeps one value per step, so a month of quarter hours stays small.
func everySo(l [][2]float64, step float64) [][2]float64 {
	out := [][2]float64{}
	for i, p := range l {
		if len(out) == 0 || p[0]-out[len(out)-1][0] >= step || i == len(l)-1 {
			out = append(out, p)
		}
	}
	return out
}

func parseRhine(body []byte) ([][2]float64, error) {
	var d []struct {
		Timestamp string
		Value     float64
	}
	if err := readJSON(body, &d); err != nil {
		return nil, err
	}
	out := [][2]float64{}
	for _, r := range d {
		if t := unix(r.Timestamp); t > 0 {
			out = append(out, [2]float64{float64(t), r.Value})
		}
	}
	return everySo(out, 3*3600), nil
}

func parseMississippi(body []byte) ([][2]float64, error) {
	var d struct {
		Value struct {
			TimeSeries []struct {
				Values []struct {
					Value []struct{ Value, DateTime string }
				}
			}
		}
	}
	if err := readJSON(body, &d); err != nil {
		return nil, err
	}
	out := [][2]float64{}
	for _, s := range d.Value.TimeSeries {
		for _, v := range s.Values {
			for _, r := range v.Value {
				if t, x := unix(r.DateTime), num(r.Value); t > 0 && x > -900 {
					out = append(out, [2]float64{float64(t), x})
				}
			}
		}
	}
	slices.SortFunc(out, func(a, b [2]float64) int { return cmp.Compare(a[0], b[0]) })
	return everySo(out, 3*3600), nil
}

func parseGatun(body []byte, now time.Time) (line [][2]float64, usual float64, err error) {
	rows, err := csv.NewReader(bytes.NewReader(body)).ReadAll()
	if err != nil {
		return nil, 0, fmt.Errorf("unexpected format: %w", err)
	}
	same, n := 0.0, 0
	for _, r := range rows {
		t, err := time.Parse(time.DateOnly, strings.TrimSpace(r[0]))
		if err != nil || len(r) < 2 || !(num(r[1]) > 50) {
			continue
		}
		v := num(r[1])
		if now.Sub(t) < 370*24*time.Hour {
			line = append(line, [2]float64{float64(t.Unix()), v})
		}
		// The usual level around this day of the year, over ten years.
		if gap := math.Abs(float64(t.YearDay() - now.YearDay())); now.Year()-t.Year() <= 10 && now.Year() > t.Year() && min(gap, 365-gap) <= 7 {
			same, n = same+v, n+1
		}
	}
	if len(line) == 0 {
		return nil, 0, errors.New("unexpected format: no levels")
	}
	return everySo(line, 2*86400), round(same/float64(max(1, n)), 2), nil
}

func fetchWaterways(ctx context.Context, env *Env) (*Result, error) {
	now := env.Now().UTC()
	out, silent := []Waterway{}, []string{}
	var last error
	add := func(w Waterway, address string, parse func([]byte) ([][2]float64, error)) {
		r, err := env.HTTP.Get(ctx, egress.Req{URL: address, Fresh: true, Timeout: 40 * time.Second})
		if err == nil {
			w.Line, err = parse(r.Body)
		}
		if err != nil || len(w.Line) == 0 {
			last, silent = cmp.Or(err, last), append(silent, w.Name)
			return
		}
		out = append(out, w)
	}
	usual := 0.0
	add(Waterway{ID: "rhine", Name: "Rhine at Kaub", ISO3: "DEU", Lat: 50.085, Lon: 7.765, Unit: "cm", Org: "German Waterways Administration", Mean: 208, Low: 77, About: "The shallowest point of the busiest river in Europe. Barges load less when it is low."},
		"https://www.pegelonline.wsv.de/webservices/rest-api/v2/stations/KAUB/W/measurements.json?start=P30D", parseRhine)
	add(Waterway{ID: "gatun", Name: "Panama Canal, Gatun Lake", ISO3: "PAN", Lat: 9.2, Lon: -79.9, Unit: "ft", Org: "Panama Canal Authority", About: "Every passage of the canal lets lake water out to sea. When the lake is low, fewer ships may pass and they must be lighter."},
		"https://evtms-rpts.pancanal.com/eng/h2o/Download_Gatun_Lake_Water_Level_History.csv", func(b []byte) ([][2]float64, error) {
			l, u, err := parseGatun(b, now)
			usual = u
			return l, err
		})
	if i := slices.IndexFunc(out, func(w Waterway) bool { return w.ID == "gatun" }); i >= 0 {
		out[i].Mean = usual
	}
	add(Waterway{ID: "mississippi", Name: "Mississippi at St. Louis", ISO3: "USA", Lat: 38.629, Lon: -90.18, Unit: "ft", Org: "US Geological Survey", Low: 0, About: "Most of the grain the United States exports goes down this river on barges."},
		"https://waterservices.usgs.gov/nwis/iv/?format=json&sites=07010000&parameterCd=00065&period=P30D", parseMississippi)
	if len(out) == 0 {
		return nil, cmp.Or(last, errors.New("no gauge answered"))
	}
	r, err := jsonBlob("waterways", out, now.Unix(), len(out))
	if err == nil && len(silent) > 0 {
		r.Note, r.Retry = "No answer for "+strings.Join(silent, ", ")+".", 20*time.Minute
	}
	return r, err
}

func shipFeeds() []Source {
	s := newSea()
	const imf = "IMF PortWatch"
	return []Source{
		{ID: "ships-fi", Name: "Ships in the Baltic, live", Org: "Fintraffic (Finland)", Class: "official", Home: "https://www.digitraffic.fi/en/marine-traffic/", Terms: "CC BY 4.0", Every: time.Minute, Demand: true, Fetch: s.fetchFinland},
		{ID: "ships-no", Name: "Ships off Norway, live", Org: "Norwegian Coastal Administration", Class: "official", Home: "https://kystdatahuset.kystverket.no/", Terms: "NLOD 1.0", Every: 2 * time.Minute, Demand: true, Fetch: s.fetchNorway},
		{ID: "ships-world", Name: "Ships on most coasts, live", Org: "aisstream.io volunteers", Class: "open", Home: "https://aisstream.io/", Terms: "Free with a key of your own", Demand: true, Key: "aisstream", Stream: s.stream},
		{ID: "havens", Name: "Codes of the world's ports", Org: "Fintraffic (Finland)", Class: "official", Home: "https://www.digitraffic.fi/en/marine-traffic/", Terms: "CC BY 4.0", Every: 30 * 24 * time.Hour, Fetch: s.fetchRegister},
		{ID: "wxships", Name: "Ships that report the weather", Org: "NOAA National Data Buoy Center", Class: "official", Home: "https://www.ndbc.noaa.gov/ship_obs.php", Terms: "Public domain", Every: 30 * time.Minute,
			Fetch: simple("https://www.ndbc.noaa.gov/data/realtime2/ship_obs.txt", parseWeatherShips)},
		{ID: "straits", Name: "Ships through 28 straits and canals", Org: imf, Class: "official", Home: "https://portwatch.imf.org/", Terms: "Free to use, credit IMF PortWatch", Every: 12 * time.Hour, Fetch: patient(fetchStraits)},
		{ID: "ports", Name: "Ships and goods at 2,000 ports", Org: imf, Class: "official", Home: "https://portwatch.imf.org/", Terms: "Free to use, credit IMF PortWatch", Every: 24 * time.Hour, Fetch: patient(fetchPorts)},
		{ID: "trade", Name: "Sea trade of every country", Org: imf, Class: "official", Home: "https://portwatch.imf.org/", Terms: "Free to use, credit IMF PortWatch", Every: 24 * time.Hour, Rev: 1, Fetch: patient(fetchTrade)},
		{ID: "disruptions", Name: "Disrupted sea routes", Org: imf, Class: "official", Home: "https://portwatch.imf.org/", Terms: "Free to use, credit IMF PortWatch", Every: 6 * time.Hour, Fetch: patient(fetchDisruptions)},
		{ID: "portcalls", Name: "Arrivals at ports of Finland and Hong Kong", Org: "Fintraffic and Hong Kong Marine Department", Class: "official", Home: "https://www.mardep.gov.hk/en/public-services/enquiry-services/arrival-departure/index.html", Terms: "CC BY 4.0 and DATA.GOV.HK terms", Every: 10 * time.Minute, Demand: true, Fetch: fetchPortCalls},
		{ID: "borders", Name: "Waits at US land borders", Org: "US Customs and Border Protection", Class: "official", Home: "https://bwt.cbp.gov/", Terms: "Public domain", Every: 15 * time.Minute, Demand: true,
			Fetch: simple("https://bwt.cbp.gov/api/waittimes", parseBorders)},
		{ID: "waterways", Name: "Water levels that freight depends on", Org: "Panama Canal Authority, German Waterways Administration, US Geological Survey", Class: "official", Home: "https://pancanal.com/en/", Terms: "Public data", Every: 3 * time.Hour, Fetch: fetchWaterways},
	}
}
