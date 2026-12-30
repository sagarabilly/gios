package sources

import (
	"bytes"
	"context"
	"errors"
	"gios/internal/config"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"gios/internal/egress"
)

func TestFlags(t *testing.T) {
	for id, want := range map[int64]string{525012345: "IDN", 257066870: "NOR", 354000000: "PAN", 636092932: "LBR", 477000100: "HKG", 111265586: "", 992570001: "", 2570001: ""} {
		if got := Flag(id); got != want {
			t.Errorf("%d flies the flag of %q, want %q", id, got, want)
		}
	}
	for mid, iso := range flags {
		if len(iso) != 3 || mid < 201 || mid > 775 {
			t.Errorf("%d is %q", mid, iso)
		}
	}
	if len(flags) < 280 {
		t.Errorf("only %d numbers", len(flags))
	}
	for iso := range Currency {
		if c := world.ByISO3(iso); c == nil {
			t.Logf("%s has money but no shape on the map", iso)
		}
	}
}

func ships(t *testing.T, r *Result) (Ships, func(id int64) int) {
	t.Helper()
	s := unpack[Ships](t, r, "ships")
	for name, n := range map[string]int{"name": len(s.Name), "call": len(s.Call), "imo": len(s.IMO), "flag": len(s.Flag), "kind": len(s.Kind), "lat": len(s.Lat), "lon": len(s.Lon), "spd": len(s.Speed), "trk": len(s.Course),
		"hdg": len(s.Heading), "nav": len(s.Nav), "dest": len(s.Dest), "eta": len(s.ETA), "len": len(s.Length), "wid": len(s.Width), "dr": len(s.Draught), "age": len(s.Age), "from": len(s.From), "to": len(s.To)} {
		if n != len(s.ID) {
			t.Fatalf("column %s has %d rows, want %d", name, n, len(s.ID))
		}
	}
	return s, func(id int64) int { return slices.Index(s.ID, id) }
}

func TestTheSeaMergesItsWatchers(t *testing.T) {
	env := &Env{Geo: world, Now: func() time.Time { return time.Unix(1798328470, 0) }} // 23:41:10 on the 26th
	s := newSea()
	if n, err := s.parseFinland(fixture(t, "ships-fi.json")); err != nil || n != 6 {
		t.Fatalf("%d ships, %v", n, err)
	}
	if err := s.parseFinnishNames(fixture(t, "ships-fi-names.json")); err != nil {
		t.Fatal(err)
	}
	if n, err := s.parseNorway(fixture(t, "ships-no.json")); err != nil || n != 4 {
		t.Fatalf("%d ships, %v", n, err)
	}
	r, err := s.result(env, 10, "")
	if err != nil {
		t.Fatal(err)
	}
	if !r.Blobs["ships"].Brief {
		t.Error("every minute's ships would be written to disk")
	}
	o, at := ships(t, r)
	if i := at(311001906); i < 0 || o.Name[i] != "STAR SPIRIT" || o.Kind[i] != 70 || o.Flag[i] != "BHS" || o.Speed[i] != 18 || o.Lat[i] != 59.6359 || o.ETA[i] == "" {
		t.Errorf("Star Spirit is at %d: %+v", i, o)
	}
	if i := at(630001042); i < 0 || o.Name[i] != "NOR STAR" || o.Flag[i] != "GNB" || o.Dest[i] != "STOKMARKNES" || o.From[i] != 1 {
		t.Errorf("Nor Star is at %d", i)
	}
	for id, why := range map[int64]string{230225000: "a sailing boat", 269112910: "a yacht", 229246000: "a ship not heard of for hours", 111265586: "a rescue helicopter", 259019220: "a ship without a position"} {
		if at(id) >= 0 {
			t.Errorf("%s is on the map", why)
		}
	}
	// An older report never moves a ship back.
	x := s.ships[311001906]
	if s.see(x.id, x.at-60, 1, func(x *ship) { x.lat = 0 }) || x.lat == 0 {
		t.Error("an older report was taken")
	}
	// What is private is a matter of the ship's own label, which may come later.
	s.see(230000001, 1798328460, 0, func(x *ship) { x.lat, x.lon = 60, 25 })
	r, _ = s.result(env, 1, "")
	if o, at = ships(t, r); at(230000001) < 0 {
		t.Error("a ship without a name is missing")
	}
}

func TestArrivalOfAShip(t *testing.T) {
	for v, want := range map[int64]string{842432: "12-27 11:00", 93120: "01-13 15:00", 1596: "", 0: ""} {
		if got := arrival(v); got != want {
			t.Errorf("%d is %q, want %q", v, got, want)
		}
	}
}

func TestWorldwideShips(t *testing.T) {
	s := newSea()
	now := time.Now().Unix()
	for _, m := range []string{
		`{"Message":{"PositionReport":{"Cog":308.2,"CommunicationState":81982,"Latitude":-6.02695,"Longitude":106.8821,"MessageID":1,"NavigationalStatus":0,"PositionAccuracy":true,"Raim":false,"RateOfTurn":4,"RepeatIndicator":0,"Sog":12.4,"Spare":0,"SpecialManoeuvreIndicator":0,"Timestamp":31,"TrueHeading":305,"UserID":525000420,"Valid":true}},"MessageType":"PositionReport","MetaData":{"MMSI":525000420,"MMSI_String":525000420,"ShipName":"KM NUSANTARA        ","latitude":-6.02695,"longitude":106.8821,"time_utc":"2026-12-27 00:22:32.318353 +0000 UTC"}}`,
		`{"Message":{"ShipStaticData":{"AisVersion":1,"CallSign":"YBAB@@@","Destination":"SURABAYA@@@@","Dimension":{"A":100,"B":20,"C":9,"D":9},"Dte":false,"Eta":{"Day":28,"Hour":6,"Minute":30,"Month":12},"FixType":1,"ImoNumber":9241061,"MaximumStaticDraught":7.4,"MessageID":5,"Name":"KM NUSANTARA","RepeatIndicator":0,"Spare":false,"Type":71,"UserID":525000420,"Valid":true}},"MessageType":"ShipStaticData","MetaData":{"MMSI":525000420,"ShipName":"KM NUSANTARA"}}`,
		`{"MessageType":"Unheard","MetaData":{"MMSI":1}}`, `not json`,
	} {
		if err := s.streamMessage([]byte(m), now); err != nil {
			t.Fatal(err)
		}
	}
	r, err := s.result(&Env{Geo: world, Now: time.Now}, 1, "")
	if err != nil {
		t.Fatal(err)
	}
	o, _ := ships(t, r)
	if len(o.ID) != 1 || o.Name[0] != "KM NUSANTARA" || o.Flag[0] != "IDN" || o.Dest[0] != "SURABAYA" || o.Call[0] != "YBAB" || o.Length[0] != 120 || o.ETA[0] != "12-28 06:30" || o.Kind[0] != 71 || o.From[0] != 2 {
		t.Errorf("%+v", o)
	}
	if err := s.streamMessage([]byte(`{"error":"Api Key Is Not Valid"}`), now); err == nil || !strings.Contains(err.Error(), "Not Valid") {
		t.Errorf("a wrong key gave %v", err)
	}
}

// The listener must greet, pass messages on, and come back after a dropped line.
func TestListenComesBack(t *testing.T) {
	calls := make(chan string, 4)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		_, hello, _ := ws.Read(r.Context())
		calls <- string(hello)
		_ = ws.Write(r.Context(), websocket.MessageText, []byte("news"))
		_ = ws.Close(websocket.StatusGoingAway, "bye")
	}))
	defer srv.Close()
	ctx, stop := context.WithTimeout(t.Context(), 30*time.Second)
	defer stop()
	got, down := 0, 0
	listenWith(ctx, srv.Client(), "wss"+strings.TrimPrefix(srv.URL, "https"), []byte("hello"), time.Millisecond, func(up bool, _ string) {
		if !up {
			down++
		}
	}, nil, func(b []byte) error {
		if got++; got == 2 {
			stop()
		}
		return nil
	})
	if got != 2 || down != 1 || <-calls != "hello" {
		t.Errorf("%d messages, %d drops", got, down)
	}
}

// A message that nobody can read, or a slip beside the listening, costs the
// line and not the program.
func TestListenSurvivesItsOwnSlips(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ws, err := websocket.Accept(w, r, nil); err == nil {
			_ = ws.Write(r.Context(), websocket.MessageText, []byte("news"))
			_, _, _ = ws.Read(r.Context()) // until the other side hangs up
		}
	}))
	defer srv.Close()
	for want, how := range map[string]struct {
		beside func(context.Context, *websocket.Conn)
		take   func([]byte) error
	}{
		"index out of range [9] with length 4, in ships_test.go": {nil, func(b []byte) error { return errors.New(string(b[len(b)+5])) }},
		"nobody is there, in ships_test.go":                      {func(context.Context, *websocket.Conn) { panic("nobody is there") }, func([]byte) error { return nil }},
	} {
		ctx, stop := context.WithTimeout(t.Context(), 30*time.Second)
		var notes []string
		listenWith(ctx, srv.Client(), "wss"+strings.TrimPrefix(srv.URL, "https"), nil, time.Millisecond, func(up bool, note string) {
			if notes = append(notes, note); !up && len(notes) >= 4 {
				stop()
			}
		}, how.beside, how.take)
		if ctx.Err() != context.Canceled || !strings.Contains(notes[1], want) || notes[2] != "listening" {
			t.Errorf("%v, %q", ctx.Err(), notes)
		}
		stop()
	}
}

func TestWeatherShips(t *testing.T) {
	r, err := parseWeatherShips(fixture(t, "ship-obs.txt"), sunday())
	if err != nil {
		t.Fatal(err)
	}
	// At 12 UTC there were more, but that is too long ago.
	w := unpack[WeatherShips](t, r, "wxships")
	if len(w.Lat) != 9 || w.T != unix("2026-12-26T18:00:00Z") || w.Wind[8] == nil || *w.Wind[8] != 7.7 || *w.Wave[8] != 0.5 || *w.Water[8] != 28 || w.Wind[4] != nil || *w.Press[0] != 1000.3 {
		t.Errorf("%+v", w)
	}
}

func fromPortWatch[T any](t *testing.T, name string) []T {
	t.Helper()
	l, _, err := rows[T](fixture(t, name), sunday().Now())
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestStraitsAndPorts(t *testing.T) {
	r, err := straitsOf(fromPortWatch[place](t, "straits.json"), fromPortWatch[passage](t, "straits-days.json"), fromPortWatch[tally](t, "straits-then.json"))
	if err != nil {
		t.Fatal(err)
	}
	s := unpack[struct {
		T0, T1 int64
		Of     []Strait
	}](t, r, "straits")
	if len(s.Of) != 3 || s.T1 != unix("2026-12-20") || s.T0 != unix("2026-12-01") {
		t.Fatalf("%+v", s)
	}
	if h := s.Of[0]; h.Name != "Strait of Hormuz" || len(h.N) != 20 || h.N[0] != 1 || h.N[19] != 3 || h.Then != 47.9 || h.Usual != 89 || len(h.Goods) == 0 {
		t.Errorf("%+v", h)
	}
	if z := s.Of[1]; z.Name != "Suez Canal" || z.N[19] != 52 || z.Tank[19] != 17 || z.Box[19] != 18 || z.Tonnes[19] != 1671833 {
		t.Errorf("%+v", z)
	}

	week := fromPortWatch[tally](t, "ports-week.json")
	r, err = portsOf(fromPortWatch[place](t, "ports.json"), week, []tally{{ID: "port1325", N: 80}}, unix("2026-12-12"), unix("2026-12-18"))
	if err != nil {
		t.Fatal(err)
	}
	p := unpack[Ports](t, r, "ports")
	if len(p.ID) != 2 || p.Name[0] != "Tsuruga" || p.ISO3[0] != "JPN" || p.Year[0] != 529 || p.Week[0] != 4 || p.Usual[0] != 10 || p.Tin[0] != 59820 || p.Mix[0] != [5]int{15, 18, 22, 35, 10} || p.In[0] != 0.42 || p.Code[0] != "JP TRG" {
		t.Errorf("%+v", p)
	}
	if _, _, err := rows[place]([]byte(`{"error":{"code":400,"message":"Cannot perform query. Invalid query parameters."}}`), sunday().Now()); err == nil {
		t.Error("a refusal passed for an empty table")
	}
	q := sums("1=1", "portid", map[string]string{"n": "sum portcalls"})
	if got := q.Get("outStatistics"); got != `[{"statisticType":"sum","onStatisticField":"portcalls","outStatisticFieldName":"n"}]` {
		t.Error(got)
	}
}

// TestPortsOnACrowdedDay: on 27 December 2026 the service refused every second
// question, and no download of four questions ever came to its end.
func TestPortsOnACrowdedDay(t *testing.T) {
	const busy = `{"error":{"code":429,"message":"Unable to perform query. Too many requests.","details":["API calls quota exceeded (9439 request units)! maximum allowed request units (6000) per Minute. Retry after 60 sec."]}}`
	env, asked, answered := sunday(), 0, map[string]int{}
	d := &talk{env: env, said: map[string][]byte{}, get: func(_ context.Context, link string) ([]byte, error) {
		if asked++; asked%2 == 1 {
			return []byte(busy), nil
		}
		answered[link]++
		name := "ports-week.json"
		u, _ := url.Parse(link)
		if u.Query().Get("cacheHint") != "true" {
			t.Errorf("the server may not keep the answer to %s", link)
		}
		switch {
		case strings.Contains(u.Query().Get("outStatistics"), "max"):
			return []byte(`{"features":[{"attributes":{"ISO3":"SGP","d":"2026-12-20"}}]}`), nil
		case strings.Contains(u.Path, "PortWatch_ports_database"):
			name = "ports.json"
		}
		return bytes.Replace(fixture(t, name), []byte(`"exceededTransferLimit":true`), []byte(`"exceededTransferLimit":false`), 1), nil
	}}
	tries := 0
	for {
		r, err := fetchPorts(t.Context(), d)
		if err == nil {
			if p := unpack[Ports](t, r, "ports"); len(p.ID) != 2 {
				t.Errorf("%d ports", len(p.ID))
			}
			break
		}
		p := (*egress.Pause)(nil)
		if !errors.As(err, &p) || p.Until.Sub(env.Now()) != time.Minute {
			t.Fatalf("a refusal is %v", err)
		}
		if tries++; tries > 10 {
			t.Fatal("it never comes to an end")
		}
	}
	if tries != 4 || len(answered) != 4 {
		t.Errorf("%d refusals, %d answers", tries, len(answered))
	}
	for link, n := range answered {
		if n > 1 {
			t.Errorf("asked %d times: %s", n, link)
		}
	}
}

func TestPatientForgetsWhatItNoLongerNeeds(t *testing.T) {
	var had []int
	var end error
	f := patient(func(_ context.Context, d *talk) (*Result, error) {
		had = append(had, len(d.said))
		d.said["question"] = []byte("answer")
		return nil, end
	})
	for _, end = range []error{&egress.Pause{Host: "PortWatch"}, nil, errors.New("unexpected format"), nil} {
		_, _ = f(t.Context(), sunday())
	}
	if !slices.Equal(had, []int{0, 1, 0, 0}) { // kept after a pause, and neither after a good end nor a broken answer
		t.Errorf("%v answers were at hand", had)
	}
}

func TestSeaTradeAndDisruptions(t *testing.T) {
	t0, t1 := unix("2026-12-17"), unix("2026-12-18")
	now := []tally{{ISO3: "IDN", N: 190.26, In: 800000.4, Out: 9e5}, {ISO3: "WLD", N: 9000}, {ISO3: "110", N: 5000}, {ISO3: "USA", N: 100}, {ISO3: "CHN", N: 600}, {ISO3: "JPN", N: 300}, {ISO3: "SGP", N: 200}}
	r, err := tradeOf(sunday(), now, []tally{{ISO3: "IDN", N: 180}}, []tradeDay{{"IDN", "2026-12-18", 197, 844869, 936579}, {"IDN", "2026-12-01", 1, 1, 1}}, t0, t1)
	if err != nil {
		t.Fatal(err)
	}
	of := unpack[struct{ Of map[string]SeaTrade }](t, r, "trade").Of
	if x := of["IDN"]; len(of) != 5 || x.Calls != 190.3 || x.In != 800000 || x.Then.Calls != 180 || len(x.Days) != 2 || x.Days[1] != 197 || x.Days[0] != 0 {
		t.Errorf("%d countries, %+v", len(of), x)
	}
	r, err = disruptionsOf(fromPortWatch[trouble](t, "disruptions.json"), sunday())
	if err != nil {
		t.Fatal(err)
	}
	d := unpack[[]Disruption](t, r, "disruptions")
	if len(d) != 2 || d[0].Name != "HORMUZ-26" || d[0].To != 0 || d[0].From != unix("2026-03-01") || d[0].Level != "red" || !slices.Equal(d[1].Ports, []string{"chokepoint4", "chokepoint1", "chokepoint7"}) {
		t.Errorf("%+v", d)
	}
}

func TestPortCalls(t *testing.T) {
	now := sunday().Now().Unix()
	l, err := parseFinnishCalls(fixture(t, "portcalls-fi.json"), now)
	if err != nil || len(l) != 2 { // one left days ago, one is due in weeks, one was called off
		t.Fatalf("%d calls, %v: %+v", len(l), err, l)
	}
	if l[0].State != "in" || l[0].Ship != "LEONIE" || l[1].State != "due" || l[1].Port == "" || l[1].ISO3 != "FIN" {
		t.Errorf("%+v", l)
	}
	l, err = parseHongKongCalls(fixture(t, "hk-in.xml"), "due")
	if err != nil || len(l) != 3 || l[0].Ship != "AEOLIAN HERITAGE" || l[0].From != "Newcastle" || l[0].T != unix("2026-12-27T00:00:00Z") || l[0].Kind != "Bulk/ woodchip/ cement/ ore carrier" {
		t.Errorf("%+v %v", l, err)
	}
	if l, err = parseHongKongCalls(fixture(t, "hk-inport.xml"), "in"); err != nil || len(l) != 0 {
		t.Errorf("ships that have left are still in port: %+v %v", l, err)
	}
	if l, err = parseHongKongCalls(fixture(t, "hk-05505.xml"), "left"); err != nil || len(l) != 3 || l[0].Berth != "Kai Tak Cruise Terminal" {
		t.Errorf("%+v %v", l, err)
	}
}

func TestBordersAndWaterways(t *testing.T) {
	r, err := parseBorders(fixture(t, "borders.json"), sunday())
	if err != nil {
		t.Fatal(err)
	}
	b := unpack[[]Crossing](t, r, "borders")
	if len(b) != 4 || b[0].Name != "Alexandria Bay" || b[0].ISO3 != "CAN" || *b[0].Truck != 10 || b[2].Truck != nil || *b[3].Foot != 20 || b[3].ISO3 != "MEX" {
		t.Errorf("%+v", b)
	}
	l, err := parseRhine(fixture(t, "rhine.json"))
	if err != nil || len(l) < 4 || l[len(l)-1] != [2]float64{float64(unix("2026-12-27T00:15:00Z")), 141} || l[1][0]-l[0][0] < 3*3600 {
		t.Errorf("%v %v", l, err)
	}
	l, err = parseMississippi(fixture(t, "mississippi.json"))
	if err != nil || len(l) == 0 || l[len(l)-1][1] != 2.93 {
		t.Errorf("%v %v", l, err)
	}
	l, usual, err := parseGatun(fixture(t, "gatun.csv"), sunday().Now())
	if err != nil || l[len(l)-1][1] != 86.22 || math.Abs(usual-86.5) > 2 {
		t.Errorf("%v, usually %v, %v", l, usual, err)
	}
}

func TestEveryKeyHasItsFeed(t *testing.T) {
	if (&Env{}).Key("aisstream") != "" {
		t.Error("a key out of nothing")
	}
	for _, k := range config.Services {
		if !slices.ContainsFunc(All(), func(s Source) bool { return s.ID == k.Feed && (s.Key == k.Name || k.Name == "nasa") }) {
			t.Errorf("no feed uses the key %s", k.Name)
		}
	}
	for _, s := range All() {
		if s.Key != "" && !slices.ContainsFunc(config.Services, func(k config.Service) bool { return s.ID == k.Feed && s.Key == k.Name }) {
			t.Errorf("nobody can enter the key of %s", s.ID)
		}
	}
}
