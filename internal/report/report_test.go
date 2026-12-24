package report

import (
	"strings"
	"testing"

	"gios/internal/model"
)

var sample = map[string]Fact{
	"S1": {ID: "S1", Topic: "seismic", Text: "17 earthquakes of magnitude 4.5 or more in the past 24 hours. The daily average over the past year is 21."},
	"S2": {ID: "S2", Topic: "seismic", Text: "Magnitude 6.1 earthquake at 04:12 UTC, 40 km SW of Padang, Indonesia, depth 32 km.", Level: model.Caution},
	"W1": {ID: "W1", Topic: "storms", Text: "Typhoon KOTO, winds of 1,105 knots, last reported at 12.0°N 130.5°E."},
}

func TestVerifyRefusesWhatTheFactsDoNotSay(t *testing.T) {
	good := []string{
		"A magnitude 6.1 earthquake struck 40 km southwest of Padang, Indonesia, at 04:12 UTC [S2].",
		"The past day brought 17 earthquakes of magnitude 4.5 or more, against a yearly average of 21 [S1].",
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
	in := "<think>plan [S1].</think>A magnitude 6.1 quake struck at 04:12 UTC [S2]. Winds reached 34.5 knots [W1].\nThe U.S. centre issued nothing [S1]. Seventeen quakes. [S1]"
	got := sentences(in)
	want := []string{"A magnitude 6.1 quake struck at 04:12 UTC [S2].", "Winds reached 34.5 knots [W1].", "The U.S. centre issued nothing [S1].", "Seventeen quakes. [S1]"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got  %q\nwant %q", got, want)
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
