package sources

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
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
	raw, err := io.ReadAll(io.LimitReader(f, 64<<20))
	if err != nil {
		return nil, err
	}
	var out []CodedEvent
	for _, line := range strings.Split(string(raw), "\n") {
		c := strings.Split(line, "\t")
		if len(c) < 61 {
			continue
		}
		at, err := time.Parse("20060102150405", c[59])
		if err != nil {
			continue
		}
		e := CodedEvent{
			Root: c[28], Base: c[27], Mentions: int(numOr(c[31], 0)), Sources: int(numOr(c[32], 0)), Articles: int(numOr(c[33], 0)), Tone: numOr(c[34], 0),
			GeoType: int(numOr(c[51], 0)), Place: plain(c[52], 80), Lat: num(c[56]), Lon: num(c[57]), T: at.Unix(), URL: safeURL(strings.TrimSpace(c[60])),
		}
		if ct := g.ByFIPS(c[53]); ct != nil {
			e.ISO3 = ct.ISO3
		}
		if u, err := url.Parse(e.URL); err == nil {
			e.Domain = strings.TrimPrefix(u.Hostname(), "www.")
		}
		out = append(out, e)
	}
	return out, nil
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
		short := strings.SplitN(c.place, ",", 2)[0]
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
			Props: map[string]any{"articles": len(c.stories), "coded": true, "type": c.label},
		})
	}
	return out
}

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
			if b, _, _ := env.Store.GetKV("gdelt.window"); b != nil && json.Unmarshal(b, &old) == nil {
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
			res.Samples = append(res.Samples, newsVolume(rows, t)...)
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
			if b, err := json.Marshal(gdeltState{last, window}); err == nil && now-saved > 3600 {
				if env.Store.SetKV("gdelt.window", now, b) == nil {
					saved = now
				}
			}
		}
		return res, nil
	}
}

type gdeltState struct {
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
		missing := 0
		queue := make(chan int64)
		for range 4 {
			wg.Go(func() {
				for t := range queue {
					r, err := env.HTTP.Get(ctx, egress.Req{URL: gdeltURL(t), Fresh: true, Timeout: 40 * time.Second})
					var got []CodedEvent
					if err == nil {
						got, err = ParseGDELT(r.Body, env.Geo)
					}
					mu.Lock()
					if err != nil {
						missing++
					}
					res.Count += len(got)
					res.Samples = append(res.Samples, newsVolume(got, t)...)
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
		if missing > len(slots)/10 { // GDELT skips the odd slot; more than that is a real gap
			return nil, fmt.Errorf("%d of %d history files unavailable", missing, len(slots))
		}
		res.Events = Unrest(rows, env.Geo)
		return res, nil
	}
}

// newsVolume measures how much each theatre is in the news and in what tone.
func newsVolume(rows []CodedEvent, t int64) []model.Sample {
	type agg struct {
		n, conflict int
		tone        float64
	}
	by := map[string]*agg{}
	for _, iso := range geo.Theatres {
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

var outlets = []outlet{
	{"bbc", "BBC", "https://feeds.bbci.co.uk/news/world/rss.xml", ""},
	{"aljazeera", "Al Jazeera", "https://www.aljazeera.com/xml/rss/all.xml", ""},
	{"guardian", "The Guardian", "https://www.theguardian.com/world/rss", ""},
	{"dw", "Deutsche Welle", "https://rss.dw.com/rdf/rss-en-world", ""},
	{"france24", "France 24", "https://www.france24.com/en/rss", ""},
	{"npr", "NPR", "https://feeds.npr.org/1004/rss.xml", ""},
	{"un", "UN News", "https://news.un.org/feed/subscribe/en/news/all/rss.xml", ""},
	{"abc", "ABC Australia", "https://www.abc.net.au/news/feed/51120/rss.xml", ""},
	{"cna", "CNA", "https://www.channelnewsasia.com/api/v1/rss-outbound-feed?_format=xml&category=6311", ""},
	{"antara", "Antara", "https://en.antaranews.com/rss/news.xml", "IDN"},
	{"japantimes", "The Japan Times", "https://www.japantimes.co.jp/feed/", "JPN"},
	{"premiumtimes", "Premium Times", "https://www.premiumtimesng.com/feed", "NGA"},
	{"thehindu", "The Hindu", "https://www.thehindu.com/news/international/feeder/default.rss", ""},
	{"dawn", "Dawn", "https://www.dawn.com/feeds/home", "PAK"},
	{"agenciabrasil", "Agência Brasil", "https://agenciabrasil.ebc.com.br/en/rss/ultimasnoticias/feed.xml", "BRA"},
	{"dailystar", "The Daily Star", "https://www.thedailystar.net/frontpage/rss.xml", "BGD"},
}

// ParseHeadlines places each story by the places its headline names. A
// national outlet's story with no place named is filed under its own country.
func ParseHeadlines(b []byte, o outlet, env *Env) ([]*model.Event, error) {
	items, err := parseFeed(b)
	if err != nil {
		return nil, err
	}
	now := env.Now().Unix()
	var out []*model.Event
	for _, it := range items {
		title, t, link := plain(it.Title, 180), it.when(), safeURL(it.Link)
		if link == "" {
			for _, l := range it.Links {
				if l.Rel == "" || l.Rel == "alternate" {
					link = safeURL(l.Href)
				}
			}
		}
		if title == "" || link == "" || t < now-10*86400 {
			continue
		}
		e := &model.Event{ID: "news:" + hash(link), Src: "news", Kind: model.News, Title: title, Note: plain(it.Desc, 260), T0: min(t, now), T1: min(t, now), Upd: t, URL: link,
			Props: map[string]any{"outlet": o.name}}
		if m := env.Geo.Mentions(title); len(m) > 0 {
			e.Geo, e.Lat, e.Lon, e.ISO3, e.Place = true, m[0].Lat, m[0].Lon, m[0].ISO3, titleCase(m[0].Name)
			e.Props["places"] = m
		} else if o.iso3 != "" {
			e.ISO3 = o.iso3
		}
		out = append(out, e)
	}
	return out, nil
}

func fetchHeadlines(ctx context.Context, env *Env) (*Result, error) {
	type got struct {
		ev   []*model.Event
		same bool
		err  error
	}
	ch := make(chan got, len(outlets))
	for _, o := range outlets {
		go func() {
			r, err := env.HTTP.Get(ctx, egress.Req{URL: o.url, Timeout: 20 * time.Second})
			if err != nil {
				ch <- got{err: err}
				return
			}
			if r.NotModified {
				ch <- got{same: true}
				return
			}
			ev, err := ParseHeadlines(r.Body, o, env)
			ch <- got{ev: ev, err: err}
		}()
	}
	res := &Result{}
	var errs []error
	for range outlets {
		g := <-ch
		if g.err != nil {
			errs = append(errs, g.err)
		}
		res.Events = append(res.Events, g.ev...)
	}
	res.Count = len(res.Events)
	if len(errs) > len(outlets)/2 { // one outlet having a bad day is normal
		return nil, errors.Join(errs[:3]...)
	}
	res.Same = res.Count == 0
	return res, nil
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
		} else if m := env.Geo.Mentions(title); len(m) > 0 {
			e.Geo, e.Lat, e.Lon, e.ISO3, e.Place = true, m[0].Lat, m[0].Lon, m[0].ISO3, titleCase(m[0].Name)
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
	Name     string   `json:"location_name"`
}

// Outages merges overlapping alarms from IODA's independent signals: routing
// tables (BGP), active probing and background traffic. One signal alone needs
// a strong score; two that agree need much less.
func Outages(rows []iodaRow, now int64, g *geo.DB) (out []*model.Event, faults int) {
	by := map[string][]iodaRow{}
	for _, r := range rows {
		if strings.HasPrefix(r.Location, "country/") && r.Score != nil {
			by[r.Location[8:]] = append(by[r.Location[8:]], r)
		}
	}
	for cc, list := range by {
		c := g.ByISO2(cc)
		if c == nil {
			continue
		}
		sort.Slice(list, func(i, j int) bool { return list[i].Start < list[j].Start })
		for i := 0; i < len(list); {
			t0, t1 := list[i].Start, list[i].Start+list[i].Duration
			signals := map[string]float64{}
			j := i
			for ; j < len(list) && list[j].Start <= t1+1800; j++ {
				t1 = max(t1, list[j].Start+list[j].Duration)
				signals[list[j].Source] = math.Max(signals[list[j].Source], *list[j].Score)
			}
			i = j
			var top float64
			var names []string
			strong := 0
			for s, v := range signals {
				top = math.Max(top, v)
				names = append(names, map[string]string{"bgp": "routing", "ping-slash24": "probing", "merit-nt": "background traffic"}[s])
				if v >= 1000 {
					strong++
				}
			}
			if top < 6000 && !(strong >= 2 && top >= 2500) {
				continue
			}
			sort.Strings(names)
			out = append(out, &model.Event{
				ID: fmt.Sprintf("ioda:%s:%d", cc, t0), Src: "ioda", Kind: model.Outage, Title: "Internet disruption, " + c.Name, Place: c.Name, T0: t0, T1: min(t1, now), Upd: min(t1, now),
				Open: t1 >= now-1800, Geo: true, Lat: c.Lat, Lon: c.Lon, ISO3: c.ISO3, Mag: math.Round(top), Unit: "IODA score", URL: "https://ioda.inetintel.cc.gatech.edu/country/" + cc,
				Props: map[string]any{"signals": names, "corroborated": strong >= 2},
			})
		}
	}
	return setAsideFaults(out)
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
		var rows []iodaRow
		step := int64(7 * 86400)
		for from := now - int64(days)*86400; from < now; from += step {
			r, err := env.HTTP.Get(ctx, egress.Req{Fresh: true, Timeout: 40 * time.Second, URL: fmt.Sprintf(
				"https://api.ioda.inetintel.cc.gatech.edu/v2/outages/events?entityType=country&from=%d&until=%d&limit=2000&format=codf", from, min(now, from+step))})
			if err != nil {
				return nil, err
			}
			var d struct{ Data []iodaRow }
			if err := json.Unmarshal(r.Body, &d); err != nil {
				return nil, fmt.Errorf("unexpected format: %w", err)
			}
			rows = append(rows, d.Data...)
		}
		events, faults := Outages(rows, now, env.Geo)
		res := &Result{Events: events, Count: len(rows)}
		if faults > 0 {
			res.Note = fmt.Sprintf("%d drops began at the same moment in many countries on one signal. That points to a fault in the monitoring, so they are not shown.", faults)
		}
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
}

// Fact is one country statistic with the year it describes.
type Fact struct {
	V    float64 `json:"v"`
	Year int     `json:"y"`
}

// CountryStats is a country's statistical profile. The population history is
// kept for the monitored twelve.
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
		path string
		use  func([]wbRow)
	}
	var tables []table
	for _, in := range indicators {
		tables = append(tables, table{"all/indicator/" + in.code + "?format=json&mrnev=1&per_page=400", func(rows []wbRow) {
			for _, w := range rows {
				if s := stats[w.ISO3]; s != nil && w.Value != nil {
					y, _ := strconv.Atoi(w.Date)
					s.Facts[in.key] = Fact{*w.Value, y}
				}
			}
		}})
	}
	for _, iso := range geo.Theatres {
		tables = append(tables, table{fmt.Sprintf("%s/indicator/SP.POP.TOTL?format=json&date=1960:%d&per_page=100", iso, env.Now().Year()), func(rows []wbRow) {
			var h [][2]float64
			for _, w := range rows {
				if w.Value != nil {
					h = append(h, [2]float64{num(w.Date), *w.Value})
				}
			}
			sort.Slice(h, func(i, j int) bool { return h[i][0] < h[j][0] })
			stats[iso].History = h
		}})
	}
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
			for range 3 {
				if r, err = env.HTTP.Get(ctx, egress.Req{Fresh: true, Timeout: 9 * time.Second, URL: "https://api.worldbank.org/v2/country/" + t.path}); err == nil || ctx.Err() != nil {
					break
				}
			}
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				missed, last = missed+1, err
				return
			}
			if rows, err := parseWB(r.Body); err == nil { // otherwise the Bank has retired the table
				t.use(rows)
				res.Count += len(rows)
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
	res.Blobs = map[string]Blob{"stats": {"application/json", b, env.Now().Unix()}}
	return res, err
}

var currency = map[string]string{"IND": "INR", "CHN": "CNY", "IDN": "IDR", "PAK": "PKR", "NGA": "NGN", "BRA": "BRL", "BGD": "BDT", "RUS": "RUB", "ETH": "ETB", "MEX": "MXN", "JPN": "JPY"}

func fetchFX(ctx context.Context, env *Env) (*Result, error) {
	var rows []struct {
		Date  string
		Quote string
		Rate  float64
	}
	ok, err := fetchJSON(ctx, env, "https://api.frankfurter.dev/v2/rates?base=USD", &rows)
	if err != nil || !ok {
		return &Result{Same: !ok}, err
	}
	type rate struct {
		Code string  `json:"code"`
		Rate float64 `json:"rate"`
		Date string  `json:"date"`
	}
	out := map[string]rate{}
	for iso, code := range currency {
		for _, r := range rows {
			if r.Quote == code {
				out[iso] = rate{code, r.Rate, r.Date}
			}
		}
	}
	b, err := json.Marshal(out)
	return &Result{Count: len(out), Blobs: map[string]Blob{"fx": {"application/json", b, env.Now().Unix()}}}, err
}
