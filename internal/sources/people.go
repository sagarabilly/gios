package sources

import (
	"bytes"
	"cmp"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"gios/internal/egress"
)

// This file is about people: who governs them, how they vote, how they live
// and what they have made that the world wants to keep.

// ---------------------------------------------------------------- elections

// Election is the latest one for a chamber of a parliament.
type Election struct {
	ISO3    string  `json:"iso3"`
	Chamber string  `json:"chamber"`
	Upper   bool    `json:"upper,omitempty"`
	Day     string  `json:"day"`
	Next    string  `json:"next,omitempty"` // when the next one is expected, as the IPU reckons it
	Seats   int     `json:"seats,omitempty"`
	Turnout float64 `json:"turnout,omitempty"`
	Women   float64 `json:"women,omitempty"` // percent of the seats
	Part    bool    `json:"part,omitempty"`  // only some of the seats were at stake
	Early   bool    `json:"early,omitempty"`
	By      []Bench `json:"by,omitempty"`
	More    int     `json:"more,omitempty"` // parties beyond those listed
	About   string  `json:"about,omitempty"`
}

// Bench is what one party won.
type Bench struct {
	Party string `json:"p"`
	Seats int    `json:"n"`
}

type ipuValue struct{ Value json.RawMessage }

func (v ipuValue) into(x any) bool {
	return len(v.Value) > 0 && string(v.Value) != "null" && json.Unmarshal(v.Value, x) == nil
}
func (v ipuValue) day() string {
	var s string
	if v.into(&s) && len(s) >= 10 {
		return s[:10]
	}
	return ""
}

// endings are short words with which the name of a party may truly end.
var endings = map[string]bool{"new": true, "one": true, "now": true, "all": true, "you": true, "yes": true, "can": true, "any": true, "our": true, "way": true, "sun": true}

var small = map[string]bool{"as": true, "of": true, "the": true, "and": true, "for": true, "de": true, "la": true, "du": true, "des": true, "del": true, "y": true, "et": true, "in": true, "do": true, "da": true, "e": true, "to": true, "a": true}

// partyName turns "jp-liberal_democratic_party_ldp" into words. The IPU keeps
// the proper names in another table that is far too large to ask for daily.
func partyName(s string) string {
	if len(s) > 3 && s[2] == '-' {
		s = s[3:]
	}
	s = strings.TrimSuffix(strings.Replace(s, "_pdi_p", "_pdip", 1), "_uni_o") // "UNIÃO", without the letter their addresses cannot hold
	w := strings.FieldsFunc(s, func(r rune) bool { return r == '_' || r == '-' || r == ' ' })
	if len(w) == 0 {
		return ""
	}
	// The last word is an abbreviation if it is made of the first letters.
	short, last := "", w[len(w)-1]
	if len(w) > 1 && len(last) > 1 && len(last) < 7 {
		big, all := "", ""
		for _, x := range w[:len(w)-1] {
			all += x[:1]
			if !small[x] {
				big += x[:1]
			}
		}
		if last == big || last == all || last == "pdip" || !strings.ContainsAny(last, "aeiouy") || len(last) == 3 && !endings[last] { // "liberal_party_pl" is short for the name in Portuguese
			short, w = strings.ToUpper(last), w[:len(w)-1]
		}
	}
	for i, x := range w {
		if i == 0 || !small[x] {
			r := []rune(x)
			w[i] = strings.ToUpper(string(r[:1])) + string(r[1:])
		}
	}
	name := strings.Join(w, " ")
	if short != "" {
		name += " (" + short + ")"
	}
	return name
}

var titled = regexp.MustCompile(`(?i)\s*(January|February|March|April|May|June|July|August|September|October|November|December)?\s*(19|20)\d\d\s*Elections?\s*$`)

// bracket holds what the IPU adds to a name, such as "[The]", and the numbers of its notes.
var bracket = regexp.MustCompile(`^\([^)]*\)\s*|\s*\((?:see )?notes? [\d, and]+\)|\[[^\]]*\]\s*`)

// ParseElections reads the newest election of every chamber.
func ParseElections(b []byte, env *Env) (*Result, error) {
	var d struct {
		Data []struct {
			ID         string
			Attributes map[string]ipuValue
		}
	}
	if err := readJSON(b, &d); err != nil {
		return nil, err
	}
	latest := map[string]*Election{}
	today := env.Now().UTC().Format(time.DateOnly)
	for _, x := range d.Data {
		a := x.Attributes
		var chamber string
		var date struct{ From string }
		if !a["chamber"].into(&chamber) || len(chamber) < 4 || !a["election_date"].into(&date) || len(date.From) < 10 {
			continue
		}
		c := env.Geo.ByISO2(chamber[:2])
		day := date.From[:10]
		if c == nil || day > today || latest[chamber] != nil && latest[chamber].Day >= day {
			continue
		}
		e := &Election{ISO3: c.ISO3, Day: day, Upper: strings.Contains(chamber, "-UC"), Next: a["expect_date_next_election"].day()}
		if e.Next <= day {
			e.Next = ""
		}
		var title struct{ En string }
		if a["election_title"].into(&title) {
			name := strings.TrimSpace(titled.ReplaceAllString(bracket.ReplaceAllString(title.En, ""), ""))
			for _, n := range []string{"United States of America", c.Name, c.Short} {
				name = strings.TrimSpace(strings.TrimPrefix(name, n))
			}
			e.Chamber = name
		}
		a["number_of_seats_at_stake"].into(&e.Seats)
		a["turnout"].into(&e.Turnout)
		a["per_women_after_election"].into(&e.Women)
		var scope, timing struct{ Term string }
		a["scope_of_elections"].into(&scope)
		a["election_timing"].into(&timing)
		e.Part, e.Early = strings.Contains(scope.Term, "partial"), strings.HasPrefix(timing.Term, "early")
		var by []struct {
			Party any
			Seats int `json:"total_number_of_seats"`
		}
		if a["seats_per_parties"].into(&by) {
			for _, p := range by {
				if s, ok := p.Party.(string); ok && p.Seats > 0 {
					e.By = append(e.By, Bench{partyName(s), p.Seats})
				}
			}
			slices.SortStableFunc(e.By, func(a, b Bench) int { return b.Seats - a.Seats })
			if len(e.By) > 12 {
				e.More, e.By = len(e.By)-12, e.By[:12]
			}
		}
		var about struct{ En string }
		if a["about_the_election"].into(&about) {
			first, _, _ := strings.Cut(strings.TrimSpace(about.En), "\n")
			e.About = clip(bracket.ReplaceAllString(first, ""), 420)
		}
		latest[chamber] = e
	}
	if len(latest) < 100 {
		return nil, fmt.Errorf("unexpected format: elections of only %d chambers", len(latest))
	}
	out := make([]*Election, 0, len(latest))
	for _, e := range latest {
		out = append(out, e)
	}
	slices.SortFunc(out, func(a, b *Election) int {
		return cmp.Or(cmp.Compare(b.Day, a.Day), cmp.Compare(a.ISO3, b.ISO3), cmp.Compare(a.Chamber, b.Chamber))
	})
	return jsonBlob("elections", out, env.Now().Unix(), len(out))
}

// clip ends a text at a sentence, or else at a word.
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	h := s[:n]
	for i := strings.LastIndex(h, ". "); i > n/2; i = strings.LastIndex(h[:i], ". ") {
		if w := h[strings.LastIndexByte(h[:i], ' ')+1 : i]; len(w) > 3 || w != "" && w[0] >= 'a' { // not after "Mr." or an initial
			return h[:i+1]
		}
	}
	if i := strings.LastIndexByte(h, ' '); i > 0 {
		h = h[:i]
	}
	return strings.ToValidUTF8(h, "") + "…"
}

// ---------------------------------------------------------------- how people live

// habit is one table of Our World in Data, which gathers and cleans what the
// UN, universities and surveys publish. The interface names the body behind each.
type habit struct {
	key, table, col string // col is part of the column's name, or empty for the first
}

var habits = []habit{
	{"hdi", "human-development-index", ""}, {"happy", "happiness-cantril-ladder", ""}, {"hours", "annual-working-hours-per-worker", ""},
	{"obesity", "obesity-prevalence-adults-who-gho", ""}, {"beer", "beer-consumption-per-person", ""}, {"spirits", "spirits-consumption-per-person", ""},
	{"calories", "daily-per-capita-caloric-supply", ""}, {"protein", "daily-per-capita-protein-supply", ""}, {"meat", "meat-supply-per-person", ""},
	{"fish", "fish-and-seafood-consumption-per-capita", ""}, {"vegetables", "vegetable-consumption-per-capita", ""}, {"fruit", "fruit-consumption-per-capita", ""},
	{"milk", "per-capita-milk-consumption", ""}, {"foodShare", "share-of-consumer-expenditure-spent-on-food", ""},
	{"trust", "self-reported-trust-attitudes", ""}, {"devout", "how-important-religion-is-in-your-life", "very_important"}, {"worship", "share-attending-religious-services", ""},
	{"school", "expected-years-of-schooling", ""}, {"tourists", "international-tourist-trips", ""}, {"libdem", "liberal-democracy-index", ""},
	{"corruption", "ti-corruption-perception-index", ""}, {"turnout", "voter-turnout-of-registered-voters", ""},
	{"christians", "religious-composition?religion=christians", ""}, {"muslims", "religious-composition?religion=muslims", ""}, {"hindus", "religious-composition?religion=hindus", ""},
	{"buddhists", "religious-composition?religion=buddhists", ""}, {"jews", "religious-composition?religion=jews", ""}, {"otherFaiths", "religious-composition?religion=other_religions", ""},
	{"noFaith", "religious-composition?religion=religiously_unaffiliated", ""},
	{"!regime", "political-regime", ""}, {"!faith", "most-common-religion", ""}, // these two are words, not numbers
}

// Said is one fact in words with the year it describes.
type Said struct {
	V    string `json:"v"`
	Year int    `json:"y"`
}

// Living is what the tables tell about one country.
type Living struct {
	Facts map[string]Fact `json:"facts"`
	Words map[string]Said `json:"words,omitempty"`
}

// grapher reads the newest row of every country from a table of Our World in
// Data. The world as a whole has the code OWID_WRL.
func grapher(b []byte, col string, now int, use func(code string, year int, v string)) error {
	r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))))
	r.FieldsPerRecord = -1
	rows, err := r.ReadAll()
	if err != nil || len(rows) < 2 || len(rows[0]) < 4 || !strings.EqualFold(rows[0][1], "code") {
		return errors.New("unexpected format")
	}
	at := 3
	if col != "" {
		if at = slices.IndexFunc(rows[0], func(h string) bool { return strings.Contains(h, col) }); at < 3 {
			return errors.New("unexpected format: a column is gone")
		}
	}
	type last struct {
		year int
		v    string
	}
	newest := map[string]last{}
	for _, x := range rows[1:] {
		if at >= len(x) || x[at] == "" || x[1] == "" {
			continue
		}
		y, err := strconv.Atoi(x[2])
		if err != nil || y > now || y < now-20 {
			continue
		}
		if l, ok := newest[x[1]]; !ok || y > l.year {
			newest[x[1]] = last{y, x[at]}
		}
	}
	if len(newest) < 20 {
		return fmt.Errorf("unexpected format: %d countries", len(newest))
	}
	for code, l := range newest {
		use(code, l.year, l.v)
	}
	return nil
}

func owidURL(table string) string {
	name, q, _ := strings.Cut(table, "?")
	if q != "" {
		q += "&"
	}
	return "https://ourworldindata.org/grapher/" + name + ".csv?" + q + "useColumnShortNames=true"
}

// tables fetches several tables side by side and tells how many failed.
func tables(ctx context.Context, env *Env, list []string, use func(i int, body []byte) error) (missed int, last error) {
	var mu sync.Mutex
	var wg sync.WaitGroup
	lanes := make(chan struct{}, 3)
	for i, t := range list {
		wg.Go(func() {
			lanes <- struct{}{}
			defer func() { <-lanes }()
			r, err := env.HTTP.Get(ctx, egress.Req{Fresh: true, Timeout: 40 * time.Second, URL: owidURL(t)})
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				err = use(i, r.Body)
			}
			if err != nil {
				missed, last = missed+1, fmt.Errorf("%s: %w", t, err)
			}
		})
	}
	wg.Wait()
	return missed, last
}

func fetchHabits(ctx context.Context, env *Env) (*Result, error) {
	all := map[string]*Living{}
	if old, _, _ := env.Store.GetKV("blob:habits"); old != nil { // a table that does not come keeps its last figures
		_, body, _ := strings.Cut(string(old), "\n")
		_ = json.Unmarshal([]byte(body), &all)
	}
	list := make([]string, len(habits))
	for i, h := range habits {
		list[i] = h.table
	}
	n := 0
	missed, last := tables(ctx, env, list, func(i int, body []byte) error {
		h := habits[i]
		return grapher(body, h.col, env.Now().UTC().Year(), func(code string, year int, v string) {
			switch code {
			case "OWID_WRL":
				code = "WLD"
			case "OWID_KOS":
				code = "XKX"
			}
			if code != "WLD" && env.Geo.ByISO3(code) == nil {
				return
			}
			c := all[code]
			if c == nil {
				c = &Living{Facts: map[string]Fact{}}
				all[code] = c
			}
			if k, ok := strings.CutPrefix(h.key, "!"); ok {
				if c.Words == nil {
					c.Words = map[string]Said{}
				}
				c.Words[k] = Said{v, year}
			} else if x, err := strconv.ParseFloat(v, 64); err == nil {
				c.Facts[h.key] = Fact{digits(x, 5), year}
			}
			n++
		})
	})
	if missed == len(habits) {
		return nil, last
	}
	res, err := jsonBlob("habits", all, env.Now().Unix(), n)
	if err == nil && missed > 0 {
		res.Retry = 2 * time.Hour
		res.Note = fmt.Sprintf("%d of %d tables did not come and will be asked for again (%v).", missed, len(habits), last)
	}
	return res, err
}

// ---------------------------------------------------------------- heritage

// Site is a place on the World Heritage List.
type Site struct {
	ID     int      `json:"id"`
	Name   string   `json:"name"`
	Lat    float64  `json:"lat"`
	Lon    float64  `json:"lon"`
	ISO3   []string `json:"iso3"`
	Kind   string   `json:"kind"` // c for culture, n for nature, m for both
	Year   int      `json:"year"`
	Danger bool     `json:"danger,omitempty"`
	About  string   `json:"about,omitempty"`
}

// Custom is an element of living culture on UNESCO's lists.
type Custom struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	ISO3  []string `json:"iso3"`
	Year  int      `json:"year"`
	List  string   `json:"list"` // RL representative, USL in need of safeguarding, GSP good practice
	About string   `json:"about,omitempty"`
}

// Heritage is everything UNESCO lists.
type Heritage struct {
	Sites   []Site   `json:"sites"`
	Customs []Custom `json:"customs"`
}

const unesco = "https://data.unesco.org/api/explore/v2.1/catalog/datasets/"

func isoList(env *Env, l []string) []string {
	out := []string{}
	for _, s := range l {
		if c := env.Geo.ByISO2(strings.Trim(s, `" `)); c != nil && !slices.Contains(out, c.ISO3) {
			out = append(out, c.ISO3)
		}
	}
	return out
}

func parseSites(b []byte, env *Env) ([]Site, error) {
	var d []struct {
		No     any    `json:"id_no"`
		Name   string `json:"name_en"`
		About  string `json:"short_description_en"`
		Year   any    `json:"date_inscribed"`
		Danger any
		Kind   string                      `json:"category"`
		ISO    []string                    `json:"iso_codes"`
		Point  *struct{ Lat, Lon float64 } `json:"geo_point_2d"`
	}
	if err := readJSON(b, &d); err != nil {
		return nil, err
	}
	var out []Site
	for _, x := range d {
		if x.Name == "" || x.Point == nil {
			continue
		}
		out = append(out, Site{
			ID: int(numOr(fmt.Sprint(x.No), 0)), Name: plain(x.Name, 200), Lat: digits(x.Point.Lat, 6), Lon: digits(x.Point.Lon, 6), ISO3: isoList(env, x.ISO), Year: int(numOr(fmt.Sprint(x.Year), 0)),
			Danger: strings.EqualFold(fmt.Sprint(x.Danger), "true"), Kind: map[string]string{"Cultural": "c", "Natural": "n", "Mixed": "m"}[x.Kind], About: clip(plain(x.About, 9000), 260),
		})
	}
	if len(out) < 1000 {
		return nil, fmt.Errorf("unexpected format: %d heritage sites", len(out))
	}
	slices.SortFunc(out, func(a, b Site) int { return cmp.Or(b.Year-a.Year, cmp.Compare(a.Name, b.Name)) })
	return out, nil
}

func parseCustoms(b []byte, env *Env) ([]Custom, error) {
	var d []struct {
		Ref   any      `json:"ich_public_ref"`
		Name  string   `json:"title_en"`
		About string   `json:"description_en"`
		Year  any      `json:"inscription_year"`
		List  string   `json:"type_acronym"`
		ISO   []string `json:"countries"`
	}
	if err := readJSON(b, &d); err != nil {
		return nil, err
	}
	var out []Custom
	for _, x := range d {
		if x.Name != "" {
			out = append(out, Custom{ID: fmt.Sprint(x.Ref), Name: plain(x.Name, 200), ISO3: isoList(env, x.ISO), Year: int(numOr(fmt.Sprint(x.Year), 0)), List: x.List, About: clip(plain(x.About, 9000), 260)})
		}
	}
	if len(out) < 500 {
		return nil, fmt.Errorf("unexpected format: %d customs", len(out))
	}
	slices.SortFunc(out, func(a, b Custom) int { return cmp.Or(b.Year-a.Year, cmp.Compare(a.Name, b.Name)) })
	return out, nil
}

func fetchHeritage(ctx context.Context, env *Env) (*Result, error) {
	get := func(set string) ([]byte, error) {
		r, err := env.HTTP.Get(ctx, egress.Req{Fresh: true, Timeout: 2 * time.Minute, URL: unesco + set + "/exports/json"})
		if err != nil {
			return nil, err
		}
		return r.Body, nil
	}
	var h Heritage
	b, err := get("whc001")
	if err != nil {
		return nil, err
	}
	if h.Sites, err = parseSites(b, env); err != nil {
		return nil, err
	}
	if b, err = get("ich001"); err != nil {
		return nil, err
	}
	if h.Customs, err = parseCustoms(b, env); err != nil {
		return nil, err
	}
	return jsonBlob("heritage", h, env.Now().Unix(), len(h.Sites)+len(h.Customs))
}

func peopleFeeds() []Source {
	return []Source{
		{ID: "leaders", Name: "Heads of state and government", Org: "Wikipedia and Wikidata", Class: "open", Home: "https://en.wikipedia.org/wiki/List_of_current_heads_of_state_and_government", Terms: "CC BY-SA 4.0; CC0", Every: 12 * time.Hour, Fetch: fetchLeaders},
		{ID: "elections", Name: "Elections to parliaments", Org: "Inter-Parliamentary Union", Class: "official", Home: "https://data.ipu.org/", Terms: "CC BY-NC-SA 4.0", Every: 24 * time.Hour,
			Fetch: simple("https://api.data.ipu.org/v1/elections?page%5Bsize%5D=420&sort=-election_date", ParseElections)},
		{ID: "habits", Name: "How people live, eat, work and believe", Org: "Our World in Data", Class: "academic", Home: "https://ourworldindata.org/", Terms: "CC BY 4.0", Every: 7 * days, Fetch: fetchHabits},
		{ID: "heritage", Name: "World Heritage and living traditions", Org: "UNESCO", Class: "official", Home: "https://data.unesco.org/", Terms: "CC BY-SA 4.0", Every: 14 * days, Fetch: fetchHeritage},
	}
}
