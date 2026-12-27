package sources

import (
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
	if a := s.AC[0]; a.Call != "SJV908" || a.Type != "A320" || a.FL != 268 || *a.VS != 1088 || a.Org != "WIII" || s.Ports[a.Dst] == nil || a.Emerg || a.Mil {
		t.Errorf("%+v", a)
	}
	p := planeOf(l[0], 1)
	if !p.Heard || p.About != "AIRBUS A-320" || p.Reg != "PK-SAG" || p.Feet != 26825 || *p.Set != 36000 || *p.Out != -20 || p.Airline == nil || p.Airline.ICAO != "SJV" || len(p.Route) < 2 || p.Org != "WIII" {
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
	if s := in[1]; s.No[0] != "DY1829" || s.State != "landed" || s.T != unix("2026-12-26T22:15:00Z") || s.Line == "" || s.Belt != "7" || s.City != "Lanzarote Island" {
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
