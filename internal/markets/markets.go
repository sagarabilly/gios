// Package markets knows when the world's stock exchanges trade: their hours,
// their holidays and their time zones, worked out here without asking anyone.
package markets

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // Windows has no time zone files that Go can read
)

//go:embed exchanges.json
var baked []byte

// Exchange is one stock exchange and its rules.
type Exchange struct {
	Code  string            `json:"code"`
	Name  string            `json:"name"`
	City  string            `json:"city"`
	ISO3  string            `json:"iso3"`
	Lat   float64           `json:"lat"`
	Lon   float64           `json:"lon"`
	TZ    string            `json:"tz"`
	Week  [7]string         `json:"week"`  // Monday first, such as "09:00-12:00-13:30-15:49"
	Shut  []string          `json:"shut"`  // holidays
	Odd   map[string]string `json:"odd"`   // days with other hours
	Until string            `json:"until"` // the last day whose holidays are known
	Note  string            `json:"note,omitempty"`
	zone  *time.Location
}

// Clock is what the interface draws of an exchange: when it opens and closes.
type Clock struct {
	Code   string     `json:"code"`
	Name   string     `json:"name"`
	City   string     `json:"city"`
	ISO3   string     `json:"iso3"`
	Lat    float64    `json:"lat"`
	Lon    float64    `json:"lon"`
	Offset int        `json:"offset"` // minutes ahead of UTC today
	Open   [][2]int64 `json:"open"`   // every session from yesterday on, in unix seconds
	Shut   []string   `json:"shut"`   // holidays in the days shown
	Sure   bool       `json:"sure"`   // the holidays of all these days are known
	Note   string     `json:"note,omitempty"`
}

var (
	once sync.Once
	list []Exchange
	york *time.Location
)

// All lists the exchanges from east to west, as the day reaches them.
func All() []Exchange {
	once.Do(func() {
		york, _ = time.LoadLocation("America/New_York")
		if json.Unmarshal(baked, &list) != nil {
			return
		}
		list = slices.DeleteFunc(list, func(e Exchange) bool { _, err := time.LoadLocation(e.TZ); return err != nil })
		for i := range list {
			list[i].zone, _ = time.LoadLocation(list[i].TZ)
		}
		slices.SortStableFunc(list, func(a, b Exchange) int { return int(b.Lon*1000) - int(a.Lon*1000) })
	})
	return list
}

// at reads a time of day such as "15:49", or "16:00n" for New York's clock.
func (e *Exchange) at(day time.Time, s string) (time.Time, error) {
	zone := e.zone
	if t, ny := strings.CutSuffix(s, "n"); ny {
		s, zone = t, york
	}
	hour, minute, _ := strings.Cut(s, ":")
	h, err1 := strconv.Atoi(hour)
	m, err2 := strconv.Atoi(minute)
	if err1 != nil || err2 != nil || h > 24 || m > 59 {
		return time.Time{}, fmt.Errorf("%s: %q is not a time", e.Code, s)
	}
	return time.Date(day.Year(), day.Month(), day.Day(), h, m, 0, 0, zone), nil
}

// Day lists the sessions of one calendar day at the exchange.
func (e *Exchange) Day(day time.Time) ([][2]time.Time, error) {
	key := day.Format(time.DateOnly)
	if slices.Contains(e.Shut, key) {
		return nil, nil
	}
	hours, ok := e.Odd[key]
	if !ok {
		hours = e.Week[(int(day.Weekday())+6)%7]
	}
	if hours == "" {
		return nil, nil
	}
	parts := strings.Split(hours, "-")
	if len(parts)%2 != 0 {
		return nil, fmt.Errorf("%s: %q does not pair up", e.Code, hours)
	}
	out := [][2]time.Time{}
	for i := 0; i < len(parts); i += 2 {
		from, err1 := e.at(day, parts[i])
		to, err2 := e.at(day, parts[i+1])
		if err1 != nil {
			return nil, err1
		} else if err2 != nil {
			return nil, err2
		}
		out = append(out, [2]time.Time{from, to})
	}
	return out, nil
}

// Clocks works out the sessions from yesterday until so many days from now.
func Clocks(now time.Time, days int) []Clock {
	out := make([]Clock, 0, 52)
	for i := range All() {
		e := &list[i]
		here := now.In(e.zone)
		_, offset := here.Zone()
		c := Clock{Code: e.Code, Name: e.Name, City: e.City, ISO3: e.ISO3, Lat: e.Lat, Lon: e.Lon, Offset: offset / 60, Open: [][2]int64{}, Shut: []string{}, Note: e.Note}
		last := ""
		for d := -1; d <= days; d++ {
			day := time.Date(here.Year(), here.Month(), here.Day()+d, 12, 0, 0, 0, e.zone)
			last = day.Format(time.DateOnly)
			if slices.Contains(e.Shut, last) {
				c.Shut = append(c.Shut, last)
			}
			sessions, _ := e.Day(day)
			for _, s := range sessions {
				c.Open = append(c.Open, [2]int64{s[0].Unix(), s[1].Unix()})
			}
		}
		c.Sure = last <= e.Until
		out = append(out, c)
	}
	return out
}

// Trading says whether an exchange has a session at a time.
func (c *Clock) Trading(at int64) bool {
	return slices.ContainsFunc(c.Open, func(s [2]int64) bool { return at >= s[0] && at < s[1] })
}
