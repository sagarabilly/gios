package sources

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"

	"gios/internal/geo"
)

// The air of a city comes from a model, and models can be far off, above all
// about desert dust. Airports measure how far one can see. If one of them sees
// much further than air as thick as the model says would allow, GIOS doubts the
// model for that city and raises no alarm, until an airport agrees with it.

// Doubt is the word of an airport against the model.
type Doubt struct {
	At   int64   `json:"at"`   // time of the report
	ID   string  `json:"id"`   // the airport
	Far  float64 `json:"far"`  // km from the city
	Sees float64 `json:"sees"` // km
	Most float64 `json:"most"` // km that the air of the model would leave at best
}

const (
	thick    = 5          // km. Most reports end at 10, so only air that leaves less than half of that can be tested
	beside   = 40         // km between the airport and the middle of the city
	heldFor  = 30 * 86400 // seconds that a doubt lasts if no airport takes it back, as long as the record that spells are read from
	freshest = 3 * 3600   // seconds
	grace    = 600        // seconds after a start in which thick air waits for the airports
)

// sightIn is how far one could see at best through air with so many µg/m³ of
// fine particles, of all particles and of dust. The light that they take away
// is reckoned as IMPROVE does it, the network that watches the view in the
// national parks of the US: 3 m² for each gram of fine particles, 1 if they are
// dust, 0.6 for coarse ones. Sight ends where 2% of the contrast is left.
func sightIn(fine, all, dust float64) float64 {
	soil := min(1, dust/max(1, all))
	return 3912 / max(1, fine*(soil+3*(1-soil))+0.6*max(0, all-fine))
}

// lastReports are the airport reports that arrived last. There are none before
// the first ones came.
func lastReports(env *Env) *Airports {
	a := &Airports{}
	if b, _, _ := env.Store.GetKV("blob:metar"); b != nil {
		if _, data, _ := bytes.Cut(b, []byte("\n")); json.Unmarshal(data, a) != nil {
			return &Airports{}
		}
	}
	return a
}

// speak tells whether any airport has reported lately.
func (a *Airports) speak(now int64) bool {
	return slices.ContainsFunc(a.At, func(t int64) bool { return t >= now-freshest })
}

// fetchReports gets the reports of the airports. When there were none before,
// as after a start, the air of the cities is looked at again with them.
func fetchReports(ctx context.Context, env *Env) (*Result, error) {
	silent := !lastReports(env).speak(env.Now().Unix())
	r, err := simple(awc+"/data/cache/metars.cache.csv.gz", ParseMETAR)(ctx, env)
	if err == nil && silent {
		r.Then = "openmeteo-air"
	}
	return r, err
}

// murky tells that the model has the air so thick that an airport could
// contradict it.
func murky(fine, all, dust *float64) bool {
	return fine != nil && all != nil && dust != nil && sightIn(*fine, *all, *dust) <= thick
}

// judge renews, lifts or keeps the doubt about a city.
func (a *Airports) judge(c geo.City, old *Doubt, fine, all, dust *float64, now int64) *Doubt {
	if old != nil && old.At < now-heldFor {
		old = nil
	}
	if !murky(fine, all, dust) {
		return old
	}
	most := sightIn(*fine, *all, *dust)
	best, far := -1, float64(beside)
	for i, sees := range a.Vis {
		if sees == nil || a.At[i] < now-freshest {
			continue
		}
		if d := geo.Km(c.Lat, c.Lon, a.Lat[i], a.Lon[i]); d <= far {
			best, far = i, d
		}
	}
	if best < 0 {
		return old
	}
	if sees := *a.Vis[best]; sees >= 2*most {
		return &Doubt{At: a.At[best], ID: a.ID[best], Far: round(far, 0), Sees: sees, Most: round(most, 1)}
	}
	return nil
}
