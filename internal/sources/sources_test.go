package sources

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gios/internal/egress"
	"gios/internal/geo"
	"gios/internal/model"
	"gios/internal/store"
)

var world = func() *geo.DB {
	g, err := geo.Load()
	if err != nil {
		panic(err)
	}
	return g
}()

// The fixtures were captured on 24 December 2026 around 18:30 UTC.
var captured = time.Date(2026, 12, 24, 18, 35, 0, 0, time.UTC)

func testEnv() *Env { return &Env{Geo: world, Now: func() time.Time { return captured }} }

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// checkEvents applies the rules every event must obey whatever its source.
func checkEvents(t *testing.T, events []*model.Event, atLeast int) {
	t.Helper()
	if len(events) < atLeast {
		t.Fatalf("got %d events, want at least %d", len(events), atLeast)
	}
	ids := map[string]bool{}
	for _, e := range events {
		switch {
		case e.ID == "" || ids[e.ID]:
			t.Errorf("missing or duplicate id %q", e.ID)
		case e.Title == "" || strings.ContainsAny(e.Title, "<>"):
			t.Errorf("%s: bad title %q", e.ID, e.Title)
		case e.T0 < captured.AddDate(-19, 0, 0).Unix() || e.T0 > captured.AddDate(0, 0, 3).Unix():
			t.Errorf("%s: implausible start %d", e.ID, e.T0)
		case e.T1 < e.T0:
			t.Errorf("%s: ends before it starts", e.ID)
		case e.Geo && !validPoint(e.Lat, e.Lon):
			t.Errorf("%s: bad position %v,%v", e.ID, e.Lat, e.Lon)
		case math.IsNaN(e.Mag) || math.IsNaN(e.Depth):
			t.Errorf("%s: magnitude or depth is not a number", e.ID)
		case e.URL != "" && !strings.HasPrefix(e.URL, "http"):
			t.Errorf("%s: unsafe link %q", e.ID, e.URL)
		}
		ids[e.ID] = true
	}
}

func TestParsersAcceptRealFeeds(t *testing.T) {
	cases := []struct {
		file  string
		parse func([]byte, *Env) (*Result, error)
		min   int
	}{
		{"usgs.json", ParseUSGS, 12}, {"emsc.json", ParseEMSC, 1}, {"bmkg_auto.json", ParseBMKG, 1}, {"bmkg_m5.json", ParseBMKG, 10}, {"bmkg_felt.json", ParseBMKG, 10},
		{"jma.json", ParseJMA, 8}, {"ptwc.xml", ParseTsunami("ptwc"), 1}, {"eonet.json", ParseEONET, 5}, {"gdacs.json", ParseGDACS, 10}, {"gvp.xml", ParseGVP, 3}, {"vhp.json", ParseHANS, 1},
		{"nws.json", ParseNWS, 5}, {"wmo.json", ParseWMO, 5}, {"bmkgcap.xml", ParseBMKGWarn, 8}, {"donki_gst.json", ParseDONKI, 3}, {"cad.json", ParseCAD, 0}, {"fireball.json", ParseFireballs, 15}, {"who.json", ParseWHO, 3},
	}
	for _, c := range cases {
		t.Run(c.file, func(t *testing.T) {
			r, err := c.parse(fixture(t, c.file), testEnv())
			if err != nil {
				t.Fatal(err)
			}
			checkEvents(t, r.Events, c.min)
		})
	}
}

func TestParsersRejectGarbage(t *testing.T) {
	for name, parse := range map[string]func([]byte, *Env) (*Result, error){
		"usgs": ParseUSGS, "emsc": ParseEMSC, "bmkg": ParseBMKG, "jma": ParseJMA, "eonet": ParseEONET, "gdacs": ParseGDACS, "hans": ParseHANS, "nws": ParseNWS, "wmo": ParseWMO, "donki": ParseDONKI, "who": ParseWHO,
	} {
		if _, err := parse([]byte("<html>502 Bad Gateway</html>"), testEnv()); err == nil {
			t.Errorf("%s accepted an error page as data", name)
		}
	}
}

func TestQuakeRightUnderATown(t *testing.T) {
	b := bytes.Replace(fixture(t, "usgs.json"), []byte("76 km SSE of Pondaguitan"), []byte("0 km WNW of Pondaguitan"), 1)
	r, err := ParseUSGS(b, testEnv())
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range r.Events {
		if e.ID == "usgs:us7000u8bk" && (e.Place != "Close to Pondaguitan, Philippines" || e.Title != "M 5.3, close to Pondaguitan, Philippines") {
			t.Errorf("%q at %q", e.Title, e.Place)
		}
	}
}

func TestBMKGIsTranslated(t *testing.T) {
	r, err := ParseBMKG(fixture(t, "bmkg_auto.json"), testEnv())
	if err != nil {
		t.Fatal(err)
	}
	e := r.Events[0]
	if e.Place != "114 km NW of Pulaukaratung, Sulut" || e.Mag != 5.6 || e.Depth != 53 || e.Lat != 5.62 || e.Lon != 126.52 {
		t.Errorf("got %q mag %v depth %v at %v,%v", e.Place, e.Mag, e.Depth, e.Lat, e.Lon)
	}
	if e.Props["bmkgTsunami"] != false {
		t.Error(`"Tidak berpotensi tsunami" means no tsunami potential`)
	}
	if want := time.Date(2026, 12, 24, 14, 37, 10, 0, time.UTC).Unix(); e.T0 != want {
		t.Errorf("time %d, want %d", e.T0, want)
	}
}

func TestBMKGWarningTimesAreConvertedToUTC(t *testing.T) {
	r, err := ParseBMKGWarn(fixture(t, "bmkgcap.xml"), testEnv())
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range r.Events {
		if e.Place == "Southeast Sulawesi" {
			// 25 December 02:30 WITA is 24 December 18:30 UTC.
			if want := time.Date(2026, 12, 24, 18, 30, 0, 0, time.UTC).Unix(); e.T0 != want {
				t.Errorf("start %d, want %d", e.T0, want)
			}
			if !strings.HasPrefix(e.Title, "Heavy rain with lightning") {
				t.Errorf("title %q", e.Title)
			}
			return
		}
	}
	t.Error("Southeast Sulawesi warning missing")
}

func TestJMADepthIsKilometres(t *testing.T) {
	r, _ := ParseJMA(fixture(t, "jma.json"), testEnv())
	for _, e := range r.Events {
		if e.ID == "jma:20261224194533" {
			if e.Depth != 60 || e.Lat != 38.2 || e.Lon != 141.6 || e.Mag != 3.5 {
				t.Errorf("got depth %v at %v,%v mag %v", e.Depth, e.Lat, e.Lon, e.Mag)
			}
			return
		}
	}
	t.Error("Miyagi earthquake missing")
}

func TestTsunamiBulletinNamesItsQuake(t *testing.T) {
	r, _ := ParseTsunami("ptwc")(fixture(t, "ptwc.xml"), testEnv())
	e := r.Events[0]
	if e.Props["qmag"] != 5.6 || e.Props["qlat"] != 17.34 || e.Props["category"] != "Information" || !strings.HasSuffix(e.URL, ".txt") {
		t.Errorf("got %+v %s", e.Props, e.URL)
	}
}

func TestDONKIKeepsAnalystLinks(t *testing.T) {
	r, _ := ParseDONKI(fixture(t, "donki_gst.json"), testEnv())
	for _, e := range r.Events {
		if e.Props["sub"] == "geomag" {
			if l, _ := e.Props["linked"].([]string); len(l) != 2 || e.Mag != 5.67 || e.Title != "Geomagnetic storm, G2" {
				t.Errorf("got %q %v linked %v", e.Title, e.Mag, e.Props["linked"])
			}
			return
		}
	}
	t.Error("storm missing")
}

func TestWMOSkipsCountriesWithRicherFeeds(t *testing.T) {
	r, _ := ParseWMO(fixture(t, "wmo.json"), testEnv())
	for _, e := range r.Events {
		if e.ISO3 == "USA" || e.ISO3 == "IDN" {
			t.Errorf("%s should come from its national feed", e.Title)
		}
	}
}

func TestGDELT(t *testing.T) {
	rows, err := ParseGDELT(fixture(t, "gdelt.zip"), world)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1448 {
		t.Errorf("read %d rows, want 1448", len(rows))
	}
	known := 0
	for _, r := range rows {
		if r.ISO3 != "" {
			known++
		}
	}
	if known < len(rows)*85/100 {
		t.Errorf("only %d of %d rows matched a country", known, len(rows))
	}
	checkEvents(t, Unrest(rows, world), 0)
}

func TestUnrestNeedsThreeOutlets(t *testing.T) {
	row := CodedEvent{Root: "14", GeoType: 4, Place: "Bandung, Jawa Barat, Indonesia", ISO3: "IDN", Lat: -6.9, Lon: 107.6, T: captured.Unix()}
	var rows []CodedEvent
	for _, d := range []string{"a.com", "a.com", "b.com"} {
		row.Domain, row.URL = d, "https://"+d+"/"+string(rune('a'+len(rows)))
		rows = append(rows, row)
	}
	if n := len(Unrest(rows, world)); n != 0 {
		t.Errorf("two outlets produced %d events", n)
	}
	row.Domain, row.URL = "c.com", "https://c.com/x"
	ev := Unrest(append(rows, row), world)
	if len(ev) != 1 || ev[0].Title != "Protest reports, Bandung, Indonesia" {
		t.Errorf("three outlets produced %v", ev)
	}
}

// TestAWarIsNotWhereOneSpeaksOfIt: on 27 December 2026 sixteen outlets had
// "armed violence" at the White House, because it spoke about strikes on Iran.
func TestAWarIsNotWhereOneSpeaksOfIt(t *testing.T) {
	capitol, moscow, kyiv := [2]float64{38.89, -77.04}, [2]float64{55.75, 37.62}, [2]float64{50.45, 30.52}
	for _, c := range []struct {
		root, place, iso3, by, on string
		at                        [2]float64
		title                     string // nothing if it must not be shown
	}{
		{"19", "White House, District of Columbia, United States", "USA", "USA", "IRN", capitol, ""},
		{"19", "The White House, District of Columbia, United States", "USA", "", "USA", capitol, ""},
		{"14", "White House, District of Columbia, United States", "USA", "", "USA", capitol, "Protest reports, White House, United States"},
		{"19", "Washington, District of Columbia, United States", "USA", "USA", "", capitol, ""},
		{"19", "Washington, District of Columbia, United States", "USA", "", "USA", capitol, "Armed violence reports, Washington, United States"}, // shots
		{"190", "Washington, District of Columbia, United States", "USA", "USA", "USA", capitol, ""},                                              // parties
		{"190", "Kyiv, Kyyiv, Misto, Ukraine", "UKR", "RUS", "UKR", kyiv, "Armed violence reports, Kyiv, Ukraine"},
		{"190", "Gulma, Kebbi, Nigeria", "NGA", "", "", [2]float64{12.64, 4.36}, "Armed violence reports, Gulma, Nigeria"},
		{"19", "Moscow, Moskva, Russia", "RUS", "RUS", "UKR", moscow, ""},
		{"19", "Moscow, Moskva, Russia", "RUS", "UKR", "RUS", moscow, "Armed violence reports, Moscow, Russia"},
		{"14", "Kremlin, Moskva, Russia", "RUS", "", "", moscow, "Protest reports, Moscow, Russia"},
		{"19", "Kiev, Kyyiv, Misto, Ukraine", "UKR", "RUS", "UKR", kyiv, "Armed violence reports, Kyiv, Ukraine"},
		{"19", "Kherson, Khersons'ka Oblast', Ukraine", "UKR", "RUS", "", [2]float64{46.65, 32.61}, "Armed violence reports, Kherson, Ukraine"}, // no capital
		{"19", "Porvoo, Uusimaa Region, Finland", "FIN", "FIN", "RUS", [2]float64{60.39, 25.66}, ""},
		{"19", "Gaza, Israel (general), Israel", "ISR", "ISR", "PSE", [2]float64{31.5, 34.46}, "Armed violence reports, Gaza, Palestine"}, // our map knows better
		{"19", "Cairo, Al Qahirah, Egypt", "EGY", "ISR", "PSE", [2]float64{30.05, 31.25}, ""},
		{"19", "Gulma, Kebbi, Nigeria", "NGA", "NGA", "AFR", [2]float64{12.64, 4.36}, "Armed violence reports, Gulma, Nigeria"}, // a region is no country
	} {
		var rows []CodedEvent
		for _, d := range []string{"a.com", "b.com", "c.com"} {
			rows = append(rows, CodedEvent{Root: c.root[:2], Base: c.root, By: c.by, On: c.on, GeoType: 4, Place: c.place, ISO3: c.iso3, Lat: c.at[0], Lon: c.at[1], T: captured.Unix(), Domain: d, URL: "https://" + d + "/x"})
		}
		got := ""
		for _, e := range Unrest(rows, world) {
			got = e.Title
			if e.Props = map[string]any{"rule": float64(newsRule)}; !Renew(testEnv(), e) {
				t.Errorf("%s does not survive a restart", e.Title)
			}
		}
		if got != c.title {
			t.Errorf("%s against %q in %s: %q, want %q", c.by, c.on, c.place, got, c.title)
		}
	}
	chicago := [2]float64{41.88, -87.63}
	for _, c := range []struct { // stored by version 2
		place string
		at    [2]float64
		days  int
		stays bool
	}{
		{"White House, United States", capitol, 20, false},
		{"Washington, United States", capitol, 20, false},
		{"Chicago, United States", chicago, 20, true},
		{"Chicago, United States", chicago, 2, false}, // read once more
	} {
		e := &model.Event{Src: "gdelt", Kind: model.Unrest, Place: c.place, ISO3: "USA", Lat: c.at[0], Lon: c.at[1], T1: captured.AddDate(0, 0, -c.days).Unix(), Props: map[string]any{"type": "Armed violence"}}
		if Renew(testEnv(), e) != c.stays {
			t.Errorf("violence in %s, %d days ago: stays %v", c.place, c.days, !c.stays)
		}
		if e.Props["type"] = "Protest"; !Renew(testEnv(), e) {
			t.Errorf("a protest in %s was left behind", c.place)
		}
	}
}

func TestHeadlines(t *testing.T) {
	for _, id := range []string{"bbc", "dw", "guardian", "antara", "un"} {
		for _, o := range outlets {
			if o.id != id {
				continue
			}
			ev, err := ParseHeadlines(fixture(t, "rss_"+id+".xml"), o, testEnv())
			if err != nil {
				t.Fatalf("%s: %v", id, err)
			}
			checkEvents(t, ev, 8)
		}
	}
}

func TestHeadlinesAreNews(t *testing.T) {
	day := captured.Format("2 Jan 06")
	item := func(title, link, cat, date string) string {
		return "<item><title>" + title + "</title><link>https://example.org" + link + "</link><category><![CDATA[" + cat + "]]></category><pubDate>" + date + " +0600\n</pubDate></item>"
	}
	ev, err := ParseHeadlines([]byte("<rss><channel>"+
		item("<a href=\"/news/1\">Another train derails</a>", "/news/1", "Transport", "Fri, "+day+" 05:32:24")+ // a title inside a link, a year in two digits
		item("Top real money sites", "/2", "Promoted Stories", "Fri, "+day+" 05:00:00")+
		item("Ten years of growth", "/promoted/3-ten-years", "Business", "Fri, "+day+" 05:00:00")+
		item("Newly promoted club wins", "/sport/4", "Promoted clubs", "Fri, "+day+" 05:00:00")+
		"</channel></rss>"), outlet{"x", "X", "", "BGD"}, testEnv())
	if err != nil || len(ev) != 2 || ev[0].Title != "Another train derails" || ev[1].Title != "Newly promoted club wins" {
		t.Fatalf("%v, %d stories", err, len(ev))
	}
}

// TestSilentNewsroomIsNamed: a feed that answers with nothing for years must not go unnoticed.
func TestSilentNewsroomIsNamed(t *testing.T) {
	env, answer := testEnv(), map[string]int{}
	env.HTTP = egress.New()
	env.HTTP.HTTP.Transport = web(func(u string) (int, string) {
		if code := answer[u]; code != 0 {
			return code, "<rss><channel></channel></rss>"
		}
		return 200, "<rss><channel><item><title>A story</title><link>" + u + "/1</link><pubDate>" + captured.Format(time.RFC1123Z) + "</pubDate></item></channel></rss>"
	})
	fetch := newHeadlines()
	run := func(what, want string, count int) {
		t.Helper()
		if r, err := fetch(context.Background(), env); err != nil || r.Note != want || r.Count != count {
			t.Fatalf("%s: %v, %+v", what, err, r)
		}
	}
	first, second := outlets[0], outlets[1]
	answer[first.url] = 200
	run("one is empty", "No stories came from "+first.name+".", len(outlets)-1)
	answer[first.url], answer[second.url] = 304, 404
	run("it has nothing new, another is gone", "No stories came from "+first.name+", "+second.name+".", len(outlets)-2)
	answer[first.url] = 0
	run("the first is back", "No stories came from "+second.name+".", len(outlets)-1)
}

func TestOutagesNeedDepthNotAge(t *testing.T) {
	now := captured.Unix()
	// IODA scores are the drop in percent times the minutes it lasted.
	row := func(src string, start, hours int64, drop float64) iodaRow {
		score := drop * float64(hours*60)
		return iodaRow{Location: "country/PK", Start: start, Duration: hours * 3600, Source: src, Score: &score}
	}
	outs := func(rows ...iodaRow) []*model.Event { ev, _ := Outages(rows, now, world); return ev }
	if n := len(outs(row("bgp", now-20*86400, 480, 3))); n != 0 {
		t.Error("a 3% dip is not an outage, however long it lasts")
	}
	if n := len(outs(row("merit-nt", now-7200, 1, 95))); n != 0 {
		t.Error("background traffic alone proves nothing")
	}
	ev := outs(row("bgp", now-7200, 2, 40), row("merit-nt", now-7000, 1, 90))
	if len(ev) != 1 || ev[0].Props["corroborated"] != true || ev[0].ISO3 != "PAK" || ev[0].Mag != 40 {
		t.Errorf("two signals down together: %+v", ev)
	}
	// A short blip on a second signal does not confirm a week-long drop.
	ev = outs(row("ping-slash24", now-7*86400, 168, 30), row("bgp", now-3*86400, 4, 12))
	if len(ev) != 1 || ev[0].Props["corroborated"] != false || !ev[0].Open {
		t.Errorf("one long signal and one blip: %+v", ev)
	}
}

func TestUnclosedAlarmsAreCheckedAgainstTheSignal(t *testing.T) {
	const step, t0 = 600, 200 * 600
	series := func(low func(i int64) bool) []*float64 {
		v := make([]*float64, 1000)
		for i := range v {
			x := 222.0 + float64(i%3)
			if low(int64(i)) {
				x = 80
			}
			if i%50 != 7 { // the real series has gaps
				v[i] = &x
			}
		}
		return v
	}
	if l, low, ok := lows(series(func(i int64) bool { return i >= 200 }), 0, step, t0, 15); !ok || !low || len(l) != 1 || l[0].from != t0 {
		t.Error("a signal that is still down must stay open")
	}
	l, low, ok := lows(series(func(i int64) bool { return i >= 200 && i < 260 || i == 700 }), 0, step, t0, 15)
	if !ok || low || len(l) != 1 || l[0].to != 260*step || l[0].depth < 60 || l[0].depth > 68 {
		t.Errorf("recovered after ten hours: %+v, low %v", l, low)
	}
	if l, low, ok := lows(series(func(int64) bool { return false }), 0, step, t0, 15); !ok || low || len(l) != 0 {
		t.Error("an alarm with no drop behind it must vanish")
	}
	if _, _, ok := lows(series(func(int64) bool { return false })[:150], 0, step, t0, 15); ok {
		t.Error("no samples after the start means nothing can be said")
	}

	// Low at night only is one long drop. Two good days in between make it two.
	if l, _, _ := lows(series(func(i int64) bool { return i >= 200 && i%144 < 70 }), 0, step, t0, 15); len(l) != 1 {
		t.Errorf("a daily rhythm was cut into %d", len(l))
	}
	l, low, _ = lows(series(func(i int64) bool { return i >= 200 && i < 400 || i >= 700 }), 0, step, t0, 15)
	if !low || len(l) != 2 || l[1].from != 700*step {
		t.Fatalf("down, two good days, down again: %+v", l)
	}
	for i := range l {
		l[i].src = "ping-slash24"
	}
	l = append(l, stretch{src: "bgp", from: 701 * step, to: 1000 * step, depth: 90})
	var rows []iodaRow
	for _, s := range l {
		rows = append(rows, iodaRow{Source: s.src, Start: s.from, Duration: s.to - s.from})
	}
	alarm := &model.Event{ID: fmt.Sprintf("ioda:TN:%d", t0), T0: t0, T1: 1000 * step, Open: true, Mag: 50}
	ev := drops(alarm, l, rows, true, 1000*step)
	if len(ev) != 2 || ev[0].ID != alarm.ID || ev[0].Open || ev[0].T1 != 400*step || ev[0].Props["corroborated"] != false {
		t.Fatalf("the first drop is over and stands alone: %+v", ev)
	}
	if ev[1].ID != "ioda:TN:420000" || !ev[1].Open || ev[1].T0 != 700*step || ev[1].Mag != 90 || ev[1].Props["corroborated"] != true {
		t.Errorf("the second drop is new and confirmed: %+v", ev[1])
	}
}

func TestAirEpisodes(t *testing.T) {
	c := world.Cities()[0]
	pts := make([]store.Point, 240)
	for i := range pts {
		pts[i] = store.Point{T: int64(i) * 3600, V: 80}
	}
	for i := 100; i < 110; i++ {
		pts[i].V = 210
	}
	pts[50].V = 400 // a single bad hour is a glitch, not an episode
	ev := AirEpisodes(c, pts)
	if len(ev) != 1 || ev[0].T0 != 100*3600 || ev[0].T1 != 109*3600 || ev[0].Props["surge"] != true || ev[0].Open {
		t.Fatalf("got %+v", ev)
	}
	for i := 230; i < 240; i++ { // still going, but past its worst
		pts[i].V = 500 - 30*float64(i-230)
	}
	if ev = AirEpisodes(c, pts); len(ev) != 2 || !ev[1].Open || ev[1].Mag != 500 || ev[1].Now != 230 || ev[0].Now != 0 {
		t.Errorf("an ongoing spell: %+v", ev)
	}
	for i := range pts {
		pts[i].V = 190
	}
	if ev = AirEpisodes(c, pts); len(ev) != 1 || ev[0].Props["surge"] != false {
		t.Error("chronically bad air must not count as a surge")
	}
}

// TestStormsKeepPeakAndPresent: the list gives one wind per position. The
// strongest and the latest are different things.
func TestStormsKeepPeakAndPresent(t *testing.T) {
	const doc = `{"events":[
	 {"id":"A","title":"Tropical Cyclone Zita","closed":null,"categories":[{"id":"severeStorms"}],"sources":[],"geometry":[
	  {"date":"2026-12-23T00:00:00Z","type":"Point","coordinates":[-149,-13],"magnitudeValue":65,"magnitudeUnit":"kts"},
	  {"date":"2026-12-24T00:00:00Z","type":"Point","coordinates":[-149,-14],"magnitudeValue":55,"magnitudeUnit":"kts"},
	  {"date":"2026-12-22T00:00:00Z","type":"Point","coordinates":[-149,-12],"magnitudeValue":40,"magnitudeUnit":"kts"}]},
	 {"id":"B","title":"Tropical Cyclone Yani","closed":"2026-12-21T00:00:00Z","categories":[{"id":"severeStorms"}],"sources":[],"geometry":[
	  {"date":"2026-12-20T00:00:00Z","type":"Point","coordinates":[-165,-11],"magnitudeValue":85,"magnitudeUnit":"kts"},
	  {"date":"2026-12-21T00:00:00Z","type":"Point","coordinates":[-165,-10],"magnitudeValue":35,"magnitudeUnit":"kts"}]}]}`
	r, err := ParseEONET([]byte(doc), &Env{Geo: world})
	if err != nil || len(r.Events) != 2 {
		t.Fatal(err, r)
	}
	if a, b := r.Events[0], r.Events[1]; a.Mag != 65 || a.Now != 55 || !a.Open || b.Mag != 85 || b.Now != 0 || b.Open {
		t.Errorf("got %+v and %+v", a, b)
	}
}

// The source names a fire by a country, and sometimes by the wrong one: South
// Sudan has been a country since 2011.
func TestAFireIsNamedByWhereItBurns(t *testing.T) {
	fire := func(title string, lat, lon float64) string {
		return fmt.Sprintf(`{"id":"%s","title":"%s","closed":null,"categories":[{"id":"wildfires"}],"sources":[],"geometry":[{"date":"2026-12-26T00:00:00Z","type":"Point","coordinates":[%v,%v],"magnitudeValue":7306,"magnitudeUnit":"hectare"}]}`, title, title, lon, lat)
	}
	doc := `{"events":[` + strings.Join([]string{
		fire("Wildfire in Sudan 1031045", 6.18, 32.19), fire("Wildfire in South Sudan, Central African Republic 1034616", 6.6, 26.4),
		fire("Hutchinson Wildfire, Hutchinson, Texas", 35.8, -101.4), fire("Wildfire in Brazil 1031046", -9.31, -54.2)}, ",") + `]}`
	r, err := ParseEONET([]byte(doc), &Env{Geo: world})
	if err != nil || len(r.Events) != 4 {
		t.Fatal(err, r)
	}
	bor, two, own, para := r.Events[0], r.Events[1], r.Events[2], r.Events[3]
	if bor.Title != "Wildfire, 70 km E of Bor, South Sudan" || bor.Place != "70 km E of Bor, South Sudan" || bor.Note != "" {
		t.Errorf("%q at %q, %q", bor.Title, bor.Place, bor.Note)
	}
	if !strings.HasSuffix(two.Title, ", South Sudan") || two.Note != "The source names South Sudan, Central African Republic." {
		t.Errorf("%q, %q", two.Title, two.Note)
	}
	if own.Title != "Hutchinson Wildfire, Hutchinson, Texas" || own.ISO3 != "USA" {
		t.Errorf("a fire with its own name became %q in %q", own.Title, own.ISO3)
	}
	if !strings.HasPrefix(para.Title, "Wildfire, ") || !strings.HasSuffix(para.Title, ", Brazil") {
		t.Errorf("%q", para.Title)
	}
	e := finishFires(&Env{Geo: world}, []*model.Event{{Kind: model.Fire, Geo: true, Lat: 9.63, Lon: -0.81}, {Kind: model.Fire, Geo: true, Lat: 0, Lon: -30}})
	if e[0].Title != "Fire cluster, 26 km N of Tamale, Ghana" || e[1].Title != "Fire cluster, open water" {
		t.Errorf("%q and %q", e[0].Title, e[1].Title)
	}
	old := &model.Event{Src: "firms", Kind: model.Fire, Title: "Fire cluster, Ghana", ISO3: "GHA", Geo: true, Lat: 9.63, Lon: -0.81}
	if Renew(&Env{Geo: world}, old); old.Title != e[0].Title {
		t.Errorf("stored by an older version: %q", old.Title)
	}
	if Renew(&Env{Geo: world}, own); own.Title != "Hutchinson Wildfire, Hutchinson, Texas" {
		t.Errorf("a fire with its own name became %q", own.Title)
	}
}

func TestStormEpisodes(t *testing.T) {
	kp := []float64{2, 4.33, 4.67, 5.67, 3, 5, 1, 1, 1, 7}
	pts := make([]store.Point, len(kp))
	for i, v := range kp {
		pts[i] = store.Point{T: int64(i+1) * 10800, V: v}
	}
	ev := StormEpisodes("swpc", pts)
	if len(ev) != 2 || ev[0].Title != "Geomagnetic storm, G2" || ev[1].Title != "Geomagnetic storm, G3" {
		t.Fatalf("got %d: %+v", len(ev), ev)
	}
}

// A short text cut from a big file keeps all of that file in memory unless it
// is copied. A week of GDELT history is 672 such files.
func TestCodedRowsLetGoOfTheirFile(t *testing.T) {
	line := make([]string, 61)
	line[26], line[27], line[28], line[59] = "141", "141", "14", "20261224180000"
	line[52], line[56], line[57], line[60] = "Jakarta, Indonesia", "-6.2", "106.8", "https://news.example/a/b"
	var file bytes.Buffer
	z := zip.NewWriter(&file)
	w, _ := z.Create("export.CSV")
	fmt.Fprintln(w, strings.Join(line, "\t"))
	fmt.Fprintln(w, strings.Repeat("x", 900_000)) // rows of no use
	z.Close()

	heap := func() uint64 {
		runtime.GC()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return m.HeapAlloc
	}
	before := heap()
	var kept []CodedEvent
	for range 40 {
		rows, err := ParseGDELT(file.Bytes(), world)
		if err != nil || len(rows) != 1 || rows[0].Domain != "news.example" {
			t.Fatalf("got %d rows, %v", len(rows), err)
		}
		kept = append(kept, rows...)
	}
	if grown := int64(heap()) - int64(before); grown > 2<<20 {
		t.Errorf("%d rows hold %d KB", len(kept), grown>>10)
	}
	runtime.KeepAlive(kept)
}

func TestGScale(t *testing.T) { // from NOAA's own table: "Kp = 8, including a 9-" is G4
	for kp, want := range map[float64]int{4.33: 0, 4.67: 1, 5.33: 1, 5.67: 2, 6.67: 3, 7.67: 4, 8.67: 4, 9: 5} {
		if got := GScale(kp); got != want {
			t.Errorf("Kp %v is G%d, want G%d", kp, got, want)
		}
	}
}

func TestFlareClass(t *testing.T) {
	for flux, want := range map[float64]string{3.2e-6: "C3.2", 1e-4: "X1.0", 2.5e-5: "M2.5", 4.4e-7: "B4.4"} {
		if got := FlareClass(flux); got != want {
			t.Errorf("%g is %s, want %s", flux, got, want)
		}
	}
}

func TestFIRMSClustering(t *testing.T) {
	csv := "latitude,longitude,bright_ti4,scan,track,acq_date,acq_time,satellite,confidence,version,bright_ti5,frp,daynight\n"
	line := func(lat, lon string, conf, frp string) string {
		return lat + "," + lon + ",330,0.4,0.4,2026-12-24,0630,N20," + conf + ",2.0NRT,280," + frp + ",D\n"
	}
	for i := 0; i < 5; i++ {
		csv += line("-2.05", "113.0"+string(rune('1'+i)), "nominal", "80")
	}
	csv += line("-2.05", "113.09", "low", "900") // sun glint
	csv += line("40.00", "-100.0", "high", "12") // one small field burn
	spots, err := ParseFIRMS(strings.NewReader(csv))
	if err != nil || len(spots) != 6 {
		t.Fatalf("%d detections, err %v", len(spots), err)
	}
	ev := ClusterFires(spots, nil)
	if len(ev) != 1 || ev[0].Mag != 400 || ev[0].Props["detections"] != 5 {
		t.Fatalf("got %+v", ev)
	}
	// A second overpass sees the same fire again. Its power must not double.
	for i := 0; i < 5; i++ {
		csv += strings.Replace(line("-2.05", "113.0"+string(rune('1'+i)), "nominal", "60"), ",0630,", ",1812,", 1)
	}
	again, _ := ParseFIRMS(strings.NewReader(csv))
	if ev := ClusterFires(again, nil); len(ev) != 1 || ev[0].Mag != 400 || ev[0].Props["detections"] != 10 {
		t.Fatalf("two passes: got %+v", ev)
	}
	mask := map[[2]int]bool{{int(math.Floor(-2.05 / fireCellDeg)), 1130}: true}
	if n := len(ClusterFires(spots, mask)); n != 0 {
		t.Error("a permanent heat source should be masked")
	}
	if n := len(packFires(spots, captured.Unix())); n != 6*12 {
		t.Errorf("packed %d bytes", n)
	}
}

func TestDODS(t *testing.T) {
	v, err := parseDODS(fixture(t, "gfs.dods"), 1, 7, 12)
	if err != nil {
		t.Fatal(err)
	}
	if got := v[0][0]; math.Abs(float64(got)-9.487) > 0.01 { // the same cell read as CSV gave 9.487029
		t.Errorf("first value %v", got)
	}
	if _, err := parseDODS(fixture(t, "gfs.dods")[:300], 1, 7, 12); err == nil {
		t.Error("accepted a truncated grid")
	}
}

func TestOpenSkyKeepsOnlyAirborne(t *testing.T) {
	f, err := ParseOpenSky(fixture(t, "opensky.json"))
	if err != nil || len(f.Lat) == 0 || len(f.Lat) != len(f.Call) || len(f.Lat) != len(f.Track) {
		t.Fatalf("%+v %v", f, err)
	}
	for _, a := range f.Age {
		if a > 60 {
			t.Error("kept a stale aircraft")
		}
	}
}

func TestEverySourceStaysOnTheAllowlist(t *testing.T) {
	urls := []string{gdeltURL(captured.Unix()), firmsBase + "24h.csv", swpc}
	for _, o := range outlets {
		urls = append(urls, o.url)
	}
	for layer, l := range Layers {
		date := "2026-12-24"
		if l.Step == "half" {
			date = "20261224T0030"
		}
		u, ok := TileURL(layer, date, 3, 1, 2)
		if !ok {
			t.Errorf("no tile address for %s", layer)
		}
		urls = append(urls, u)
	}
	for _, s := range urls {
		u, err := url.Parse(s)
		if err != nil || egress.Check(u) != nil {
			t.Errorf("%s would be blocked", s)
		}
	}
	for _, bad := range []struct {
		date      string
		z, row, c int
	}{{"../../etc", 3, 1, 1}, {"2026-12-24", 99, 0, 0}, {"2026-12-24", 3, -1, 0}} {
		if u, ok := TileURL("truecolor", bad.date, bad.z, bad.row, bad.c); ok {
			t.Errorf("built %s from bad input", u)
		}
	}
	for _, date := range []string{"2026-12-24", "20261224T0010", "20261224T00:30", "../20261224T0030"} {
		if u, ok := TileURL("rain", date, 3, 1, 2); ok {
			t.Errorf("built %s from %q", u, date)
		}
	}
	if u, _ := TileURL("rain", "20261224T0030", 3, 1, 2); !strings.Contains(u, "/2026-12-24T00:30:00Z/") {
		t.Errorf("half-hourly picture at %s", u)
	}
}

func TestSafeURL(t *testing.T) {
	for in, want := range map[string]string{"javascript:alert(1)": "", " https://a.b/c ": "https://a.b/c", "data:text/html,x": "", "": ""} {
		if got := safeURL(in); got != want {
			t.Errorf("%q became %q", in, got)
		}
	}
}

// TestMonitoringFaultIsNotAGlobalBlackout replays what live data showed: many
// countries "failing" at the same minute on one signal. Only the one with a
// second, independent signal is believed.
func TestMonitoringFaultIsNotAGlobalBlackout(t *testing.T) {
	now := captured.Unix()
	hour := func(cc, src string, ago int64, drop float64) iodaRow {
		score := drop * 60
		return iodaRow{Location: "country/" + cc, Start: now - ago, Duration: 3600, Source: src, Score: &score}
	}
	var rows []iodaRow
	for i, cc := range []string{"ER", "LS", "PW", "GW", "KM", "KI", "BT", "SR", "FJ"} {
		rows = append(rows, hour(cc, "bgp", 7200-int64(i)*30, 12))
	}
	rows = append(rows, hour("FJ", "ping-slash24", 7100, 45), hour("IR", "bgp", 40000, 60))
	ev, faults := Outages(rows, now, world)
	if faults != 8 || len(ev) != 2 {
		t.Fatalf("%d faults, %d outages kept", faults, len(ev))
	}
	for _, e := range ev {
		if e.ISO3 != "FJI" && e.ISO3 != "IRN" {
			t.Errorf("kept %s", e.Title)
		}
	}
}

func TestSyndicatedStoryCountsOnce(t *testing.T) {
	row := func(link string) CodedEvent {
		u := strings.Split(link, "/")
		return CodedEvent{Root: "19", GeoType: 3, Place: "Springfield, Ohio, United States", ISO3: "USA", Lat: 39.9, Lon: -83.8, T: captured.Unix(), Domain: u[2], URL: link}
	}
	var copies []CodedEvent
	for _, d := range []string{"wabc.example", "kiss.example", "rock.example", "talk.example", "news.example"} {
		copies = append(copies, row("https://"+d+"/featured/content/2026-12-24-shots-fired-downtown/"))
	}
	if n := len(Unrest(copies, world)); n != 0 {
		t.Error("five copies of one article passed for five reports")
	}
	copies = append(copies, row("https://one.example/local/police-respond-downtown-springfield"), row("https://two.example/world/clashes-in-ohio-continue"))
	if ev := Unrest(copies, world); len(ev) != 1 || ev[0].Mag != 3 {
		t.Errorf("three independent stories gave %+v", ev)
	}
}

func TestCityFeedsDoNotOverwriteEachOther(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "gios.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	env := &Env{Store: st, Geo: world, Now: func() time.Time { return captured }}
	temp, aqi := 28.5, 98.0
	var wg sync.WaitGroup
	cities := world.Cities()[:20]
	for _, c := range cities { // both feeds landing at once, again and again
		wg.Go(func() { mergeCities(env, map[int]func(*CityNow){c.ID: func(n *CityNow) { n.Temp = &temp }}) })
		wg.Go(func() { mergeCities(env, map[int]func(*CityNow){c.ID: func(n *CityNow) { n.AQI = &aqi }}) })
	}
	wg.Wait()
	all := latestCities(env)
	for _, c := range cities {
		if n := all[c.ID]; n == nil || n.Temp == nil || n.AQI == nil {
			t.Fatalf("%s lost a reading: %+v", c.Name, n)
		}
	}
}

// TestSharedDataSetsTakeTurns: a data set that several feeds fill says which
// version was made last, so that one which arrives late cannot undo it.
func TestSharedDataSetsTakeTurns(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "gios.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	env := &Env{Store: st, Geo: world, Now: func() time.Time { return captured }}
	g, b, s := &grids{of: map[string]PowerGrid{}, asked: map[string]int64{}}, newBoard(), newSea()
	blob := func(name string, r *Result, err error) Blob {
		if err != nil {
			t.Fatal(name, err)
		}
		return r.Blobs[name]
	}
	for name, next := range map[string]func() Blob{
		"cities": func() Blob {
			c, err := mergeCities(env, nil)
			return blob("cities", &Result{Blobs: map[string]Blob{"cities": c}}, err)
		},
		"power": func() Blob {
			r, err := g.add(env, operators[0], []PowerGrid{{T: captured.Unix(), MW: map[string]float64{"wind": 1}}})
			return blob("power", r, err)
		},
		"quotes": func() Blob { r, err := b.result(env, 1, ""); return blob("quotes", r, err) },
		"ships":  func() Blob { r, err := s.result(env, 1, ""); return blob("ships", r, err) },
	} {
		if one, two := next().Turn, next().Turn; one <= 0 || two <= one {
			t.Errorf("%s: version %d, then %d", name, one, two)
		}
	}

	// All operators answering at once: the last version made holds every one of them.
	var wg sync.WaitGroup
	var mu sync.Mutex
	var last Blob
	for i := range 40 {
		wg.Go(func() {
			r, err := g.add(env, operators[0], []PowerGrid{{ID: fmt.Sprint("grid", i), T: captured.Unix(), MW: map[string]float64{"wind": 1}}})
			mu.Lock()
			defer mu.Unlock()
			if x := blob("power", r, err); x.Turn > last.Turn {
				last = x
			}
		})
	}
	wg.Wait()
	if l := unpack[[]PowerGrid](t, &Result{Blobs: map[string]Blob{"power": last}}, "power"); len(l) != 41 {
		t.Errorf("%d of 41 grids", len(l))
	}
}

func TestWindFile(t *testing.T) {
	got := parseWind([]byte(`[["time_tag","speed","density","temperature","bx","by","bz","bt"],
		["2026-12-17T20:20:00Z",344.7,1.04,75672.0,-2.11,1.31,-4.81,5.45],
		["2026-12-17T20:21:00Z",345.0,1.05,75672.0,-2.11,1.31,-4.81,5.45],
		["2026-12-17T20:25:00Z",null,1.10,75672.0,-2.11,1.31,3.2,5.5]]`))
	by := map[string][]float64{}
	for _, s := range got {
		by[s.Series] = append(by[s.Series], s.V)
	}
	if len(by["sw.speed"]) != 1 || by["sw.speed"][0] != 344.7 || len(by["sw.bz"]) != 2 || by["sw.bz"][1] != 3.2 || len(by["sw.density"]) != 2 || len(by["sw.bt"]) != 2 {
		t.Errorf("read %v", by)
	}
	if parseWind([]byte("<html>")) != nil {
		t.Error("an error page is not data")
	}
}

// TestFirstReadingIsCompared: on the very first launch the weather is there a
// few seconds before the month it is held against.
func TestFirstReadingIsCompared(t *testing.T) {
	const now = 1798148700 // 21:45 UTC
	hour := int64(now / 3600 * 3600)
	var temp, air []store.Point
	for h := int64(720); h >= 0; h-- {
		at := hour - h*3600
		temp = append(temp, store.Point{T: at, V: 10 + float64((at/3600)%24)}) // 31 degrees at 21:00, every day
		air = append(air, store.Point{T: at, V: 80})
	}
	temp[len(temp)-1].V = 99 // the present hour is what is compared, not part of the normal
	n := CityNow{T: now}
	n.compare(temp, air)
	if n.Norm == nil || *n.Norm != 31 || n.AQNorm == nil || *n.AQNorm != 80 {
		t.Errorf("normal %v and %v", n.Norm, n.AQNorm)
	}
	own := 12.5
	n = CityNow{T: now, Norm: &own}
	if n.compare(temp, nil); *n.Norm != 12.5 || n.AQNorm != nil {
		t.Error("a normal that is already known must stay, and none must be made up")
	}
	n = CityNow{}
	if n.compare(temp, air); n.Norm != nil {
		t.Error("nothing to compare without a reading")
	}
}

type web func(url string) (int, string)

func (f web) RoundTrip(r *http.Request) (*http.Response, error) {
	code, body := f(r.URL.String())
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}, Request: r}, nil
}

// TestLargeFilesOnlyFillGaps: a feed read every five minutes must not fetch a
// week each time, but it has to notice that the computer was asleep.
func TestLargeFilesOnlyFillGaps(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "gios.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	clock := captured.Truncate(5 * time.Minute)
	var asked []string
	broken, silent := false, false
	env := &Env{Store: st, HTTP: egress.New(), Now: func() time.Time { return clock }}
	env.HTTP.HTTP.Transport = web(func(u string) (int, string) {
		span := time.Hour
		if strings.HasSuffix(u, "solar-wind.json") {
			span = 7 * 24 * time.Hour
		}
		asked = append(asked, map[bool]string{true: "hour", false: "week"}[span == time.Hour])
		if broken {
			return 500, ""
		}
		b := []byte(`[["time_tag","speed","bz"]`)
		for at := clock.Add(-span); !at.After(clock); at = at.Add(5 * time.Minute) {
			if !silent || at.Before(clock.Add(-3*time.Hour)) || span == time.Hour {
				b = fmt.Appendf(b, `,["%s",400,1]`, at.Format("2006-01-02T15:04:05Z"))
			}
		}
		return 200, string(append(b, ']'))
	})
	fetch := newSolarWind()
	run := func(what, want string) {
		t.Helper()
		asked = nil
		if r, err := fetch(context.Background(), env); err == nil && !silent {
			st.PutSamples(r.Samples)
		}
		if got := strings.Join(asked, " "); got != want {
			t.Errorf("%s: asked for %q, want %q", what, got, want)
		}
	}
	broken = true
	run("first launch, service down", "week")
	broken = false
	run("first launch, second try", "week")
	for range 3 {
		clock = clock.Add(5 * time.Minute)
		run("an ordinary visit", "hour")
	}
	clock = clock.Add(8 * time.Hour)
	run("after a night's sleep", "week")
	clock = clock.Add(5 * time.Minute)
	run("awake again", "hour")
	silent = true // the satellite sends nothing new
	clock = clock.Add(7 * time.Hour)
	run("nothing new for hours", "week")
	clock = clock.Add(5 * time.Minute)
	run("still nothing", "hour")
}

// TestAddedCountry: a country that the reader adds gets its weather, and the
// month that this is held against, without asking for all the others again.
func TestAddedCountry(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "gios.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	g, err := geo.Load()
	if err != nil {
		t.Fatal(err)
	}
	clock := captured.Truncate(time.Hour).Add(20 * time.Minute)
	env := &Env{Store: st, Geo: g, HTTP: egress.New(), Now: func() time.Time { return clock }}
	present, month := 0, 0
	env.HTTP.HTTP.Transport = web(func(u string) (int, string) {
		q, _ := url.Parse(u)
		n := len(strings.Split(q.Query().Get("latitude"), ","))
		row := fmt.Sprintf(`{"current":{"time":%d,"temperature_2m":31,"us_aqi":60}}`, clock.Unix())
		if q.Query().Has("hourly") {
			month += n
			var at, v []string
			for h := clock.Truncate(time.Hour).Add(-30 * 24 * time.Hour); h.Before(clock.Add(5 * time.Hour)); h = h.Add(time.Hour) {
				at, v = append(at, fmt.Sprint(h.Unix())), append(v, "25")
			}
			row = fmt.Sprintf(`{"hourly":{"time":[%s],"%s":[%s]}}`, strings.Join(at, ","), q.Query().Get("hourly"), strings.Join(v, ","))
		} else {
			present += n
		}
		return 200, "[" + strings.TrimSuffix(strings.Repeat(row+",", n), ",") + "]"
	})
	visit := func(what string, fetch func(context.Context, *Env) (*Result, error), now, past int) map[int]*CityNow {
		t.Helper()
		present, month = 0, 0
		r, err := fetch(context.Background(), env)
		if err != nil {
			t.Fatal(what, err)
		}
		st.PutSamples(r.Samples)
		if present != now || month != past {
			t.Errorf("%s: asked for %d cities and the month of %d, want %d and %d", what, present, month, now, past)
		}
		return latestCities(env)
	}
	visit("the first twelve", fetchCityWeather, 144, 0)
	if err := env.SetWatch([]string{"MYS"}); err != nil {
		t.Fatal(err)
	}
	clock = clock.Add(5 * time.Minute)
	const kl = 1735161
	visit("a new country", fetchCityWeather, 12, 12)
	all := visit("its air", fetchCityAir, 156, 12) // nothing has asked for the air of the others yet
	if c := all[kl]; c == nil || *c.Temp != 31 || c.Norm == nil || *c.Norm != 25 || *c.AQI != 60 || c.AQNorm == nil || *c.AQNorm != 25 {
		t.Errorf("Kuala Lumpur: %+v", c)
	}
	clock = clock.Add(time.Hour)
	visit("an ordinary visit", fetchCityWeather, 156, 0)

	// After a restart it is still there, and gone once it is taken back.
	if env.Geo, err = geo.Load(); err != nil {
		t.Fatal(err)
	}
	if err := env.Recall(); err != nil || len(env.Geo.Cities()) != 156 {
		t.Errorf("after a restart %d cities, %v", len(env.Geo.Cities()), err)
	}
	if err := env.SetWatch(nil); err != nil {
		t.Fatal(err)
	}
	clock = clock.Add(time.Hour)
	if all := visit("without it", fetchCityWeather, 144, 0); len(all) != 144 {
		t.Errorf("%d cities are kept", len(all))
	}
}

type trip func(*http.Request) (*http.Response, error)

func (f trip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Without a connection a week of history is hundreds of requests to nobody. It
// must give up early, and say why, or GIOS would take the failure for an answer.
func TestHistoryWithoutConnection(t *testing.T) {
	asked := atomic.Int32{}
	env := testEnv()
	env.HTTP = egress.New()
	env.HTTP.HTTP = &http.Client{Transport: trip(func(*http.Request) (*http.Response, error) {
		asked.Add(1)
		return nil, &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("no route to host")}
	})}
	if _, err := gdeltHistory(7*24*time.Hour)(context.Background(), env); !egress.Unreached(err) {
		t.Errorf("the reason was lost: %v", err)
	}
	if n := asked.Load(); n < 8 || n > 16 {
		t.Errorf("asked %d times", n)
	}
}

// With NASA's shared key only one of two questions may get through. They must
// take turns, or the second would never be answered.
func TestDONKITakesTurns(t *testing.T) {
	rule := egress.Allow["api.nasa.gov"]
	defer func() { egress.Allow["api.nasa.gov"] = rule }()
	fast := rule
	fast.Gap = 0
	egress.Allow["api.nasa.gov"] = fast
	st, err := store.Open(filepath.Join(t.TempDir(), "gios.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	clock := captured
	run := func(allowed int) (asked []string, r *Result, err error) {
		c := egress.New()
		c.HTTP = &http.Client{Transport: trip(func(q *http.Request) (*http.Response, error) {
			kind := filepath.Base(q.URL.Path)
			asked = append(asked, kind)
			res := &http.Response{StatusCode: http.StatusTooManyRequests, Body: http.NoBody, Header: http.Header{}, Request: q}
			if len(asked) <= allowed {
				res.StatusCode, res.Body = http.StatusOK, io.NopCloser(bytes.NewReader(map[string][]byte{"GST": fixture(t, "donki_gst.json"), "CME": []byte("[]")}[kind]))
			}
			return res, nil
		})}
		env := testEnv()
		env.HTTP, env.Store, env.Now = c, st, func() time.Time { return clock }
		r, err = fetchDONKI(context.Background(), env)
		if err == nil {
			for name, b := range r.Blobs { // as the hub does
				if err := st.SetKV("blob:"+name, b.At, b.Data); err != nil {
					t.Fatal(err)
				}
			}
		}
		clock = clock.Add(5 * time.Hour)
		return asked, r, err
	}
	if asked, r, err := run(1); err != nil || fmt.Sprint(asked) != "[GST CME]" || len(r.Events) == 0 || r.Blobs != nil || r.Retry == 0 {
		t.Fatalf("the first time: asked %v, %+v, %v", asked, r, err)
	}
	if asked, r, err := run(1); err != nil || fmt.Sprint(asked) != "[CME GST]" || string(r.Blobs["cme"].Data) != "[]" || r.Retry == 0 {
		t.Fatalf("the second time: asked %v, %+v, %v", asked, r, err)
	}
	if asked, _, err := run(0); err == nil || fmt.Sprint(asked) != "[GST]" {
		t.Fatalf("nothing allowed: asked %v, %v", asked, err)
	}
	if asked, r, err := run(2); err != nil || fmt.Sprint(asked) != "[GST CME]" || len(r.Events) == 0 || r.Blobs == nil || r.Retry != 0 {
		t.Fatalf("both allowed: asked %v, %+v, %v", asked, r, err)
	}
}
