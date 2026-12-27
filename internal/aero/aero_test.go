package aero

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"strings"
	"testing"
	"time"
)

func names(r []*Airport) string {
	out := []string{}
	for _, a := range r {
		out = append(out, a.IATA)
	}
	return strings.Join(out, " ")
}

func TestTheTableInsideTheProgram(t *testing.T) {
	a := Get()
	if a.Len() < 600000 || len(a.Airports) < 3800 || len(a.Airlines) < 5000 {
		t.Fatalf("%d call signs, %d airports, %d airlines", a.Len(), len(a.Airports), len(a.Airlines))
	}
	if cgk := a.Airport("cgk"); cgk == nil || cgk.ICAO != "WIII" || cgk.ISO2 != "ID" || cgk.Lat > -6 || a.Airport("WIII") != cgk {
		t.Errorf("Jakarta's airport: %+v", cgk)
	}
	if g := a.Airline("GIA402"); g == nil || g.IATA != "GA" || !strings.Contains(g.Name, "Garuda") {
		t.Errorf("GIA is %+v", g)
	}
	for _, private := range []string{"N123AB", "PKABC", "DEABC", "", "GIA", "GIAX2"} {
		if a.Airline(private) != nil {
			t.Errorf("%q was given an airline", private)
		}
	}
	if a.Route("ZZZ9999") != nil || a.Route("") != nil || a.Route("much too long") != nil {
		t.Error("an unknown call sign has a route")
	}
	// Every call sign is found again, and its airports exist.
	n := a.Len()
	for i := 0; i < n; i += 997 {
		call := strings.TrimRight(string(a.Calls[i*wide:(i+1)*wide]), "\x00")
		if r := a.Route(strings.ToLower(call)); len(r) < 2 {
			t.Fatalf("%s has the route %q", call, names(r))
		}
	}
}

func TestAirlinesHaveTheirPresentNames(t *testing.T) {
	a := Get()
	for icao, n := range renamed {
		l := a.Airline(icao + "1")
		if l == nil {
			t.Errorf("%s is not in the table", icao)
		} else if n.IATA+n.Name == "" || n.IATA != "" && (len(n.IATA) != 2 || l.IATA != n.IATA) || n.Name != "" && l.Name != n.Name {
			t.Errorf("%s should be %+v and is %+v", icao, n, *l)
		}
	}
	// What is on the ticket leads to the call sign of the company that flies it.
	for ticket, call := range map[string]string{"LA3445": "TAM3445", "LA 2012": "LPE2012", "JH117": "FDA117", "PA200": "ABQ200", "FR1": "RYR1"} {
		if l := a.CallsFor(ticket); l[0] != call {
			t.Errorf("%s leads to %v", ticket, l)
		}
	}
}

func sample(t *testing.T) *Table {
	t.Helper()
	a := &Table{Built: 1}
	place := func(code, iata string, lat, lon float64) Airport {
		return Airport{ICAO: code, IATA: iata, Name: iata, Lat: lat, Lon: lon}
	}
	a.Airlines = []Airline{{"GIA", "GA", "Garuda"}, {"QQQ", "GA", "Other"}, {"SIA", "SQ", "Singapore"}}
	a.fill(map[string]Airport{
		"WIII": place("WIII", "CGK", -6.126, 106.656), "WADD": place("WADD", "DPS", -8.748, 115.167), "WSSS": place("WSSS", "SIN", 1.350, 103.994),
	}, map[string]string{"GIA402\x00\x00": "WIII-WADD", "GIA1\x00\x00\x00\x00": "WADD-WIII-WSSS", "SIA9\x00\x00\x00\x00": "WSSS-KXXX", "SIA7\x00\x00\x00\x00": "WSSS-WIII-WSSS"})
	return a
}

func TestLegs(t *testing.T) {
	a := sample(t)
	leg := func(call string, lat, lon, track float64) string {
		from, to := a.Leg(call, lat, lon, track)
		if from == nil {
			return ""
		}
		return from.IATA + " " + to.IATA
	}
	for _, c := range []struct {
		call            string
		lat, lon, track float64
		want            string
	}{
		{"GIA402", -7.2, 111, 105, "CGK DPS"},
		{"GIA402", -7.2, 111, 285, ""},          // it flies the other way
		{"GIA402", 35, 139, 105, ""},            // it is over Japan
		{"GIA402", -6.2, 106.7, 285, "CGK DPS"}, // just off the ground, still turning
		{"GIA1", -7.2, 111, 285, "DPS CGK"},     // the first of two legs
		{"GIA1", -2, 105.2, 350, "CGK SIN"},     // the second
		{"SIA7", -2, 105.2, 160, "SIN CGK"},     // out
		{"SIA7", -2, 105.2, 340, "CGK SIN"},     // and back
		{"SIA9", 1, 104, 10, ""},                // one end is not known
	} {
		if got := leg(c.call, c.lat, c.lon, c.track); got != c.want {
			t.Errorf("%s at %v,%v heading %v: %q, want %q", c.call, c.lat, c.lon, c.track, got, c.want)
		}
	}
	if got := a.CallsFor("ga 402"); strings.Join(got, " ") != "GIA402 QQQ402 GA402" {
		t.Errorf("GA 402 may be %v", got)
	}
	if got := a.CallsFor("sia-9"); strings.Join(got, " ") != "SIA9" {
		t.Errorf("sia-9 may be %v", got)
	}
}

func TestPackAndBuild(t *testing.T) {
	b, err := sample(t).Pack()
	if err != nil {
		t.Fatal(err)
	}
	a, err := Unpack(b)
	if err != nil || names(a.Route("GIA1")) != "DPS CGK SIN" || a.Airport("SIN") == nil {
		t.Fatalf("%v %v", a, err)
	}
	for _, bad := range [][]byte{nil, []byte("<html>"), b[:len(b)/2]} {
		if _, err := Unpack(bad); err == nil {
			t.Error("a damaged table was accepted")
		}
	}
	var buf bytes.Buffer
	z := gzip.NewWriter(&buf)
	f := tar.NewWriter(z)
	text := "\ufeffCallsign,Code,Number,AirlineCode,AirportCodes\r\nGIA402,GA,402,GIA,WIII-WADD\r\n"
	f.WriteHeader(&tar.Header{Name: "standing-data-main/routes/schema-01/G/GIA-all.csv", Size: int64(len(text)), Typeflag: tar.TypeReg, ModTime: time.Unix(1e9, 0)})
	f.Write([]byte(text))
	f.Close()
	z.Close()
	// A tiny archive is not the whole one: it must not replace a good table.
	if _, err := Build(&buf); err == nil || !strings.Contains(err.Error(), "1 routes") {
		t.Errorf("a tiny archive gave %v", err)
	}
}

func BenchmarkUnpack(b *testing.B) {
	for b.Loop() {
		if _, err := Unpack(baked); err != nil {
			b.Fatal(err)
		}
	}
}
