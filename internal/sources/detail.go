package sources

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
)

// Detail is fetched only when somebody opens an event or a map, so the feeds
// themselves stay light.

// QuakeDetail is the US Geological Survey's assessment of one earthquake.
type QuakeDetail struct {
	ID      string   `json:"id"`
	Status  string   `json:"status"` // automatic or reviewed
	Updated int64    `json:"updated"`
	URL     string   `json:"url"`
	MagType string   `json:"magType"`
	Felt    int      `json:"felt"`          // people who filled in the questionnaire
	CDI     *float64 `json:"cdi,omitempty"` // strongest shaking they described
	MMI     *float64 `json:"mmi,omitempty"` // strongest shaking estimated by instruments and model
	Sta     int      `json:"stations"`
	Gap     *float64 `json:"gap,omitempty"` // degrees without a station
	MagErr  *float64 `json:"magErr,omitempty"`
	KmErr   *float64 `json:"kmErr,omitempty"`
	DepErr  *float64 `json:"depErr,omitempty"`
	Fault   *Fault   `json:"fault,omitempty"`
	Pager   *Pager   `json:"pager,omitempty"`
	Slides  string   `json:"slides,omitempty"`  // alert colour for landslides
	Liquefy string   `json:"liquefy,omitempty"` // and for ground turning to mud
	PGA     *float64 `json:"pga,omitempty"`     // strongest ground acceleration, share of gravity
	Map     bool     `json:"map,omitempty"`     // a shaking map exists
	MapURL  string   `json:"-"`
}

// Fault is how the ground broke, from the moment tensor.
type Fault struct {
	Kind   string  `json:"kind"` // thrust, normal, strike-slip or oblique
	Strike float64 `json:"strike"`
	Dip    float64 `json:"dip"`
	Rake   float64 `json:"rake"`
	Depth  float64 `json:"depth"`
}

// Pager is the estimate of who was shaken and how badly it may end.
type Pager struct {
	Alert   string        `json:"alert"` // green, yellow, orange, red
	Exposed [10]float64   `json:"exposed"`
	Cities  []ShakenCity  `json:"cities"`
	Impact  []string      `json:"impact"`
	Build   string        `json:"build,omitempty"`
	Past    string        `json:"past,omitempty"`
	Deaths  []Probability `json:"deaths"`
	Dollars []Probability `json:"dollars"` // millions
}

type ShakenCity struct {
	Name string  `json:"name"`
	Pop  float64 `json:"pop"`
	MMI  float64 `json:"mmi"`
}

type Probability struct {
	Min   float64 `json:"min"`
	Max   float64 `json:"max"`
	P     float64 `json:"p"`
	Color string  `json:"color"`
}

type usgsProduct struct {
	Properties map[string]string
	Contents   usgsFiles
}

// usgsFiles is an object, or an empty list where a product has no files.
type usgsFiles map[string]struct{ URL string }

func (f *usgsFiles) UnmarshalJSON(b []byte) error {
	if bytes.HasPrefix(bytes.TrimSpace(b), []byte("[")) {
		return nil
	}
	return json.Unmarshal(b, (*map[string]struct{ URL string })(f))
}

type usgsDetail struct {
	ID         string
	Properties struct {
		Status   string
		Updated  int64
		URL      string
		MagType  string
		Felt     *int
		CDI      *float64
		MMI      *float64
		NST      *int
		Gap      *float64
		Products map[string][]usgsProduct
	}
}

var usgsID = regexp.MustCompile(`^[a-z]{2,8}[a-z0-9]{4,24}$`)

// ParseQuake reads the event page and lists the small files worth adding.
func ParseQuake(b []byte) (*QuakeDetail, map[string]string, error) {
	var in usgsDetail
	if err := json.Unmarshal(b, &in); err != nil {
		return nil, nil, fmt.Errorf("unexpected format: %w", err)
	}
	p := in.Properties
	if in.ID == "" || p.Products == nil {
		return nil, nil, errors.New("unexpected format: no products")
	}
	q := &QuakeDetail{ID: in.ID, Status: p.Status, Updated: p.Updated / 1000, URL: safeURL(p.URL), MagType: p.MagType, CDI: p.CDI, MMI: p.MMI, Gap: p.Gap}
	if p.Felt != nil {
		q.Felt = *p.Felt
	}
	if p.NST != nil {
		q.Sta = *p.NST
	}
	first := func(kind string) *usgsProduct {
		if l := p.Products[kind]; len(l) > 0 {
			return &l[0]
		}
		return nil
	}
	if o := first("origin"); o != nil {
		q.MagErr, q.KmErr, q.DepErr = opt(o.Properties["magnitude-error"]), opt(o.Properties["horizontal-error"]), opt(o.Properties["vertical-error"])
	}
	if m := first("moment-tensor"); m != nil {
		s, d, r := num(m.Properties["nodal-plane-1-strike"]), num(m.Properties["nodal-plane-1-dip"]), num(m.Properties["nodal-plane-1-rake"])
		if !math.IsNaN(s) && !math.IsNaN(d) && !math.IsNaN(r) {
			q.Fault = &Fault{Kind: faulting(r), Strike: s, Dip: d, Rake: r, Depth: numOr(m.Properties["derived-depth"], 0)}
		}
	}
	files := map[string]string{}
	take := func(p *usgsProduct, name, as string) {
		if c, ok := p.Contents[name]; ok && strings.HasPrefix(c.URL, "https://earthquake.usgs.gov/") {
			files[as] = c.URL
		}
	}
	if s := first("shakemap"); s != nil {
		q.PGA = opt(s.Properties["maxpga"])
		take(s, "download/intensity.jpg", "map")
		q.Map, q.MapURL = files["map"] != "", files["map"]
		delete(files, "map")
	}
	if l := first("losspager"); l != nil {
		q.Pager = &Pager{Alert: l.Properties["alertlevel"], Cities: []ShakenCity{}, Impact: []string{}, Deaths: []Probability{}, Dollars: []Probability{}}
		for _, f := range []string{"exposures", "cities", "comments", "alerts"} {
			take(l, "json/"+f+".json", f)
		}
	}
	if g := first("ground-failure"); g != nil {
		q.Slides, q.Liquefy = g.Properties["landslide-alert"], g.Properties["liquefaction-alert"]
	}
	return q, files, nil
}

// faulting names a rupture by the direction the upper block slid.
func faulting(rake float64) string {
	switch {
	case rake > 45 && rake < 135:
		return "thrust"
	case rake < -45 && rake > -135:
		return "normal"
	case math.Abs(rake) < 25 || math.Abs(rake) > 155:
		return "strike-slip"
	}
	return "oblique"
}

// Impact adds one of the small files to the assessment.
func (p *Pager) Impacted(name string, b []byte) {
	switch name {
	case "exposures":
		var x struct {
			People struct {
				MMI   []int     `json:"mmi"`
				Total []float64 `json:"aggregated_exposure"`
			} `json:"population_exposure"`
		}
		if json.Unmarshal(b, &x) == nil {
			for i, m := range x.People.MMI {
				if m >= 1 && m <= 10 && i < len(x.People.Total) {
					p.Exposed[m-1] = x.People.Total[i]
				}
			}
		}
	case "cities":
		var x struct {
			All []ShakenCity `json:"all_cities"`
		}
		if json.Unmarshal(b, &x) == nil {
			for i, c := range x.All {
				if i == 12 {
					break
				}
				p.Cities = append(p.Cities, ShakenCity{plain(c.Name, 40), c.Pop, round(c.MMI, 1)})
			}
		}
	case "comments":
		var x struct{ Impact1, Impact2, Struct_comment, Historical_comment string }
		if json.Unmarshal(b, &x) == nil {
			for _, s := range []string{x.Impact1, x.Impact2} {
				if s = plain(s, 400); s != "" {
					p.Impact = append(p.Impact, s)
				}
			}
			p.Build, p.Past = plain(x.Struct_comment, 400), plain(x.Historical_comment, 400)
		}
	case "alerts":
		type bins struct {
			Bins []struct {
				Color    string
				Min, Max string
				P        float64 `json:"probability"`
			}
		}
		var x struct{ Fatality, Economic bins }
		if json.Unmarshal(b, &x) == nil {
			read := func(l bins) []Probability {
				out := []Probability{}
				for _, v := range l.Bins {
					out = append(out, Probability{numOr(v.Min, 0), numOr(v.Max, 0), round(v.P, 4), v.Color})
				}
				return out
			}
			p.Deaths, p.Dollars = read(x.Fatality), read(x.Economic)
		}
	}
}

// FetchQuake asks the USGS about one earthquake.
func FetchQuake(ctx context.Context, env *Env, id string) (*QuakeDetail, error) {
	if !usgsID.MatchString(id) {
		return nil, errors.New("not an earthquake the USGS lists")
	}
	r, err := env.HTTP.Get(ctx, freshReq("https://earthquake.usgs.gov/fdsnws/event/1/query?format=geojson&eventid="+id))
	if err != nil {
		return nil, err
	}
	q, files, err := ParseQuake(r.Body)
	if err != nil {
		return nil, err
	}
	for name, u := range files {
		if r, err := env.HTTP.Get(ctx, freshReq(u)); err == nil { // each is an extra; the rest stands without it
			q.Pager.Impacted(name, r.Body)
		}
	}
	return q, nil
}

// ------------------------------------------------------------------ rain radar

// Radar is the list of pictures of the last two hours.
type Radar struct {
	Frames []RadarFrame `json:"frames"`
}
type RadarFrame struct {
	T    int64  `json:"t"`
	Path string `json:"path"`
}

var radarPath = regexp.MustCompile(`^/v2/radar/[a-z0-9_]{6,40}$`)

func ParseRadar(b []byte) (*Radar, error) {
	var in struct {
		Host  string
		Radar struct {
			Past []struct {
				Time int64
				Path string
			}
		}
	}
	if err := json.Unmarshal(b, &in); err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	out := &Radar{Frames: []RadarFrame{}}
	for _, f := range in.Radar.Past {
		if radarPath.MatchString(f.Path) {
			out.Frames = append(out.Frames, RadarFrame{f.Time, strings.TrimPrefix(f.Path, "/v2/radar/")})
		}
	}
	if len(out.Frames) == 0 {
		return nil, errors.New("no radar pictures listed")
	}
	return out, nil
}

func FetchRadar(ctx context.Context, env *Env) (*Radar, error) {
	r, err := env.HTTP.Get(ctx, freshReq("https://api.rainviewer.com/public/weather-maps.json"))
	if err != nil {
		return nil, err
	}
	return ParseRadar(r.Body)
}

// RadarURL is one square of one picture, or false for a square that does not
// exist. The free service ends at zoom level 7.
func RadarURL(frame string, z, x, y int) (string, bool) {
	if !radarPath.MatchString("/v2/radar/"+frame) || z < 0 || z > 7 || x < 0 || y < 0 || x >= 1<<z || y >= 1<<z {
		return "", false
	}
	return fmt.Sprintf("https://tilecache.rainviewer.com/v2/radar/%s/512/%d/%d/%d/2/1_1.png", frame, z, x, y), true
}

// Guide is what GOV.UK and the holiday calendar say about a country now.
type Guide struct {
	At       int64     `json:"at"`
	UK       *UKPage   `json:"uk,omitempty"`
	Holidays []Holiday `json:"holidays"`
	Missing  []string  `json:"missing"` // which of the two did not answer
}

// FetchGuide asks both, and says which one failed.
func FetchGuide(ctx context.Context, env *Env, iso2, slug string) *Guide {
	g := &Guide{At: env.Now().Unix(), Holidays: []Holiday{}, Missing: []string{}}
	ctx, stop := context.WithTimeout(ctx, 40*time.Second)
	defer stop()
	if slug != "" {
		if p, err := FetchUKPage(ctx, env, slug); err == nil {
			g.UK = p
		} else {
			g.Missing = append(g.Missing, "GOV.UK")
		}
	}
	if len(iso2) == 2 {
		if h, err := FetchHolidays(ctx, env, iso2); err == nil {
			g.Holidays = h
		} else {
			g.Missing = append(g.Missing, "Nager.Date")
		}
	}
	return g
}
