// Package model holds the vocabulary every other package speaks: what an
// event is, which kinds exist, and how urgent one can be.
package model

import "math"

// Kind is the type of phenomenon an event describes.
type Kind string

const (
	Quake   Kind = "quake"
	Tsunami Kind = "tsunami"
	Volcano Kind = "volcano"
	Fire    Kind = "fire"
	Storm   Kind = "storm"
	Flood   Kind = "flood"
	Drought Kind = "drought"
	Weather Kind = "weather"
	Air     Kind = "air"
	Space   Kind = "space"
	Outage  Kind = "outage"
	Unrest  Kind = "unrest"
	Health  Kind = "health"
	Object  Kind = "object"
	News    Kind = "news"
)

// KindInfo describes a kind for the interface.
type KindInfo struct {
	Kind  Kind   `json:"kind"`
	Code  string `json:"code"`
	Name  string `json:"name"`
	About string `json:"about"`
}

// Kinds is the display order used by every lane, legend and matrix.
var Kinds = []KindInfo{
	{Quake, "EQK", "Earthquakes", "Seismic events located by USGS, EMSC, BMKG and JMA"},
	{Tsunami, "TSU", "Tsunami bulletins", "Statements from the US tsunami warning centres"},
	{Volcano, "VOL", "Volcanoes", "Eruptive activity and aviation colour codes"},
	{Storm, "STM", "Cyclones", "Tropical cyclones and named severe storms"},
	{Flood, "FLD", "Floods", "Flood events assessed by GDACS and EONET"},
	{Weather, "WXR", "Weather warnings", "Official warnings from national weather services"},
	{Fire, "FIR", "Wildfires", "Clusters of satellite thermal detections"},
	{Air, "AIR", "Air quality", "City episodes above the US AQI unhealthy threshold"},
	{Drought, "DRT", "Drought", "Long-running drought episodes assessed by GDACS"},
	{Space, "SWX", "Space weather", "Geomagnetic storms, flares and radiation storms"},
	{Outage, "NET", "Internet outages", "Country-level connectivity drops measured by IODA"},
	{Unrest, "CIV", "Civil unrest", "Protest and conflict reports machine-coded by GDELT"},
	{Health, "HLT", "Outbreaks", "WHO Disease Outbreak News"},
	{Object, "NEO", "Near-Earth objects", "Fireballs and close asteroid approaches"},
}

// Level is how urgently an event deserves attention. It follows the cockpit
// convention: information, advisory, caution, warning.
type Level int

const (
	Info     Level = 0
	Advisory Level = 1
	Caution  Level = 2
	Warning  Level = 3
)

func (l Level) String() string {
	return [...]string{"INFO", "ADVISORY", "CAUTION", "WARNING"}[max(0, min(3, int(l)))]
}

// Event is one report from one source, or, once fused, the best single
// description of something several sources reported.
type Event struct {
	ID     string  `json:"id"`
	Src    string  `json:"src"`
	Kind   Kind    `json:"kind"`
	Title  string  `json:"title"`
	Note   string  `json:"note,omitempty"`
	T0     int64   `json:"t0"`             // start, unix seconds
	T1     int64   `json:"t1"`             // last known active moment
	Open   bool    `json:"open,omitempty"` // still going as far as the source knows
	Upd    int64   `json:"upd,omitempty"`  // when the source last revised it
	Geo    bool    `json:"geo"`            // has a meaningful location
	Lat    float64 `json:"lat"`
	Lon    float64 `json:"lon"`
	Radius float64 `json:"r,omitempty"` // footprint or uncertainty, km
	ISO3   string  `json:"iso3,omitempty"`
	Place  string  `json:"place,omitempty"`
	Mag    float64 `json:"mag,omitempty"` // for spells such as storms and smog, the strongest reading
	Now    float64 `json:"now,omitempty"` // and the latest one, while it lasts
	Unit   string  `json:"unit,omitempty"`
	Depth  float64 `json:"depth,omitempty"` // km, earthquakes only
	Level  Level   `json:"level"`
	Why    string  `json:"why,omitempty"` // what set the level
	URL    string  `json:"url,omitempty"`

	Track []TrackPoint   `json:"track,omitempty"`
	Props map[string]any `json:"props,omitempty"`

	Reports []string `json:"reports,omitempty"` // every report merged into this event
}

// TrackPoint is one fix along a moving event's path.
type TrackPoint struct {
	T    int64   `json:"t"`
	Lat  float64 `json:"lat"`
	Lon  float64 `json:"lon"`
	Wind float64 `json:"w,omitempty"` // knots
}

// Overlaps reports whether the event was active at any point in [from, to].
func (e *Event) Overlaps(from, to int64) bool { return e.T0 <= to && max(e.T1, e.T0) >= from }

// Sample is one measurement in a time series.
type Sample struct {
	Series string
	T      int64
	V      float64
}

// Valid drops the NaN and infinite readings that sensors emit when they fail.
func (s Sample) Valid() bool { return !math.IsNaN(s.V) && !math.IsInf(s.V, 0) && s.T > 0 }
