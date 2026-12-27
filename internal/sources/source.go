// Package sources turns public feeds into GIOS events and measurements. Each
// parser is a pure function from bytes to events, so it can be tested against
// a saved sample without touching the network.
package sources

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode"

	"gios/internal/egress"
	"gios/internal/geo"
	"gios/internal/model"
	"gios/internal/store"
)

// Env is everything a source may use. There is deliberately no way to reach
// the network except through the allowlisted client.
type Env struct {
	HTTP  *egress.Client
	Geo   *geo.DB
	Store *store.Store
	Now   func() time.Time
	NASA  string // api.nasa.gov key; DEMO_KEY works at GIOS's pace
}

// Blob is a prepared binary or JSON payload served to the interface as is.
type Blob struct {
	Type  string
	Data  []byte
	At    int64 // time the data describes
	Brief bool  // replaced every few seconds or minutes, so not every version is worth writing to disk
	Turn  int64 // the order of making, for data sets that several feeds fill
}

// made counts the versions of data sets. Two feeds that fill the same one may
// be ready at the same moment, and then the version made first can arrive last.
// It must not replace the newer one, which holds what both of them said.
var made atomic.Int64

// Result is what one fetch produced.
type Result struct {
	Events  []*model.Event
	Samples []model.Sample
	Blobs   map[string]Blob
	Count   int    // items the source delivered
	Same    bool   // the source says nothing has changed
	Note    string // something the reader should know about this data
	Grid    *Grid
	Ticks   []Tick        // prices that have just moved
	Retry   time.Duration // part of it was missing: ask again this soon
}

// Source is one scheduled feed.
type Source struct {
	ID     string
	Name   string
	Org    string
	Class  string // official, academic, open or media
	Home   string
	Terms  string
	Every  time.Duration
	Demand bool  // only runs while someone has the interface open
	Once   bool  // history backfill: runs once, and again if a gap opens
	Rev    int64 // raised when a new release wants more from a slow feed: it then runs at once

	// What the correlation engine may rely on.
	Feeds    []string      // event id prefixes this source keeps complete
	Look     time.Duration // how far back one fetch reaches without holes
	Snapshot bool          // the full list of what is in force: absence means ended
	Then     string        // source to rerun after this one succeeds
	Fetch    func(ctx context.Context, env *Env) (*Result, error)

	// Stream, in place of Fetch, holds a connection open and hands over what
	// comes. It returns when the context ends.
	Stream func(ctx context.Context, env *Env, deliver func(*Result), status func(up bool, note string))
	Key    string // the free key it cannot do without, one of Keys
	Own    bool   // its data is kept inside the program, so its success says nothing about the internet
}

// Keys are the services that give away a key to whoever asks. GIOS works
// without any of them; each one adds something.
var Keys = map[string]struct{ Feed, Home string }{
	"aisstream": {"ships-world", "https://aisstream.io/"},
}

var keyShape = regexp.MustCompile(`^[A-Za-z0-9_-]{16,100}$`)

// Key is what the owner of this computer has entered for a service. It lives
// in the local database and goes to that service alone.
func (env *Env) Key(name string) string {
	if env.Store == nil {
		return ""
	}
	b, _, _ := env.Store.GetKV("key:" + name)
	return string(b)
}

// SetKey keeps a key, or forgets it when it is empty.
func (env *Env) SetKey(name, value string) error {
	value = strings.TrimSpace(value)
	if _, ok := Keys[name]; !ok {
		return errors.New("GIOS has no use for this key")
	}
	if value != "" && !keyShape.MatchString(value) {
		return errors.New("this does not look like a key: it should be 16 to 100 letters and digits without spaces")
	}
	return env.Store.SetKV("key:"+name, env.Now().Unix(), []byte(value))
}

const watchKey = "watch"

// SetWatch changes which countries are watched besides the first twelve, and
// remembers it.
func (env *Env) SetWatch(more []string) error {
	if err := env.Geo.Watch(more); err != nil {
		return err
	}
	b, err := json.Marshal(env.Geo.Added())
	if err != nil {
		return err
	}
	return env.Store.SetKV(watchKey, env.Now().Unix(), b)
}

// Recall puts back the countries that were added before the last stop.
func (env *Env) Recall() error {
	b, _, err := env.Store.GetKV(watchKey)
	if err != nil || b == nil {
		return err
	}
	var more []string
	if err := json.Unmarshal(b, &more); err != nil {
		return err
	}
	return env.Geo.Watch(more)
}

func (env *Env) get(ctx context.Context, url string) (*egress.Resp, error) {
	return env.HTTP.Get(ctx, egress.Req{URL: url})
}

// fetchJSON decodes a JSON endpoint; the boolean is false when unchanged.
func fetchJSON(ctx context.Context, env *Env, url string, v any) (bool, error) {
	r, err := env.get(ctx, url)
	if err != nil {
		return false, err
	}
	if r.NotModified {
		return false, nil
	}
	if err := readJSON(r.Body, v); err != nil {
		return false, err
	}
	return true, nil
}

// readJSON forgives empty bytes after the end. NOAA's space weather files have
// them for a moment when a shorter version replaces a longer one.
func readJSON(b []byte, v any) error {
	if err := json.Unmarshal(bytes.TrimRight(b, "\x00"), v); err != nil {
		return fmt.Errorf("unexpected format: %w", err)
	}
	return nil
}

// simple builds the common case: one URL, one pure parser.
func simple(url string, parse func([]byte, *Env) (*Result, error)) func(context.Context, *Env) (*Result, error) {
	return func(ctx context.Context, env *Env) (*Result, error) {
		r, err := env.get(ctx, url)
		if err != nil {
			return nil, err
		}
		if r.NotModified {
			return &Result{Same: true}, nil
		}
		return parse(r.Body, env)
	}
}

func eventsResult(ev []*model.Event) *Result { return &Result{Events: ev, Count: len(ev)} }

var stamps = []string{
	time.RFC3339Nano, "2006-01-02T15:04:05Z", "2006-01-02T15:04Z", "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02T15:04", "2006-01-02 15:04", "2006-01-02",
	time.RFC1123Z, time.RFC1123, "Mon, 2 Jan 2006 15:04:05 -0700", "Mon, 2 Jan 2006 15:04:05 MST", "Mon, 02 Jan 2006 15:04 MST", "2 Jan 2006 15:04:05 -0700", "Mon, 2 Jan 06 15:04:05 -0700",
}

// zones spells out the abbreviations that Go accepts but does not know: it
// would read 3 PM PDT as 3 PM UTC.
var zones = strings.NewReplacer(" EST", " -0500", " EDT", " -0400", " CST", " -0600", " CDT", " -0500", " MST", " -0700", " MDT", " -0600", " PST", " -0800", " PDT", " -0700", " CET", " +0100", " CEST", " +0200", " JST", " +0900", " WIB", " +0700", " HKT", " +0800")

// unix parses the many timestamp dialects feeds use; zero means unreadable.
// Times without a zone are UTC, which every source here documents.
func unix(s string) int64 {
	s = zones.Replace(strings.TrimSpace(s))
	for _, f := range stamps {
		if t, err := time.Parse(f, s); err == nil {
			return t.Unix()
		}
	}
	return 0
}

func num(s string) float64 {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return math.NaN()
	}
	return f
}

// numOr parses a number, falling back when the field is blank or malformed.
func numOr(s string, def float64) float64 {
	if f := num(s); !math.IsNaN(f) {
		return f
	}
	return def
}

func round(v float64, places int) float64 {
	p := math.Pow(10, float64(places))
	return math.Round(v*p) / p
}

func hash(s string) string {
	h := sha1.Sum([]byte(s))
	return hex.EncodeToString(h[:6])
}

var (
	tagRe   = regexp.MustCompile(`(?s)<[^>]*>`)
	spaceRe = regexp.MustCompile(`\s+`)
)

// plain strips markup and collapses whitespace, keeping at most n runes.
func plain(s string, n int) string {
	s = html.UnescapeString(html.UnescapeString(s))
	s = strings.Join(strings.Fields(strings.Map(Visible, tagRe.ReplaceAllString(s, " "))), " ")
	if r := []rune(s); len(r) > n {
		return strings.TrimSpace(string(r[:n])) + "…"
	}
	return s
}

// Visible drops what a reader cannot see: control characters, zero-width marks,
// soft hyphens, and direction overrides, which can make a text read differently
// from what it is.
func Visible(r rune) rune {
	switch {
	case r == '\u00ad', r == '\u200b', r == '\u2060', r == '\ufeff', r >= '\u202a' && r <= '\u202e', r >= '\u2066' && r <= '\u2069':
		return -1
	case unicode.IsControl(r) && !unicode.IsSpace(r):
		return -1
	}
	return r
}

// upTo shortens a text of several sentences to those that fit whole.
func upTo(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	for i := n; i > n/3 && i > 1; i-- {
		if r[i] == ' ' && strings.ContainsRune(".!?", r[i-1]) && unicode.IsLower(r[i-2]) {
			return string(r[:i])
		}
	}
	return strings.TrimSpace(string(r[:n])) + "…"
}

func sentence(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return s
	}
	r := []rune(s)
	return strings.ToUpper(string(r[0])) + string(r[1:])
}

// Small words inside hyphenated names: Rostov-on-Don, Port-au-Prince.
var joining = map[string]bool{"on": true, "upon": true, "na": true, "de": true, "du": true, "la": true, "le": true, "les": true, "en": true, "au": true, "aux": true, "sur": true, "di": true, "am": true, "der": true, "the": true, "of": true}

// titleCase capitalises each word of an all-caps agency place name.
func titleCase(s string) string {
	words := strings.Fields(strings.ToLower(s))
	for i, w := range words {
		if i > 0 && (w == "of" || w == "the" || w == "and" || w == "near") {
			continue
		}
		parts := strings.Split(w, "-")
		for j, p := range parts {
			if r := []rune(p); len(r) > 0 && (j == 0 || !joining[p]) {
				parts[j] = strings.ToUpper(string(r[0])) + string(r[1:])
			}
		}
		words[i] = strings.Join(parts, "-")
	}
	return strings.Join(words, " ")
}

// safeURL keeps only web links, so a hostile feed cannot plant a script URL.
func safeURL(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "http://") {
		return s
	}
	return ""
}

// locate fills in the country of an event from its coordinates.
func locate(env *Env, e *model.Event, offshoreKm float64) *model.Event {
	if e.Geo && e.ISO3 == "" {
		if c, _ := env.Geo.Near(e.Lat, e.Lon, offshoreKm); c != nil {
			e.ISO3 = c.ISO3
		}
	}
	return e
}

func validPoint(lat, lon float64) bool {
	return !math.IsNaN(lat) && !math.IsNaN(lon) && math.Abs(lat) <= 90 && math.Abs(lon) <= 180 && !(lat == 0 && lon == 0)
}

// words is everything written inside an element, also inside a link or other
// element within it, where The Daily Star has its titles.
type words string

func (w *words) UnmarshalXML(d *xml.Decoder, _ xml.StartElement) error {
	var b strings.Builder
	for depth := 1; depth > 0; {
		t, err := d.Token()
		if err != nil {
			return err
		}
		switch t := t.(type) {
		case xml.StartElement:
			depth++
		case xml.EndElement:
			depth--
		case xml.CharData:
			b.Write(t)
		}
	}
	*w = words(b.String())
	return nil
}

// feedItem is the overlap of RSS 2.0, RSS 1.0 (RDF) and Atom entries.
type feedItem struct {
	Title words  `xml:"title"`
	Link  string `xml:"link"`
	Links []struct {
		Href string `xml:"href,attr"`
		Rel  string `xml:"rel,attr"`
	} `xml:"http://www.w3.org/2005/Atom link"`
	GUID    string   `xml:"guid"`
	Cats    []string `xml:"category"`
	Desc    string   `xml:"description"`
	Summary struct {
		Body string `xml:",innerxml"`
	} `xml:"summary"`
	PubDate string `xml:"pubDate"`
	Date    string `xml:"http://purl.org/dc/elements/1.1/ date"`
	Updated string `xml:"updated"`
	Point   string `xml:"http://www.georss.org/georss point"`
	Lat     string `xml:"http://www.w3.org/2003/01/geo/wgs84_pos# lat"`
	Long    string `xml:"http://www.w3.org/2003/01/geo/wgs84_pos# long"`
}

func (f feedItem) when() int64 {
	for _, s := range []string{f.PubDate, f.Date, f.Updated} {
		if t := unix(s); t > 0 {
			return t
		}
	}
	return 0
}

// Newspapers label what others pay for, by its section or in its address.
var paid = regexp.MustCompile(`(?i)^(promoted|sponsored|advertorials?|paid|partner)( (stor(y|ies)|posts?|contents?))?$|/(promoted|sponsored|advertorials?|paid-?posts?|partner-?content)/`)

func (f feedItem) paid() bool {
	return slices.ContainsFunc(append(f.Cats, f.Link), func(s string) bool { return paid.MatchString(strings.TrimSpace(s)) })
}

// parseFeed reads the items of any RSS or Atom document.
func parseFeed(b []byte) ([]feedItem, error) {
	d := xml.NewDecoder(strings.NewReader(string(b)))
	d.Strict = false
	d.Entity = xml.HTMLEntity
	d.CharsetReader = latin1
	var items []feedItem
	for {
		t, err := d.Token()
		if err != nil {
			if len(items) == 0 && !strings.Contains(err.Error(), "EOF") {
				return nil, fmt.Errorf("unexpected format: %w", err)
			}
			return items, nil
		}
		if s, ok := t.(xml.StartElement); ok && (s.Name.Local == "item" || s.Name.Local == "entry") {
			var it feedItem
			if err := d.DecodeElement(&it, &s); err == nil {
				items = append(items, it)
			}
		}
	}
}
