package markets

import (
	"testing"
	"time"
)

func find(t *testing.T, code string) *Exchange {
	t.Helper()
	for i := range All() {
		if list[i].Code == code {
			return &list[i]
		}
	}
	t.Fatalf("no exchange %s", code)
	return nil
}

func TestEveryDayOfEveryExchangeReads(t *testing.T) {
	if len(All()) < 50 {
		t.Fatalf("%d exchanges", len(All()))
	}
	for i := range list {
		e, open := &list[i], 0
		if e.Lat == 0 || e.Lon == 0 || len(e.ISO3) != 3 || e.City == "" {
			t.Errorf("%s is incomplete: %+v", e.Code, e)
		}
		for d := range 760 {
			day := time.Date(2026, 12, 1+d, 12, 0, 0, 0, e.zone)
			sessions, err := e.Day(day)
			if err != nil {
				t.Fatal(err)
			}
			if len(sessions) > 0 {
				open++
			}
			for j, s := range sessions {
				if hours := s[1].Sub(s[0]).Hours(); hours < 1 || hours > 11 || s[0].In(e.zone).Day() != day.Day() || j > 0 && !s[0].After(sessions[j-1][1]) {
					t.Errorf("%s on %s trades %v", e.Code, day.Format(time.DateOnly), s)
				}
			}
		}
		if open < 470 || open > 543 {
			t.Errorf("%s trades on %d days in two years", e.Code, open)
		}
	}
}

func TestHoursThatWereCheckedByHand(t *testing.T) {
	for _, c := range []struct{ code, day, want string }{
		{"XIDX", "2026-12-28", "02:00-05:00 06:30-08:49"}, // Monday in Jakarta
		{"XIDX", "2027-01-08", "02:00-04:30 07:00-08:49"}, // a Friday
		{"XIDX", "2026-12-31", ""},
		{"XIDX", "2027-01-05", ""},
		{"XNYS", "2026-12-28", "14:30-21:00"},
		{"XNYS", "2027-07-06", "13:30-20:00"},
		{"BVMF", "2026-12-28", "13:00-21:00"}, // follows New York's winter
		{"BVMF", "2027-07-06", "13:00-20:00"}, // and its summer
		{"XMEX", "2027-07-06", "13:30-20:00"},
		{"XMEX", "2027-01-06", "14:30-21:00"},
		{"XTKS", "2027-01-04", "00:00-02:30 03:30-06:30"},
		{"XSHG", "2027-02-10", ""},
		{"XBOM", "2027-01-26", ""},
		{"XBOM", "2027-01-27", "03:45-10:00"},
		{"XDHA", "2026-12-27", "04:00-08:20"}, // Dhaka trades on Sundays
		{"XDHA", "2027-01-01", ""},
		{"XNSA", "2026-12-28", ""},
		{"XLON", "2026-12-28", ""}, // Boxing Day fell on a Saturday
		{"XSAU", "2026-12-27", "07:00-12:00"},
	} {
		e := find(t, c.code)
		day, _ := time.ParseInLocation(time.DateOnly, c.day, e.zone)
		sessions, err := e.Day(day.Add(12 * time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		for i, s := range sessions {
			if i > 0 {
				got += " "
			}
			got += s[0].UTC().Format("15:04") + "-" + s[1].UTC().Format("15:04")
		}
		if got != c.want {
			t.Errorf("%s on %s: %q, want %q", c.code, c.day, got, c.want)
		}
	}
}

func TestClocks(t *testing.T) {
	now := time.Date(2026, 12, 28, 3, 0, 0, 0, time.UTC) // Monday morning in Asia
	open := map[string]bool{}
	for _, c := range Clocks(now, 7) {
		open[c.Code] = c.Trading(now.Unix())
		if len(c.Open) == 0 {
			t.Errorf("%s has no session in a week", c.Code)
		}
		if c.Code == "XDHA" && c.Sure {
			t.Error("Dhaka's holidays of 2027 are not known")
		}
		if c.Code == "XIDX" && (!c.Sure || c.Offset != 420 || len(c.Shut) != 2) {
			t.Errorf("Jakarta: %+v", c)
		}
	}
	if !open["XIDX"] || open["XNYS"] || open["XLON"] || !open["XSHG"] {
		t.Errorf("trading at 03:00 UTC: %v", open)
	}
}
