package sources

import (
	"archive/zip"
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"gios/internal/egress"
	"gios/internal/geo"
	"gios/internal/model"
)

// ---------------------------------------------------------------- GDELT

// CodedEvent is one row of the GDELT 2.0 event table. GDELT is written by
// software reading the news, so a row means "someone reported this", not
// "this happened".
type CodedEvent struct {
	Root     string // CAMEO root code: 14 protest, 19 fight, 20 mass violence
	Base     string // CAMEO base code: 183 is a bombing
	By, On   string // the countries of who acts and of whom it is aimed at, where the software knew them
	Mentions int
	Sources  int
	Articles int
	Tone     float64
	GeoType  int
	Place    string
	ISO3     string
	Lat, Lon float64
	T        int64
	URL      string
	Domain   string
}

// ParseGDELT unzips and reads one fifteen-minute export file.
func ParseGDELT(b []byte, g *geo.DB) ([]CodedEvent, error) {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil || len(zr.File) != 1 {
		return nil, fmt.Errorf("unexpected format: not a single-file zip")
	}
	f, err := zr.File[0].Open()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []CodedEvent
	lines := bufio.NewScanner(io.LimitReader(f, 64<<20))
	lines.Buffer(make([]byte, 64<<10), 1<<20)
	for lines.Scan() {
		c := strings.Split(lines.Text(), "\t")
		if len(c) < 61 {
			continue
		}
		at, err := time.Parse("20060102150405", c[59])
		if err != nil {
			continue
		}
		e := CodedEvent{
			Root: c[28], Base: c[27], By: c[7], On: c[17], Mentions: int(numOr(c[31], 0)), Sources: int(numOr(c[32], 0)), Articles: int(numOr(c[33], 0)), Tone: numOr(c[34], 0),
			GeoType: int(numOr(c[51], 0)), Place: plain(c[52], 80), Lat: num(c[56]), Lon: num(c[57]), T: at.Unix(), URL: safeURL(strings.TrimSpace(c[60])),
		}
		if ct := g.ByFIPS(c[53]); ct != nil {
			e.ISO3 = ct.ISO3
		}
		if u, err := url.Parse(e.URL); err == nil {
			e.Domain = strings.TrimPrefix(u.Hostname(), "www.")
		}
		// A piece of a line keeps the whole line in memory, so copy what stays.
		for _, s := range []*string{&e.Root, &e.Base, &e.By, &e.On, &e.Place, &e.URL, &e.Domain} {
			*s = strings.Clone(*s)
		}
		out = append(out, e)
	}
	return out, lines.Err()
}

type unrestCell struct {
	label, place, iso3 string
	lat, lon           float64
	t0, t1             int64
	domains            map[string]bool
	stories            map[string]bool
	link               string
	best               int
}

// Unrest distils coded conflict rows into events. A place needs reports from
// at least three separate outlets before GIOS shows it, because a single
// article is often coded to the wrong town.
func Unrest(rows []CodedEvent, g *geo.DB) []*model.Event {
	cells := map[string]*unrestCell{}
	for _, r := range rows {
		if !isConflict(r) {
			continue
		}
		label := "Armed violence"
		if r.Root == "14" {
			label = "Protest"
		} else if elsewhere(r, g) {
			continue
		}
		k := fmt.Sprintf("%s|%.1f|%.1f|%d", label, r.Lat, r.Lon, r.T/86400)
		c := cells[k]
		if c == nil {
			c = &unrestCell{label: label, place: r.Place, iso3: r.ISO3, lat: r.Lat, lon: r.Lon, t0: r.T, t1: r.T, domains: map[string]bool{}, stories: map[string]bool{}}
			cells[k] = c
		}
		c.t0, c.t1 = min(c.t0, r.T), max(c.t1, r.T)
		c.domains[r.Domain] = true
		c.stories[slug(r.URL)] = true
		if r.Mentions > c.best {
			c.best, c.link = r.Mentions, r.URL
		}
	}
	var out []*model.Event
	for k, c := range cells {
		n := min(len(c.domains), len(c.stories))
		if n < 3 {
			continue
		}
		short, _, _ := strings.Cut(c.place, ",")
		short = cmp.Or(presentNames[short], short)
		country, iso := strings.TrimSpace(c.place[strings.LastIndex(c.place, ",")+1:]), c.iso3
		if x := g.At(c.lat, c.lon); x != nil { // our own map outranks the coder's label
			country, iso = x.Name, x.ISO3
		}
		where := short + ", " + country
		if short == "Jerusalem" || short == country { // claimed by two sides, or a whole country
			where = short
		}
		out = append(out, &model.Event{
			ID: "gdelt:" + hash(k), Src: "gdelt", Kind: model.Unrest, Title: fmt.Sprintf("%s reports, %s", c.label, where), Place: where,
			T0: c.t0, T1: c.t1, Upd: c.t1, Geo: true, Lat: round(c.lat, 3), Lon: round(c.lon, 3), ISO3: iso, Mag: float64(n), Unit: "outlets", URL: c.link,
			Props: map[string]any{"articles": len(c.stories), "coded": true, "type": c.label, "rule": newsRule},
		})
	}
	return out
}

// Places that stand in the news for those who speak, or act, there.
var speakers = map[string]bool{"White House": true, "Capitol Hill": true, "Pentagon": true, "Kremlin": true, "Buckingham Palace": true, "Downing Street": true, "Hollywood": true}

func ofSpeakers(place string) bool {
	name, _, _ := strings.Cut(place, ",")
	return speakers[strings.TrimPrefix(name, "The ")]
}

// elsewhere tells whether violence was hardly where the software has placed it.
// Governments speak about wars far away, and the software then often takes the
// place of the speaker for the place of the war: strikes on Iran came from the
// White House. What is aimed at another country did not happen here. In a
// capital only what is aimed at the country itself counts, and the vaguest
// code, 190, only if another country does it: parties and parliaments "fight"
// every day.
func elsewhere(r CodedEvent, g *geo.DB) bool {
	land := r.ISO3
	if c := g.At(r.Lat, r.Lon); c != nil {
		land = c.ISO3
	}
	switch foreign := r.By != land && g.ByISO3(r.By) != nil; {
	case ofSpeakers(r.Place):
		return true
	case r.On == land:
		return r.Base == "190" && !foreign && inCapital(g, land, r.Lat, r.Lon)
	}
	return g.ByISO3(r.On) != nil || inCapital(g, land, r.Lat, r.Lon)
}

func inCapital(g *geo.DB, land string, lat, lon float64) bool {
	towns := g.CitiesOf(land)
	return len(towns) > 0 && towns[0].Capital && geo.Km(lat, lon, towns[0].Lat, towns[0].Lon) < 25
}

// newsRule is raised when news is placed in another way than before.
const newsRule = 2

// renewNews tells whether a report of violence that an older version stored
// may stay. The past week is read once more, so its old counts must not stand
// in the way. Before that, nobody can know any more whom the violence in a
// capital was aimed at.
func renewNews(env *Env, e *model.Event) bool {
	if e.Props["rule"] != nil || e.Props["type"] == "Protest" {
		return true
	}
	return e.T1 < env.Now().Unix()-6*86400 && !ofSpeakers(e.Place) && !inCapital(env.Geo, e.ISO3, e.Lat, e.Lon)
}

// Names on the map of the software that nobody uses for the place today.
var presentNames = map[string]string{"Kiev": "Kyiv", "Kremlin": "Moscow", "Peking": "Beijing", "Petersburg": "Saint Petersburg"}

const gdeltStep = 15 * 60

func gdeltURL(t int64) string {
	return "https://data.gdeltproject.org/gdeltv2/" + time.Unix(t, 0).UTC().Format("20060102150405") + ".export.CSV.zip"
}

// newGDELT keeps a rolling two-day window of conflict rows, so an event keeps
// gathering reports from file to file.
func newGDELT(history time.Duration) func(context.Context, *Env) (*Result, error) {
	var window []CodedEvent
	var last, saved int64
	return func(ctx context.Context, env *Env) (*Result, error) {
		now := env.Now().Unix()
		if last == 0 {
			var old gdeltState
			if b, _, _ := env.Store.GetKV("gdelt.window"); b != nil && json.Unmarshal(b, &old) == nil && old.Rule == newsRule {
				window, last = old.Rows, old.Last
			}
			first := now - int64(history.Seconds())
			last = max(last, first-first%gdeltStep)
		}
		res := &Result{}
		var failed error
		misses := 0
		for t := last + gdeltStep; t <= now-120; t += gdeltStep {
			r, err := env.HTTP.Get(ctx, egress.Req{URL: gdeltURL(t), Fresh: true, Timeout: 25 * time.Second})
			if err != nil {
				if r != nil && r.Status == http.StatusNotFound {
					// Not published yet, or a slot GDELT skipped. Give a fresh
					// slot an hour before moving past it.
					if now-t < 3600 {
						break
					}
					if misses++; misses < 40 {
						last = t
						continue
					}
				}
				failed = err
				break
			}
			rows, err := ParseGDELT(r.Body, env.Geo)
			if err != nil {
				failed = err
				break
			}
			res.Count += len(rows)
			res.Samples = append(res.Samples, newsVolume(env.Geo.Watched(), rows, t)...)
			for _, row := range rows {
				if isConflict(row) {
					window = append(window, row)
				}
			}
			last = t
		}
		cut := now - 48*3600
		keep := window[:0]
		for _, r := range window {
			if r.T >= cut {
				keep = append(keep, r)
			}
		}
		window = keep
		if failed != nil && res.Count == 0 {
			return nil, failed
		}
		res.Same = res.Count == 0
		if !res.Same {
			res.Events = Unrest(window, env.Geo)
			if b, err := json.Marshal(gdeltState{newsRule, last, window}); err == nil && now-saved > 3600 {
				if env.Store.SetKV("gdelt.window", now, b) == nil {
					saved = now
				}
			}
		}
		return res, nil
	}
}

type gdeltState struct {
	Rule int
	Last int64
	Rows []CodedEvent
}

// isConflict keeps protest, fighting and bombing reports pinned to an actual
// town. Assault codes are left out because they are mostly everyday crime, and
// a whole country or state is too vague to put on a map.
func isConflict(r CodedEvent) bool {
	return (r.Root == "14" || r.Root == "19" || r.Root == "20" || r.Base == "183") &&
		(r.GeoType == 3 || r.GeoType == 4) && validPoint(r.Lat, r.Lon) && r.Domain != ""
}

// slug is the last part of an article's address. Syndicated copies on a
// hundred station websites share it, and count as one report.
func slug(link string) string {
	u, err := url.Parse(link)
	if err != nil {
		return link
	}
	p := strings.Trim(u.Path, "/")
	if s := p[strings.LastIndex(p, "/")+1:]; len(s) >= 12 {
		return s
	}
	return u.Host + p
}

// gdeltHistory reads past files a few at a time.
func gdeltHistory(span time.Duration) func(context.Context, *Env) (*Result, error) {
	return func(ctx context.Context, env *Env) (*Result, error) {
		now := env.Now().Unix()
		from := now - int64(span.Seconds())
		from -= from % gdeltStep
		var slots []int64
		for t := from; t < now-3600; t += gdeltStep {
			slots = append(slots, t)
		}
		res := &Result{}
		var rows []CodedEvent
		var mu sync.Mutex
		var wg sync.WaitGroup
		var last error
		had, lost := 0, 0 // files that arrived, and tries since then that reached nobody
		queue := make(chan int64)
		for range 4 {
			wg.Go(func() {
				for t := range queue {
					r, err := env.HTTP.Get(ctx, egress.Req{URL: gdeltURL(t), Fresh: true, Timeout: 40 * time.Second})
					var got []CodedEvent
					if err == nil {
						err = model.Guard(func() (err error) { got, err = ParseGDELT(r.Body, env.Geo); return err })
					}
					mu.Lock()
					if err == nil {
						had, lost = had+1, 0
					} else if last = err; egress.Unreached(err) {
						lost++
					}
					res.Count += len(got)
					res.Samples = append(res.Samples, newsVolume(env.Geo.Watched(), got, t)...)
					for _, g := range got {
						if isConflict(g) {
							rows = append(rows, g)
						}
					}
					mu.Unlock()
				}
			})
		}
		for _, t := range slots {
			mu.Lock()
			gone := lost >= 8
			mu.Unlock()
			if gone { // without a connection, the other hundreds would fail as well
				break
			}
			select {
			case queue <- t:
			case <-ctx.Done():
			}
		}
		close(queue)
		wg.Wait()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if missing := len(slots) - had; missing > len(slots)/10 { // GDELT skips the odd slot; more than that is a real gap
			return nil, fmt.Errorf("%d of %d history files unavailable: %w", missing, len(slots), last)
		}
		res.Events = Unrest(rows, env.Geo)
		return res, nil
	}
}

// newsVolume measures how much each theatre is in the news and in what tone.
func newsVolume(lands []string, rows []CodedEvent, t int64) []model.Sample {
	type agg struct {
		n, conflict int
		tone        float64
	}
	by := map[string]*agg{}
	for _, iso := range lands {
		by[iso] = &agg{}
	}
	for _, r := range rows {
		a := by[r.ISO3]
		if a == nil {
			continue
		}
		a.n++
		a.tone += r.Tone
		if r.Root >= "14" {
			a.conflict++
		}
	}
	var out []model.Sample
	for iso, a := range by {
		out = append(out, model.Sample{Series: "news." + iso, T: t, V: float64(a.n)}, model.Sample{Series: "conflict." + iso, T: t, V: float64(a.conflict)})
		if a.n >= 5 {
			out = append(out, model.Sample{Series: "tone." + iso, T: t, V: round(a.tone/float64(a.n), 2)})
		}
	}
	return out
}

// ---------------------------------------------------------------- headlines

type outlet struct{ id, name, url, iso3 string }

// outlets are the feeds that are read. A newsroom with one feed for the world
// and one for its own country is in here twice, by the same name, and counts as
// one. The national feed comes later, because it knows better where a story is.
var outlets = []outlet{
	{"bbc", "BBC", "https://feeds.bbci.co.uk/news/world/rss.xml", ""},
	{"aljazeera", "Al Jazeera", "https://www.aljazeera.com/xml/rss/all.xml", ""},
	{"guardian", "The Guardian", "https://www.theguardian.com/world/rss", ""},
	{"dw", "Deutsche Welle", "https://rss.dw.com/rdf/rss-en-world", ""},
	{"france24", "France 24", "https://www.france24.com/en/rss", ""},
	{"npr", "NPR", "https://feeds.npr.org/1004/rss.xml", ""},
	{"un", "UN News", "https://news.un.org/feed/subscribe/en/news/all/rss.xml", ""},
	{"abc", "ABC Australia", "https://www.abc.net.au/news/feed/51120/rss.xml", "AUS"},
	{"cna", "CNA", "https://www.channelnewsasia.com/api/v1/rss-outbound-feed?_format=xml&category=6311", ""},
	{"antara", "Antara", "https://en.antaranews.com/rss/news.xml", "IDN"},
	{"japantimes", "The Japan Times", "https://www.japantimes.co.jp/feed/", "JPN"},
	{"premiumtimes", "Premium Times", "https://www.premiumtimesng.com/feed", "NGA"},
	{"thehindu", "The Hindu", "https://www.thehindu.com/news/international/feeder/default.rss", ""},
	{"dawn", "Dawn", "https://www.dawn.com/feeds/home", "PAK"},
	{"agenciabrasil", "Agência Brasil", "https://agenciabrasil.ebc.com.br/en/rss/ultimasnoticias/feed.xml", "BRA"},
	{"dailystar", "The Daily Star", "https://www.thedailystar.net/top-news/rss.xml", "BGD"},
	{"aa", "Anadolu Agency", "https://www.aa.com.tr/en/rss/default?cat=turkiye", "TUR"},
	{"dw-de", "Deutsche Welle", "https://rss.dw.com/rdf/rss-en-ger", "DEU"},
	{"bbc-uk", "BBC", "https://feeds.bbci.co.uk/news/uk/rss.xml", "GBR"},
	{"rfi", "RFI", "https://www.rfi.fr/en/france/rss", "FRA"},
	{"sabc", "SABC News", "https://www.sabcnews.com/sabcnews/south-africa/feed/", "ZAF"},
	{"ansa", "ANSA", "https://www.ansa.it/english/news/english_nr_rss.xml", "ITA"},
	{"yonhap", "Yonhap", "https://en.yna.co.kr/RSS/national.xml", "KOR"},
	{"batimes", "Buenos Aires Times", "https://www.batimes.com.ar/feed", "ARG"},
	{"cbc", "CBC", "https://www.cbc.ca/webfeed/rss/rss-canada", "CAN"},
	{"saudigazette", "Saudi Gazette", "https://saudigazette.com.sa/rssFeed/74", "SAU"},
}

// marked is what agencies put before a title: a later version of the story, as
// in "(2nd LD)", or its urgency.
var marked = regexp.MustCompile(`^\((?:LEAD|\d+[a-z]{2} LD|URGENT)\) *`)

// filler is no news: what papers think, pages of a calendar, tables of contents
// and quizzes. (To quiz somebody is news, as it means to question them.)
var filler = regexp.MustCompile(`(?i)^\(editorial\b|\| the hindu editorial$|^today in korean history$|^yonhap news summary$|^top headlines in major |^morning news brief$|\bquiz\b`)

// ParseHeadlines places each story by the places its headline names. A
// national outlet's story with no place named is filed under its own country.
func ParseHeadlines(b []byte, o outlet, env *Env) ([]*model.Event, error) {
	items, err := parseFeed(b)
	if err != nil {
		return nil, err
	}
	now := env.Now().Unix()
	seen := map[string]bool{} // some print a story in two sections, or once more after each change
	var out []*model.Event
	for _, it := range items {
		title, t, link := marked.ReplaceAllString(plain(string(it.Title), 180), ""), it.when(), safeURL(it.Link)
		if link == "" {
			for _, l := range it.Links {
				if l.Rel == "" || l.Rel == "alternate" {
					link = safeURL(l.Href)
				}
			}
		}
		if title == "" || link == "" || t < now-10*86400 || it.paid() || seen[title] || filler.MatchString(title) {
			continue
		}
		seen[title] = true
		e := &model.Event{ID: "news:" + hash(link), Src: "news", Kind: model.News, Title: title, Note: plain(it.Desc, 260), T0: min(t, now), T1: min(t, now), Upd: t, URL: link,
			Props: map[string]any{"outlet": o.name}}
		if m := env.Geo.Mentions(title, o.iso3); len(m) > 0 {
			e.Geo, e.Lat, e.Lon, e.ISO3, e.Place = true, m[0].Lat, m[0].Lon, m[0].ISO3, m[0].Name
			e.Props["places"] = m
		} else if o.iso3 != "" {
			e.ISO3 = o.iso3
		}
		out = append(out, e)
	}
	return out, nil
}

// newHeadlines asks every newsroom. One of them having a bad day is normal, so
// it only leaves a note, which stays until that newsroom has stories again.
func newHeadlines() func(context.Context, *Env) (*Result, error) {
	silent := map[string]bool{}
	return func(ctx context.Context, env *Env) (*Result, error) {
		type got struct {
			ev   []*model.Event
			same bool
			err  error
		}
		all := make([]got, len(outlets))
		var wg sync.WaitGroup
		for i, o := range outlets {
			wg.Go(func() {
				g := &all[i]
				r, err := env.HTTP.Get(ctx, egress.Req{URL: o.url, Timeout: 20 * time.Second})
				if g.err = err; err == nil && r.NotModified {
					g.same = true
				} else if err == nil {
					g.err = model.Guard(func() (err error) { g.ev, err = ParseHeadlines(r.Body, o, env); return err })
				}
			})
		}
		wg.Wait()
		res := &Result{}
		var errs []error
		at := map[string]int{}
		for i, g := range all {
			if g.err != nil {
				errs = append(errs, g.err)
			}
			if !g.same {
				silent[outlets[i].id] = len(g.ev) == 0
			}
			for _, e := range g.ev {
				if k, twice := at[e.ID]; twice {
					res.Events[k] = e
					continue
				}
				at[e.ID] = len(res.Events)
				res.Events = append(res.Events, e)
			}
		}
		if len(errs) > len(outlets)/2 {
			return nil, errors.Join(errs[:3]...)
		}
		var none []string
		for i, o := range outlets {
			if !silent[o.id] {
				continue
			}
			if slices.ContainsFunc(outlets[:i], func(x outlet) bool { return x.name == o.name }) {
				o.name += " (" + env.Geo.ByISO3(o.iso3).Name + ")"
			}
			none = append(none, o.name)
		}
		if len(none) > 0 {
			res.Note = "No stories came from " + strings.Join(none, ", ") + "."
		}
		res.Count = len(res.Events)
		res.Same = res.Count == 0
		return res, nil
	}
}

// ---------------------------------------------------------------- WHO

// ParseWHO reads Disease Outbreak News and places each notice by country.
func ParseWHO(b []byte, env *Env) (*Result, error) {
	var doc struct {
		Value []struct {
			ItemDefaultURL string `json:"ItemDefaultUrl"`
			T              string `json:"PublicationDateAndTime"`
			Title          string
			DonID          string `json:"DonId"`
		}
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	var out []*model.Event
	for _, v := range doc.Value {
		t := unix(v.T)
		if t == 0 || v.Title == "" {
			continue
		}
		title := plain(v.Title, 160)
		e := &model.Event{ID: "who:" + v.ItemDefaultURL, Src: "who", Kind: model.Health, Title: title, T0: t, T1: t, Upd: t,
			URL: "https://www.who.int/emergencies/disease-outbreak-news/item" + strings.ReplaceAll(v.ItemDefaultURL, " ", ""), Props: map[string]any{}}
		// Titles end in the place: "Nipah virus infection-India".
		tail := title[strings.LastIndexAny(title, "-–")+1:]
		if c := env.Geo.ByName(strings.TrimSpace(tail)); c != nil {
			e.Geo, e.Lat, e.Lon, e.ISO3, e.Place = true, c.Lat, c.Lon, c.ISO3, c.Name
		} else if m := env.Geo.Mentions(title, ""); len(m) > 0 {
			e.Geo, e.Lat, e.Lon, e.ISO3, e.Place = true, m[0].Lat, m[0].Lon, m[0].ISO3, m[0].Name
		}
		out = append(out, e)
	}
	return eventsResult(out), nil
}

// ---------------------------------------------------------------- IODA

type iodaRow struct {
	Location string   `json:"location"`
	Start    int64    `json:"start"`
	Duration int64    `json:"duration"`
	Source   string   `json:"datasource"`
	Score    *float64 `json:"score"`
	unclosed bool     // still in alarm when the queried window ended
}

// depth is the average drop in percent. IODA's score is that drop multiplied
// by the minutes it lasted, so by itself it mostly says how old an alarm is.
func (r iodaRow) depth() float64 {
	return math.Min(100, *r.Score/math.Max(1, float64(r.Duration)/60))
}

// iodaSignals are IODA's independent views of a country's connectivity. A
// signal counts once it falls this many percent below its own normal. Traffic
// counts swing so much that they can only confirm what the other two show.
var iodaSignals = map[string]struct {
	name  string
	need  float64
	alone bool
}{
	"bgp": {"routing", 10, true}, "ping-slash24": {"probing", 15, true}, "gtr": {"Google traffic", 25, false}, "merit-nt": {"background traffic", 75, false},
}

// Outages merges alarms into one event per spell. A spell is confirmed when
// two signals were down together for at least a quarter of it.
func Outages(rows []iodaRow, now int64, g *geo.DB) (out []*model.Event, faults int) {
	by := map[string][]iodaRow{}
	for _, r := range rows {
		cc, ok := strings.CutPrefix(r.Location, "country/")
		if k := iodaSignals[r.Source]; ok && r.Score != nil && k.need > 0 && r.depth() >= k.need {
			by[cc] = append(by[cc], r)
		}
	}
	for cc, list := range by {
		c := g.ByISO2(cc)
		if c == nil {
			continue
		}
		var main []iodaRow
		for _, r := range list {
			if iodaSignals[r.Source].alone {
				main = append(main, r)
			}
		}
		sort.Slice(main, func(i, j int) bool { return main[i].Start < main[j].Start })
		for i := 0; i < len(main); {
			t0, t1, deep, unclosed := main[i].Start, main[i].Start, 0.0, false
			for ; i < len(main) && main[i].Start <= t1+1800; i++ {
				t1 = max(t1, main[i].Start+main[i].Duration)
				deep = math.Max(deep, main[i].depth())
				unclosed = unclosed || main[i].unclosed
			}
			down, share := together(list, t0, t1)
			names := make([]string, len(down))
			for k, s := range down {
				names[k] = iodaSignals[s].name
			}
			out = append(out, &model.Event{
				ID: fmt.Sprintf("ioda:%s:%d", cc, t0), Src: "ioda", Kind: model.Outage, Title: "Internet disruption, " + c.Name, Place: c.Name, T0: t0, T1: min(t1, now), Upd: min(t1, now),
				Open: t1 >= now-1800, Geo: true, Lat: c.Lat, Lon: c.Lon, ISO3: c.ISO3, Mag: math.Round(deep), Unit: "%", URL: "https://ioda.inetintel.cc.gatech.edu/country/" + cc,
				Props: map[string]any{"signals": names, "corroborated": share >= 0.25, "raw": list, "unclosed": unclosed},
			})
		}
	}
	return setAsideFaults(out)
}

// together finds the signals that were down during a spell and the share of it
// for which at least two were down at once.
func together(rows []iodaRow, t0, t1 int64) (down []string, share float64) {
	cuts := []int64{t0, t1}
	seen := map[string]bool{}
	for _, r := range rows {
		if a, b := max(r.Start, t0), min(r.Start+r.Duration, t1); a < b {
			cuts = append(cuts, a, b)
			if !seen[r.Source] {
				seen[r.Source] = true
				down = append(down, r.Source)
			}
		}
	}
	slices.Sort(cuts)
	slices.Sort(down)
	var both int64
	for i := 1; i < len(cuts); i++ {
		at := map[string]bool{}
		for _, r := range rows {
			if r.Start <= cuts[i-1] && r.Start+r.Duration >= cuts[i] {
				at[r.Source] = true
			}
		}
		if len(at) >= 2 {
			both += cuts[i] - cuts[i-1]
		}
	}
	return down, float64(both) / float64(max(1, t1-t0))
}

// stretch is a time during which a raw signal stayed low.
type stretch struct {
	src      string
	from, to int64
	depth    float64 // average drop in percent
}

// lows compares a raw signal with its level in the day before an alarm and
// lists when it has been low since. A full day back at a normal level ends a
// stretch, so a later drop is a new one. It also tells whether the signal is
// low now, and whether there were enough samples to say anything.
func lows(v []*float64, from, step, t0 int64, need float64) (out []stretch, low, known bool) {
	var before, after []float64
	for i, x := range v {
		if t := from + int64(i)*step; x == nil {
			continue
		} else if t < t0-900 {
			before = append(before, *x)
		} else if t >= t0 {
			after = append(after, *x)
		}
	}
	normal := middle(before)
	if len(before) < 6 || len(after) < 3 || normal <= 0 {
		return nil, false, false
	}
	line := normal * (1 - need/200)
	var cur *stretch
	n, run, good := 0.0, 0, int64(0)
	for i, x := range v {
		t := from + int64(i)*step
		if t < t0-900 || x == nil {
			continue
		}
		if *x >= line {
			run = 0
			if good += step; good >= 86400 {
				cur = nil
			}
			continue
		}
		if run++; run < 2 { // one stray sample is noise
			continue
		}
		if good = 0; cur == nil {
			out = append(out, stretch{from: max(t0, t-step)})
			cur, n = &out[len(out)-1], 0
		}
		n++
		cur.to = t + step
		cur.depth += (100*(1-*x/normal) - cur.depth) / n
	}
	return out, cur != nil && middle(after[max(0, len(after)-6):]) < line, true
}

func middle(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := slices.Clone(v)
	slices.Sort(s)
	return s[len(s)/2]
}

// settle checks a drop that IODA has not closed against the raw signals. Some
// alarms are never closed and would otherwise look worse every day. It returns
// what is left of the event: nothing, one drop, or several in a row.
func settle(ctx context.Context, env *Env, e *model.Event, now int64) []*model.Event {
	cc := strings.Split(e.ID, ":")[1]
	var found []stretch
	var rows []iodaRow
	low, answered, known := false, false, false
	asked := map[string]bool{}
	for _, a := range e.Props["raw"].([]iodaRow) {
		if a.Start >= e.T1 || a.Start+a.Duration <= e.T0 {
			continue
		}
		if !iodaSignals[a.Source].alone {
			rows = append(rows, a)
			continue
		}
		if asked[a.Source] {
			continue
		}
		asked[a.Source] = true
		r, err := env.HTTP.Get(ctx, egress.Req{Fresh: true, Timeout: 30 * time.Second, URL: fmt.Sprintf(
			"https://api.ioda.inetintel.cc.gatech.edu/v2/signals/raw/country/%s?from=%d&until=%d&datasource=%s", cc, e.T0-86400, now, a.Source)})
		var d struct {
			Data [][]struct {
				From, Step int64
				Values     []*float64
			}
		}
		if err != nil || json.Unmarshal(r.Body, &d) != nil || len(d.Data) == 0 || len(d.Data[0]) == 0 {
			continue
		}
		answered = true
		x := d.Data[0][0]
		if l, still, ok := lows(x.Values, x.From, x.Step, e.T0, iodaSignals[a.Source].need); ok {
			known, low = true, low || still
			for _, s := range l {
				s.src = a.Source
				found = append(found, s)
				rows = append(rows, iodaRow{Source: s.src, Start: s.from, Duration: s.to - s.from})
			}
		}
	}
	if !known {
		if answered { // without samples from the day before, the alarm began when the monitoring itself came back
			return nil
		}
		return []*model.Event{e} // IODA did not say, so its alarm stands
	}
	return drops(e, found, rows, low, now)
}

// drops turns the stretches found behind one alarm into events. The first
// keeps the alarm's identity, the later ones began on their own.
func drops(e *model.Event, found []stretch, rows []iodaRow, low bool, now int64) (out []*model.Event) {
	sort.Slice(found, func(i, j int) bool { return found[i].from < found[j].from })
	for i := 0; i < len(found); {
		t0, t1, deep := found[i].from, found[i].from, 0.0
		for ; i < len(found) && found[i].from <= t1+1800; i++ {
			t1, deep = max(t1, found[i].to), math.Max(deep, found[i].depth)
		}
		open := low && i == len(found)
		if t1 <= t0+600 && !open {
			continue
		}
		down, share := together(rows, t0, t1)
		names := make([]string, len(down))
		for k, s := range down {
			names[k] = iodaSignals[s].name
		}
		c := *e
		c.Props = map[string]any{"signals": names, "corroborated": share >= 0.25}
		if len(out) > 0 {
			c.ID, c.T0 = e.ID[:strings.LastIndex(e.ID, ":")+1]+fmt.Sprint(t0), t0
		}
		if c.T1 = min(t1, now); open {
			c.T1 = now
		}
		c.Open, c.Upd, c.Mag = open, c.T1, math.Round(deep)
		out = append(out, &c)
	}
	return out
}

// setAsideFaults removes drops that a broken instrument explains better than
// broken networks do. When six or more unconnected countries fall silent
// within minutes of each other, on one signal only, it is the listener that
// failed. Drops confirmed by a second, independent signal always stay.
func setAsideFaults(all []*model.Event) (kept []*model.Event, faults int) {
	single := func(e *model.Event) bool { return e.Props["corroborated"] != true }
	for _, e := range all {
		together := 0
		for _, o := range all {
			if d := o.T0 - e.T0; single(o) && d <= 1200 && d >= -1200 {
				together++
			}
		}
		if single(e) && together >= 6 {
			faults++
			continue
		}
		kept = append(kept, e)
	}
	return kept, faults
}

func fetchIODA(days int) func(context.Context, *Env) (*Result, error) {
	return func(ctx context.Context, env *Env) (*Result, error) {
		now := env.Now().Unix()
		longest := map[string]iodaRow{} // an alarm can appear in several windows
		count := 0
		step := int64(7 * 86400)
		for from := now - int64(days)*86400; from < now; from += step {
			until := min(now, from+step)
			r, err := env.HTTP.Get(ctx, egress.Req{Fresh: true, Timeout: 40 * time.Second, URL: fmt.Sprintf(
				"https://api.ioda.inetintel.cc.gatech.edu/v2/outages/events?entityType=country&from=%d&until=%d&limit=2000&format=codf", from, until)})
			if err != nil {
				return nil, err
			}
			var d struct{ Data []iodaRow }
			if err := json.Unmarshal(r.Body, &d); err != nil {
				return nil, fmt.Errorf("unexpected format: %w", err)
			}
			count += len(d.Data)
			for _, x := range d.Data {
				x.unclosed = x.Start+x.Duration >= until-900
				k := fmt.Sprint(x.Location, x.Source, x.Start)
				if old, ok := longest[k]; !ok || x.Duration > old.Duration {
					longest[k] = x
				}
			}
		}
		rows := make([]iodaRow, 0, len(longest))
		for _, x := range longest {
			rows = append(rows, x)
		}
		events, faults := Outages(rows, now, env.Geo)
		res := &Result{Count: count}
		stale := 0
		for _, e := range events {
			left := []*model.Event{e}
			if e.Props["unclosed"] == true && ctx.Err() == nil {
				if left = settle(ctx, env, e, now); e.Open && (len(left) == 0 || !left[len(left)-1].Open) {
					stale++
				}
			}
			for _, x := range left {
				delete(x.Props, "raw")
				delete(x.Props, "unclosed")
				res.Events = append(res.Events, x)
			}
		}
		var notes []string
		if faults > 0 {
			notes = append(notes, fmt.Sprintf("%d drops began at the same moment in many countries on one signal. That points to a fault in the monitoring, so they are not shown.", faults))
		}
		if stale > 0 {
			notes = append(notes, fmt.Sprintf("GIOS ended %d that IODA had left open although the signal had recovered.", stale))
		}
		res.Note = strings.Join(notes, " ")
		return res, nil
	}
}

// ---------------------------------------------------------------- World Bank

// Indicators shown on every country deck.
var indicators = []struct{ code, key string }{
	{"SP.POP.TOTL", "pop"}, {"SP.POP.GROW", "growth"}, {"EN.POP.DNST", "density"}, {"SP.URB.TOTL.IN.ZS", "urban"}, {"SP.DYN.CBRT.IN", "births"}, {"SP.DYN.CDRT.IN", "deaths"},
	{"SM.POP.NETM", "migration"}, {"SP.DYN.TFRT.IN", "fertility"}, {"SP.DYN.LE00.IN", "life"}, {"SP.DYN.IMRT.IN", "infantMortality"}, {"SP.POP.0014.TO.ZS", "age0"}, {"SP.POP.1564.TO.ZS", "age15"},
	{"SP.POP.65UP.TO.ZS", "age65"}, {"NY.GDP.MKTP.CD", "gdp"}, {"NY.GDP.PCAP.CD", "gdpPerCapita"}, {"NY.GDP.MKTP.KD.ZG", "gdpGrowth"}, {"FP.CPI.TOTL.ZG", "inflation"}, {"SL.UEM.TOTL.ZS", "unemployment"},
	{"EG.ELC.ACCS.ZS", "electricity"}, {"IT.NET.USER.ZS", "internet"}, {"SH.MED.BEDS.ZS", "beds"}, {"AG.LND.TOTL.K2", "area"}, {"AG.LND.FRST.ZS", "forest"}, {"EN.ATM.PM25.MC.M3", "pm25"},
	{"SH.H2O.BASW.ZS", "water"}, {"SH.STA.BASS.ZS", "sanitation"}, {"SE.ADT.LITR.ZS", "literacy"}, {"EN.GHG.CO2.PC.CE.AR5", "co2"}, {"SH.MED.PHYS.ZS", "doctors"}, {"VC.IHR.PSRC.P5", "homicide"},
	{"EG.FEC.RNEW.ZS", "renewable"}, {"SI.POV.DDAY", "poverty"}, {"SI.POV.GINI", "gini"}, {"SH.XPD.CHEX.GD.ZS", "health"}, {"MS.MIL.XPND.GD.ZS", "military"}, {"IT.CEL.SETS.P2", "mobiles"},
	// Food and farming
	{"NV.AGR.TOTL.ZS", "farming"}, {"SL.AGR.EMPL.ZS", "farmers"}, {"AG.LND.ARBL.ZS", "arable"}, {"AG.YLD.CREL.KG", "yield"}, {"AG.CON.FERT.ZS", "fertiliser"}, {"TM.VAL.FOOD.ZS.UN", "foodIn"},
	{"TX.VAL.FOOD.ZS.UN", "foodOut"}, {"SN.ITK.DEFC.ZS", "hunger"}, {"SN.ITK.MSFI.ZS", "unsure"},
	// Industry and trade
	{"NV.IND.MANF.ZS", "making"}, {"NV.IND.MANF.CD", "madeValue"}, {"SL.IND.EMPL.ZS", "workers"}, {"TX.VAL.MANF.ZS.UN", "madeOut"}, {"TX.VAL.TECH.CD", "highTech"}, {"NE.TRD.GNFS.ZS", "openness"}, {"LP.LPI.OVRL.XQ", "logistics"},
	// Health and habits
	{"SH.STA.OWAD.ZS", "overweight"}, {"SH.PRV.SMOK", "smoking"}, {"SH.ALC.PCAP.LI", "alcohol"}, {"SH.STA.DIAB.ZS", "diabetes"}, {"SH.STA.SUIC.P5", "suicide"}, {"SH.STA.TRAF.P5", "traffic"}, {"SH.IMM.MEAS", "measles"},
	{"SH.STA.MMRT", "maternal"}, {"SH.DYN.NCOM.ZS", "chronic"}, {"SP.DYN.SMAM.FE", "brides"}, {"SP.ADO.TFRT", "teens"},
	// Politics
	{"SG.GEN.PARL.ZS", "womenSeats"},
}

// Fact is one country statistic with the year it describes.
type Fact struct {
	V    float64 `json:"v"`
	Year int     `json:"y"`
}

// CountryStats is a country's statistical profile. The population history is
// kept for the watched ones.
type CountryStats struct {
	Facts   map[string]Fact `json:"facts"`
	History [][2]float64    `json:"history,omitempty"` // year, population
}

type wbRow struct {
	Indicator struct{ ID string }
	ISO3      string `json:"countryiso3code"`
	Date      string
	Value     *float64
}

// parseWB reads the Bank's envelope: a paging header, then the rows.
func parseWB(b []byte) ([]wbRow, error) {
	var parts []json.RawMessage
	var rows []wbRow
	if err := json.Unmarshal(b, &parts); err != nil || len(parts) < 2 {
		return nil, fmt.Errorf("unexpected format")
	}
	err := json.Unmarshal(parts[1], &rows)
	return rows, err
}

// fetchWorldBank collects every table it can. The service leaves some requests
// hanging at random, so each gets a short wait and another try, and a table
// that still will not come keeps its last known figures.
func fetchWorldBank(ctx context.Context, env *Env) (*Result, error) {
	stats := map[string]*CountryStats{}
	if old, _, _ := env.Store.GetKV("blob:stats"); old != nil {
		_, body, _ := strings.Cut(string(old), "\n") // the first line holds the type
		_ = json.Unmarshal([]byte(body), &stats)
	}
	for _, c := range env.Geo.Countries {
		if stats[c.ISO3] == nil {
			stats[c.ISO3] = &CountryStats{Facts: map[string]Fact{}}
		}
	}
	type table struct {
		path  string
		tries int
		use   func([]wbRow)
	}
	var tables []table
	for _, in := range indicators {
		tries := 3
		if in.key == "pop" || in.key == "growth" { // today's population rests on these two
			tries = 6
		}
		tables = append(tables, table{"all/indicator/" + in.code + "?format=json&mrnev=1&per_page=400", tries, func(rows []wbRow) {
			for _, w := range rows {
				if s := stats[w.ISO3]; s != nil && w.Value != nil {
					y, _ := strconv.Atoi(w.Date)
					s.Facts[in.key] = Fact{*w.Value, y}
				}
			}
		}})
	}
	tables = append(tables, table{fmt.Sprintf("all/indicator/SP.POP.TOTL?format=json&date=1960:%d&per_page=25000", env.Now().Year()), 4, func(rows []wbRow) {
		past := map[string][][2]float64{}
		for _, w := range rows {
			if stats[w.ISO3] != nil && w.Value != nil {
				past[w.ISO3] = append(past[w.ISO3], [2]float64{num(w.Date), *w.Value})
			}
		}
		for iso, h := range past {
			sort.Slice(h, func(i, j int) bool { return h[i][0] < h[j][0] })
			stats[iso].History = h
		}
	}})
	res := &Result{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	var last error
	missed := 0
	lanes := make(chan struct{}, 4)
	for _, t := range tables {
		wg.Go(func() {
			lanes <- struct{}{}
			defer func() { <-lanes }()
			var r *egress.Resp
			var err error
			for range t.tries {
				if r, err = env.HTTP.Get(ctx, egress.Req{Fresh: true, Timeout: 12 * time.Second, URL: "https://api.worldbank.org/v2/country/" + t.path}); err == nil || ctx.Err() != nil || egress.Unreached(err) {
					break // asking again helps against a slow answer, not against a missing connection
				}
			}
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				err = model.Guard(func() error {
					if rows, err := parseWB(r.Body); err == nil { // otherwise the Bank has retired the table
						t.use(rows)
						res.Count += len(rows)
					}
					return nil
				})
			}
			if err != nil {
				missed, last = missed+1, err
			}
		})
	}
	wg.Wait()
	if missed == len(tables) {
		return nil, last
	}
	if missed > 0 {
		res.Retry = 20 * time.Minute
		res.Note = fmt.Sprintf("%d of %d tables did not answer and will be asked for again.", missed, len(tables))
	}
	for iso, s := range stats {
		if len(s.Facts) == 0 {
			delete(stats, iso)
		}
	}
	b, err := json.Marshal(stats)
	res.Blobs = map[string]Blob{"stats": {Type: "application/json", Data: b, At: env.Now().Unix()}}
	return res, err
}
