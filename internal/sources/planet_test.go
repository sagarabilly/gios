package sources

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"gios/internal/aero"
	"gios/internal/egress"
	"gios/internal/safety"
)

// These fixtures were captured on 25 December 2026 around 07:00 UTC.
func christmas() *Env {
	return &Env{Geo: world, Now: func() time.Time { return time.Date(2026, 12, 25, 7, 20, 0, 0, time.UTC) }}
}

// blob parses a fixture and unpacks the data set it makes.
func blob[T any](t *testing.T, parse func([]byte, *Env) (*Result, error), file, name string) (T, *Result) {
	t.Helper()
	var v T
	r, err := parse(fixture(t, file), christmas())
	if err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	b, ok := r.Blobs[name]
	if !ok || r.Count == 0 || b.At == 0 {
		t.Fatalf("%s: no %s in %v", file, name, r)
	}
	if err := json.Unmarshal(b.Data, &v); err != nil {
		t.Fatal(err)
	}
	return v, r
}

func TestDataFeedsRejectGarbage(t *testing.T) {
	for name, parse := range map[string]func([]byte, *Env) (*Result, error){
		"metar": ParseMETAR, "stations": ParseStations, "faa": ParseFAA, "buoys": ParseBuoys, "gauges": ParseGauges, "co2": ParseCO2, "ch4": ParseCH4, "nino": ParseNino,
		"volcanoes": ParseVolcanoes, "epic": ParseEPIC, "launches": ParseLaunches, "outlook27": ParseOutlook27, "regions": ParseRegions, "kev": ParseKEV, "wiki": ParseWikipedia, "cameras": ParseCameras,
	} {
		for _, bad := range []string{"", "<html><body>503 Service Unavailable</body></html>", "{}", "[]", "null", "\x1f\x8b\x00"} {
			if r, err := parse([]byte(bad), christmas()); err == nil {
				t.Errorf("%s accepted %.20q as %d items", name, bad, r.Count)
			}
		}
	}
}

func TestAirportReports(t *testing.T) {
	a, r := blob[Airports](t, ParseMETAR, "metar.csv", "metar")
	n := len(a.ID)
	if r.Count != n || n < 100 {
		t.Fatalf("%d airports", n)
	}
	for _, l := range []int{len(a.Lat), len(a.Lon), len(a.At), len(a.Temp), len(a.Dew), len(a.Dir), len(a.Speed), len(a.Gust), len(a.Vis), len(a.QNH), len(a.Wx), len(a.Ceil), len(a.Cat), len(a.Raw), len(a.Elev)} {
		if l != n {
			t.Fatal("the columns have different lengths")
		}
	}
	for i := range n {
		if !strings.Contains(a.Raw[i], a.ID[i]) {
			t.Errorf("row %d: %s is not in %q", i, a.ID[i], a.Raw[i])
		}
		if a.QNH[i] != nil && (*a.QNH[i] < 850 || *a.QNH[i] > 1090) {
			t.Errorf("%s: pressure %v hPa", a.ID[i], *a.QNH[i])
		}
	}
	if len(a.Hot) == 0 || len(a.Cold) == 0 || *a.Temp[a.Hot[0]] < 30 || *a.Temp[a.Cold[0]] > -20 {
		t.Error("the extremes are not extreme")
	}
	for i := 1; i < len(a.Hot); i++ {
		if *a.Temp[a.Hot[i]] > *a.Temp[a.Hot[i-1]] {
			t.Error("the hottest airports are out of order")
		}
	}
}

// Port Blair once typed a zero too many and had the strongest wind on Earth.
func TestAMistypedWindIsNoWind(t *testing.T) {
	var b strings.Builder
	b.WriteString("raw_text,station_id,observation_time,latitude,longitude,temp_c,wind_dir_degrees,wind_speed_kt,wind_gust_kt,flight_category,altim_in_hg,elevation_m\n")
	for i := range 25 {
		wind, speed, gust, inch, up := "07009KT", 9, "", "29.88", 5
		switch i {
		case 3:
			wind, speed = "070090KT", 90
		case 4:
			wind, speed, gust, inch = "090105G130KT", 105, "130", "28.05" // a real hurricane
		case 6:
			wind, speed = "07090KT", 90
		case 7:
			wind, speed, inch = "09065KT", 65, "28.90" // a cold wind down from the ice of Antarctica
		case 8:
			wind, speed, up = "28070KT", 70, 1911 // a summit
		case 9:
			wind, speed, gust = "35033G39KT 10SM CLR 19/07 A3025 RMK A01 WINDS UN-RELIABLE", 33, "39"
		}
		fmt.Fprintf(&b, "METAR AA%02d 250700Z %s 5000 HZ 30/23,AA%02d,2026-12-25T07:00:00Z,%d,90,20,70,%d,%s,VFR,%s,%d\n", i, wind, i, i*3, speed, gust, inch, up)
	}
	r, err := ParseMETAR([]byte(b.String()), christmas())
	if err != nil {
		t.Fatal(err)
	}
	var a Airports
	_ = json.Unmarshal(r.Blobs["metar"].Data, &a)
	if a.Speed[3] != nil || a.Speed[6] != nil || a.Speed[9] != nil || a.Gust[9] != nil || *a.Speed[5] != 9 || !slices.Equal(a.Windy[:3], []int{4, 8, 7}) {
		t.Errorf("winds %v, windiest %v", a.Speed[:10], a.Windy)
	}
}

// One broken thermometer must not become the hottest place on Earth.
func TestBrokenSensorIsNotARecord(t *testing.T) {
	head := "raw_text,station_id,observation_time,latitude,longitude,temp_c,dewpoint_c,wind_dir_degrees,wind_speed_kt,wind_gust_kt,visibility_statute_mi,altim_in_hg,sky_cover,cloud_base_ft_agl,flight_category,vert_vis_ft,elevation_m\n"
	var b strings.Builder
	b.WriteString("No errors\n" + head)
	for i := range 30 {
		temp, wind, elev, altim := 20+i%3, 5, 100, "29.92"
		switch i {
		case 7:
			temp = 51
		case 11:
			temp = -39
		case 13:
			temp = 28 // hotter than its neighbours, as a valley may be
		case 17:
			temp, wind, elev, altim = 9, 49, 1900, "30.50" // a summit
		case 19:
			wind = 45 // in the plain
		case 21:
			temp, elev = 22, 900 // no colder than the valleys around it
		case 23:
			temp, elev = 34, 900
		}
		fmt.Fprintf(&b, "METAR AA%02d,AA%02d,2026-12-25T07:00:00Z,%.2f,%.2f,%d,10,90,%d,,10+,%s,BKN,3000,VFR,,%d\n", i, i, 40+float64(i)*0.1, 10.0, temp, wind, altim, elev)
	}
	r, err := ParseMETAR([]byte(b.String()), christmas())
	if err != nil {
		t.Fatal(err)
	}
	var a Airports
	_ = json.Unmarshal(r.Blobs["metar"].Data, &a)
	if a.ID[a.Hot[0]] != "AA13" || slices.Contains(a.Hot, 7) || slices.Contains(a.Hot, 23) || slices.Contains(a.Cold, 11) {
		t.Errorf("among neighbours at 20 degrees the hottest are %v and the coldest %v", a.Hot, a.Cold)
	}
	if !slices.Equal(a.Odd["temp"], []int{7, 11, 23}) || !slices.Equal(a.Odd["spd"], []int{19}) || !slices.Equal(a.Odd["qnh"], []int{17}) {
		t.Errorf("odd readings: %v", a.Odd)
	}
	if a.Windy[0] != 17 || slices.Contains(a.High, 17) {
		t.Errorf("a summit may be the windiest place, but its pressure at sea level is worked out: %v, %v", a.Windy, a.High)
	}
	if *a.Vis[0] != 16 || *a.QNH[0] != 1013 || *a.Ceil[0] != 3000 {
		t.Errorf("units: %v km, %v hPa, %v ft", *a.Vis[0], *a.QNH[0], *a.Ceil[0])
	}
}

func TestAirportNames(t *testing.T) {
	s, _ := blob[map[string][3]string](t, ParseStations, "stations.json", "airports")
	for id, iso := range map[string]string{"WIII": "IDN", "RJTT": "JPN", "KJFK": "USA", "SBGR": "BRA"} {
		if s[id][2] != iso || s[id][0] == "" || s[id][1] == "" {
			t.Errorf("%s: %v", id, s[id])
		}
	}
	if s["WIII"][0] != "Jakarta, Soekarno-Hatta International" {
		t.Errorf("the airport of Jakarta is %q", s["WIII"][0])
	}
}

func TestAirportsHaveTheirWholeNames(t *testing.T) {
	for id, c := range map[string][2]string{
		"WIII": {"Jakarta, Hatta International", "Jakarta, Soekarno-Hatta International"}, "WIHH": {"Jakarta, Perdanakusum", "Jakarta, Halim Perdanakusuma"}, "LFPG": {"Paris, De Gaulle Airport", "Paris, Charles de Gaulle Airport"},
		"LTFJ": {"Istanbul, Gokcen International", "Istanbul, Sabiha Gökçen International"}, "LHBP": {"Budapest, Liszt International", "Budapest, Ferenc Liszt International"}, "LFPB": {"Paris, Le Bourge Airport", "Paris, Le Bourget Airport"},
		// These stay as they are: a mere tail, a part of a word, the town once more, too long, no town, and North America.
		"UUDD": {"Moscow, Domodedovo Airport", "Moscow, Domodedovo Airport"}, "EDDF": {"Frankfurt, Main Airport", "Frankfurt, Main Airport"}, "LFOB": {"Beauvais, Tille Airport", "Beauvais, Tille Airport"},
		"LIRF": {"Rome, Fiumicino", "Rome, Fiumicino"}, "OMDB": {"Dubai International", "Dubai International"}, "KBOS": {"Boston, Logan International", "Boston, Logan International"}, "XXXX": {"Nowhere, Field", "Nowhere, Field"},
	} {
		a := aero.Get().Airport(id)
		if (a == nil) != (id == "XXXX") {
			t.Errorf("%s is not in the directory", id)
		}
		got := fuller(c[0], a)
		if got != c[1] || fuller(got, a) != got {
			t.Errorf("%s: %q becomes %q and then %q, want %q", id, c[0], got, fuller(got, a), c[1])
		}
	}
	if got := string(NameAirports([]byte(`{"WADD":["Bali, Rai International","DPS","IDN"]}`))); got != `{"WADD":["Bali, Ngurah Rai International","DPS","IDN"]}` {
		t.Error(got)
	}
	if got := string(NameAirports([]byte("[]"))); got != "[]" {
		t.Error(got)
	}
}

func TestNamesAreSpelledOut(t *testing.T) {
	for in, want := range map[string]string{
		"Tampa/MacDill AFB": "Tampa, MacDill Air Force Base", "Norfolk NAS": "Norfolk Naval Air Station", "Jakarta/Soekarno-Hatta Intl": "Jakarta, Soekarno-Hatta International",
		"Schleswig)": "Schleswig", "Yeovilton Arpt)": "Yeovilton Airport", "Pascagoula /  Ja": "Pascagoula, Ja", "Fort Campbell Arpt(AAF)": "Fort Campbell Airport (Army Airfield)",
		"Cape Canaveral NASA Shuttle": "Cape Canaveral NASA Shuttle", "Dallas-Ft Worth Intl": "Dallas-Fort Worth International", "Lehighton/Arner Mem": "Lehighton, Arner Memorial", "Memphis": "Memphis",
	} {
		if got := airportName(in); got != want {
			t.Errorf("airport %q: %q, want %q", in, got, want)
		}
	}
	for in, want := range map[[2]string]string{
		{"MHTG", "MHCC CENTRAL AMERICAN"}: "Central American", {"CZQX/O", "CZQX GANDER OCEANIC"}: "Gander Oceanic", {"WBFC", "WBFC KOTA KINABALU"}: "Kota Kinabalu", {"KZWY", "NEW YORK OCEANIC"}: "New York Oceanic",
		{"FACA", "CAPE TOWN"}: "Cape Town", {"URRV", "URRV ROSTOV-NA-DONU"}: "Rostov-na-Donu", {"", "LIMA"}: "Lima",
	} {
		if got := firName(in[0], in[1]); got != want {
			t.Errorf("region %q: %q, want %q", in, got, want)
		}
	}
}

func TestForecastAshIsNotASecondCloud(t *testing.T) {
	const one = `{"firId":"UHMM","firName":"UHMM MAGADAN","validTimeFrom":100,"validTimeTo":900,"seriesId":"%s","hazard":"VA","qualifier":"ERUPTION MT SHEVELUCH","base":0,"top":33000,"coords":[{"lat":57,"lon":161},{"lat":56,"lon":162},{"lat":56,"lon":161}],"rawSigmet":"%s"}`
	s, err := ParseSigmets([]byte("["+fmt.Sprintf(one, "P01", "a")+","+fmt.Sprintf(one, "P01F", "a")+","+fmt.Sprintf(one, "2F", "b")+"]"), 200)
	if err != nil || len(s) != 3 || s[0].Later || !s[1].Later || s[2].Later {
		t.Errorf("%+v, %v", s, err)
	}
}

func TestPaddedJSON(t *testing.T) {
	var v []int
	if err := readJSON([]byte("[1,2]\n\x00\x00\x00"), &v); err != nil || len(v) != 2 {
		t.Errorf("%v, %v", v, err)
	}
	for _, s := range []string{"[1,2", "[1,2]\x00x", ""} {
		if readJSON([]byte(s), &v) == nil {
			t.Errorf("accepted %q", s)
		}
	}
}

func TestPlainText(t *testing.T) {
	for in, want := range map[string]string{
		"Demonstrations\u202foccur\u00a0often&nbsp;<b>here</b>": "Demonstrations occur often here",
		"in\u200bvis\u00adible \u202egnp.exe":                   "invisible gnp.exe", "a\x00b\tc\u2003d": "ab c d", "R&amp;amp;D": "R&D", "  ": "",
	} {
		if got := plain(in, 100); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	const long = "First sentence here. The U.S. embassy is open. And a third one that is far too long for the space there is."
	if got := upTo(long, 60); got != "First sentence here. The U.S. embassy is open." {
		t.Errorf("%q", got)
	}
	if got := upTo("one two three four", 9); got != "one two t…" {
		t.Errorf("%q", got)
	}
}

func TestAdviceReadsAsText(t *testing.T) {
	for in, want := range map[string]string{
		"Exercise increased caution<p>in <b>Brazil </b>due to\u202f<b>crime\u202f</b>and<b>\u202fkidnapping</b>.</p>\n<p><b>Crime</b></p>\n<p>It occurs day and night.\u00a0</p>":                                                                                "Exercise increased caution in Brazil due to crime and kidnapping. Crime: It occurs day and night.",
		"Exercise increased caution<p><b>Exercise increased caution</b> in <b>Türkiye </b>due to <b>terrorism</b>.</p><h5><b>Terrorism</b></h5><p>Attacks may target:\u202f</p><ul><li><span>Markets\u202f</span></li><li>Hotels.</li><li>Clubs&nbsp;</li></ul>": "Exercise increased caution in Türkiye due to terrorism. Terrorism: Attacks may target: Markets; Hotels. Clubs",
		"Exercise normal precaution<p>in <b>Japan.</b></p>": "Exercise normal precaution in Japan.",
		"Do not travel<p><span class='x'><b>Citizens should leave<br>\n </b></span><b data-rte-class='y'><span>The government cannot help.</span></b></p><p><span><b>Crime</b></span></p><p>It is common.</p>": "Do not travel Citizens should leave. The government cannot help. Crime: It is common.",
		"Stay<br> aware<p><b>Do not travel to Somalia for any reason.</b></p><p>The government cannot help.</p>":                                                                                               "Stay aware Do not travel to Somalia for any reason. The government cannot help.",
		"Reconsider travel<p>to<b>&nbsp;Nigeria</b> due to <b>crime</b>, and i<b>nconsistent availability of care</b>.</p>":                                                                                    "Reconsider travel to Nigeria due to crime, and inconsistent availability of care.",
	} {
		if got := adviceProse(in); got != want {
			t.Errorf("%q", got)
		}
	}
}

func TestWarningsToAircraft(t *testing.T) {
	now := christmas().Now().Unix()
	for file, parse := range map[string]func([]byte, int64) ([]Sigmet, error){"isigmet.json": ParseSigmets, "airsigmet.json": ParseUSSigmets} {
		s, err := parse(fixture(t, file), now-6*3600)
		if err != nil || len(s) == 0 {
			t.Fatalf("%s: %d, %v", file, len(s), err)
		}
		ids := map[string]bool{}
		for _, x := range s {
			if x.ID == "" || ids[x.ID] || x.Hazard == "" || x.Region == "" || x.To < x.From || len(x.Area) == 0 || x.Raw == "" {
				t.Errorf("%s: %+v", file, x)
			}
			ids[x.ID] = true
		}
		if late, _ := parse(fixture(t, file), now+3*86400); len(late) != 0 {
			t.Errorf("%s: %d warnings outlived their time", file, len(late))
		}
	}
}

func TestUSAirportDelays(t *testing.T) {
	r, err := ParseFAA(fixture(t, "faa.xml"), christmas())
	if err != nil {
		t.Fatal(err)
	}
	var d []Delay
	_ = json.Unmarshal(r.Blobs["faa"].Data, &d)
	for _, x := range d {
		if len(x.Airport) != 3 || x.Kind == "" || x.Why == "" {
			t.Errorf("%+v", x)
		}
	}
	const busy = `<AIRPORT_STATUS_INFORMATION><Update_Time>Fri Dec 25 07:00:00 2026 GMT</Update_Time>
<Delay_type><Name>Ground Delay Programs</Name><Ground_Delay_List><Ground_Delay><ARPT>SFO</ARPT><Reason>low ceilings</Reason><Avg>54 minutes</Avg><Max>2 hours</Max></Ground_Delay></Ground_Delay_List></Delay_type>
<Delay_type><Name>Airport Closures</Name><Airport_Closure_List><Airport><ARPT>LAS</ARPT><Reason>!LAS 12/1 LAS AD AP CLSD TO TRANSIENT GA</Reason><Reopen>Jan 01</Reopen></Airport><Airport><ARPT>DCA</ARPT><Reason>!DCA 12/2 DCA AD AP CLSD</Reason><Reopen>Dec 26</Reopen></Airport></Airport_Closure_List></Delay_type></AIRPORT_STATUS_INFORMATION>`
	r, err = ParseFAA([]byte(busy), christmas())
	if err != nil {
		t.Fatal(err)
	}
	_ = json.Unmarshal(r.Blobs["faa"].Data, &d)
	if len(d) != 2 || d[0].Airport != "SFO" || d[0].Why != "Low ceilings" || d[1].Airport != "DCA" {
		t.Errorf("a ban on private flights is not a closed airport: %+v", d)
	}
}

func TestBuoys(t *testing.T) {
	b, _ := blob[Buoys](t, ParseBuoys, "buoys.txt", "buoys")
	if len(b.ID) < 20 || len(b.Wave) != len(b.ID) || len(b.Pres) != len(b.ID) {
		t.Fatalf("%d buoys", len(b.ID))
	}
	waves := 0
	for i := range b.ID {
		if b.Wave[i] != nil {
			waves++
		}
	}
	if waves == 0 {
		t.Error("no buoy measured a wave")
	}
}

func TestTideGauges(t *testing.T) {
	g, _ := blob[[]Gauge](t, ParseGauges, "gauges.json", "gauges")
	for _, x := range g {
		if x.Code == "" || x.Name == "" || x.Last < christmas().Now().Unix()-3*86400 {
			t.Errorf("%+v", x)
		}
	}
	s, err := ParseSeaLevel(fixture(t, "sealevel.json"), "test")
	if err != nil || len(s.Pts) < 40 || s.Sensor == "bat" {
		t.Fatalf("%d points from %q, %v", len(s.Pts), s.Sensor, err)
	}
	for i, p := range s.Pts {
		if math.Abs(p[1]) > 15 || i > 0 && p[0] <= s.Pts[i-1][0] {
			t.Errorf("point %d: %v", i, p)
		}
	}
	if _, err := FetchSeaLevel(t.Context(), christmas(), "../x", 0, 1); err == nil {
		t.Error("a made-up gauge code was accepted")
	}
}

func TestAirRecords(t *testing.T) {
	type co2 struct{ Months, Days [][2]float64 }
	c, _ := blob[co2](t, ParseCO2, "co2.csv", "co2")
	last := c.Days[len(c.Days)-1]
	if last[1] != 431.07 || time.Unix(int64(last[0]), 0).UTC().Format("2006-01-02") != "2026-12-23" {
		t.Errorf("latest CO2 %v", last)
	}
	for i, m := range c.Months {
		if m[1] < 400 || m[1] > 445 || i > 0 && m[0] <= c.Months[i-1][0] {
			t.Errorf("month %v", m)
		}
	}
	m, _ := blob[[][2]float64](t, ParseCH4, "ch4.csv", "ch4")
	if v := m[len(m)-1][1]; v < 1900 || v > 2000 {
		t.Errorf("latest methane %v", v)
	}
}

func TestIceIsRankedAgainstTheSameDay(t *testing.T) {
	var b bytes.Buffer
	b.WriteString("Year, Month, Day,     Extent,    Missing, Source Data\nYYYY,    MM,  DD, 10^6 sq km, 10^6 sq km, Source data product web sites\n")
	for y := 1980; y <= 2026; y++ {
		for d := time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC); d.Year() == y && !d.After(time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)); d = d.AddDate(0, 0, 1) {
			if y < 1988 && d.YearDay()%2 == 0 { // the early satellites saw every other day
				continue
			}
			v := 11 + 4*math.Cos(2*math.Pi*float64(d.YearDay()-70)/365) - 0.02*float64(y-1980)
			if y == 2012 {
				v -= 2
			}
			fmt.Fprintf(&b, "%d,    %02d,  %02d,     %.3f,      0.000, x\n", y, d.Month(), d.Day(), v)
		}
	}
	i, err := ParseIce(b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if i.Year != 2026 || i.Of != 47 || i.Rank != 2 || time.Unix(i.T, 0).UTC().Format("01-02") != "12-23" {
		t.Errorf("rank %d of %d in %d", i.Rank, i.Of, i.Year)
	}
	if len(i.Mid) != 366 || len(i.This) != 366 || i.This[365] != nil || i.This[0] == nil || i.Lo[40] >= i.Mid[40] || i.Hi[40] <= i.Mid[40] {
		t.Error("the curves are wrong")
	}
	if _, err := ParseIce([]byte("nothing")); err == nil {
		t.Error("accepted garbage")
	}
}

func TestNinoColumnsThatRunTogether(t *testing.T) {
	type week struct{ T, SST, A, E, W float64 }
	n, _ := blob[[]week](t, ParseNino, "nino.txt", "nino")
	if l := n[len(n)-1]; l.SST != 30.2 || l.A != 3.6 || l.E != 6.0 || l.W != 1.4 {
		t.Errorf("latest week %+v", l)
	}
	line := " 16DEC2026     22.8-1.0     24.1-1.1     25.2-1.4     27.9-0.6\n"
	r, err := ParseNino([]byte(strings.Repeat(line, 60)), christmas())
	if err != nil {
		t.Fatal(err)
	}
	_ = json.Unmarshal(r.Blobs["nino"].Data, &n)
	if n[0].SST != 25.2 || n[0].A != -1.4 || n[0].W != -0.6 {
		t.Errorf("a cold week was read as %+v", n[0])
	}
}

func TestWarming(t *testing.T) {
	var b strings.Builder
	b.WriteString("Land-Ocean: Global Means\nYear,Jan,Feb,Mar,Apr,May,Jun,Jul,Aug,Sep,Oct,Nov,Dec,J-D,D-N,DJF,MAM,JJA,SON\n")
	for y := 1880; y < 2026; y++ {
		fmt.Fprintf(&b, "%d,.1,-.2,.3,.1,.1,.1,.1,.1,.1,.1,.1,.1,.1,.1,.1,.1,.1,.1\n", y)
	}
	b.WriteString("2026,1.40,1.31,1.38,1.33,1.28,1.29,1.33,1.40,1.55,1.62,1.72,***,***,***,1.4,1.3,1.3,1.6\n")
	m, err := ParseGISTEMP([]byte(b.String()))
	if err != nil || len(m) != 146*12+11 || m[len(m)-1][1] != 1.72 {
		t.Fatalf("%d months, last %v, %v", len(m), m[len(m)-1], err)
	}
	if y := ParseHadCRUT([]byte("Year,HadCRUT5 (degC),HadCRUT5 uncertainty\n1850,-0.09,0.173\n2025,1.41,0.041\n")); len(y) != 2 || y[1].V != 1.41 {
		t.Errorf("%v", y)
	}
}

func TestVolcanoList(t *testing.T) {
	type mount struct {
		ID       int
		Name     string
		Lat, Lon float64
		ISO3     string
	}
	v, _ := blob[[]mount](t, ParseVolcanoes, "volcanoes.json", "volcanoes")
	placed := 0
	for _, m := range v {
		if m.ID < 100000 || m.Name == "" {
			t.Errorf("%+v", m)
		}
		if m.ISO3 != "" {
			placed++
		}
	}
	if placed < len(v)/2 {
		t.Errorf("only %d of %d volcanoes have a country", placed, len(v))
	}
}

func TestEarthPictures(t *testing.T) {
	type shot struct{ ID string }
	s, _ := blob[[]shot](t, ParseEPIC, "epic.json", "epic")
	u, ok := EPICURL(s[0].ID)
	if !ok || !strings.HasSuffix(u, ".jpg") || !strings.Contains(u, "/2026/12/") {
		t.Errorf("%s: %v", u, ok)
	}
	for _, bad := range []string{"", "epic_1b_../../x", "epic_1b_20261222003634/../..", s[0].ID + "x"} {
		if u, ok := EPICURL(bad); ok {
			t.Errorf("built %s from %q", u, bad)
		}
	}
}

func TestLaunches(t *testing.T) {
	l, _ := blob[[]Launch](t, ParseLaunches, "launches.json", "launches")
	for i, x := range l {
		if x.Rocket == "" || x.Status == "" || x.Place == "" || !validPoint(x.Lat, x.Lon) || i > 0 && x.T < l[i-1].T {
			t.Errorf("%+v", x)
		}
	}
}

func TestSunAhead(t *testing.T) {
	type day struct{ T, Flux, A, Kp float64 }
	d, _ := blob[[]day](t, ParseOutlook27, "outlook27.txt", "outlook27")
	if len(d) != 27 || d[0].Kp != 5 || d[0].Flux != 80 {
		t.Errorf("%d days, first %+v", len(d), d[0])
	}
	type group struct {
		ID   int
		Area float64
	}
	g, _ := blob[[]group](t, ParseRegions, "regions.json", "regions")
	for _, x := range g {
		if x.ID < 4000 {
			t.Errorf("%+v", x)
		}
	}
}

func TestExploitedHoles(t *testing.T) {
	type kev struct {
		Total  int
		Latest []struct {
			CVE, What string
			T         int64
		}
		Months []struct {
			T int64
			N int
		}
	}
	k, _ := blob[kev](t, ParseKEV, "kev.json", "kev")
	if len(k.Latest) != 60 || k.Total != 70 || len(k.Months) != 24 || k.Latest[0].T < k.Latest[1].T {
		t.Errorf("%d of %d, %d months", len(k.Latest), k.Total, len(k.Months))
	}
}

func TestWikipediaIsCleaned(t *testing.T) {
	type wiki struct {
		News []struct{ Text, URL string }
		Read []struct {
			Title string
			Views int
			Hist  []int
		}
		Past []struct {
			Year int
			Text string
		}
		Day int64
	}
	w, _ := blob[wiki](t, ParseWikipedia, "wiki.json", "wiki")
	if len(w.News) < 3 || len(w.Read) < 10 || len(w.Past) < 3 || w.Day == 0 {
		t.Fatalf("%d stories, %d articles, %d anniversaries", len(w.News), len(w.Read), len(w.Past))
	}
	for _, n := range w.News {
		if strings.ContainsAny(n.Text, "<>") || strings.Contains(n.Text, " ,") || strings.HasSuffix(n.Text, " .") || !strings.HasPrefix(n.URL, "https://en.wikipedia.org/") {
			t.Errorf("%+v", n)
		}
	}
	for s, bad := range map[string]bool{"Pornhub": true, "XXX (film)": true, "Sussex": false, "Essex County": false, "Sexual reproduction": true, "Nudibranch": false} {
		if adult.MatchString(s) != bad {
			t.Errorf("%q: %v", s, !bad)
		}
	}
}

func TestTravelAdvice(t *testing.T) {
	env := christmas()
	a, err := ParseUSAdvice(fixture(t, "advice-us.json"), env)
	if err != nil {
		t.Fatal(err)
	}
	if x := a["ARE"]; x == nil || x.Level != 3 || x.Name != "Reconsider Travel" || x.T == 0 || strings.Contains(x.Why, "<") {
		t.Errorf("United Arab Emirates: %+v", x)
	}
	// The department's two-letter codes are its own. Gaza's page, coded "IS",
	// must not end up as advice about Iceland, nor Tonga's, "TN", as Tunisia's.
	for iso, level := range map[string]int{"ISL": 1, "PSE": 4, "ISR": 3, "TON": 1, "TUN": 2, "XKX": 2, "NER": 4, "NGA": 3, "CHN": 2, "CHE": 1} {
		if x := a[iso]; x == nil || x.Level != level {
			t.Errorf("%s: %+v, want level %d", iso, x, level)
		}
	}
	if err := ParseUKIndex(fixture(t, "advice-uk.json"), a); err != nil {
		t.Fatal(err)
	}
	if x := a["KEN"]; x == nil || x.UKSlug != "kenya" || x.UKT == 0 || x.UKWhat == "" {
		t.Errorf("Kenya: %+v", x)
	}
	p, err := ParseUKPage(fixture(t, "uk-page.json"), "thailand")
	if err != nil || len(p.Lines) < 4 || p.T == 0 {
		t.Fatalf("%+v, %v", p, err)
	}
	if s := strings.Join(p.Lines, "\n"); !strings.Contains(s, "Tourist police: 1155") || strings.ContainsAny(s, "<>") {
		t.Errorf("emergency lines: %q", s)
	}
}

func TestDisplacedPeople(t *testing.T) {
	rows, err := ParseUNHCR(fixture(t, "unhcr.json"))
	if err != nil || len(rows) != 6 || rows[0].COA != "USA" || rows[0].Refugees != 457647 || rows[0].IDPs != 0 {
		t.Errorf("%v, %v", rows, err)
	}
	if _, err := ParseUNHCR([]byte(`{"maxPages":3,"items":[]}`)); err == nil {
		t.Error("half a table was accepted")
	}
}

func TestHolidays(t *testing.T) {
	h, err := ParseHolidays(fixture(t, "holidays.json"))
	if err != nil || len(h) < 8 || h[0].Date != "2026-01-01" || h[0].Local != "Tahun Baru Masehi" || h[0].Parts {
		t.Errorf("%v, %v", h, err)
	}
	const day = `[{"date":"2026-12-28","localName":"%s","name":"St. Stephen's Day","countryCode":"%s","global":true,"types":["Public"]}]`
	for _, c := range [][3]string{{"GB", "Boxing Day", "Boxing Day"}, {"IE", "Lá Fhéile Stiofáin", "St. Stephen's Day"}, {"CA", "Lendemain de Noël", "St. Stephen's Day"}, {"DE", "Zweiter Weihnachtstag", "St. Stephen's Day"}, {"", "Boxing Day", "St. Stephen's Day"}} {
		if h, err := ParseHolidays(fmt.Appendf(nil, day, c[1], c[0])); err != nil || len(h) != 1 || h[0].Name != c[2] || h[0].Local != c[1] {
			t.Errorf("%s: %+v, %v", c[0], h, err)
		}
	}
	h, err = ParseHolidays([]byte(`[{"date":"2027-01-01","name":"New Year's Day","countryCode":"GB","counties":["GB-ENG","GB-NIR","GB-SCT","GB-WLS"],"types":["Public"]},
		{"date":"2027-01-02","name":"2 January","countryCode":"GB","counties":["GB-SCT"],"types":["Public"]},
		{"date":"2027-04-26","name":"Anzac Day","countryCode":"AU","counties":["AU-NSW"],"types":["Public"]},{"date":"2027-04-26","name":"Anzac Day","countryCode":"AU","counties":["AU-ACT"],"types":["Public"]}]`))
	if err != nil || len(h) != 3 || h[0].Parts || !h[1].Parts || !h[2].Parts {
		t.Errorf("%+v, %v", h, err)
	}
}

func TestVolcanoCameras(t *testing.T) {
	c, _ := blob[[]Camera](t, ParseCameras, "cameras.json", "cameras")
	for _, x := range c {
		if x.T < christmas().Now().Unix()-3*3600 || x.Volcano == "" || x.Number == 0 {
			t.Errorf("%+v", x)
		}
	}
	if _, ok := CameraURL("../../etc/passwd"); ok {
		t.Error("a made-up camera was accepted")
	}
}

func TestEmergencyNumbers(t *testing.T) {
	l := safety.All()
	if len(l.Countries) < 225 || l.Checked == "" {
		t.Fatalf("%d countries, checked %q", len(l.Countries), l.Checked)
	}
	for iso, e := range l.Countries {
		if world.ByISO3(iso) == nil {
			t.Errorf("%s is not a country GIOS knows", iso)
		}
		for service, list := range e.Core {
			if service != "any" && service != "police" && service != "ambulance" && service != "fire" {
				t.Errorf("%s: unknown service %q", iso, service)
			}
			for _, n := range list {
				if len(n.By) == 0 {
					t.Errorf("%s: %s has no source", iso, n.N)
				}
				for _, s := range n.By {
					if l.Sources[s].URL == "" {
						t.Errorf("%s: unknown source %q", iso, s)
					}
				}
			}
		}
		for _, m := range append(append([]safety.Line{}, e.More...), e.Differ...) {
			if m.N == "" || m.For == "" || l.Sources[m.Src].URL == "" {
				t.Errorf("%s: %+v", iso, m)
			}
		}
	}
	for iso, want := range map[string]string{"USA": "911", "GBR": "999", "JPN": "110", "IDN": "110", "IND": "112", "FRA": "112", "AUS": "000", "CHN": "110"} {
		e, found := l.Countries[iso], false
		for _, k := range []string{"any", "police"} {
			for _, n := range e.Core[k] {
				found = found || n.N == want
			}
		}
		if !found {
			t.Errorf("%s does not list %s", iso, want)
		}
	}
	for _, s := range l.Sources {
		if u, err := url.Parse(s.URL); err != nil || u.Scheme != "https" {
			t.Errorf("%s: %s", s.Name, s.URL)
		}
	}
}

func TestNewAddressesAreAllowed(t *testing.T) {
	cam, _ := CameraURL("akunIsland-N")
	epic, _ := EPICURL("epic_1b_20261222003634")
	for _, s := range []string{awc + "/api/data/isigmet", cam, epic, "https://date.nager.at/api/v3/PublicHolidays/2026/ID", "https://nagerholidays.com/api/v3/PublicHolidays/2026/ID", "https://www.gov.uk/api/content/foreign-travel-advice/kenya", "https://cadataapi.state.gov/api/TravelAdvisories",
		"https://api.unhcr.org/population/v1/population/", "https://noaadata.apps.nsidc.org/NOAA/G02135/north/daily/data/N_seaice_extent_daily_v4.0.csv", "https://data.giss.nasa.gov/gistemp/tabledata_v4/GLB.Ts+dSST.csv", "https://climate.metoffice.cloud/formatted_data/gmt_HadCRUT5.csv",
		"https://www.ioc-sealevelmonitoring.org/service.php?query=data", "https://en.wikipedia.org/api/rest_v1/feed/featured/2026/12/25"} {
		if u, err := url.Parse(s); err != nil || egress.Check(u) != nil {
			t.Errorf("%s would be blocked", s)
		}
	}
}

func TestQuakeAssessment(t *testing.T) {
	q, files, err := ParseQuake(fixture(t, "quake.json"))
	if err != nil {
		t.Fatal(err)
	}
	if q.Felt != 44 || q.Sta != 132 || *q.MMI < 6 || q.Status != "reviewed" || q.Slides != "green" || q.Liquefy != "yellow" || !q.Map || *q.MagErr != 0.047 {
		t.Errorf("%+v", q)
	}
	if q.Fault == nil || q.Fault.Kind != "normal" {
		t.Errorf("fault %+v", q.Fault)
	}
	if len(files) != 4 {
		t.Errorf("files %v", files)
	}
	for name, u := range files {
		if x, err := url.Parse(u); err != nil || egress.Check(x) != nil {
			t.Errorf("%s: %s", name, u)
		}
		q.Pager.Impacted(name, fixture(t, "pager-"+name+".json"))
	}
	p := q.Pager
	if p.Alert != "yellow" || p.Exposed[4] != 75887 || len(p.Cities) != 6 || p.Cities[0].Name != "Nemuro" || len(p.Impact) != 2 || len(p.Deaths) != 7 || p.Deaths[0].P < 0.9 {
		t.Errorf("%+v", p)
	}
	p.Impacted("alerts", []byte("<html>"))
	if q, _, err := ParseQuake([]byte(`{"id":"us1","properties":{"products":{"origin":[{"properties":{"magnitude-error":"0.1"},"contents":[]}]}}}`)); err != nil || *q.MagErr != 0.1 {
		t.Errorf("a product without files: %v", err)
	}
	if _, _, err := ParseQuake([]byte("{}")); err == nil {
		t.Error("accepted an empty page")
	}
	for rake, want := range map[float64]string{90: "thrust", -90: "normal", 0: "strike-slip", 180: "strike-slip", 35: "oblique"} {
		if faulting(rake) != want {
			t.Errorf("rake %v: %s", rake, faulting(rake))
		}
	}
	for _, bad := range []string{"", "us7000&x=1", "../x", "US7000U727"} {
		if _, err := FetchQuake(t.Context(), christmas(), bad); err == nil {
			t.Errorf("asked about %q", bad)
		}
	}
}

func TestRadar(t *testing.T) {
	r, err := ParseRadar(fixture(t, "radar.json"))
	if err != nil || len(r.Frames) < 10 {
		t.Fatalf("%+v, %v", r, err)
	}
	s, ok := RadarURL(r.Frames[0].Path, 6, 50, 33)
	if u, err := url.Parse(s); !ok || err != nil || egress.Check(u) != nil {
		t.Errorf("%s would be blocked", s)
	}
	for _, bad := range []struct {
		f       string
		z, x, y int
	}{{"../../x", 1, 0, 0}, {r.Frames[0].Path, 8, 0, 0}, {r.Frames[0].Path, 3, 8, 0}} {
		if s, ok := RadarURL(bad.f, bad.z, bad.x, bad.y); ok {
			t.Errorf("built %s", s)
		}
	}
}
