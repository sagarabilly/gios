package hub

import (
	"fmt"
	"strings"
	"testing"

	"gios/internal/sources"
)

// teller feeds versions of one data set to a hub and returns what the journal
// says about each of them.
func teller(t *testing.T, name string) (r *rig, say func(body string) []string) {
	r = newRig(t)
	r.keepJournal()
	return r, func(body string) []string {
		t.Helper()
		n := len(r.lines("notice"))
		r.clock += 60
		r.ingest(&sources.Source{ID: name}, &sources.Result{Blobs: map[string]sources.Blob{name: {Type: "application/json", Data: []byte(body), At: r.clock}}})
		return r.lines("notice")[n:]
	}
}

func expect(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("%s: got\n%s\nwant\n%s", what, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestAircraftCallingForHelp(t *testing.T) {
	r, say := teller(t, "alarms")
	calm := `{"t":1,"ac":[]}`
	loud := `{"t":1,"ac":[{"hex":"a1","call":"N123AB","sq":"7700","lat":-6.6,"lon":106.4},{"hex":"b2","reg":"PK-XYZ","sq":"7600","lat":-48,"lon":-123},{"hex":"c3","call":"N5","sq":"7500","lat":-48,"lon":-123}]}`
	emergency := "N123AB has set its transponder to 7700, the code for an emergency, "
	expect(t, "nothing to compare with", say(calm))
	got := say(loud)
	if len(got) != 3 || !strings.HasPrefix(got[0], emergency) || !strings.HasSuffix(got[0], ", Indonesia") {
		t.Errorf("%q", got)
	}
	if all := strings.Join(got, "\n"); !strings.Contains(all, emergency) || !strings.Contains(all, "PK-XYZ has set its transponder to 7600, the code for radio failure, 48.0°S 123.0°W") || !strings.Contains(all, "unlawful interference, 48.0°S 123.0°W. It can be set by mistake") {
		t.Errorf("%s", all)
	}
	expect(t, "still the same", say(loud))
	expect(t, "out of reach for a moment", append(say(calm), say(loud)...))
	r.clock += 7 * hour
	say(calm)
	if got := say(loud); len(got) != 3 {
		t.Errorf("hours later it is news again: %q", got)
	}
}

func TestServicesInTheirOwnWords(t *testing.T) {
	_, say := teller(t, "services")
	is := func(state, text, open string) string {
		return fmt.Sprintf(`[{"id":"x","name":"Example Cloud","state":%q,"text":%q,"open":[%s]}]`, state, text, open)
	}
	expect(t, "first word", say(is("ok", "All fine", "")))
	expect(t, "a small matter", say(is("minor", "Partially degraded", `"Slow logins"`)), "Example Cloud reports trouble: Partially degraded. Slow logins")
	expect(t, "worse", say(is("critical", "Major outage", "")), "Example Cloud reports serious trouble: Major outage")
	expect(t, "its page is silent", say(is("silent", "", "")))
	expect(t, "over", say(is("ok", "All fine", "")), "Example Cloud reports that all is well again")
	expect(t, "silent, then fine as before", append(say(is("silent", "", "")), say(is("ok", "All fine", ""))...))
}

func TestInterestRatesAndCurrencies(t *testing.T) {
	r, say := teller(t, "policy")
	d := func(days int) int64 { return t0 - int64(days)*day }
	was := fmt.Sprintf(`{"IDN":{"rate":6,"was":5.75,"since":%d},"AUT":{"rate":2,"was":2.25,"since":%d},"DEU":{"rate":2,"was":2.25,"since":%d},"JPN":{"rate":1.5,"was":1.25,"since":%d}}`, d(90), d(200), d(200), d(3))
	expect(t, "first copy", say(was))
	expect(t, "three banks, one of them for many countries", say(fmt.Sprintf(`{"IDN":{"rate":6.25,"was":6,"since":%d},"AUT":{"rate":1.75,"was":2,"since":%d},"DEU":{"rate":1.75,"was":2,"since":%d},"JPN":{"rate":1.5,"was":1.25,"since":%d},"USA":{"rate":4,"was":3,"since":%d}}`, d(8), d(1), d(1), d(3), d(2))),
		"Central bank interest rate, Indonesia: raised from 6% to 6.25% on 16 December", "Central bank interest rate, euro area: lowered from 2% to 1.75% on 23 December")
	_ = r

	_, say = teller(t, "fx")
	expect(t, "first copy", say(`{"NGA":{"code":"NGN","name":"Nigerian Naira","rate":1500,"date":"2026-12-23","day":1490}}`))
	expect(t, "a leap, and one money in two countries", say(`{"NGA":{"code":"NGN","name":"Nigerian Naira","rate":1600,"date":"2026-12-24","day":1500},"SEN":{"code":"XOF","name":"CFA Franc","rate":600,"date":"2026-12-24","day":630},"MLI":{"code":"XOF","name":"CFA Franc","rate":600,"date":"2026-12-24","day":630},"JPN":{"code":"JPY","name":"Yen","rate":161,"date":"2026-12-24","day":160}}`),
		"CFA Franc (XOF) gained 5.0% against the US dollar within a day", "Nigerian Naira (NGN) lost 6.2% against the US dollar within a day")
	expect(t, "the same day again", say(`{"NGA":{"code":"NGN","name":"Nigerian Naira","rate":1600,"date":"2026-12-24","day":1500}}`))
}

func TestPricesThatLeap(t *testing.T) {
	r, say := teller(t, "quotes")
	is := func(btc float64, more string) string {
		return fmt.Sprintf(`[{"id":"BTC","name":"Bitcoin","group":"coin","d":%v},{"id":"SPY","name":"S&P 500","group":"index","d":-2.6%s}]`, btc, more)
	}
	expect(t, "first copy", say(is(-1, "")))
	expect(t, "known already, and a leap", say(is(-8.4, "")), "Bitcoin: down 8.4% within 24 hours")
	expect(t, "to and fro", append(say(is(-7.9, "")), say(is(-8.1, ""))...))
	expect(t, "the other way", say(is(9, "")), "Bitcoin: up 9.0% within 24 hours")
	r.clock += 13 * hour
	say(is(0, ""))
	expect(t, "the next day", say(is(-8.1, "")), "Bitcoin: down 8.1% within 24 hours")

	_, say = teller(t, "quotes")
	say(`[{"id":"IWM","name":"Russell 2000","group":"index","d":0},{"id":"USDJPY","name":"USD/JPY","group":"fx","d":0}]`)
	expect(t, "hardly traded, or closed", say(`[{"id":"IWM","name":"Russell 2000","group":"index","d":-9,"thin":true},{"id":"USDJPY","name":"USD/JPY","group":"fx","d":5,"shut":true}]`))
}

func TestSeaRoutes(t *testing.T) {
	_, say := teller(t, "straits")
	week := func(t1 int64, n, usual int) string {
		return fmt.Sprintf(`{"t0":0,"t1":%d,"of":[{"id":"chokepoint6","name":"Strait of Hormuz","usual":%d,"n":[90,90,%s]},{"id":"x","name":"Small Strait","usual":2,"n":[0]}]}`, t1, usual, strings.TrimSuffix(strings.Repeat(fmt.Sprint(n, ","), 7), ","))
	}
	expect(t, "first copy", say(week(t0-20*day, 60, 89)))
	expect(t, "the same week", say(week(t0-20*day, 4, 89)))
	say(week(t0-19*day, 60, 89))
	expect(t, "empty", say(week(t0-4*day, 4, 89)), "The Strait of Hormuz has lost most of its traffic: 4.0 ships a day in the week to 20 December, usually 89")
	expect(t, "still empty", say(week(t0-3*day, 3, 89)))
	expect(t, "back", say(week(t0-2*day, 70, 89)), "More ships in the Strait of Hormuz again: 70 a day in the week to 22 December, usually 89")

	_, say = teller(t, "disruptions")
	red := `{"id":1,"name":"RED SEA","text":"Trade disruptions in the Red Sea.","from":1,"to":0,"ports":["chokepoint4"]}`
	expect(t, "first copy", say("["+red+"]"))
	expect(t, "a new one, and one that is over", say(`[`+red+`,{"id":2,"name":"HORMUZ","text":"Trade disruptions in the Strait of Hormuz.","ports":["chokepoint6"]},{"id":3,"name":"OLD","from":1,"to":2}]`), "IMF PortWatch reports: Trade disruptions in the Strait of Hormuz")
	expect(t, "ended", say(`[{"id":2,"name":"HORMUZ","ports":["chokepoint6"]}]`), "IMF PortWatch no longer lists: Trade disruptions in the Red Sea")

	_, say = teller(t, "waterways")
	kaub := func(cm string) string {
		return `[{"id":"rhine","name":"Rhine at Kaub","unit":"cm","low":77,"line":[[1,200],` + cm + `]},{"id":"gatun","name":"Gatun Lake","unit":"ft","line":[]}]`
	}
	expect(t, "first copy", say(kaub("[2,80]")))
	expect(t, "low", say(kaub("[3,76]")), "Rhine at Kaub has fallen to 76 cm. Below 77 cm ships load less")
	expect(t, "still low", say(kaub("[4,70]")))
	expect(t, "no reading", say(`[{"id":"rhine","name":"Rhine at Kaub","unit":"cm","low":77,"line":[]}]`))
	say(kaub("[5,70]"))
	expect(t, "risen", say(kaub("[6,79]")), "Rhine at Kaub is back at 79 cm. Below 77 cm ships load less")
}
