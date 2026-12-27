package sources

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"gios/internal/safety"
)

// Slower feeds about countries and people: travel advice, displaced people,
// rocket launches, software holes, what the world is reading.

// ------------------------------------------------------------------ launches

// Launch is one rocket due to fly, or just flown.
type Launch struct {
	ID     string  `json:"id"`
	Rocket string  `json:"rocket"`
	Load   string  `json:"load"`
	Status string  `json:"status"` // Go, TBC, TBD, Success, Failure, In Flight, Hold
	T      int64   `json:"t"`
	Prec   string  `json:"prec"` // how exact the time is: SEC, MIN, HR, DAY, M …
	Who    string  `json:"who"`
	Pad    string  `json:"pad"`
	Place  string  `json:"place"`
	Lat    float64 `json:"lat"`
	Lon    float64 `json:"lon"`
	Orbit  string  `json:"orbit,omitempty"`
	About  string  `json:"about,omitempty"`
}

// ParseLaunches reads the launch calendar of The Space Devs.
func ParseLaunches(b []byte, env *Env) (*Result, error) {
	var in struct {
		Results []struct {
			ID     string
			Name   string
			Status struct{ Abbrev string }
			Net    string
			Prec   *struct{ Abbrev string } `json:"net_precision"`
			Who    struct{ Name string }    `json:"launch_service_provider"`
			Rocket struct {
				Configuration struct {
					Full string `json:"full_name"`
				}
			}
			Mission *struct {
				Name        string
				Description string
				Orbit       *struct{ Name string }
			}
			Pad struct {
				Name      string
				Latitude  json.Number
				Longitude json.Number
				Location  struct{ Name string }
			}
		}
	}
	d := json.NewDecoder(bytes.NewReader(b))
	if err := d.Decode(&in); err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	out := []Launch{}
	for _, r := range in.Results {
		t := unix(r.Net)
		if t == 0 || r.Name == "" {
			continue
		}
		rocket, load, _ := strings.Cut(r.Name, " | ")
		l := Launch{ID: r.ID, Rocket: plain(rocket, 50), Load: plain(load, 90), Status: r.Status.Abbrev, T: t, Prec: "MIN", Who: plain(r.Who.Name, 70), Pad: plain(r.Pad.Name, 60), Place: plain(r.Pad.Location.Name, 80)}
		if r.Prec != nil {
			l.Prec = r.Prec.Abbrev
		}
		if lat, lon := num(string(r.Pad.Latitude)), num(string(r.Pad.Longitude)); validPoint(lat, lon) {
			l.Lat, l.Lon = round(lat, 3), round(lon, 3)
		}
		if m := r.Mission; m != nil {
			l.About = plain(m.Description, 420)
			if m.Orbit != nil {
				l.Orbit = m.Orbit.Name
			}
		}
		out = append(out, l)
	}
	if len(out) == 0 {
		return nil, errors.New("no launches listed")
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].T < out[j].T })
	return jsonBlob("launches", out, env.Now().Unix(), len(out))
}

// --------------------------------------------------------------- the Sun ahead

// ParseOutlook27 reads NOAA's forecast for the coming solar rotation.
func ParseOutlook27(b []byte, _ *Env) (*Result, error) {
	type day struct {
		T    int64   `json:"t"`
		Flux float64 `json:"flux"`
		A    float64 `json:"a"`
		Kp   float64 `json:"kp"`
	}
	out := []day{}
	for line := range strings.Lines(string(b)) {
		f := strings.Fields(line)
		if len(f) != 6 {
			continue
		}
		t, err := time.Parse("2006 Jan 02", strings.Join(f[:3], " "))
		if err != nil {
			continue
		}
		d := day{t.Unix(), num(f[3]), num(f[4]), num(f[5])}
		if math.IsNaN(d.Flux) || math.IsNaN(d.A) || math.IsNaN(d.Kp) || d.Kp > 9 {
			continue
		}
		out = append(out, d)
	}
	if len(out) < 20 {
		return nil, errors.New("unexpected format: too few days")
	}
	return jsonBlob("outlook27", out, out[0].T, len(out))
}

// ParseRegions keeps the sunspot groups of the latest day.
func ParseRegions(b []byte, _ *Env) (*Result, error) {
	var in []struct {
		Date   string   `json:"observed_date"`
		Region *int     `json:"region"`
		Lat    *float64 `json:"latitude"`
		Lon    *float64 `json:"longitude"`
		Area   *float64 `json:"area"`
		Spots  *int     `json:"number_spots"`
		Class  *string  `json:"spot_class"`
		Mag    *string  `json:"mag_class"`
		C      *float64 `json:"c_flare_probability"`
		M      *float64 `json:"m_flare_probability"`
		X      *float64 `json:"x_flare_probability"`
	}
	if err := json.Unmarshal(b, &in); err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	last := ""
	for _, r := range in {
		last = max(last, r.Date)
	}
	type group struct {
		ID    int      `json:"id"`
		Lat   float64  `json:"lat"`
		Lon   float64  `json:"lon"` // from the centre of the disc
		Area  float64  `json:"area"`
		Spots int      `json:"spots"`
		Class string   `json:"class"`
		Mag   string   `json:"mag"`
		M     *float64 `json:"m"` // chance of an M flare in a day, percent
		X     *float64 `json:"x"`
	}
	out := []group{}
	text := func(s *string) string {
		if s == nil {
			return ""
		}
		return plain(*s, 12)
	}
	for _, r := range in {
		if r.Date != last || r.Region == nil || r.Lat == nil || r.Lon == nil {
			continue
		}
		g := group{ID: *r.Region, Lat: *r.Lat, Lon: *r.Lon, Class: text(r.Class), Mag: text(r.Mag), M: r.M, X: r.X}
		if r.Area != nil {
			g.Area = *r.Area
		}
		if r.Spots != nil {
			g.Spots = *r.Spots
		}
		out = append(out, g)
	}
	if last == "" {
		return nil, errors.New("unexpected format: no dates")
	}
	return jsonBlob("regions", out, unix(last), len(out))
}

// ------------------------------------------------------------- software holes

var cveName = regexp.MustCompile(`^CVE-\d{4}-\d{4,}$`)

// ParseKEV reads CISA's list of software holes that criminals and spies are
// already using. It is a list of facts, not a forecast.
func ParseKEV(b []byte, env *Env) (*Result, error) {
	var in struct {
		Released string `json:"dateReleased"`
		All      []struct {
			CVE     string `json:"cveID"`
			Vendor  string `json:"vendorProject"`
			Product string `json:"product"`
			Name    string `json:"vulnerabilityName"`
			Added   string `json:"dateAdded"`
			About   string `json:"shortDescription"`
			Ransom  string `json:"knownRansomwareCampaignUse"`
		} `json:"vulnerabilities"`
	}
	if err := json.Unmarshal(b, &in); err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	if len(in.All) == 0 {
		return nil, errors.New("the list is empty")
	}
	type hole struct {
		CVE    string `json:"cve"`
		What   string `json:"what"`
		Name   string `json:"name"`
		T      int64  `json:"t"`
		About  string `json:"about"`
		Ransom bool   `json:"ransom,omitempty"`
	}
	type month struct {
		T int64 `json:"t"`
		N int   `json:"n"`
	}
	sort.SliceStable(in.All, func(i, j int) bool { return in.All[i].Added > in.All[j].Added })
	latest, now := []hole{}, env.Now().UTC()
	per := map[int64]int{}
	first := time.Date(now.Year(), now.Month()-23, 1, 0, 0, 0, 0, time.UTC)
	for _, v := range in.All {
		what := v.Product
		if !strings.HasPrefix(strings.ToLower(what), strings.ToLower(v.Vendor)) {
			what = v.Vendor + " " + what
		}
		t := unix(v.Added)
		if t == 0 || !cveName.MatchString(v.CVE) {
			continue
		}
		if len(latest) < 60 {
			latest = append(latest, hole{v.CVE, plain(what, 70), plain(v.Name, 160), t, plain(v.About, 360), v.Ransom == "Known"})
		}
		if d := time.Unix(t, 0).UTC(); !d.Before(first) {
			per[time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC).Unix()]++
		}
	}
	months := []month{}
	for m := first; !m.After(now); m = m.AddDate(0, 1, 0) {
		months = append(months, month{m.Unix(), per[m.Unix()]})
	}
	return jsonBlob("kev", map[string]any{"total": len(in.All), "released": unix(in.Released), "latest": latest, "months": months}, unix(in.Released), len(in.All))
}

// --------------------------------------------------- what the world is reading

var (
	comment = regexp.MustCompile(`(?s)<!--.*?-->`)
	adult   = regexp.MustCompile(`(?i)\bporn|\bxxx\b|\bsex(?:ual|y)?\b|\bnud(?:e|ity)\b|\berotic|\bfetish|onlyfans|\bgenital|\bmasturbat|\bprostitut|\bescort\b`)
	oddPage = regexp.MustCompile(`^(?:Main_Page|Special:|Wikipedia:|File:|Portal:|Category:|Template:|\.|Index\.)`)
)

// fetchWikipedia reads the front page of the English encyclopedia: its own
// news box, the most read articles of the day before, and this day in history.
func fetchWikipedia(ctx context.Context, env *Env) (*Result, error) {
	day := env.Now().UTC()
	r, err := env.HTTP.Get(ctx, freshReq("https://en.wikipedia.org/api/rest_v1/feed/featured/"+day.Format("2006/01/02")))
	if err != nil {
		return nil, err
	}
	return ParseWikipedia(r.Body, env)
}

// ParseWikipedia reads the front page's own feed.
func ParseWikipedia(b []byte, env *Env) (*Result, error) {
	type page struct {
		Title  string
		Titles struct{ Normalized string }
		About  string `json:"description"`
		Views  int
		Rank   int
		Hist   []struct {
			Date  string
			Views int
		} `json:"view_history"`
		URLs struct {
			Desktop struct{ Page string }
		} `json:"content_urls"`
	}
	var in struct {
		News []struct {
			Story string
			Links []page
		}
		Most struct {
			Date     string
			Articles []page
		} `json:"mostread"`
		Past []struct {
			Text  string
			Year  int
			Pages []page
		} `json:"onthisday"`
	}
	if err := json.Unmarshal(b, &in); err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	type story struct {
		Text string `json:"text"`
		URL  string `json:"url"`
	}
	type read struct {
		Title string `json:"title"`
		About string `json:"about"`
		Views int    `json:"views"`
		Hist  []int  `json:"hist"`
		URL   string `json:"url"`
	}
	type past struct {
		Year int    `json:"year"`
		Text string `json:"text"`
		URL  string `json:"url"`
	}
	link := func(p page) string {
		if u := safeURL(p.URLs.Desktop.Page); strings.HasPrefix(u, "https://en.wikipedia.org/") {
			return u
		}
		return ""
	}
	out := struct {
		News []story `json:"news"`
		Day  int64   `json:"day"` // the day the reading figures are for
		Read []read  `json:"read"`
		Past []past  `json:"past"`
	}{News: []story{}, Read: []read{}, Past: []past{}, Day: unix(strings.TrimSuffix(in.Most.Date, "Z"))}
	for _, n := range in.News {
		s := story{Text: stray.ReplaceAllString(plain(comment.ReplaceAllString(n.Story, ""), 320), "$1$2")}
		if len(n.Links) > 0 {
			s.URL = link(n.Links[0])
		}
		if s.Text != "" {
			out.News = append(out.News, s)
		}
	}
	for _, a := range in.Most.Articles {
		name := plain(a.Titles.Normalized, 90)
		// The figures include pages driven up by adult sites and by robots.
		if oddPage.MatchString(a.Title) || adult.MatchString(name+" "+a.About) || name == "" {
			continue
		}
		x := read{Title: name, About: plain(a.About, 90), Views: a.Views, URL: link(a), Hist: []int{}}
		for _, h := range a.Hist {
			x.Hist = append(x.Hist, h.Views)
		}
		if out.Read = append(out.Read, x); len(out.Read) == 25 {
			break
		}
	}
	for _, p := range in.Past {
		if adult.MatchString(p.Text) || p.Text == "" {
			continue
		}
		x := past{Year: p.Year, Text: plain(p.Text, 260)}
		if len(p.Pages) > 0 {
			x.URL = link(p.Pages[0])
		}
		out.Past = append(out.Past, x)
	}
	if len(out.News)+len(out.Read)+len(out.Past) == 0 {
		return nil, errors.New("the page is empty")
	}
	return jsonBlob("wiki", out, env.Now().Unix(), len(out.News)+len(out.Read)+len(out.Past))
}

// -------------------------------------------------------------- travel advice

// Advice is what two governments tell their own citizens about a country.
type Advice struct {
	Level   int    `json:"level,omitempty"` // US: 1 to 4
	Name    string `json:"name,omitempty"`  // the level in words
	Why     string `json:"why,omitempty"`
	T       int64  `json:"t,omitempty"`
	URL     string `json:"url,omitempty"`
	UKSlug  string `json:"slug,omitempty"`
	UKT     int64  `json:"ukt,omitempty"`
	UKWhat  string `json:"ukwhat,omitempty"` // what changed last on GOV.UK
	UKTitle string `json:"-"`
}

var (
	usLevel = regexp.MustCompile(`^(.*?)[\s–—-]*Level ([1-4]): (.+)$`)
	usPage  = regexp.MustCompile(`/destination\.([a-z]{3})\.html$`)
)

// usOwn holds the department's own codes for places that GIOS knows by another.
var usOwn = map[string]string{"XGZ": "PSE", "XWB": "PSE", "XKS": "XKX"}

var (
	adviceHead = regexp.MustCompile(`(?is)<h[3-6][^>]*>(.*?)</h[3-6]>|<p[^>]*>(?:&nbsp;|[\s\p{Z}])*<b>([^<]{2,60})</b>(?:&nbsp;|[\s\p{Z}])*</p>`)
	adviceLine = regexp.MustCompile(`([\pL\d])((?:&nbsp;|[\s\p{Z}]|</?b>)*)<(?i:br)\s*/?>((?:&nbsp;|[\s\p{Z}]|</?b>)*)(\p{Lu})`)
	boldly     = regexp.MustCompile(`(?i)<(/?)(?:b|strong)(?:\s[^>]*)?>`)
	inline     = regexp.MustCompile(`(?i)</?(?:a|em|font|i|small|span|sub|sup|u)(?:\s[^>]*)?>`)
	adviceItem = regexp.MustCompile(`(?is)([^\s<>;])((?:&nbsp;|[\s\p{Z}]|</?[a-z][^>]*>)*)</li>`)
)

// adviceProse turns the department's page into running text: "Crime: Violent
// crime occurs in urban areas." A plain removal of the markup would join
// headings and list items to the sentences that follow.
func adviceProse(page string) string {
	if lead, rest, ok := strings.Cut(page, "<p>"); ok && lead != "" && strings.HasPrefix(plain(rest, 200), plain(lead, 100)) {
		page = "<p>" + rest // the first words, given twice
	}
	// These add no space on a page either: "i<b>nconsistent".
	page = boldly.ReplaceAllString(inline.ReplaceAllString(page, ""), "<${1}b>")
	page = adviceHead.ReplaceAllStringFunc(page, func(h string) string {
		said := plain(h, 400)
		s := strings.TrimRight(said, " .:")
		if s == "" {
			return " "
		}
		if len(s) > 80 || strings.HasSuffix(said, ".") {
			return " " + s + ". " // a paragraph marked as a heading
		}
		return " " + s + ": "
	})
	page = adviceItem.ReplaceAllStringFunc(page, func(s string) string {
		m := adviceItem.FindStringSubmatch(s)
		if strings.ContainsAny(m[1], ".:!?") {
			return m[1] + " "
		}
		return m[1] + "; "
	})
	page = boldly.ReplaceAllString(adviceLine.ReplaceAllString(page, "$1.$2 $3$4"), "")
	return strings.TrimRight(stray.ReplaceAllString(plain(page, 4000), "$1$2"), " ;:")
}

// ParseUSAdvice reads the State Department's list. Worse levels win where two
// pages cover one country. A page is matched by the code in its address, or by
// its full title. The two-letter categories are never used: they look like ISO
// codes and are not, so that "IS" is Israel there and Iceland here.
func ParseUSAdvice(b []byte, env *Env) (map[string]*Advice, error) {
	var in []struct {
		Title   string
		Link    string
		Summary string
		Updated string
	}
	if err := json.Unmarshal(b, &in); err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	out := map[string]*Advice{}
	for _, x := range in {
		m := usLevel.FindStringSubmatch(plain(x.Title, 200))
		if m == nil {
			continue
		}
		iso := ""
		if p := usPage.FindStringSubmatch(x.Link); p != nil {
			if iso = strings.ToUpper(p[1]); usOwn[iso] != "" {
				iso = usOwn[iso]
			}
		} else if c := env.Geo.ByName(m[1]); c != nil {
			iso = c.ISO3
		}
		if env.Geo.ByISO3(iso) == nil {
			continue // an overseas part of a country, which GIOS does not list
		}
		level, _ := strconv.Atoi(m[2])
		if old := out[iso]; old != nil && old.Level >= level {
			continue
		}
		out[iso] = &Advice{Level: level, Name: m[3], Why: upTo(adviceProse(x.Summary), 700), T: unix(x.Updated), URL: safeURL(x.Link)}
	}
	if len(out) < 100 {
		return nil, fmt.Errorf("only %d countries", len(out))
	}
	return out, nil
}

// ParseUKIndex adds the date and reason of GOV.UK's latest change per country.
func ParseUKIndex(b []byte, into map[string]*Advice) error {
	var in struct {
		Links struct {
			Children []struct {
				Updated string `json:"public_updated_at"`
				Details struct {
					What    string `json:"change_description"`
					Country struct{ Slug string }
				}
			}
		}
	}
	if err := json.Unmarshal(b, &in); err != nil {
		return fmt.Errorf("unexpected format: %w", err)
	}
	n := 0
	for _, c := range in.Links.Children {
		for _, iso := range safety.BySlug(c.Details.Country.Slug) {
			a := into[iso]
			if a == nil {
				a = &Advice{}
				into[iso] = a
			}
			a.UKSlug, a.UKT, a.UKWhat = c.Details.Country.Slug, unix(c.Updated), plain(c.Details.What, 300)
			n++
		}
	}
	if n < 100 {
		return fmt.Errorf("only %d countries matched", n)
	}
	return nil
}

func fetchAdvice(ctx context.Context, env *Env) (*Result, error) {
	r, err := env.HTTP.Get(ctx, freshReq("https://cadataapi.state.gov/api/TravelAdvisories"))
	if err != nil {
		return nil, err
	}
	all, err := ParseUSAdvice(r.Body, env)
	if err != nil {
		return nil, err
	}
	res := &Result{}
	if r, err := env.HTTP.Get(ctx, freshReq("https://www.gov.uk/api/content/foreign-travel-advice")); err != nil {
		res.Retry, res.Note = time.Hour, "GOV.UK did not answer; only the American advice is current."
	} else if err := ParseUKIndex(r.Body, all); err != nil {
		res.Note = "GOV.UK: " + err.Error()
	}
	b, err := jsonBlob("advice", all, env.Now().Unix(), len(all))
	if err != nil {
		return nil, err
	}
	res.Blobs, res.Count = b.Blobs, b.Count
	return res, nil
}

// UKPage is the part of a GOV.UK country page that GIOS shows.
type UKPage struct {
	Slug    string   `json:"slug"`
	T       int64    `json:"t"`
	Changed string   `json:"changed"`
	Alerts  []string `json:"alerts"` // avoid_all_travel_to_parts, …
	Lines   []string `json:"lines"`  // the emergency numbers in GOV.UK's words
}

func ParseUKPage(b []byte, slug string) (*UKPage, error) {
	var in struct {
		Updated string `json:"public_updated_at"`
		Details struct {
			Alerts []string `json:"alert_status"`
			What   string   `json:"change_description"`
			Parts  []struct {
				Slug string
				Body json.RawMessage
			}
		}
	}
	if err := json.Unmarshal(b, &in); err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	out := &UKPage{Slug: slug, T: unix(in.Updated), Changed: plain(in.Details.What, 500), Alerts: []string{}, Lines: []string{}}
	for _, a := range in.Details.Alerts {
		out.Alerts = append(out.Alerts, plain(a, 60))
	}
	for _, p := range in.Details.Parts {
		if !strings.Contains(p.Slug, "help") {
			continue
		}
		var body string
		if json.Unmarshal(p.Body, &body) != nil {
			var kinds []struct {
				Type    string `json:"content_type"`
				Content string
			}
			_ = json.Unmarshal(p.Body, &kinds)
			for _, k := range kinds {
				if k.Type == "text/html" {
					body = k.Content
				}
			}
		}
		if l := safety.Lines(body); l != nil {
			out.Lines = l
		}
	}
	return out, nil
}

var slugShape = regexp.MustCompile(`^[a-z][a-z-]{2,60}$`)

// FetchUKPage reads the current page of one country.
func FetchUKPage(ctx context.Context, env *Env, slug string) (*UKPage, error) {
	if !slugShape.MatchString(slug) || safety.BySlug(slug) == nil {
		return nil, errors.New("not a page GIOS knows")
	}
	r, err := env.HTTP.Get(ctx, freshReq("https://www.gov.uk/api/content/foreign-travel-advice/"+slug))
	if err != nil {
		return nil, err
	}
	return ParseUKPage(r.Body, slug)
}

// Holiday is one public holiday.
type Holiday struct {
	Date  string `json:"date"`
	Name  string `json:"name"`
	Local string `json:"local"`
	Parts bool   `json:"parts,omitempty"` // only in parts of the country
}

func ParseHolidays(b []byte) ([]Holiday, error) {
	var in []struct {
		Date     string
		Local    string `json:"localName"`
		Name     string
		Country  string `json:"countryCode"`
		Global   bool
		Counties []string
		Types    []string
	}
	if err := json.Unmarshal(b, &in); err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	out := []Holiday{}
	for _, h := range in {
		public := false
		for _, t := range h.Types {
			public = public || t == "Public"
		}
		// Where most people speak English, their own name of a day is the better one: Boxing Day, Labor Day.
		if strings.Contains("AU CA GB JM NZ US", cmp.Or(h.Country, "-")) && !strings.ContainsFunc(h.Local, func(r rune) bool { return r > 126 }) {
			h.Name = cmp.Or(h.Local, h.Name)
		}
		x := Holiday{h.Date, plain(h.Name, 80), plain(h.Local, 80), !h.Global}
		if h.Country == "GB" && len(h.Counties) == 4 { // England, Scotland, Wales and Northern Ireland
			x.Parts = false
		}
		again := slices.ContainsFunc(out, func(o Holiday) bool { return o.Date == x.Date && o.Name == x.Name }) // for other states
		if public && unix(h.Date) > 0 && !again {
			out = append(out, x)
		}
	}
	return out, nil
}

// FetchHolidays asks for one country's public holidays this year and next. The
// service covers most of the world; an empty answer means it does not know.
func FetchHolidays(ctx context.Context, env *Env, iso2 string) ([]Holiday, error) {
	if len(iso2) != 2 || strings.ToUpper(iso2) != iso2 {
		return nil, errors.New("not a country code")
	}
	out := []Holiday{}
	for y := env.Now().Year(); y <= env.Now().Year()+1; y++ {
		r, err := env.HTTP.Get(ctx, freshReq(fmt.Sprintf("https://date.nager.at/api/v3/PublicHolidays/%d/%s", y, iso2)))
		if r != nil && (r.Status == 404 || r.Status == 204) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		if len(bytes.TrimSpace(r.Body)) == 0 {
			return out, nil
		}
		h, err := ParseHolidays(r.Body)
		if err != nil {
			return nil, err
		}
		out = append(out, h...)
	}
	return out, nil
}

// ----------------------------------------------------------- displaced people

// Displaced is how many people a country shelters and how many have fled it.
type Displaced struct {
	Year     int     `json:"year"`
	Refugees float64 `json:"ref"`           // living here
	Asylum   float64 `json:"asy"`           // waiting here for an answer
	Internal float64 `json:"idp"`           // displaced inside their own country
	Fled     float64 `json:"fled"`          // refugees from here, living elsewhere
	FledAsk  float64 `json:"fledAsk"`       // from here, asking elsewhere
	Protect  float64 `json:"oip,omitempty"` // others in need of international protection, here
}

// loose reads a figure the UNHCR writes as a number, a string or "-".
type loose float64

func (l *loose) UnmarshalJSON(b []byte) error {
	*l = loose(numOr(strings.Trim(string(b), `"`), 0))
	return nil
}

type unhcrRow struct {
	Year                           int
	COA                            string `json:"coa_iso"`
	COO                            string `json:"coo_iso"`
	Refugees, Asylum_seekers, IDPs loose
	OIP                            loose
}

func ParseUNHCR(b []byte) ([]unhcrRow, error) {
	var in struct {
		MaxPages int
		Items    []unhcrRow
	}
	if err := json.Unmarshal(b, &in); err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	if in.MaxPages > 1 {
		return nil, errors.New("the table no longer fits one page")
	}
	return in.Items, nil
}

func fetchDisplaced(ctx context.Context, env *Env) (*Result, error) {
	// The yearly figures appear in June for the year before.
	for y := env.Now().Year() - 1; y > env.Now().Year()-4; y-- {
		table := func(by string) ([]unhcrRow, error) {
			r, err := env.HTTP.Get(ctx, freshReq(fmt.Sprintf("https://api.unhcr.org/population/v1/population/?limit=300&yearFrom=%d&yearTo=%d&%s_all=true", y, y, by)))
			if err != nil {
				return nil, err
			}
			return ParseUNHCR(r.Body)
		}
		here, err := table("coa")
		if err != nil {
			return nil, err
		}
		if len(here) < 50 {
			continue
		}
		away, err := table("coo")
		if err != nil {
			return nil, err
		}
		out := map[string]*Displaced{}
		at := func(iso string) *Displaced {
			if len(iso) != 3 {
				return &Displaced{}
			}
			if out[iso] == nil {
				out[iso] = &Displaced{Year: y}
			}
			return out[iso]
		}
		for _, r := range here {
			d := at(r.COA)
			d.Refugees, d.Asylum, d.Internal, d.Protect = float64(r.Refugees), float64(r.Asylum_seekers), float64(r.IDPs), float64(r.OIP)
		}
		for _, r := range away {
			d := at(r.COO)
			d.Fled, d.FledAsk = float64(r.Refugees), float64(r.Asylum_seekers)
		}
		return jsonBlob("displaced", out, time.Date(y, 12, 31, 0, 0, 0, 0, time.UTC).Unix(), len(out))
	}
	return nil, errors.New("no recent year has figures")
}

// ------------------------------------------------------------ volcano cameras

// Camera is one volcano camera that has sent a picture lately.
type Camera struct {
	Code    string  `json:"id"`
	Name    string  `json:"name"`
	Volcano string  `json:"volcano"`
	Number  int     `json:"vnum"` // Smithsonian volcano number
	Lat     float64 `json:"lat"`
	Lon     float64 `json:"lon"`
	T       int64   `json:"t"`
	Night   bool    `json:"night,omitempty"`
}

// The space that a removed link leaves before a comma or full stop.
var stray = regexp.MustCompile(`\s+([.,;)])(\s|$)`)

var camCode = regexp.MustCompile(`^[A-Za-z0-9_-]{2,40}$`)

// ParseCameras lists the US Geological Survey's cameras. Many are out of
// service, so only pictures from the last three hours count.
func ParseCameras(b []byte, env *Env) (*Result, error) {
	var in struct {
		Webcams []struct {
			Code string          `json:"webcamCode"`
			Name string          `json:"webcamName"`
			Lat  json.Number     `json:"latitude"`
			Lon  json.Number     `json:"longitude"`
			VNum json.Number     `json:"vnum"`
			Vol  string          `json:"vName"`
			Has  string          `json:"hasImages"`
			Last int64           `json:"lastImageTimestamp"`
			New  json.RawMessage `json:"newestImage"` // an empty list when there is none
		}
	}
	if err := json.Unmarshal(b, &in); err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	if len(in.Webcams) == 0 {
		return nil, errors.New("no cameras listed")
	}
	now := env.Now().Unix()
	out := []Camera{}
	for _, c := range in.Webcams {
		if c.Has != "Y" || c.Last < now-3*3600 || c.Last > now+3600 || !camCode.MatchString(c.Code) || c.Vol == "" {
			continue
		}
		var pic struct {
			Night string `json:"isNighttimeInd"`
		}
		_ = json.Unmarshal(c.New, &pic)
		n, _ := strconv.Atoi(string(c.VNum))
		out = append(out, Camera{c.Code, plain(c.Name, 60), plain(c.Vol, 50), n, num(string(c.Lat)), num(string(c.Lon)), c.Last, pic.Night == "Y"})
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Volcano < out[j].Volcano || out[i].Volcano == out[j].Volcano && out[i].Name < out[j].Name
	})
	return jsonBlob("cameras", out, now, len(out))
}

// CameraURL is the latest picture of one camera.
func CameraURL(code string) (string, bool) {
	if !camCode.MatchString(code) {
		return "", false
	}
	return "https://volcview.wr.usgs.gov/ashcam-api/images/webcams/" + code + "/current-medium.jpg", true
}
