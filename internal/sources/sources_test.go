package sources

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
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
	"slices"
	"strconv"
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

// TestWarningsNameTheirProvince: every service lists its areas in its own way.
func TestWarningsNameTheirProvince(t *testing.T) {
	env := testEnv()
	env.Now = func() time.Time { return time.Date(2026, 12, 30, 21, 30, 0, 0, time.UTC) }
	r, err := ParseWMO(fixture(t, "wmo-areas.json"), env)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]*model.Event{}
	for _, e := range r.Events {
		got[e.Title] = e
	}
	// The place each should be close to, and how many warnings went into it.
	for title, want := range map[string][3]float64{
		"Snow, Scotland, United Kingdom":                  {56.8, -4, 1},
		"Snow, United Kingdom":                            {55.9, -2.9, 1}, // for England too
		"Danger to livestock, New South Wales, Australia": {-33.7, 151, 1},
		"Wind, Western Australia":                         {-31.9, 116, 1}, // which needs no "Australia" after it
		"Rain, Qassim, Saudi Arabia":                      {26.2, 43.9, 1}, // though a Riyadh Al Khabra is on its list
		"Fog, Asir, Saudi Arabia":                         {18.8, 42.5, 2},
		"Rain, Emilia-Romagna, Italy":                     {44.5, 11.3, 1},
		"Wind, Apulia, Italy":                             {41, 16.8, 1},
		"Coastal hazards, Nouvelle-Aquitaine, France":     {44, -0.8, 1},
		"Flooding, France":                                {50, 0.9, 1}, // in Normandy and in the north
		"Gales, Bavaria, Germany":                         {47.5, 11.1, 1},
		"Cold wave, Qinghai, China":                       {36.5, 101.5, 1}, // where a county has the name of the province of Henan
		"Cold wave, Shandong, China":                      {36.3, 118.3, 1}, // and one that of a town near Hong Kong
		"Gales, Beijing, China":                           {39.9, 116.4, 1},
		"Dry air, Gangwon, South Korea":                   {37.9, 128.8, 1},
		"Avalanches, North Ossetia-Alania, Russia":        {43.1, 44.6, 1},
		"Avalanches, Buryatia, Russia":                    {52, 107.6, 1},
		"Thunderstorms, Salta, Argentina":                 {-24.8, -65.4, 1},
	} {
		e := got[title]
		if e == nil {
			t.Errorf("no %q", title)
			continue
		}
		if km := geo.Km(e.Lat, e.Lon, want[0], want[1]); km > 120 || e.Props["areas"] != int(want[2]) || e.Place == "" {
			t.Errorf("%s: %.0f km off at %.1f %.1f, %v areas", title, km, e.Lat, e.Lon, e.Props["areas"])
		}
	}
	// Argentina names no areas for most, and sends the whole set again each time.
	n := 0
	for title, e := range got {
		if strings.HasSuffix(title, ", Argentina") && !strings.Contains(title, "Salta") {
			n += e.Props["areas"].(int)
		}
	}
	if n != 3 {
		t.Errorf("%d areas in Argentina, of which 3 are of the last set", n)
	}
	for _, name := range chineseProvinces {
		at := world.Areas(name, "CHN")
		if len(at) != 1 || at[0].Province != name {
			t.Errorf("%s is %+v", name, at)
		}
	}
	if len(chineseProvinces) != 31 {
		t.Errorf("%d provinces", len(chineseProvinces))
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
	for _, c := range []struct { // stored by an early build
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
		item("(2nd LD) Another train derails", "/news/5", "Transport", "Fri, "+day+" 05:40:00")+ // the same story once more
		item("(EDITORIAL from Korea Times on Dec. 31)", "/news/6", "Opinion", "Fri, "+day+" 05:40:00")+
		item("(URGENT) Another train derails", "/news/7", "Transport", "Fri, "+day+" 05:20:00")+
		"</channel></rss>"), outlet{"x", "X", "", "BGD"}, testEnv())
	if err != nil || len(ev) != 2 || ev[0].Title != "Another train derails" || ev[1].Title != "Newly promoted club wins" {
		t.Fatalf("%v, %d stories", err, len(ev))
	}
	for title, no := range map[string]bool{
		"(EDITORIAL from Korea Herald on Dec. 31)": true, "Trump’s Cuba strikes: A dangerous violation of sovereignty | The Hindu Editorial": true, "Today in Korean history": true, "Yonhap News Summary": true,
		"Top headlines in major S. Korean newspapers": true, "Morning news brief": true, "Daily Quiz: On the Cuban revolution": true, "Can you get 10/10 in our last history quiz for 2026?": true,
		"Special counsel quizzes ex-NEC chief over alleged fund misuse": false, "Peter Obi, PREMIUM TIMES and the test of Editorial Independence": false, "Trump set to sign bill seeking AI chip curbs on China: What we know": false,
	} {
		if filler.MatchString(title) != no {
			t.Errorf("%q: filler %v", title, !no)
		}
	}
}

// TestSilentNewsroomIsNamed: a feed that answers with nothing for years must not go unnoticed.
func TestSilentNewsroomIsNamed(t *testing.T) {
	hurry(t, "feeds.bbci.co.uk", "rss.dw.com")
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
	uk := slices.IndexFunc(outlets, func(o outlet) bool { return o.id == "bbc-uk" })
	answer[second.url], answer[outlets[uk].url] = 0, 404
	run("a second feed is gone", "No stories came from BBC (United Kingdom).", len(outlets)-1)
}

// TestTwoFeedsOneNewsroom: a story may be in the feed for the world and in the
// one for the country. It is one story, of one newsroom, and the national feed
// knows which Newport is meant.
func TestTwoFeedsOneNewsroom(t *testing.T) {
	hurry(t, "feeds.bbci.co.uk", "rss.dw.com")
	names := Outlets()
	if slices.Sort(names); len(slices.Compact(slices.Clone(names))) != len(names) || len(names) != len(outlets)-2 {
		t.Errorf("%d newsrooms for %d feeds: %v", len(names), len(outlets), names)
	}
	env := testEnv()
	env.HTTP = egress.New()
	env.HTTP.HTTP.Transport = web(func(u string) (int, string) {
		if !strings.Contains(u, "bbci") {
			return 200, "<rss><channel></channel></rss>"
		}
		return 200, "<rss><channel><item><title>Newport bridge closed by high winds</title><link>https://www.bbc.co.uk/news/1</link><pubDate>" + captured.Format(time.RFC1123Z) + "</pubDate></item></channel></rss>"
	})
	r, err := newHeadlines()(context.Background(), env)
	if err != nil || len(r.Events) != 1 || r.Events[0].ISO3 != "GBR" || !strings.HasPrefix(r.Events[0].Place, "Newport") {
		t.Errorf("%v, %d stories, %+v", err, len(r.Events), r.Events)
	}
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
	ev := AirEpisodes(c, pts, nil)
	if len(ev) != 1 || ev[0].T0 != 100*3600 || ev[0].T1 != 109*3600 || ev[0].Props["surge"] != true || ev[0].Open {
		t.Fatalf("got %+v", ev)
	}
	for i := 230; i < 240; i++ { // still going, but past its worst
		pts[i].V = 500 - 30*float64(i-230)
	}
	if ev = AirEpisodes(c, pts, nil); len(ev) != 2 || !ev[1].Open || ev[1].Mag != 500 || ev[1].Now != 230 || ev[0].Now != 0 {
		t.Errorf("an ongoing spell: %+v", ev)
	}
	for i := range pts {
		pts[i].V = 190
	}
	if ev = AirEpisodes(c, pts, nil); len(ev) != 1 || ev[0].Props["surge"] != false {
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
	const now = 1798146900 // 21:15 UTC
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
	n = CityNow{T: now + 1800} // at 21:45 it is nearly ten
	if n.compare(temp, nil); n.Norm == nil || *n.Norm != 32 {
		t.Errorf("normal %v at 21:45", n.Norm)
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

// meteo answers like Open-Meteo, which sends a list, or a bare object if it is
// asked about one place only. What it says follows from the hour of the day.
type meteo struct {
	clock              *time.Time
	present, month     int // how many places were asked about
	back, asks, broken int // hours into the past, requests, and the first of them that fails
	dust               float64
}

func warmth(h int64) float64 { return 20 + float64(h/3600%24)/2 }
func smog(h int64) float64   { return 60 + 3*float64(h/3600%24) }

func (m *meteo) answer(u string) (int, string) {
	if m.asks++; m.broken > 0 && m.asks >= m.broken {
		return 500, "{}"
	}
	p, _ := url.Parse(u)
	q := p.Query()
	number := func(k string) time.Duration { n, _ := strconv.Atoi(q.Get(k)); return time.Duration(n) }
	n := len(strings.Split(q.Get("latitude"), ","))
	from, to := m.clock.Truncate(time.Hour).Add(-number("past_hours")*time.Hour), m.clock.Truncate(time.Hour).Add((number("forecast_hours")-1)*time.Hour)
	if q.Has("past_days") {
		from = m.clock.Truncate(24 * time.Hour).Add(-number("past_days") * 24 * time.Hour)
		to = m.clock.Truncate(24 * time.Hour).Add(number("forecast_days")*24*time.Hour - time.Hour)
		m.month += n
	} else {
		m.present += n
		m.back = int(number("past_hours"))
	}
	hours := map[string][]any{}
	for t := from; !t.After(to); t = t.Add(time.Hour) {
		h := t.Unix()
		hours["time"] = append(hours["time"], h)
		for _, v := range strings.Split(q.Get("hourly"), ",") {
			x := map[string]float64{"temperature_2m": warmth(h), "us_aqi": smog(h), "precipitation": float64(t.UTC().Hour()) / 10, "weather_code": float64(t.UTC().Hour()), "is_day": float64(t.UTC().Hour() / 12), "dust": m.dust, "pm10": m.dust, "pm2_5": m.dust / 8}[v]
			hours[v] = append(hours[v], x)
		}
	}
	row, _ := json.Marshal(map[string]any{"hourly": hours})
	if n == 1 {
		return 200, string(row)
	}
	return 200, "[" + strings.TrimSuffix(strings.Repeat(string(row)+",", n), ",") + "]"
}

// hurry drops the pause between two requests. Nobody has to be spared here.
func hurry(t *testing.T, hosts ...string) {
	for _, h := range hosts {
		rule := egress.Allow[h]
		quick := rule
		quick.Gap = 0
		egress.Allow[h] = quick
		t.Cleanup(func() { egress.Allow[h] = rule })
	}
}

func weatherRoom(t *testing.T, clock *time.Time) (*Env, *meteo) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "gios.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	g, err := geo.Load()
	if err != nil {
		t.Fatal(err)
	}
	hurry(t, "api.open-meteo.com", "air-quality-api.open-meteo.com")
	m := &meteo{clock: clock}
	env := &Env{Store: st, Geo: g, HTTP: egress.New(), Now: func() time.Time { return *clock }}
	env.HTTP.HTTP.Transport = web(m.answer)
	return env, m
}

// TestCityWeather follows the weather of the cities from a first launch through
// an added country, a restart, a night with the computer off and a service that
// fails halfway.
func TestCityWeather(t *testing.T) {
	clock := captured.Truncate(24 * time.Hour).Add(10*time.Hour + 20*time.Minute)
	env, m := weatherRoom(t, &clock)
	visit := func(what string, fetch func(context.Context, *Env) (*Result, error), now, past int) (map[int]*CityNow, *Result) {
		t.Helper()
		m.present, m.month, m.asks = 0, 0, 0
		r, err := fetch(context.Background(), env)
		if err != nil {
			t.Fatal(what, err)
		}
		env.Store.PutSamples(r.Samples)
		if m.present != now || m.month != past {
			t.Errorf("%s: asked for %d cities and the month of %d, want %d and %d", what, m.present, m.month, now, past)
		}
		return latestCities(env), r
	}
	const jakarta, kl, singapore = 1642911, 1735161, 1880252
	unbroken := func(what, series string, days int) {
		t.Helper()
		p, err := env.Store.Series(context.Background(), series, clock.Unix()-int64(days)*86400, clock.Unix())
		if err != nil || len(p) < 24*days {
			t.Errorf("%s: %d hours on record in %d days, %v", what, len(p), days, err)
		}
		for i := range p {
			if i > 0 && p[i].T != p[i-1].T+3600 {
				t.Errorf("%s: a hole before %s", what, time.Unix(p[i].T, 0).UTC())
			}
			if want := map[bool]float64{true: warmth(p[i].T), false: smog(p[i].T)}[series[0] == 't']; p[i].V != want {
				t.Errorf("%s: %v at %s, want %v", what, p[i].V, time.Unix(p[i].T, 0).UTC(), want)
			}
		}
	}

	// On a first launch the month is the business of cityHistory.
	all, _ := visit("the first launch", fetchCityWeather, 276, 0)
	if c := all[jakarta]; c == nil || *c.Temp != 25.2 || *c.Rain != 1.1 || *c.Code != 11 || *c.Day != 0 || c.Norm != nil || c.T != clock.Unix() {
		t.Errorf("at 10:20 Jakarta has %+v", c)
	}
	if all, _ = visit("the month", cityHistory, 0, 2*276); all[jakarta].Norm == nil || *all[jakarta].Norm != 25 {
		t.Errorf("Jakarta's usual temperature: %+v", all[jakarta])
	}

	// A country that is added costs its own questions only.
	if err := env.SetWatch([]string{"MYS"}); err != nil {
		t.Fatal(err)
	}
	clock = clock.Add(25 * time.Minute)
	visit("a new country", fetchCityWeather, 12, 12)
	all, _ = visit("the air of all", newCityAir(), 288, 12)
	if c := all[kl]; c == nil || *c.Temp != 25.4 || c.Norm == nil || *c.Norm != 25.5 || *c.Day != 0 || *c.AQI != 92 || c.AQNorm == nil {
		t.Errorf("at 10:45 Kuala Lumpur has %+v", c)
	}
	unbroken("Kuala Lumpur", fmt.Sprintf("aqi.%d", kl), 29)

	// Each visit asks about half of them, and the present is read from the rest.
	clock = clock.Add(time.Hour)
	all, _ = visit("an ordinary visit", fetchCityWeather, 144, 0)
	for id, c := range all {
		if c.T != clock.Unix() || *c.Temp != 25.9 || *c.Day != 1 {
			t.Fatalf("at 11:45 city %d has %+v", id, c)
		}
	}
	clock = clock.Add(time.Hour)
	visit("the next one", fetchCityWeather, 144, 0)
	var l outlooks
	b, _, _ := env.Store.GetKV("outlook:temp")
	if json.Unmarshal(b, &l); len(l.Cities) != 288 {
		t.Errorf("%d outlooks are kept", len(l.Cities))
	}
	for id, o := range l.Cities {
		if clock.Unix()-o.Asked > 3600 {
			t.Fatalf("city %d waits longer than two hours", id)
		}
	}

	// A restart asks for nothing again. One city alone gets no list for an answer.
	var err error
	if env.Geo, err = geo.Load(); err != nil {
		t.Fatal(err)
	}
	if err := env.Recall(); err != nil || len(env.Geo.Cities()) != 288 {
		t.Errorf("after a restart %d cities, %v", len(env.Geo.Cities()), err)
	}
	clock = clock.Add(5 * time.Minute)
	visit("after a restart", fetchCityWeather, 0, 0)
	if err := env.SetWatch([]string{"MYS", "SGP"}); err != nil {
		t.Fatal(err)
	}
	if all, _ = visit("a single city", fetchCityWeather, 1, 1); all[singapore] == nil || all[singapore].Norm == nil {
		t.Errorf("Singapore: %+v", all[singapore])
	}
	if err := env.SetWatch(nil); err != nil {
		t.Fatal(err)
	}

	// The hours of a night are asked for in the morning.
	clock = clock.Add(9 * time.Hour)
	_, r := visit("after a night", fetchCityWeather, 276, 0)
	if m.back < 10 || r.Reach < 10*time.Hour || len(latestCities(env)) != 276 {
		t.Errorf("reached %d h back, says %v, and keeps %d cities", m.back, r.Reach, len(latestCities(env)))
	}
	unbroken("Jakarta after a night", fmt.Sprintf("temp.%d", jakarta), 29)
	clock = clock.Add(time.Hour)
	visit("awake again", fetchCityWeather, 138, 0)

	// What comes before a failure is kept, and only the rest is asked again.
	clock, m.broken = clock.Add(12*time.Hour), 3
	before := latestCities(env)[jakarta].T
	all, r = visit("a failure halfway", fetchCityWeather, 96, 0)
	if r.Retry == 0 || r.Note == "" || r.Count != 96 || all[jakarta].T != before && all[jakarta].T != clock.Unix() {
		t.Errorf("%d cities, again in %v, %q", r.Count, r.Retry, r.Note)
	}
	clock, m.broken = clock.Add(r.Retry), 0
	if all, r = visit("the rest", fetchCityWeather, 180, 0); r.Retry != 0 || all[jakarta].T != clock.Unix() {
		t.Errorf("again in %v, Jakarta at %d", r.Retry, all[jakarta].T)
	}
	clock, m.broken, m.asks = clock.Add(3*time.Hour), 1, 0
	if r, err := fetchCityWeather(context.Background(), env); err == nil {
		t.Errorf("a service that is down passes for an answer: %+v", r)
	}
}

// TestCountriesOfANewRelease: the cities that a new version brings get their
// month too, although the record of the others began long ago.
func TestCountriesOfANewRelease(t *testing.T) {
	clock := captured.Truncate(time.Hour).Add(10 * time.Minute)
	env, m := weatherRoom(t, &clock)
	var old []model.Sample
	for _, c := range env.Geo.Cities()[:144] {
		for h := clock.Truncate(time.Hour).Add(-72 * time.Hour); h.Before(clock); h = h.Add(time.Hour) {
			old = append(old, model.Sample{Series: fmt.Sprintf("aqi.%d", c.ID), T: h.Unix(), V: 50})
		}
	}
	if err := env.Store.PutSamples(old); err != nil {
		t.Fatal(err)
	}
	r, err := newCityAir()(context.Background(), env)
	if err != nil || m.present != 276 || m.month != 132 || r.Count != 276 {
		t.Errorf("asked for %d and the month of %d, %v", m.present, m.month, err)
	}
	usual := func() (out []float64) {
		for _, c := range latestCities(env) {
			out = append(out, *c.AQNorm)
		}
		slices.Sort(out)
		return out
	}
	first := usual() // from the month as it came, and then from the record
	env.Store.PutSamples(r.Samples)
	if _, err := newCityAir()(context.Background(), env); err != nil || !slices.Equal(first, usual()) {
		t.Errorf("what is usual changes from one look to the next, %v", err)
	}
	for _, x := range r.Samples { // what is on record is not written over
		if slices.Contains(old, model.Sample{Series: x.Series, T: x.T, V: 50}) {
			t.Fatalf("%+v replaces an old hour", x)
		}
	}
}

func TestReadingAnOutlook(t *testing.T) {
	x := func(v ...float64) (out []*float64) {
		for _, f := range v {
			out = append(out, &f)
		}
		return out
	}
	o := &outlook{Asked: 7200, From: 3600, V: [][]*float64{x(10, 20, 30), x(0, 1, 1), x(5, 6, 7)}}
	o.V[2][2] = nil
	show := func(p *float64) string {
		if p == nil {
			return "-"
		}
		return fmt.Sprint(*p)
	}
	for now, want := range map[int64]string{3600: "10 0 6", 5000: "13.9 0 6", 5400: "15 1 6", 7199: "20 1 6", 7200: "20 1 -", 10800: "30 1 -", 0: "- - 5"} {
		if got := show(o.at(0, now, 1)) + " " + show(o.near(1, now)) + " " + show(o.during(2, now)); got != want {
			t.Errorf("at %d: %s, want %s", now, got, want)
		}
	}
	for now, want := range map[int64]bool{0: false, 7199: false, 7200: true, 10799: true, 10800: false} { // asked at 7200
		if o.covers(now, 3) != want {
			t.Errorf("covers %d: %v", now, !want)
		}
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
