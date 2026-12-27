package sources

import (
	"encoding/json"
	"math"
	"slices"
	"testing"

	"gios/internal/aero"
)

func TestFleetKnowsItsRoutes(t *testing.T) {
	f, err := ParseOpenSky([]byte(`{"time":1798329012,"states":[
		["8a08de","SJV908  ","Indonesia",1798329011,1798329011,105.54,-5.714,8176.3,false,232.2,307.5,5.5,null,8755.4,"1777",false,0],
		["8a0001","SJV908  ","Indonesia",1798329011,1798329011,139.7,35.6,8176.3,false,232.2,307.5,5.5,null,8755.4,"7700",false,0],
		["400001","","United Kingdom",1798328900,1798329011,1,52,1000,false,60,1,0,null,1000,null,false,0],
		["400002","GTEST","United Kingdom",1798329011,1798329011,1,52,0,true,6,1,0,null,0,null,false,0]]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Call) != 2 || f.Hex[0] != "8a08de" || f.Code[0] != "" || f.Code[1] != "7700" {
		t.Fatalf("%+v", f)
	}
	a, b := f.Ports[f.Org[0]], f.Ports[f.Dst[0]]
	if a == nil || b == nil || a.IATA != "CGK" || f.Lines["SJV"] == "" {
		t.Errorf("from %+v to %+v with %q", a, b, f.Lines["SJV"])
	}
	// The same call sign over Tokyo is on no route that is known.
	if f.Org[1] != "" || f.Dst[1] != "" {
		t.Errorf("over Tokyo it flies from %s to %s", f.Org[1], f.Dst[1])
	}
	for name, n := range map[string]int{"from": len(f.From), "lat": len(f.Lat), "lon": len(f.Lon), "alt": len(f.Alt), "spd": len(f.Speed), "trk": len(f.Track), "vs": len(f.Climb), "age": len(f.Age), "org": len(f.Org), "dst": len(f.Dst)} {
		if n != 2 {
			t.Errorf("column %s has %d rows", name, n)
		}
	}
}

func TestAircraftNearby(t *testing.T) {
	l, err := parseHeard(fixture(t, "adsbfi.json"))
	if err != nil {
		t.Fatal(err)
	}
	s := skyOf(l, 1798329012)
	if len(s.AC) != 4 { // the fifth stands on the ground
		t.Fatalf("%d aircraft", len(s.AC))
	}
	if a := s.AC[0]; a.Call != "SJV908" || a.Type != "A320" || *a.FL != 268 || *a.VS != 1088 || a.Org != "WIII" || s.Ports[a.Dst] == nil || a.Emerg || a.Mil {
		t.Errorf("%+v", a)
	}
	p := planeOf(l[0], 1)
	if !p.Heard || p.About != "AIRBUS A-320" || p.Reg != "PK-SAG" || *p.Feet != 26825 || *p.Set != 36000 || *p.Out != -20 || p.Airline == nil || p.Airline.ICAO != "SJV" || len(p.Route) < 2 || p.Org != "WIII" {
		t.Errorf("%+v", p)
	}
	if p := planeOf(l[4], 1); !p.Ground {
		t.Error("a plane on the ground flies")
	}
	r, err := parseMilitary(fixture(t, "adsbfi-mil.json"), sunday())
	if err != nil {
		t.Fatal(err)
	}
	m := unpack[Sky](t, r, "military")
	if len(m.AC) != 3 || !m.AC[1].Mil || m.AC[1].Type != "C17" {
		t.Errorf("%+v", m)
	}
	x, err := parsePath(fixture(t, "opensky-track.json"))
	if err != nil || len(x.Line) != 6 || x.Call != "SJV908" || x.Line[0] != [5]float64{1798328239, -6.1204, 106.6405, 304, 0} {
		t.Errorf("%+v %v", x, err)
	}
}

func TestAirportBoards(t *testing.T) {
	in, err := parseHongKongBoard(fixture(t, "hkg-in.json"))
	if err != nil || len(in) != 6 {
		t.Fatalf("%d arrivals, %v", len(in), err)
	}
	if s := in[0]; s.T != unix("2026-12-25T15:25:00Z") || s.Now != unix("2026-12-25T16:27:00Z") || s.State != "arrived" || s.Call != "HKE647" || s.City != "Tokyo" && s.City != "Narita" || s.Belt != "13" {
		t.Errorf("%+v", s)
	}
	if s := in[4]; s.No[0] != "CX 636" || s.Now != unix("2026-12-25T16:09:00Z") || s.Line == "" {
		t.Errorf("%+v", s)
	}
	out, err := parseHongKongBoard(fixture(t, "hkg-out.json"))
	if err != nil || out[1].State != "expected" || out[1].Now != unix("2026-12-27T02:00:00Z") || out[0].State != "left" || out[2].Call != "CRK35" || out[4].Place[0] != "LHR" {
		t.Errorf("%+v %v", out, err)
	}
	in, out, err = parseAvinor(fixture(t, "avinor.xml"))
	if err != nil || len(in) != 6 || len(out) != 0 {
		t.Fatalf("%d in, %d out, %v", len(in), len(out), err)
	}
	if s := in[1]; s.No[0] != "DY1829" || s.State != "landed" || s.T != unix("2026-12-26T22:15:00Z") || s.Line == "" || s.Belt != "7" || s.City != "Lanzarote" {
		t.Errorf("%+v", s)
	}
	in, out = parseTaoyuan(fixture(t, "taoyuan.txt"), unix("2026-12-27T00:30:00Z"))
	if len(out) != 1 || !slices.Equal(out[0].No, []string{"VN 579", "CI 9123"}) || out[0].State != "left" || out[0].City != "Hanoi" || out[0].Gate != "D10" || out[0].Hall != "T2" {
		t.Errorf("departures: %+v", out)
	}
	if len(in) != 7 || in[0].State != "late" || in[1].State != "expected" || in[1].Now-in[1].T != 900 || in[2].State != "due" || in[2].Type != "A330-343" || in[2].Belt != "3" || len(in[2].No) != 2 {
		t.Errorf("arrivals: %+v", in)
	}
	for _, code := range BoardAirports() {
		if aero.Get().Airport(code) == nil {
			t.Errorf("no airport %s", code)
		}
	}
}

// On a day of high air pressure a plane that is about to land reports that it
// is below the sea.
func TestNoPlaneFliesBelowTheSea(t *testing.T) {
	f, err := ParseOpenSky([]byte(`{"time":1000,"states":[["06a1b2","QTR5U   ","Qatar",998,998,51.55,25.3,-68.58,false,70,160,-3.3,null,null,null,false,0]]}`))
	if err != nil || len(f.Alt) != 1 || *f.Alt[0] != 0 {
		t.Errorf("the picture of the world has it at %+v, %v", f, err)
	}
	l, err := parseHeard([]byte(`{"ac":[{"hex":"06a1b2","flight":"QTR5U","alt_baro":-225,"lat":25.3,"lon":51.55,"gs":136,"track":160,"seen_pos":1}]}`))
	if err != nil || len(l) != 1 {
		t.Fatal(l, err)
	}
	if p := planeOf(l[0], 1000); *p.Feet != 0 || p.Ground {
		t.Errorf("the followed plane is at %v feet, on the ground: %v", *p.Feet, p.Ground)
	}
	if s := skyOf(l, 1000); len(s.AC) != 1 || *s.AC[0].FL != 0 {
		t.Errorf("the picture from near has %+v", s.AC)
	}
	p, err := parsePath([]byte(`{"icao24":"06a1b2","callsign":"QTR5U","path":[[900,25.4,51.5,304,160,false],[990,25.31,51.55,-304,160,false]]}`))
	if err != nil || len(p.Line) != 2 || p.Line[1][3] != 0 {
		t.Errorf("its way is %+v, %v", p, err)
	}
}

// Over the sea and in much of the world a plane is heard only now and then,
// and not every message tells everything.
func TestAFollowedPlaneIsRemembered(t *testing.T) {
	const hex = "8a02c3"
	m := memory{last: map[string]*Plane{}, whole: map[string]*Plane{}}
	num := func(v float64) *float64 { return &v }
	hear := func(now int64, gs, track *float64, feet float64) *Plane {
		return m.add(hex, &Plane{T: now, Hex: hex, Heard: true, Call: "GIA838", Feet: num(feet), GS: gs, Track: track, Lat: num(-5), Lon: num(106), Age: 4}, now)
	}
	if p := m.add(hex, nil, 900); p.Heard || p.Lat != nil || p.Route == nil || p.T != 900 {
		t.Errorf("nobody has ever heard it, and still: %+v", p)
	}
	hear(1000, num(336), num(341), 12749)
	if p := hear(1100, nil, nil, 16900); !p.Heard || p.GS == nil || *p.GS != 336 || p.Track == nil || *p.Track != 341 || p.VS != nil || *p.Feet != 16900 {
		t.Errorf("a short message: %+v", p)
	}
	if p := m.add(hex, nil, 1160); p.Heard || p.at() != 1096 || p.T != 1160 || *p.Feet != 16900 || *p.GS != 336 {
		t.Errorf("then silence: %+v", p)
	}
	if p := hear(1300, nil, nil, 21000); p.GS != nil || p.Track != nil {
		t.Errorf("a speed of five minutes ago passes for the present one: %+v", p)
	}
	if p := m.add("ffffff", nil, 1300); p.Lat != nil {
		t.Errorf("another plane is mistaken for it: %+v", p)
	}
	// The other network has heard it later, and at another height.
	way := &Path{Hex: hex, Call: "GIA838", Line: [][5]float64{{1300, -5.5, 106, 6400, 0}, {1500, -5.1, 105.9, 7315, 0}, {1540, -5.05, 105.88, 7620, 0}}}
	m.last[hex].Reg = "PK-GMW"
	m.trace(way, 1600)
	p := m.add(hex, nil, 1610)
	if p.Heard || !p.Rough || p.at() != 1540 || math.Round(*p.Feet) != 25000 || p.Reg != "PK-GMW" || p.GS == nil || *p.GS < 380 || *p.GS > 420 || *p.Track < 340 || *p.Track > 350 {
		t.Errorf("the end of its way: %+v", p)
	}
	if hear(1650, num(420), num(345), 26000); m.last[hex].Rough {
		t.Error("what is heard now must count more than the way of before")
	}
	if m.trace(way, 1660); m.last[hex].Rough {
		t.Error("an older end of the way has replaced what was heard since")
	}
	if p := m.add(hex, nil, 1650+7*3600); p.Lat != nil || len(m.last)+len(m.whole) != 0 {
		t.Errorf("seven hours later it is still remembered: %+v", p)
	}
}

// What a plane does not tell stays unknown, and is no nought. Without a height
// it flies if it moves like a plane.
func TestAHeightThatNobodySentIsUnknown(t *testing.T) {
	state := func(call string, height, gps, speed any) []any {
		return []any{"06a1b2", call, "Qatar", 998, 998, 96.11, 16.98, height, false, speed, 160, 0, nil, gps, nil, false, 0}
	}
	body, _ := json.Marshal(map[string]any{"time": 1000, "states": [][]any{
		state("ABY970", nil, nil, 200),       // in the air, and its height is missing
		state("DAL9937", nil, nil, 0),        // at the gate
		state("KLM1", nil, 9000, 230),        // its height by GPS
		state("AFR2", 3000, 3100, nil),       // no speed
		state("AIC2356", 10972.8, 10012, 13), // its GPS is jammed
		state("HBAL846", 20360, 21320, 2),    // a balloon
		state("TTW253", 36850, 36636, 194),   // misread
	}})
	f, err := ParseOpenSky(body)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal([]any{f.Call, f.Alt, f.Speed})
	if want := `[["ABY970","KLM1","AFR2","HBAL846","TTW253"],[null,9000,3000,20360,null],[200,230,null,2,194]]`; string(b) != want {
		t.Errorf("the picture of the world:\n%s\nwant\n%s", b, want)
	}

	l, err := parseHeard([]byte(`{"ac":[
		{"hex":"400001","flight":"GBSLK","lat":51.5,"lon":0.1,"gs":82,"seen_pos":3},
		{"hex":"400002","flight":"GPARK","lat":51.5,"lon":0.1,"gs":3,"seen_pos":3},
		{"hex":"400003","flight":"GGPS","alt_geom":4200,"lat":51.5,"lon":0.1,"seen_pos":3},
		{"hex":"400004","flight":"GTAXI","alt_baro":"ground","lat":51.5,"lon":0.1,"gs":12,"seen_pos":3}]}`))
	if err != nil {
		t.Fatal(err)
	}
	s := skyOf(l, 1000)
	if len(s.AC) != 2 || s.AC[0].Call != "GBSLK" || s.AC[0].FL != nil || s.AC[1].Call != "GGPS" || *s.AC[1].FL != 42 {
		t.Errorf("the picture from near has %+v", s.AC)
	}
	if p := planeOf(l[0], 1000); p.Ground || p.Feet != nil {
		t.Errorf("a plane that sends no height stands on the ground: %+v", p)
	}
	if p := planeOf(l[3], 1000); !p.Ground {
		t.Error("a plane that taxies flies")
	}
	p, err := parsePath([]byte(`{"icao24":"06a1b2","callsign":"QTR5U","path":[[900,25.4,51.5,3040,160,false],[950,25.35,51.52,null,160,false],[990,25.31,51.55,2740,160,false]]}`))
	if err != nil || len(p.Line) != 2 || p.Line[1][3] != 2740 {
		t.Errorf("its way is %+v, %v", p, err)
	}
}
