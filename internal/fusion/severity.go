package fusion

import (
	"fmt"
	"strings"

	"gios/internal/geo"
	"gios/internal/model"
)

// AtWorst grades an ongoing event by its strongest reading instead of its
// latest. Replays use it, because yesterday's storm was not yet today's.
func AtWorst(e *event) (model.Level, string) {
	c := *e
	c.Now = 0
	Grade(&c, nil)
	return c.Level, c.Why
}

// Sight tells how far an airport sees. Most of them count no further than 10 km.
func Sight(km float64) string {
	if km >= 9.5 {
		return "10 km or more"
	}
	return fmt.Sprintf("%.0f km", km)
}

// Grade sets an event's level and says in plain words what set it. An
// authority's own assessment outranks a rule of thumb, and anything coded by
// software from news text never counts for more than an advisory.
func Grade(e *event, g *geo.DB) {
	e.Level, e.Why = model.Info, ""
	raise := func(l model.Level, format string, a ...any) {
		if l > e.Level {
			e.Level, e.Why = l, fmt.Sprintf(format, a...)
		}
	}
	str := func(k string) string { s, _ := e.Props[k].(string); return s }
	val := func(k string) float64 { f, _ := number(e.Props[k]); return f }
	still := func(going, over string) string {
		if e.Open {
			return going
		}
		return over
	}

	if a := str("alert"); a == "red" {
		raise(model.Warning, "GDACS red alert: severe humanitarian impact expected")
	} else if a == "orange" {
		raise(model.Caution, "GDACS orange alert: international help may be needed")
	}

	switch e.Kind {
	case model.Quake:
		switch p := str("pager"); p {
		case "red", "orange":
			raise(model.Warning, "USGS PAGER %s: significant losses likely", p)
		case "yellow":
			raise(model.Caution, "USGS PAGER yellow: some losses possible")
		}
		if e.Props["bmkgTsunami"] == true {
			raise(model.Warning, "BMKG reports tsunami potential")
		}
		deep := e.Depth > 300
		switch {
		case e.Mag >= 7 && !deep:
			raise(model.Warning, "Magnitude 7 or more")
		case e.Mag >= 6 && !deep, e.Mag >= 7:
			raise(model.Caution, "Magnitude 6 or more")
		case e.Mag >= 4.5:
			raise(model.Advisory, "Magnitude 4.5 or more")
		}
		if e.Mag >= 4 && e.Depth <= 70 {
			if c, d := g.NearestCity(e.Lat, e.Lon); c != nil {
				if e.Mag >= 5.5 && d <= 100 {
					raise(model.Caution, "Shallow, %.0f km from %s", d, c.Name)
				} else if d <= 50 {
					raise(model.Advisory, "Shallow, %.0f km from %s", d, c.Name)
				}
			}
		}

	case model.Tsunami:
		peak := str("peak")
		if peak == "" {
			peak = str("category")
		}
		switch now := tsunamiRank(str("category")); {
		case tsunamiRank(peak) == 3 && now >= 2:
			raise(model.Warning, "Tsunami warning in force")
		case tsunamiRank(peak) == 3:
			raise(model.Caution, "Tsunami warning, since ended")
		case tsunamiRank(peak) == 2:
			raise(model.Caution, "Tsunami %s issued", strings.ToLower(peak))
		}

	case model.Volcano:
		switch c := str("color"); c {
		case "red":
			raise(model.Warning, "Aviation colour red: hazardous eruption under way or imminent")
		case "orange":
			raise(model.Caution, "Aviation colour orange: heightened unrest or minor eruption")
		case "yellow":
			raise(model.Advisory, "Aviation colour yellow: above background")
		}
		raise(model.Advisory, "%s", still("Active in the latest volcanic activity report", "Active in a weekly volcanic activity report"))

	case model.Storm: // while it lasts, how it stands counts, not its worst day
		wind, of, peak := e.Mag, "up to", ""
		if e.Now > 0 {
			wind, of = e.Now, "of"
			if e.Mag >= e.Now+10 {
				peak = fmt.Sprintf(". Peaked at %.0f kt", e.Mag)
			}
		}
		switch {
		case wind >= 96:
			raise(model.Warning, "Winds %s %.0f kt, category 3 or stronger%s", of, wind, peak)
		case wind >= 64:
			raise(model.Caution, "Winds %s %.0f kt, hurricane strength%s", of, wind, peak)
		case wind >= 34:
			raise(model.Advisory, "Winds %s %.0f kt, storm strength%s", of, wind, peak)
		}

	case model.Flood, model.Weather:
		const wide = 30 // some services warn county by county, so few areas is a small place
		areas := val("areas")
		switch sev := val("capSeverity"); {
		case sev >= 4 && areas >= wide:
			raise(model.Warning, "Rated extreme across %.0f areas", areas)
		case sev >= 4:
			raise(model.Caution, "Rated extreme by the issuing service")
		case sev >= 3 && areas >= wide:
			raise(model.Caution, "Rated severe across %.0f areas", areas)
		case sev >= 3:
			raise(model.Advisory, "Rated severe by the issuing service")
		case sev > 0 && areas >= 12:
			raise(model.Advisory, "%s %.0f areas", still("In force across", "Covered"), areas)
		case sev == 0:
			raise(model.Advisory, "%s", still("Listed as an active flood", "Listed as a flood"))
		}

	case model.Fire:
		mw, ha := val("MW"), val("ha")
		switch {
		case mw >= 3000:
			raise(model.Caution, "Exceptionally intense in one satellite pass")
		case ha >= 40000:
			raise(model.Caution, "Over 40,000 ha burned")
		case mw >= 1000:
			raise(model.Advisory, "Intense in one satellite pass")
		case ha >= 5000:
			raise(model.Advisory, "Over 5,000 ha burned")
		}
		if mw >= 500 {
			if c, d := g.NearestCity(e.Lat, e.Lon); c != nil && d <= 60 {
				raise(model.Caution, "Large fire %.0f km from %s", d, c.Name)
			}
		}

	case model.Air:
		// The same figure is an emergency in one city and an ordinary winter
		// day in another, so it is also held against the city's past month.
		aqi, norm, surge, manner, peak := e.Mag, val("norm"), e.Props["surge"] == true, "", ""
		if sees := val("sees"); sees > 0 {
			raise(model.Advisory, "Doubtful. An airport %.0f km away sees %s, too far for air as bad as the model says", val("far"), Sight(sees))
			break
		}
		if e.Now > 0 {
			aqi, surge = e.Now, surge && e.Now >= 1.5*norm
			if e.Mag > 500 && e.Now <= 500 {
				peak = ". Peaked at 500+"
			} else if e.Mag >= 1.2*e.Now && e.Now <= 500 {
				peak = fmt.Sprintf(". Peaked at %.0f", e.Mag)
			}
		}
		switch days := float64(e.T1-e.T0) / 86400; {
		case surge && e.Now == 0 && days > 14:
			// Weeks of bad air are a standing condition, whatever its worst day.
			surge, manner = false, fmt.Sprintf(" at its worst, in a spell of %.0f days", days)
		case surge:
			manner = ", and well above normal here"
		case norm > 0:
			manner = ", though not unusual here"
		}
		switch {
		case aqi > 300 && surge:
			raise(model.Warning, "Hazardous%s%s", manner, peak)
		case aqi > 300:
			raise(model.Caution, "Hazardous%s%s", manner, peak)
		case aqi > 200 && surge:
			raise(model.Caution, "Very unhealthy%s%s", manner, peak)
		case aqi > 200:
			raise(model.Advisory, "Very unhealthy%s%s", manner, peak)
		case aqi > 150:
			raise(model.Advisory, "Unhealthy for everyone%s", peak)
		default:
			raise(model.Advisory, "Easing%s", peak)
		}

	case model.Drought:
		if e.Level > model.Caution {
			e.Level = model.Caution // it unfolds over months, not minutes
		}
		raise(model.Advisory, "%s", still("Ongoing drought episode", "Drought episode"))

	case model.Space:
		switch str("sub") {
		case "geomag":
			switch {
			case e.Mag >= 7.5:
				raise(model.Warning, "NOAA scale G4 or G5: grid and satellite problems possible")
			case e.Mag >= 6.5:
				raise(model.Caution, "NOAA scale G3: strong")
			case e.Mag >= 4.5:
				raise(model.Advisory, "NOAA scale G1 or G2")
			}
		case "flare":
			switch {
			case e.Mag >= 1e-3:
				raise(model.Warning, "NOAA scale R4 or R5: wide-area radio blackout")
			case e.Mag >= 1e-4:
				raise(model.Caution, "NOAA scale R3: radio blackout on the sunlit side")
			case e.Mag >= 5e-5:
				raise(model.Advisory, "NOAA scale R2")
			}
		}

	case model.Outage:
		sure := e.Props["corroborated"] == true
		seen := "seen on one signal only"
		if sure {
			seen = "seen on independent signals at the same time"
		}
		switch days := float64(e.T1-e.T0) / 86400; {
		case days > 7:
			raise(model.Advisory, "Down %.0f%% for %.0f days, %s", e.Mag, days, seen)
		case e.Mag >= 50 && sure:
			raise(model.Warning, "Average drop of %.0f%%, %s", e.Mag, seen)
		case e.Mag >= 50 || e.Mag >= 20 && sure:
			raise(model.Caution, "Average drop of %.0f%%, %s", e.Mag, seen)
		default:
			raise(model.Advisory, "Average drop of %.0f%%, %s", e.Mag, seen)
		}

	case model.Unrest:
		if e.Mag >= 5 {
			raise(model.Advisory, "Reported by %.0f outlets, coded by software", e.Mag)
		}

	case model.Health:
		raise(model.Advisory, "WHO outbreak notice")
		for _, grave := range []string{"ebola", "marburg", "nipah", "plague", "h5n1", "sudan virus"} {
			if strings.Contains(strings.ToLower(e.Title), grave) {
				raise(model.Caution, "WHO outbreak notice for a high-fatality disease")
			}
		}

	case model.Object:
		switch {
		case str("sub") == "bolide" && e.Mag >= 10:
			raise(model.Caution, "Impact energy of %.0f kilotons", e.Mag)
		case str("sub") == "bolide" && e.Mag >= 1:
			raise(model.Advisory, "Impact energy above 1 kiloton")
		case str("sub") == "approach" && e.Mag > 0 && e.Mag < 0.1:
			raise(model.Advisory, "Passed inside a tenth of the Moon's distance")
		}
	}
}

// number reads a numeric property whether it is fresh from a parser or back
// from the database as JSON.
func number(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	}
	return 0, false
}
