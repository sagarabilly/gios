package sources

import (
	"math"
	"testing"
)

func TestWhereShipsGo(t *testing.T) {
	l, err := parseRegister(fixture(t, "havens.json"))
	if err != nil {
		t.Fatal(err)
	}
	r := newRegister(l)
	for _, c := range []struct {
		typed  string
		length float64
		want   string
	}{
		{"RUULU", 200, "RUULU"}, {"RU ULU", 20, "RUULU"}, {"NL RTM>NO MON", 150, "NOMON"}, {"FIHEL FIMHQ SESTO", 90, "SESTO"}, {"RULED=>FIHMN", 90, "FIHMN"}, // codes
		{"AALESUND", 20, "NOAES"}, {"TROMSOE", 20, "NOTOS"}, {"MAALOEY", 20, "NOMAY"}, {"KEMI", 20, "FIKEM"}, {"HELSINGFORS", 20, "FIHEL"}, {"BERGEN", 20, "NOBGO"}, {"PORT OF ROTTERDAM", 300, "NLRTM"}, {"DRAUGEN", 200, "XZDRA"}, // names
		{"HOUSTON", 250, "USHOU"}, {"HOUSTON", 20, ""}, // only a large ship crosses an ocean
		{"DEPOT", 20, ""}, {"FISKE", 20, ""}, {"FISHFARMS CH16", 20, ""}, {"NLRTM>FOR ORDERS", 200, ""}, {"", 200, ""}, {"E", 20, ""}, // not a goal
	} {
		h := r.goal(&ship{lat: 61, lon: 4.5, dest: c.typed, length: c.length})
		got := ""
		if h != nil {
			got = h.Code
		}
		if got != c.want {
			t.Errorf("%q leads to %q, want %q", c.typed, got, c.want)
		}
	}
	env := sunday()
	for code, want := range map[string]Goal{"RUULU": {Name: "Ust-Luga", ISO3: "RUS"}, "FIHEL": {Name: "Helsinki", ISO3: "FIN"}, "IDJKT": {Name: "Jakarta", ISO3: "IDN"}, "XZDRA": {Name: "Draugen"}} {
		if g := r.code[code].goal(env); g.Name != want.Name || g.ISO3 != want.ISO3 || (g.At == nil) != (code == "FIHEL") {
			t.Errorf("%s: %+v", code, g)
		}
	}
	var nobody *register
	if nobody.goal(&ship{dest: "RUULU"}) != nil {
		t.Error("a goal without a register")
	}
}

// What the ships feed sends names each goal once.
func TestGoalsTravelWithTheShips(t *testing.T) {
	l, _ := parseRegister(fixture(t, "havens.json"))
	s := newSea()
	s.reg = newRegister(l)
	env := sunday()
	now := env.Now().Unix()
	for i, dest := range []string{"RUULU", "RU ULU", "FOR ORDERS"} {
		s.see(int64(230000001+i), now, 0, func(x *ship) { x.lat, x.lon, x.dest, x.length = 60, 25, dest, 120 })
	}
	r, err := s.result(env, 3, "")
	if err != nil {
		t.Fatal(err)
	}
	o, _ := ships(t, r)
	if len(o.To) != 3 || o.To[0] != 0 || o.To[1] != 0 || o.To[2] != -1 || len(o.Goals) != 1 || o.Goals[0].Name != "Ust-Luga" {
		t.Errorf("%v %+v", o.To, o.Goals)
	}
}

func TestSignposts(t *testing.T) {
	for in, want := range map[string]string{"HIDALGO/PHARR": "Hidalgo/Pharr", "Hidalgo/pharr": "Hidalgo/Pharr", "Douglas (raul Hector Castro)": "Douglas (Raul Hector Castro)", "PRESIDIO PORT OF ENTRY": "Presidio Port of Entry", "Bridge of the Americas (BOTA)": "Bridge of the Americas (BOTA)", "": ""} {
		if got := signpost(in); got != want {
			t.Errorf("%q reads %q, want %q", in, got, want)
		}
	}
}

func TestSteadyHeights(t *testing.T) {
	up := func(at, metres float64) [5]float64 { return [5]float64{at, 0, 0, metres, 0} }
	// Level, one false report, then level again; a true dive stays.
	l := steady([][5]float64{up(0, 0), up(600, 9000), up(1200, 10600), up(1206, 6100), up(1800, 10600), up(2400, 10600), up(2500, 7600), up(2600, 4600), up(3600, 0)})
	if len(l) != 8 {
		t.Fatalf("%d reports are left: %v", len(l), l)
	}
	for i := 1; i < len(l); i++ {
		if math.Abs(l[i][3]-l[i-1][3])/(l[i][0]-l[i-1][0]) > 60 {
			t.Errorf("a fall no aircraft survives: %v to %v", l[i-1], l[i])
		}
	}
}
