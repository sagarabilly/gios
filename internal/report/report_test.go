package report

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"gios/internal/egress"
	"gios/internal/geo"
	"gios/internal/hub"
	"gios/internal/model"
	"gios/internal/sources"
	"gios/internal/store"
)

var sample = map[string]Fact{
	"S1": {ID: "S1", Topic: "seismic", Text: "17 earthquakes of magnitude 4.5 or more in the past 24 hours. The daily average over the past year is 21."},
	"S2": {ID: "S2", Topic: "seismic", Text: "Magnitude 6.1 earthquake at 04:12 UTC, 40 km SW of Padang, Indonesia, depth 32 km.", Level: model.Caution},
	"W1": {ID: "W1", Topic: "storms", Text: "Typhoon KOTO, winds of 1,105 knots, last reported at 12.0°N 130.5°E."},
}

func TestVerifyRefusesWhatTheFactsDoNotSay(t *testing.T) {
	good := []string{
		"A magnitude 6.1 earthquake struck 40 km southwest of Padang, Indonesia, at 04:12 UTC [S2].",
		"The past day brought 17 earthquakes of magnitude 4.5 or more, against a daily average of 21 over the past year [S1].",
		"Typhoon KOTO was last reported at 12.0°N 130.5°E [W1].",
		"Seventeen is not used here, but 17 earthquakes were recorded [S1, S2].",
	}
	for _, s := range good[:3] {
		if l, err := verify(s, sample); err != nil {
			t.Errorf("refused %q: %v", s, err)
		} else if strings.Contains(l.Text, "[") || len(l.Cites) != 1 {
			t.Errorf("citation not lifted out: %+v", l)
		}
	}
	bad := map[string]string{
		"A magnitude 6.1 earthquake struck near Padang.":                                      "no citation",
		"A magnitude 6.1 earthquake struck near Padang [S9].":                                 "a fact that does not exist",
		"A magnitude 6.4 earthquake struck near Padang [S2].":                                 "a changed number",
		"A magnitude 6.1 earthquake killed 12 people near Padang [S2].":                       "an added number",
		"Three aftershocks followed the earthquake near Padang [S2].":                         "an added number word",
		"A magnitude 6.1 earthquake struck near Padang and Medan [S2].":                       "an added place",
		"The magnitude 6.1 earthquake triggered 17 more earthquakes near Padang [S1, S2].":    "a claimed cause",
		"Typhoon KOTO led to the earthquake near Padang [W1, S2].":                            "a claimed cause",
		"Because of Typhoon KOTO, winds reached 1,105 knots [W1].":                            "a claimed cause",
		"Magnitude 32 earthquake struck Padang; experts in Jakarta expect more of them [S2].": "an added source",
	}
	for s, why := range bad {
		if _, err := verify(s, sample); err == nil {
			t.Errorf("accepted %s: %q", why, s)
		}
	}
}

func TestSentencesKeepTheirCitations(t *testing.T) {
	in := "<think>plan [S1].</think>A magnitude 6.1 quake struck at 04:12 UTC [S2]. Winds reached 34.5 knots [W1].\n- The U.S. centre issued nothing [S1]. Seventeen quakes. [S1]\nThe pass is at 10:05 UTC. It poses no danger [A2]."
	got := sentences(in)
	want := []string{"A magnitude 6.1 quake struck at 04:12 UTC [S2].", "Winds reached 34.5 knots [W1].", "The U.S. centre issued nothing [S1].", "Seventeen quakes. [S1]", "The pass is at 10:05 UTC. It poses no danger [A2]."}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

// day is a real day's list of facts.
var day = func() map[string]Fact {
	m := map[string]Fact{}
	for _, f := range [][3]string{
		{"S1", "seismic", "18 earthquakes of magnitude 4.5 or more in the past 24 hours. The daily average over the past year is 21."},
		{"S2", "seismic", "The two US tsunami warning centres issued no bulletins in the past 24 hours."},
		{"S3", "seismic", "14 volcanoes are listed as active or restless. Elevated aviation colour codes: Sheveluch (orange) and Great Sitkin (orange)."},
		{"S4", "seismic", "Magnitude 6.1 earthquake at 04:12 UTC, 40 km SW of Padang, Indonesia, depth 32 km."},
		{"W1", "storms", "Tropical Cyclone Zita: winds of 65 knots, last reported at 06:00 UTC, 340 km NW of Papeete, French Polynesia."},
		{"W2", "storms", "Blizzard Warning, Montana: in force, rated extreme by the issuing service."},
		{"W3", "storms", "Blizzard Warning, Alaska: in force, rated extreme by the issuing service."},
		{"W4", "storms", "Heat, Paraguay: warning in force, rated extreme by the issuing service."},
		{"W5", "storms", "Rain and thunderstorms, Ecuador: warning in force, rated extreme by the issuing service."},
		{"W7", "storms", "Severe weather warnings are in force in 25 countries, most of them in United States (22), Canada (6), Russia (6) and China (5)."},
		{"F1", "fire", "9 fire clusters radiated more than 1,000 MW in a single satellite pass within the past 24 hours."},
		{"F2", "fire", "Fire cluster, Ghana: 3,214 MW, exceptionally intense in one satellite pass."},
		{"F5", "fire", "42 of the 144 monitored cities are above the unhealthy air threshold (US AQI 150)."},
		{"F6", "fire", "Faisalabad, Pakistan: modelled US AQI of 477."},
		{"F7", "fire", "Lahore, Pakistan: modelled US AQI of 404."},
		{"K1", "space", "The planetary Kp index peaked at 5.7, a G2 geomagnetic storm on the NOAA scale."},
		{"K2", "space", "Solar wind speed peaked at 685 km/s and is now 631 km/s."},
		{"N4", "society", "Armed violence reports, Kyiv, Ukraine: 69 outlets."},
		{"N5", "society", "Armed violence reports, Gaza, Palestine: 61 outlets."},
		{"N9", "society", "WHO outbreak notice of 18 Dec: \"Ebola disease caused by Bundibugyo virus, Democratic Republic of the Congo\"."},
		{"M1", "trade", "On average 3.7 ships a day passed the Strait of Hormuz in the week to 20 December, against 89 usually."},
		{"A2", "ahead", "The closest asteroid pass in the next three days is 2026 YP at 1.4 lunar distances on 27 Dec 10:05 UTC. It poses no danger."},
	} {
		m[f[0]] = Fact{ID: f[0], Topic: f[1], Text: f[2]}
	}
	return m
}()

var faithful = []string{
	"Eighteen earthquakes of magnitude 4.5 or more occurred in the past 24 hours, while the daily average over the past year is 21 [S1].",
	"The two US tsunami warning centres issued no bulletins in the past 24 hours [S2].",
	"Fourteen volcanoes are listed as active or restless, with elevated aviation colour codes for Sheveluch and Great Sitkin [S3].",
	"A magnitude 6.1 earthquake struck 40 km southwest of Padang, Indonesia, at 04:12 UTC, at a depth of 32 km [S4].",
	"Tropical Cyclone Zita was last reported at 06:00 UTC with winds of 65 knots, 340 km NW of Papeete, French Polynesia [W1].",
	"Blizzard Warnings are in effect in Montana and Alaska, both rated extreme [W2, W3].",
	"Extreme heat warnings are in force in Paraguay, and rain and thunderstorms warnings in Ecuador [W4, W5].",
	"Severe weather warnings are in force in 25 countries, most of them in the United States (22), Canada (6), Russia (6) and China (5) [W7].",
	"Nine fire clusters radiated over 1,000 MW in a single satellite pass within the past 24 hours [F1].",
	"A fire cluster in Ghana radiated 3,214 MW, exceptionally intense in one satellite pass [F1, F2].",
	"Forty-two of the 144 monitored cities are above the unhealthy air threshold of US AQI 150 [F5].",
	"Modelled US AQI values stood at 477 in Faisalabad and 404 in Lahore, Pakistan [F6, F7].",
	"Faisalabad and Lahore recorded modelled US AQI values of 477 and 404 respectively [F6, F7].",
	"The planetary Kp index peaked at 5.7, indicating a G2 geomagnetic storm on the NOAA scale [K1].",
	"Solar wind speed peaked at 685 km/s and is now 631 km/s [K2].",
	"Armed violence was reported in Kyiv, Ukraine, by 69 outlets and in Gaza, Palestine, by 61 outlets [N4, N5].",
	"The WHO outbreak notice of 18 Dec names Ebola disease caused by Bundibugyo virus in the Democratic Republic of the Congo [N9].",
	"The closest asteroid pass in the next three days is 2026 YP at 1.4 lunar distances on 27 Dec 10:05 UTC. It poses no danger [A2].",
	"In the week to 20 December, an average of 3.7 ships a day passed the Strait of Hormuz, against 89 usually [M1].",
}

func TestFaithfulRewritesPass(t *testing.T) {
	passed := 0
	for _, s := range faithful {
		if _, err := verify(s, day); err != nil {
			t.Logf("refused %q: it %v", s, err)
			continue
		}
		passed++
	}
	// Refusing a good sentence only costs style: the fact's own words appear
	// instead. Too many refusals would make the model pointless, though.
	if passed < len(faithful)-1 {
		t.Errorf("%d of %d faithful sentences passed", passed, len(faithful))
	}
}

func TestDistortionsAreCaught(t *testing.T) {
	for s, why := range map[string]string{
		"Modelled US AQI values stood at 404 in Faisalabad and 477 in Lahore, Pakistan [F6, F7].":                                                    "two cities' figures swapped",
		"Lahore and Faisalabad recorded modelled US AQI values of 477 and 404 respectively [F6, F7].":                                                "two cities' figures swapped",
		"Solar wind speed peaked at 631 km/s and is now 685 km/s [K2].":                                                                              "peak and present swapped",
		"Twenty-one earthquakes of magnitude 4.5 or more occurred in the past 24 hours, while the daily average is 18 [S1].":                         "count and average swapped",
		"A magnitude 6.1 earthquake struck 32 km southwest of Padang, Indonesia, at a depth of 40 km [S4].":                                          "depth and distance swapped",
		"The two US tsunami warning centres issued bulletins in the past 24 hours [S2].":                                                             "a denial dropped",
		"No volcanoes are listed as active or restless [S3].":                                                                                        "a denial added",
		"Tropical Cyclone Zita struck Papeete, French Polynesia, with winds of 65 knots [W1].":                                                       "a landfall nobody reported",
		"Heat warnings are in force in Ecuador, and rain and thunderstorms warnings in Paraguay [W4, W5].":                                           "two countries' warnings swapped",
		"Severe weather warnings are in force in 25 countries, most of them in Canada (22), United States (6), Russia (6) and China (5) [W7].":       "two countries' counts swapped",
		"Residents of Montana should stay indoors during the Blizzard Warning [W2].":                                                                 "added advice",
		"Lahore has a modelled US AQI of 404, the worst in the world [F7].":                                                                          "an added ranking",
		"A fire cluster in Ghana radiated 3,214 MW, destroying villages [F2].":                                                                       "added damage",
		"Solar wind speed peaked at 685 km/s and is now 631 km/s, so satellites are at risk [K2].":                                                   "an added risk",
		"Eighteen earthquakes of magnitude 4.5 or more occurred in the past 24 hours, above the daily average of 21 [S1].":                           "a wrong comparison",
		"Eighteen earthquakes, more than the daily average over the past year of 21, occurred in the past 24 hours [S1].":                            "a wrong comparison",
		"Armed violence was reported in Kyiv, Ukraine, by 61 outlets and in Gaza, Palestine, by 69 outlets [N4, N5].":                                "two places' counts swapped",
		"The Ebola outbreak in the Democratic Republic of the Congo was caused by Bundibugyo virus and armed violence [N9].":                         "a cause beyond the name",
		"The planetary Kp index peaked at 5.7, which triggered a G2 geomagnetic storm [K1].":                                                         "a claimed cause",
		"Forty-four of the 144 monitored cities are above the unhealthy air threshold [F5].":                                                         "a changed number in words",
		"The closest asteroid pass in the next three days is 2026 YP at 1.4 lunar distances on 27 Dec 10:05 UTC. It could hit the Pacific [A2].":     "an added threat",
		"On average 89 ships a day passed the Strait of Hormuz in the week to 20 December, against 3.7 usually [M1].":                                "the present and the usual swapped",
		"On average 3.7 ships a day passed the Strait of Hormuz in the week to 20 December, against 89 before the war [M1].":                         "an added reason",
		"Tropical Cyclone Zita is expected to intensify over the coming days [W1].":                                                                  "an added forecast",
		"Fourteen volcanoes are erupting, with elevated aviation colour codes for Sheveluch and Great Sitkin [S3].":                                  "a stronger claim",
		"Nine fire clusters radiated more than 1,000 MW in the past 24 hours. The situation in Ghana is deteriorating after months of drought [F1].": "an uncited claim carried along",
	} {
		if l, err := verify(s, day); err == nil {
			t.Errorf("accepted %s: %q", why, l.Text)
		}
	}
	zita := map[string]Fact{"W1": {ID: "W1", Topic: "storms", Text: "Tropical Cyclone Zita has winds of 65 knots. It was last reported at 18:00 UTC, 14.9°S 148.9°W."}}
	if _, err := verify("Tropical Cyclone Zita has winds of 65 knots, last reported at 18:00 UTC, 14.9°S 14.9°W [W1].", zita); err == nil {
		t.Error("accepted a longitude that belongs to the latitude")
	}
	// Directions: "above", "below" and "exceed" only where the fact says so.
	ways := map[string]Fact{
		"S1": {ID: "S1", Topic: "seismic", Text: "There were 18 earthquakes of magnitude 4.5 or more in the past 24 hours, close to the daily average of 21 over the past year."},
		"F4": {ID: "F4", Topic: "fire", Text: "42 of the 144 monitored cities are above the unhealthy air threshold (US AQI 150)."},
		"F6": {ID: "F6", Topic: "fire", Text: "The largest temperature departure is in Irkutsk, Russia, 16°C colder than its 30-day average for this hour."},
	}
	for text, fine := range map[string]bool{
		"18 earthquakes of magnitude 4.5 or more occurred in the past 24 hours, exceeding the daily average of 21 [S1].": false,
		"18 earthquakes of magnitude 4.5 or more occurred in the past 24 hours, below the daily average of 21 [S1].":     false,
		"Forty-two of the 144 monitored cities exceed the unhealthy air threshold (US AQI 150) [F4].":                    true,
		"Forty-two of the 144 monitored cities are below the unhealthy air threshold (US AQI 150) [F4].":                 false,
		"The largest temperature departure is in Irkutsk, Russia, 16°C below its 30-day average for this hour [F6].":     true,
		"The largest temperature departure is in Irkutsk, Russia, 16°C above its 30-day average for this hour [F6].":     false,
	} {
		if _, err := verify(text, ways); (err == nil) != fine {
			t.Errorf("%q: %v", text, err)
		}
	}
	// Every pair of different figures in every faithful sentence, swapped.
	tried, missed := 0, 0
	for _, s := range faithful {
		body := citeRe.FindStringIndex(s)
		if _, err := verify(s, day); err != nil {
			continue
		}
		at := regexp.MustCompile(`\d+(?:[.,:]\d+)*`).FindAllStringIndex(s[:body[0]], -1)
		for i := range at {
			for j := i + 1; j < len(at); j++ {
				a, b := s[at[i][0]:at[i][1]], s[at[j][0]:at[j][1]]
				if a == b {
					continue
				}
				tried++
				bad := s[:at[i][0]] + b + s[at[i][1]:at[j][0]] + a + s[at[j][1]:]
				if _, err := verify(bad, day); err == nil {
					missed++
					t.Logf("missed %q", bad)
				}
			}
		}
	}
	if tried < 25 || missed > 0 {
		t.Errorf("%d of %d swapped figures slipped through", missed, tried)
	}
}

func TestReviewLeavesNoLooseEnds(t *testing.T) {
	good, bad := review("Tropical Cyclone Zita has reached Tahiti [W1]. It has winds of 65 knots [W1]. Heat warnings are in force in Paraguay [W4].", day)
	if len(good) != 1 || len(bad) != 2 || !strings.Contains(bad[1].Why, "left out") {
		t.Errorf("good %+v bad %+v", good, bad)
	}
	all := complete(good, []Fact{day["W1"], day["W2"], day["W4"]})
	if len(all) != 3 || all[0].AI || all[0].Text != day["W1"].Text || !all[2].AI {
		t.Errorf("facts went missing: %+v", all)
	}
}

// The model takes 3 GB at a moment nobody chose, so it starts only where there
// is room. The report is then written by rules, and says why.
func TestTheModelNeedsRoom(t *testing.T) {
	defer func() { freeMemory = available }()
	l := &local{bin: filepath.Join(t.TempDir(), "missing"), log: t.Logf}
	freeMemory = func() uint64 { return 3 << 30 }
	if _, err := l.start(context.Background()); err == nil || !strings.Contains(err.Error(), "only 3.0 GB of memory was free") {
		t.Errorf("a full computer: %v", err)
	}
	for _, free := range []uint64{0, 6 << 30} { // not known, or enough
		freeMemory = func() uint64 { return free }
		if _, err := l.start(context.Background()); err == nil || strings.Contains(err.Error(), "memory") {
			t.Errorf("%d bytes free: %v", free, err)
		}
	}
	if m := available(); runtime.GOOS == "windows" && (m < 1<<20 || m > 1<<43) {
		t.Errorf("%d bytes free cannot be right", m)
	}
}

func TestModelIsNoticedWithoutARestart(t *testing.T) {
	dir := t.TempDir()
	d := NewDesk(nil, nil, dir, t.Logf)
	if s := d.Status(); s.AI {
		t.Fatal("found a model in an empty folder")
	}
	exe := "llama-server"
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	for _, p := range []string{filepath.Join(dir, "llama", exe), filepath.Join(dir, "model", "Tiny-1B.gguf")} {
		if err := errors.Join(os.MkdirAll(filepath.Dir(p), 0o755), os.WriteFile(p, []byte("x"), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	if s := d.Status(); !s.AI || s.Model != "Tiny-1B" {
		t.Errorf("a new model was not noticed: %+v", s)
	}
	if err := os.RemoveAll(filepath.Join(dir, "model")); err != nil {
		t.Fatal(err)
	}
	if s := d.Status(); s.AI || s.Model != "" {
		t.Errorf("a deleted model is still offered: %+v", s)
	}
}

func TestNumberWords(t *testing.T) {
	for in, want := range map[string]string{"forty-two cities": "42", "one hundred and forty-four cities": "144", "two thousand five hundred": "2500", "twenty five of them": "25", "eighteen": "18", "a hundred": ""} {
		if got := tokens(in)[0].num; got != want {
			t.Errorf("%q read as %q, want %q", in, got, want)
		}
	}
	if l := tokens("sixty and three"); l[0].num != "60" || l[len(l)-1].num != "3" {
		t.Errorf("two numbers ran together: %+v", l)
	}
}

func TestComposePutsTheSeriousFirst(t *testing.T) {
	facts := []Fact{
		{ID: "S1", Topic: "seismic", Text: "Quiet day.", key: true},
		{ID: "S2", Topic: "seismic", Text: "Large earthquake.", Level: model.Warning, key: true},
		{ID: "S3", Topic: "seismic", Text: "Another one.", Level: model.Caution, key: true},
		{ID: "W1", Topic: "storms", Text: "A storm.", Level: model.Caution, key: true},
		{ID: "W2", Topic: "storms", Text: "Not for the top.", Level: model.Warning},
	}
	r := Compose(facts)
	var ids []string
	for _, l := range r.Summary {
		ids = append(ids, l.Cites...)
	}
	if strings.Join(ids, " ") != "S2 S3 W1" || r.Level != model.Warning {
		t.Errorf("summary %v at level %d", ids, r.Level)
	}
	if len(r.Sections) != 2 || len(r.Sections[0].Lines) != 3 {
		t.Errorf("sections %+v", r.Sections)
	}
}

func TestEachPlaceIsNamedOnce(t *testing.T) {
	var l []*event
	for _, x := range []struct {
		id, title string
		n         float64
	}{
		{"a", "Armed violence reports, Kyiv", 69}, {"b", "Armed violence reports, Moscow", 60}, {"c", "Armed violence reports, Moscow", 59}, {"d", "Protest reports, Gaza", 23},
		{"e", "Armed violence reports, Gaza", 20}, {"f", "Protest reports, Gaza", 9}, {"g", "Armed violence reports, Goma", 8}, {"h", "Armed violence reports, Bamako", 7},
	} {
		l = append(l, &event{ID: x.id, Title: x.title, Mag: x.n})
	}
	if got, first := busiest(l, "Armed violence reports, "); strings.Join(got, ", ") != "Kyiv (69 outlets), Moscow (60 outlets), Gaza (20 outlets), Goma (8 outlets)" || first != "a" {
		t.Errorf("%q, first %q", got, first)
	}
	if got, first := busiest(l, "Protest reports, "); len(got) != 1 || first != "d" {
		t.Errorf("%q, first %q", got, first)
	}
}

func TestEachCountryIsNamedOnce(t *testing.T) {
	const sau, ecu, uk, aus = "Saudi Arabia", "Ecuador", "United Kingdom", "Australia"
	many := []spot{}
	for _, n := range strings.Fields("A B C D E F G H") {
		many = append(many, spot{n, sau})
	}
	for want, l := range map[string][]spot{
		"Saudi Arabia (Mecca and Tabuk)":                                  {{"Mecca", sau}, {"Tabuk", sau}, {"Mecca", sau}},
		"Ecuador (Napo and elsewhere) and Nevada":                         {{"", ecu}, {"Napo", ecu}, {"Nevada", ""}, {"Nevada", ""}},
		"Scotland, United Kingdom and Ecuador":                            {{"Scotland", uk}, {"", ecu}, {"", ecu}},
		"the United Kingdom (Scotland and Wales) and Mecca, Saudi Arabia": {{"Scotland", uk}, {"Mecca", sau}, {"Wales", uk}},
		"Saudi Arabia (A, B, C, D, E, F and 2 more places)":               many,
		"Australia (Queensland and Western Australia)":                    {{"Queensland", aus}, {"Western Australia", aus}},
		"Western Australia and Ecuador":                                   {{"Western Australia", aus}, {"", ecu}},
	} {
		if got := join(spots(l)); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

func TestAFireBeginsASentence(t *testing.T) {
	for title, want := range map[string]string{
		"Fire cluster, 25 km N of Tamale, Ghana": "A fire cluster 25 km N of Tamale, Ghana,",
		"Wildfire, near Bor, South Sudan":        "A wildfire near Bor, South Sudan,",
		"Wildfire in Central African Republic":   "A wildfire in the Central African Republic",
		"Fire cluster, Ghana":                    "A fire cluster in Ghana",
		"Hutchinson Wildfire, Hutchinson, Texas": "The Hutchinson Wildfire, Hutchinson, Texas",
	} {
		if got := theFire(title); got != want {
			t.Errorf("%q: %q, want %q", title, got, want)
		}
	}
}

// TestTheDayIsClosed takes the desk past midnight UTC with a set clock. There
// is nothing in the record, as on a first launch without internet.
func TestTheDayIsClosed(t *testing.T) {
	world, err := geo.Load()
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "gios.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	at := func(day, h, m int) time.Time { return time.Date(2026, 12, day, h, m, 0, 0, time.UTC) }
	clock := at(24, 23, 59)
	env := &sources.Env{HTTP: egress.New(), Geo: world, Store: st, Now: func() time.Time { return clock }}
	d := NewDesk(hub.New(env, t.Logf), env, t.TempDir(), t.Logf)
	read := func(day string) *Report {
		b, _ := st.Report(day)
		var r Report
		if b == nil || json.Unmarshal(b, &r) != nil {
			return nil
		}
		return &r
	}

	d.make(context.Background(), false)
	if r := read("2026-12-24"); r == nil || r.Final || len(r.Summary) == 0 {
		t.Fatalf("a report during the day: %+v", r)
	}
	due := func(what string, when time.Time, launched, closing, opening bool) {
		t.Helper()
		if c, o := d.due(when, launched); c != closing || o != opening {
			t.Errorf("%s, %s: closing %v, opening %v", what, when.Format("2 Jan 15:04"), c, o)
		}
	}
	due("today has one", at(24, 23, 59), true, false, false)
	due("feeds may still be sending the last of yesterday", at(25, 0, 2), false, false, false)
	due("time to close", at(25, 0, 3), false, true, false)
	due("time to close", at(25, 0, 59), false, true, false)
	due("one report is enough, also after a launch", at(25, 0, 30), true, true, false)
	due("slept through the closing", at(25, 1, 0), false, false, true)
	due("slept until the afternoon", at(25, 14, 0), false, false, true)
	due("slept for days", at(28, 9, 0), false, false, true)
	clock = at(25, 0, 3)
	d.make(context.Background(), true)
	r := read("2026-12-24")
	if r == nil || !r.Final || r.At != clock.Unix() || r.From != clock.Unix()-86400 {
		t.Fatalf("the closing report: %+v", r)
	}
	if read("2026-12-25") != nil {
		t.Error("the closing report belongs to the day it closes")
	}
	due("closed already", at(25, 0, 10), false, false, false)
	due("closed already, also after a launch", at(25, 0, 40), true, false, false)
	due("the closing report is the latest", at(25, 9, 0), false, false, false)
	due("a launch later that day", at(25, 9, 0), true, false, true)
	due("the next midnight", at(26, 0, 3), false, true, false)
	// With no feed heard, nothing may be called quiet or absent.
	if len(r.Sections) != 1 || r.Sections[0].ID != "gaps" || r.Level != model.Caution || !strings.HasPrefix(r.Summary[0].Text, "No feed has answered lately") {
		t.Errorf("a report about nothing: %+v", r)
	}
}

// TestOpenEventsStayInTheReport: the last bulletin about a storm or a flood may
// be older than the day the report tells of. While it is open, it goes on.
func TestOpenEventsStayInTheReport(t *testing.T) {
	const now = 1798149600
	world, err := geo.Load()
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "gios.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var events []*model.Event
	for _, e := range []struct {
		name   string
		kind   model.Kind
		silent int64 // hours
		open   bool
	}{
		{"Tropical Cyclone Ana", model.Storm, 30, true}, {"Tropical Cyclone Bob", model.Storm, 30, false}, {"Tropical Cyclone Cid", model.Storm, 10, false},
		{"Flood in Peru", model.Flood, 90, true}, {"Flood in Chile", model.Flood, 90, false},
	} {
		events = append(events, &model.Event{ID: "gdacs:" + e.name, Src: "gdacs", Kind: e.kind, Title: e.name, T0: now - 6*86400, T1: now - e.silent*3600, Open: e.open, Geo: true, Lat: -15, Lon: -75, Mag: 65, Unit: "kts", Props: map[string]any{"alert": "orange"}})
	}
	if err := st.PutEvents(events); err != nil {
		t.Fatal(err)
	}
	env := &sources.Env{HTTP: egress.New(), Geo: world, Store: st, Now: func() time.Time { return time.Unix(now, 0) }}
	h := hub.New(env, t.Logf)
	if err := h.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	p := &pack{h: h, env: env, now: now, from: now - 86400, n: map[string]int{}}
	p.storms()
	said := ""
	for _, f := range p.facts {
		said += f.Text + "\n"
	}
	for name, want := range map[string]bool{"Ana": true, "Bob": false, "Cid": true, "Peru": true, "Chile": false} {
		if strings.Contains(said, name) != want {
			t.Errorf("%s told: %v\n%s", name, !want, said)
		}
	}
}

// TestSilenceProvesNothing: GIOS may say that something did not happen only if
// the feed that would have told it has answered lately.
func TestSilenceProvesNothing(t *testing.T) {
	const now = 1798149600
	world, err := geo.Load()
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "gios.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	env := &sources.Env{HTTP: egress.New(), Geo: world, Store: st, Now: func() time.Time { return time.Unix(now, 0) }}
	h := hub.New(env, t.Logf)
	told := func(age map[string]int64) string {
		p := &pack{h: h, env: env, now: now, from: now - 86400, n: map[string]int{}}
		for _, id := range []string{"usgs", "emsc", "tsu-pac", "tsu-us", "gdacs", "ioda", "wmo", "news"} {
			f := hub.Health{ID: id, Name: id, Every: 600, State: "ok"}
			if a, ok := age[id]; ok {
				f.Last = now - a
			}
			p.feeds = append(p.feeds, f)
		}
		p.feeds = append(p.feeds, hub.Health{ID: "inside", Name: "inside", Every: 600, State: "ok", Last: now, Own: true, Note: "Worked out here."})
		p.seismic()
		p.storms()
		p.society()
		p.gaps()
		var all []string
		for _, f := range p.facts {
			all = append(all, f.Text)
		}
		return strings.Join(all, " ")
	}
	claims := []string{"0 earthquakes", "issued no bulletins", "No active tropical cyclone", "No large country-level internet disruption", "No weather warnings were received", "Every feed has answered on schedule"}
	fine := map[string]int64{"usgs": 60, "emsc": 60, "tsu-pac": 60, "tsu-us": 3000, "gdacs": 60, "ioda": 60, "wmo": 60, "news": 60}
	for _, c := range claims {
		if !strings.Contains(told(fine), c) {
			t.Errorf("with every feed fresh, %q should be said", c)
		}
		if strings.Contains(told(nil), c) {
			t.Errorf("with every feed silent, %q was said", c)
		}
	}
	if s := told(nil); !strings.Contains(s, "No feed has answered lately") || strings.Contains(s, "Worked out here") {
		t.Errorf("what is kept inside the program is no answer from outside: %s", s)
	}
	without := func(ids ...string) string {
		age := maps.Clone(fine)
		for _, id := range ids {
			age[id] = 3 * 86400 // it worked, but days ago
		}
		return told(age)
	}
	for _, c := range []struct {
		silent []string
		claim  string
		said   bool
	}{
		{[]string{"emsc"}, claims[0], true}, {[]string{"usgs", "emsc"}, claims[0], false}, {[]string{"tsu-us"}, claims[1], false},
		{[]string{"gdacs"}, claims[2], false}, {[]string{"ioda"}, claims[3], false}, {[]string{"wmo"}, claims[4], false}, {[]string{"news"}, claims[5], false}, {[]string{"news"}, claims[0], true},
	} {
		if strings.Contains(without(c.silent...), c.claim) != c.said {
			t.Errorf("%v silent: %q said: %v", c.silent, c.claim, !c.said)
		}
	}
	feeds := []hub.Health{{ID: "a", Every: 60, Last: now - 30}, {ID: "b", Every: 60, Last: now - 7200}, {ID: "c", Every: 43200, Last: now - 7200}, {ID: "d", Every: 60, State: "idle"}, {ID: "e", Last: now}, {ID: "f", Every: 60}, {ID: "g", Every: 60, Last: now, Own: true}}
	if asked, heard := answering(feeds, now); asked != 4 || heard != 2 {
		t.Errorf("asked %d, heard %d", asked, heard)
	}
	if s := without("gdacs", "ioda"); !strings.Contains(s, "2 feeds have no fresh data: gdacs and ioda.") {
		t.Errorf("silent feeds must be named: %s", s)
	}
}
