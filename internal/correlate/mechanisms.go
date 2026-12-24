package correlate

import (
	"math"

	"gios/internal/model"
)

// Ref points to where a mechanism is documented.
type Ref struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

// Reach is how the footprint of an anchor event is drawn.
type Reach int

const (
	Radius  Reach = iota // within Km of the anchor or its track
	Country              // in the same country
	Global               // anywhere
)

// Hypothesis is one directional question GIOS asks of the data: do B events
// follow A events more than chance would allow? Everything about it is fixed
// in advance, because choosing the window after seeing the data is how false
// patterns get made.
type Hypothesis struct {
	ID        string           `json:"id"`
	A         model.Kind       `json:"a"`
	B         model.Kind       `json:"b"`
	Name      string           `json:"name"`
	Mechanism string           `json:"mechanism"`
	Ref       Ref              `json:"ref"`
	Hours     [2]float64       `json:"hours"` // allowed delay from A to B
	Reach     Reach            `json:"-"`
	Km        float64          `json:"km,omitempty"`
	Control   bool             `json:"control,omitempty"` // no accepted mechanism: must NOT come out significant
	Debated   bool             `json:"debated,omitempty"`
	Downwind  bool             `json:"-"` // smoke and ash travel with the wind, so check it
	PickA     func(*E) bool    `json:"-"`
	PickB     func(*E) bool    `json:"-"`
	FeedA     string           `json:"-"` // overrides Records
	FeedB     string           `json:"-"`
	Scale     func(*E) float64 `json:"-"` // footprint in km as a function of the anchor
}

// Records names, for each kind, the feeds whose history is deep and even
// enough to count from. Other feeds still appear on the globe, but one that
// only began yesterday would look like a sudden outbreak of events.
var Records = map[model.Kind][]string{
	model.Quake: {"usgs"}, model.Tsunami: {"tsu"}, model.Volcano: {"gdacs", "eonet"}, model.Storm: {"gdacs"}, model.Flood: {"gdacs", "eonet"},
	model.Weather: {"nws", "wmo", "bmkgw"}, model.Fire: {"firms"}, model.Air: {"aqi"}, model.Drought: {"gdacs"}, model.Space: {"kp"}, model.Outage: {"ioda"},
	model.Unrest: {"gdelt"}, model.Health: {"who"}, model.Object: {"bolide"},
}

func (h *Hypothesis) feeds() (a, b []string) {
	a, b = Records[h.A], Records[h.B]
	if h.FeedA != "" {
		a = []string{h.FeedA}
	}
	if h.FeedB != "" {
		b = []string{h.FeedB}
	}
	return
}

// E shortens signatures below.
type E = model.Event

func magAtLeast(m float64) func(*E) bool { return func(e *E) bool { return e.Mag >= m } }
func sub(name string) func(*E) bool      { return func(e *E) bool { return e.Props["sub"] == name } }
func isSurge(e *E) bool                  { return e.Props["surge"] == true }

// burning selects fires by radiated power, which only satellites report.
func burning(mw float64) func(*E) bool {
	return func(e *E) bool { v, _ := e.Props["MW"].(float64); return v >= mw }
}

// strongQuake is a shallow earthquake large enough to damage infrastructure.
func strongQuake(e *E) bool { return e.Mag >= 5.5 && e.Depth <= 100 }

// Hypotheses is the complete, pre-registered list.
var Hypotheses = []Hypothesis{
	{ID: "quake-outage", A: model.Quake, B: model.Outage, Name: "Strong earthquake, then internet disruption",
		Mechanism: "Shaking can damage power lines, exchanges and undersea cables.", Ref: Ref{"IODA, Georgia Tech", "https://ioda.inetintel.cc.gatech.edu/"},
		Hours: [2]float64{0, 24}, Reach: Country, PickA: strongQuake},
	{ID: "quake-volcano", A: model.Quake, B: model.Volcano, Name: "Large earthquake, then new volcanic unrest nearby", Debated: true,
		Mechanism: "Large earthquakes may disturb a volcano that is already primed. Documented cases are few.", Ref: Ref{"USGS: Can earthquakes trigger volcanic eruptions?", "https://www.usgs.gov/faqs/can-earthquakes-trigger-volcanic-eruptions"},
		Hours: [2]float64{0, 24 * 21}, Reach: Radius, Km: 250, PickA: magAtLeast(6)},
	{ID: "storm-flood", A: model.Storm, B: model.Flood, Name: "Tropical cyclone, then flooding along its track",
		Mechanism: "Cyclones bring extreme rain and storm surge.", Ref: Ref{"NOAA NHC: hurricane hazards", "https://www.nhc.noaa.gov/prepare/hazards.php"}, Hours: [2]float64{0, 96}, Reach: Radius, Km: 450},
	{ID: "storm-outage", A: model.Storm, B: model.Outage, Name: "Tropical cyclone, then internet disruption",
		Mechanism: "Wind and flooding can cut power and fibre.", Ref: Ref{"NOAA NHC: hurricane hazards", "https://www.nhc.noaa.gov/prepare/hazards.php"}, Hours: [2]float64{0, 72}, Reach: Country, PickA: magAtLeast(50)},
	{ID: "flood-outage", A: model.Flood, B: model.Outage, Name: "Major flood, then internet disruption",
		Mechanism: "Floodwater can take out substations and exchanges.", Ref: Ref{"GDACS: about", "https://www.gdacs.org/About/overview.aspx"}, Hours: [2]float64{0, 72}, Reach: Country, PickA: func(e *E) bool { return e.Src == "gdacs" && e.Level >= model.Caution }},
	{ID: "flood-health", A: model.Flood, B: model.Health, Name: "Major flood, then a disease outbreak notice",
		Mechanism: "Flooding can contaminate drinking water.", Ref: Ref{"WHO: Disease Outbreak News", "https://www.who.int/emergencies/disease-outbreak-news"}, Hours: [2]float64{72, 24 * 60}, Reach: Country, PickA: func(e *E) bool { return e.Src == "gdacs" && e.Level >= model.Caution }},
	{ID: "fire-air", A: model.Fire, B: model.Air, Name: "Large fire, then a surge in air pollution downwind", Downwind: true,
		Mechanism: "Smoke carries fine particles for hundreds of kilometres.", Ref: Ref{"WHO: wildfires", "https://www.who.int/health-topics/wildfires"}, Hours: [2]float64{0, 72}, Reach: Radius, Km: 400, PickA: burning(1000), PickB: isSurge},
	{ID: "volcano-air", A: model.Volcano, B: model.Air, Name: "Eruption, then a surge in air pollution downwind", Downwind: true,
		Mechanism: "Ash and sulphur dioxide drift with the wind.", Ref: Ref{"USGS: volcanic ash impacts", "https://volcanoes.usgs.gov/volcanic_ash/"}, Hours: [2]float64{0, 24 * 10}, Reach: Radius, Km: 300, PickA: func(e *E) bool { return e.Level >= model.Caution }, PickB: isSurge},
	{ID: "drought-fire", A: model.Drought, B: model.Fire, Name: "Drought, then large fires in the same region",
		Mechanism: "Dry vegetation ignites easily and burns longer.", Ref: Ref{"NIDIS: drought and wildfire", "https://www.drought.gov/sectors/wildfire-management"}, Hours: [2]float64{0, 24 * 30}, Reach: Radius, Km: 600, FeedB: "eonet"},
	{ID: "unrest-outage", A: model.Unrest, B: model.Outage, Name: "Civil unrest, then internet disruption",
		Mechanism: "Some governments restrict access during unrest.", Ref: Ref{"Access Now: #KeepItOn", "https://www.accessnow.org/campaign/keepiton/"}, Hours: [2]float64{0, 48}, Reach: Country, PickA: magAtLeast(5)},
	{ID: "flare-storm", A: model.Space, B: model.Space, Name: "Strong solar flare, then a geomagnetic storm",
		Mechanism: "Flares often accompany ejections that reach Earth in one to four days.", Ref: Ref{"NOAA SWPC: coronal mass ejections", "https://www.swpc.noaa.gov/phenomena/coronal-mass-ejections"}, Hours: [2]float64{15, 96}, Reach: Global, FeedA: "flare", PickA: func(e *E) bool { return e.Props["sub"] == "flare" && e.Mag >= 5e-5 }, PickB: sub("geomag")},

	// Negative controls. No accepted mechanism connects these, so the engine
	// should find nothing. When it does find something here, that is the
	// measured rate at which it fools itself.
	{ID: "x-storm-quake", A: model.Space, B: model.Quake, Name: "Geomagnetic storm, then a large earthquake", Control: true,
		Mechanism: "None accepted.", Ref: Ref{"USGS: Do solar flares cause earthquakes?", "https://www.usgs.gov/faqs/do-solar-flares-or-magnetic-storms-space-weather-cause-earthquakes"}, Hours: [2]float64{0, 48}, Reach: Global, PickA: sub("geomag"), PickB: magAtLeast(6.3)},
	{ID: "x-quake-storm", A: model.Quake, B: model.Storm, Name: "Large earthquake, then a new cyclone nearby", Control: true,
		Mechanism: "None accepted.", Ref: Ref{"USGS: Is there earthquake weather?", "https://www.usgs.gov/faqs/there-earthquake-weather"}, Hours: [2]float64{0, 24 * 7}, Reach: Radius, Km: 1500, PickA: magAtLeast(5.8)},
	{ID: "x-quake-space", A: model.Quake, B: model.Space, Name: "Large earthquake, then a geomagnetic storm", Control: true,
		Mechanism: "None accepted.", Ref: Ref{"USGS: Do solar flares cause earthquakes?", "https://www.usgs.gov/faqs/do-solar-flares-or-magnetic-storms-space-weather-cause-earthquakes"}, Hours: [2]float64{0, 48}, Reach: Global, PickA: magAtLeast(6.3), PickB: sub("geomag")},
	{ID: "x-bolide-quake", A: model.Object, B: model.Quake, Name: "Fireball, then an earthquake in the region", Control: true,
		Mechanism: "None accepted.", Ref: Ref{"NASA JPL: fireballs", "https://cneos.jpl.nasa.gov/fireballs/"}, Hours: [2]float64{0, 72}, Reach: Radius, Km: 1000, PickA: sub("bolide"), PickB: magAtLeast(4.5)},
	{ID: "x-storm-volcano", A: model.Space, B: model.Volcano, Name: "Geomagnetic storm, then a new eruption", Control: true,
		Mechanism: "None accepted.", Ref: Ref{"USGS: Can earthquakes trigger volcanic eruptions?", "https://www.usgs.gov/faqs/can-earthquakes-trigger-volcanic-eruptions"}, Hours: [2]float64{0, 72}, Reach: Global, PickA: sub("geomag")},
	{ID: "x-storm-flood", A: model.Space, B: model.Flood, Name: "Geomagnetic storm, then a flood", Control: true,
		Mechanism: "None accepted.", Ref: Ref{"NOAA SWPC: geomagnetic storms", "https://www.swpc.noaa.gov/phenomena/geomagnetic-storms"}, Hours: [2]float64{0, 48}, Reach: Global, PickA: sub("geomag"), PickB: func(e *E) bool { return e.Src == "gdacs" && e.Level >= model.Caution }},
}

// footprint is an anchor's search radius in km.
func (h *Hypothesis) footprint(a *E) float64 {
	if h.Scale != nil {
		return h.Scale(a)
	}
	return h.Km + a.Radius
}

// aftershockWindow is the Gardner and Knopoff (1974) convention for how far
// and how long a mainshock's sequence extends.
func aftershockWindow(m float64) (km, days float64) {
	km = math.Pow(10, 0.1238*m+0.983)
	if m >= 6.5 {
		return km, math.Pow(10, 0.032*m+2.7389)
	}
	return km, math.Pow(10, 0.5409*m-0.547)
}
