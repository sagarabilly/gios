package sources

import (
	"cmp"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	"gios/internal/egress"
	"gios/internal/model"
)

// ---------------------------------------------------------------- the services everybody leans on

// Service is how a large internet service says it is doing.
type Service struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	About string   `json:"about"`
	Home  string   `json:"home"`
	State string   `json:"state"` // ok, minor, major, critical, or silent when its page did not answer
	Text  string   `json:"text"`  // in its own words
	Open  []string `json:"open"`  // trouble it has not solved yet
	Since int64    `json:"since,omitempty"`
}

type station struct {
	id, name, about, home, url string
	parse                      func([]byte, time.Time) (Service, error)
}

func statuspage(id, name, about, home string) station {
	return station{id, name, about, home, home + "/api/v2/summary.json", parseStatuspage}
}

var stations = []station{
	statuspage("cloudflare", "Cloudflare", "Carries about a fifth of all websites", "https://www.cloudflarestatus.com"),
	{"aws", "Amazon Web Services", "The largest cloud", "https://health.aws.amazon.com/health/status", "https://status.aws.amazon.com/rss/all.rss", parseAWS},
	{"azure", "Microsoft Azure", "The second largest cloud", "https://azure.status.microsoft/en-us/status", "https://azure.status.microsoft/en-us/status/feed/", parseAzure},
	{"google", "Google Cloud", "The third largest cloud", "https://status.cloud.google.com/", "https://status.cloud.google.com/incidents.json", parseGoogleCloud},
	statuspage("digitalocean", "DigitalOcean", "Servers for small companies", "https://status.digitalocean.com"),
	statuspage("github", "GitHub", "Where most software is written", "https://www.githubstatus.com"),
	statuspage("openai", "OpenAI", "ChatGPT", "https://status.openai.com"),
	statuspage("claude", "Claude", "Anthropic's assistant", "https://status.claude.com"),
	statuspage("wikipedia", "Wikipedia", "And its sister projects", "https://www.wikimediastatus.net"),
	statuspage("reddit", "Reddit", "Forums", "https://www.redditstatus.com"),
	statuspage("discord", "Discord", "Chat and calls", "https://discordstatus.com"),
	{"slack", "Slack", "Chat at work", "https://slack-status.com/", "https://slack-status.com/api/v2.0.0/current", parseSlack},
	statuspage("zoom", "Zoom", "Video calls", "https://www.zoomstatus.com"),
	statuspage("dropbox", "Dropbox", "Files", "https://status.dropbox.com"),
	statuspage("proton", "Proton", "Private mail", "https://status.proton.me"),
	statuspage("canva", "Canva", "Design", "https://www.canvastatus.com"),
	statuspage("epic", "Epic Games", "Fortnite and other games", "https://status.epicgames.com"),
}

func parseStatuspage(body []byte, _ time.Time) (Service, error) {
	var d struct {
		Status    struct{ Indicator, Description string }
		Incidents []struct {
			Name    string
			Status  string
			Started string `json:"started_at"`
			Created string `json:"created_at"`
		}
	}
	if err := readJSON(body, &d); err != nil {
		return Service{}, err
	}
	state := map[string]string{"none": "ok", "minor": "minor", "major": "major", "critical": "critical", "maintenance": "ok"}[d.Status.Indicator]
	if state == "" {
		return Service{}, errors.New("unexpected format: no status")
	}
	s := Service{State: state, Text: plain(d.Status.Description, 80), Open: []string{}}
	for _, i := range d.Incidents {
		if i.Status == "resolved" || i.Status == "postmortem" {
			continue
		}
		s.Open = append(s.Open, plain(i.Name, 140))
		if t := unix(cmp.Or(i.Started, i.Created)); s.Since == 0 || t < s.Since {
			s.Since = t
		}
	}
	return s, nil
}

func parseSlack(body []byte, _ time.Time) (Service, error) {
	var d struct {
		Status string
		Active []struct{ Title, Type string } `json:"active_incidents"`
	}
	if err := readJSON(body, &d); err != nil {
		return Service{}, err
	}
	if d.Status == "" {
		return Service{}, errors.New("unexpected format: no status")
	}
	s := Service{State: "ok", Text: "All systems operational", Open: []string{}}
	for _, i := range d.Active {
		s.Open = append(s.Open, plain(i.Title, 140))
		s.State, s.Text = "minor", "Something is wrong"
		if i.Type == "outage" {
			s.State = "major"
		}
	}
	return s, nil
}

func parseGoogleCloud(body []byte, now time.Time) (Service, error) {
	var d []struct {
		Begin, End string
		Text       string `json:"external_desc"`
		Impact     string `json:"status_impact"`
	}
	if err := readJSON(body, &d); err != nil {
		return Service{}, err
	}
	s := Service{State: "ok", Text: "No open incident", Open: []string{}}
	for _, i := range d {
		if t := unix(i.Begin); i.End == "" && t > now.Unix()-30*86400 {
			s.Open = append(s.Open, plain(i.Text, 140))
			s.Text, s.Since = "Something is wrong", t
			if s.State = "minor"; i.Impact == "SERVICE_OUTAGE" {
				s.State = "major"
			}
		}
	}
	return s, nil
}

// parseAWS reads a feed that tells of trouble and later of its end. Only the
// last word on each matter counts, and only while it is fresh.
func parseAWS(body []byte, now time.Time) (Service, error) {
	if !strings.Contains(string(body[:min(len(body), 600)]), "<rss") {
		return Service{}, errors.New("unexpected format: no feed")
	}
	items, err := parseFeed(body)
	if err != nil {
		return Service{}, err
	}
	s := Service{State: "ok", Text: "Nothing new reported in the last day", Open: []string{}}
	seen := map[string]bool{}
	for _, it := range items { // the newest comes first
		_, tag, _ := strings.Cut(it.GUID, "#")
		matter, _, _ := strings.Cut(tag, "_") // such as multipleservices-me-south-1
		if seen[matter] {
			continue
		}
		seen[matter] = true
		title := plain(string(it.Title), 110)
		if _, region, ok := strings.Cut(matter, "-"); ok {
			title += " in " + plain(region, 24)
		}
		t := it.when()
		if low := strings.ToLower(title); now.Unix()-t > 86400 || strings.Contains(low, "[resolved]") || strings.Contains(low, "operating normally") {
			continue
		}
		s.Open = append(s.Open, title)
		s.State, s.Text = "minor", "Something is wrong"
		if s.Since == 0 || t < s.Since {
			s.Since = t
		}
	}
	return s, nil
}

func parseAzure(body []byte, now time.Time) (Service, error) {
	if !strings.Contains(string(body[:min(len(body), 900)]), "<rss") {
		return Service{}, errors.New("unexpected format: no feed")
	}
	items, err := parseFeed(body)
	if err != nil {
		return Service{}, err
	}
	s := Service{State: "ok", Text: "No open incident", Open: []string{}}
	for _, it := range items { // the feed only lists what is still open
		s.Open = append(s.Open, plain(string(it.Title), 140))
		s.State, s.Text, s.Since = "minor", "Something is wrong", it.when()
	}
	return s, nil
}

func fetchServices(ctx context.Context, env *Env) (*Result, error) {
	var wg sync.WaitGroup
	out, silent := make([]Service, len(stations)), 0
	var mu sync.Mutex
	var last error
	for i, x := range stations {
		wg.Go(func() {
			r, err := env.HTTP.Get(ctx, egress.Req{URL: x.url, Fresh: true, Timeout: 20 * time.Second})
			s := Service{}
			if err == nil {
				err = model.Guard(func() (err error) { s, err = x.parse(r.Body, env.Now()); return err })
			}
			if err != nil {
				s = Service{State: "silent", Text: "Its status page did not answer", Open: []string{}}
				mu.Lock()
				silent, last = silent+1, err
				mu.Unlock()
			}
			s.ID, s.Name, s.About, s.Home = x.id, x.name, x.about, x.home
			out[i] = s
		})
	}
	wg.Wait()
	if silent == len(stations) {
		return nil, last
	}
	r, err := jsonBlob("services", out, env.Now().Unix(), len(stations)-silent)
	if err == nil && silent > 0 {
		r.Note = fmt.Sprintf("%d of %d status pages did not answer.", silent, len(stations))
	}
	return r, err
}

// ---------------------------------------------------------------- talking to spacecraft

// Dish is one antenna of NASA's Deep Space Network and whom it talks to.
type Dish struct {
	Name  string    `json:"name"`
	Site  string    `json:"site"`
	Lat   float64   `json:"lat"`
	Lon   float64   `json:"lon"`
	Az    float64   `json:"az"`
	El    float64   `json:"el"`
	Wind  *float64  `json:"wind,omitempty"` // km/h
	Doing string    `json:"doing"`
	With  []Contact `json:"with"`
}

// Contact is a spacecraft that an antenna points at.
type Contact struct {
	Name  string  `json:"name"`
	Up    bool    `json:"up"`
	Down  bool    `json:"down"`
	Rate  float64 `json:"rate"` // bits a second coming down
	Band  string  `json:"band"`
	Km    float64 `json:"km"`   // how far away, 0 when not told
	Light float64 `json:"rtlt"` // seconds for a signal to go there and back
}

// DSN is the state of the whole network.
type DSN struct {
	T      int64  `json:"t"`
	Dishes []Dish `json:"dishes"`
}

type dsnNames struct {
	craft map[string]string
	at    int64
}

func (n *dsnNames) parse(body []byte) error {
	var d struct {
		Craft []struct {
			Name     string `xml:"name,attr"`
			Friendly string `xml:"friendlyName,attr"`
		} `xml:"spacecraftMap>spacecraft"`
	}
	if err := xml.Unmarshal(body, &d); err != nil {
		return err
	}
	if len(d.Craft) == 0 {
		return errors.New("unexpected format: no spacecraft")
	}
	n.craft = map[string]string{}
	for _, c := range d.Craft {
		n.craft[strings.ToLower(c.Name)] = plain(c.Friendly, 60)
	}
	return nil
}

func parseDSN(body []byte, names map[string]string) (*DSN, error) {
	type signal struct {
		Active string `xml:"active,attr"`
		Rate   string `xml:"dataRate,attr"`
		Band   string `xml:"band,attr"`
		Craft  string `xml:"spacecraft,attr"`
	}
	places := map[string][2]float64{"gdscc": {35.244, -116.89}, "mdscc": {40.241, -4.248}, "cdscc": {-35.221, 148.981}}
	d := xml.NewDecoder(strings.NewReader(string(body)))
	out := &DSN{Dishes: []Dish{}}
	site, spot := "", [2]float64{}
	for {
		t, err := d.Token()
		if err != nil {
			break
		}
		s, ok := t.(xml.StartElement)
		if !ok {
			continue
		}
		attr := func(name string) string {
			for _, a := range s.Attr {
				if a.Name.Local == name {
					return a.Value
				}
			}
			return ""
		}
		switch s.Name.Local {
		case "station":
			site, spot = plain(attr("friendlyName"), 30), places[attr("name")]
			out.T = max(out.T, int64(numOr(attr("timeUTC"), 0)/1000))
		case "dish":
			var x struct {
				Down   []signal `xml:"downSignal"`
				Up     []signal `xml:"upSignal"`
				Target []struct {
					Name  string `xml:"name,attr"`
					Range string `xml:"downlegRange,attr"`
					Light string `xml:"rtlt,attr"`
				} `xml:"target"`
			}
			dish := Dish{Name: strings.Replace(attr("name"), "DSS", "DSS ", 1), Site: site, Lat: spot[0], Lon: spot[1], Az: numOr(attr("azimuthAngle"), 0), El: numOr(attr("elevationAngle"), 0), Doing: plain(attr("activity"), 80), With: []Contact{}}
			if w := num(attr("windSpeed")); !math.IsNaN(w) {
				dish.Wind = &w
			}
			if err := d.DecodeElement(&x, &s); err != nil {
				return nil, fmt.Errorf("unexpected format: %w", err)
			}
			for _, t := range x.Target {
				if t.Name == "" || t.Name == "DSN" || t.Name == "DSS" { // the network testing itself
					continue
				}
				c := Contact{Name: cmp.Or(names[strings.ToLower(t.Name)], t.Name), Km: max(0, numOr(t.Range, 0)), Light: max(0, numOr(t.Light, 0))}
				for _, u := range x.Up {
					if u.Craft == t.Name && u.Active == "true" {
						c.Up, c.Band = true, u.Band
					}
				}
				for _, w := range x.Down {
					if w.Craft == t.Name && w.Active == "true" {
						c.Down, c.Band = true, w.Band
						c.Rate = max(c.Rate, numOr(w.Rate, 0))
					}
				}
				dish.With = append(dish.With, c)
			}
			out.Dishes = append(out.Dishes, dish)
		}
	}
	if len(out.Dishes) == 0 {
		return nil, errors.New("unexpected format: no antennas")
	}
	slices.SortStableFunc(out.Dishes, func(a, b Dish) int { return cmp.Compare(a.Site, b.Site) })
	return out, nil
}

func (n *dsnNames) fetch(ctx context.Context, env *Env) (*Result, error) {
	now := env.Now().Unix()
	if now-n.at > 86400 {
		if r, err := env.HTTP.Get(ctx, egress.Req{URL: "https://eyes.nasa.gov/dsn/config.xml", Fresh: true}); err == nil && n.parse(r.Body) == nil {
			n.at = now
		}
	}
	r, err := env.HTTP.Get(ctx, egress.Req{URL: fmt.Sprintf("https://eyes.nasa.gov/dsn/data/dsn.xml?r=%d", now/5), Fresh: true})
	if err != nil {
		return nil, err
	}
	d, err := parseDSN(r.Body, n.craft)
	if err != nil {
		return nil, err
	}
	busy := 0
	for _, x := range d.Dishes {
		busy += len(x.With)
	}
	res, err := jsonBlob("dsn", d, cmp.Or(d.T, now), busy)
	if err == nil {
		b := res.Blobs["dsn"]
		b.Brief = true
		res.Blobs["dsn"] = b
	}
	return res, err
}

func serviceFeeds() []Source {
	return []Source{
		{ID: "services", Name: "Clouds and internet services", Org: "The services themselves", Class: "official", Home: "https://www.cloudflarestatus.com/", Terms: "Public status pages", Every: 5 * time.Minute, Demand: true, Fetch: fetchServices},
		{ID: "dsn", Name: "Radio contact with spacecraft", Org: "NASA Deep Space Network", Class: "official", Home: "https://eyes.nasa.gov/apps/dsn-now/dsn.html", Terms: "Public domain", Every: time.Minute, Demand: true, Fetch: (&dsnNames{}).fetch},
	}
}
