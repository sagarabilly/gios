package safety

import (
	"regexp"
	"strings"
	"testing"

	"gios/internal/geo"
)

var dialled = regexp.MustCompile(`^[+#*\d][\d\s\-/()]*(?: ext\. \d+)?$`)

// TestNumbersAreWhole guards the one list in GIOS where a slip could hurt
// someone: every number can be dialled, and every one names its source.
func TestNumbersAreWhole(t *testing.T) {
	l := All()
	g, err := geo.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Countries) < 225 || l.Checked == "" {
		t.Fatalf("only %d countries, checked %q", len(l.Countries), l.Checked)
	}
	for id, s := range l.Sources {
		if s.Name == "" || !strings.HasPrefix(s.URL, "https://") {
			t.Errorf("source %s: %+v", id, s)
		}
	}
	from := func(iso, n, src string) {
		if _, ok := l.Sources[src]; !ok {
			t.Errorf("%s %s: unknown source %q", iso, n, src)
		}
		if !dialled.MatchString(n) {
			t.Errorf("%s: %q cannot be dialled", iso, n)
		}
	}
	for iso, e := range l.Countries {
		if g.ByISO3(iso) == nil {
			t.Errorf("GIOS has no country %s", iso)
		}
		for kind, ns := range e.Core {
			if kind != "any" && kind != "police" && kind != "ambulance" && kind != "fire" {
				t.Errorf("%s: unknown service %q", iso, kind)
			}
			for _, n := range ns {
				if len(n.By) == 0 {
					t.Errorf("%s: nobody vouches for %s", iso, n.N)
				}
				for _, b := range n.By {
					from(iso, n.N, b)
				}
			}
		}
		for _, x := range append(append([]Line{}, e.More...), e.Differ...) {
			from(iso, x.N, x.Src)
			if x.For == "" {
				t.Errorf("%s %s: for what?", iso, x.N)
			}
		}
	}
}

// TestKnownNumbers pins what the official pages of the countries on the front
// row say, so that a new run of the tool cannot change it unnoticed.
func TestKnownNumbers(t *testing.T) {
	want := map[string]map[string]string{
		"USA": {"any": "911"}, "IND": {"any": "112"}, "NGA": {"any": "112"}, "MEX": {"any": "911"}, "RUS": {"any": "112"}, "BGD": {"any": "999"},
		"CHN": {"police": "110", "ambulance": "120", "fire": "119"},
		"JPN": {"police": "110", "ambulance": "119", "fire": "119"},
		"IDN": {"police": "110", "ambulance": "118", "fire": "113"},
		"BRA": {"police": "190", "ambulance": "192", "fire": "193"},
		"PAK": {"police": "15"},
		"GBR": {"any": "999"}, "AUS": {"any": "000"}, "CAN": {"any": "911"}, "SAU": {"any": "911"}, "TUR": {"any": "112"}, "NZL": {"any": "111"},
		"DEU": {"police": "110", "ambulance": "112", "fire": "112"},
		"FRA": {"any": "112", "police": "17", "ambulance": "15", "fire": "18"},
		"ITA": {"police": "112", "ambulance": "118", "fire": "115"},
		"KOR": {"police": "112", "ambulance": "119", "fire": "119"},
		"ARG": {"police": "911", "ambulance": "107", "fire": "100"},
		"ZAF": {"any": "112", "police": "10111", "ambulance": "10177"},
	}
	for _, iso := range geo.Theatres {
		if e := All().Countries[iso]; e == nil || len(e.Core) == 0 {
			t.Errorf("nothing for %s", iso)
		}
	}
	for iso, core := range want {
		for kind, n := range core {
			found := false
			for _, x := range All().Countries[iso].Core[kind] {
				found = found || x.N == n
			}
			if !found {
				t.Errorf("%s %s: want %s, have %+v", iso, kind, n, All().Countries[iso].Core)
			}
		}
	}
	if iso := BySlug("japan"); len(iso) != 1 || iso[0] != "JPN" {
		t.Errorf("japan is %v", iso)
	}
}

func TestLiveWording(t *testing.T) {
	body := `<h2 id="x">Entry</h2><p>No.</p><h3>Emergency services in Japan</h3><p>Ambulance and fire: 119</p><ul><li>Police: 110</li></ul><p>Calls may&nbsp;not be answered in <b>English</b>.</p><h2>Next</h2><p>No.</p>`
	got := Lines(body)
	want := []string{"Ambulance and fire: 119", "Police: 110", "Calls may not be answered in English."}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("%q", got)
	}
	if Lines("<h2>Other</h2>") != nil {
		t.Error("found a section that is not there")
	}
}
