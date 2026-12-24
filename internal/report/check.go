package report

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"gios/internal/correlate"
	"gios/internal/geo"
)

// The local model may rearrange the facts. It may not add to them. Every word
// it writes has to come from the facts a sentence cites or from the short
// list of plain words below, every figure has to stay with the thing it
// measures, and no sentence may claim a cause. What fails is not published:
// the fact's own wording appears instead.

// Line is one published sentence and the facts behind it.
type Line struct {
	Text  string   `json:"text"`
	Cites []string `json:"cites"`
	AI    bool     `json:"ai,omitempty"`
}

var citeRe = regexp.MustCompile(`\[((?:[A-Z]\d+)(?:\s*,\s*[A-Z]\d+)*)\]`)

// plain words link facts together without claiming anything.
var plain = set(`a an the and or of in on at to for from by with as that which while where when whose who its it they their them
these those this there here both each all another other others such also well along together respectively per via is are was were be been being
has have had having do does did but during within since until through across among between include includes included including
weather space conditions now current currently today day days hour hours week weeks month months time times utc period past last date dates
report reports reported reporting recorded registered measured observed detected listed noted stated shown shows show saw seen brought found
indicate indicates indicating according occur occurs occurred occurring remain remains remained remaining stand stands stood exist exists
total number count level levels value values reading readings figure figures unit units located additional addition additionally meanwhile separately same
country countries city cities region regions area areas place places location locations event events activity service services
against compared versus world worldwide globally global us u s t`)

// licence lists words the model may use when a fact says the same thing in
// another word.
var licence = map[string][]string{
	"active": {"force"}, "effect": {"force"}, "issued": {"force", "notice", "bulletin"}, "issue": {"notice"}, "warned": {"warning"}, "storm": {"cyclone", "typhoon", "hurricane"},
	"approach": {"pass"}, "approaches": {"pass"}, "expected": {"forecast"}, "expects": {"forecast"}, "predicts": {"forecast"}, "predicted": {"forecast"}, "maximum": {"peak"},
	"media": {"outlet", "newsroom"}, "news": {"outlet", "newsroom"}, "mentioned": {"named"}, "names": {"notice"}, "concerns": {"notice"}, "covers": {"notice"}, "covered": {"named"}, "inaccurate": {"wrong"}, "incorrect": {"wrong"}, "uncertain": {"wrong"},
	"might": {"may"}, "could": {"may"}, "started": {"began"}, "starting": {"began"}, "beginning": {"began"}, "continues": {"ongoing"}, "continuing": {"ongoing"}, "deep": {"depth"}, "classified": {"rated"}, "threat": {"danger"},
	"intensity": {"intense"}, "reached": {"radiated", "peaked"}, "produced": {"radiated"}, "exceed": {"above"}, "exceeds": {"above"}, "exceeded": {"above"}, "exceeding": {"above"}, "below": {"colder"}, "above": {"warmer"}, "reaching": {"radiated", "peaked"}, "will": {"next"}, "intensities": {"intense"}, "extremely": {"exceptionally"}, "strongest": {"largest"}, "states": {"united"}, "ended": {"lasted"},
}

// Words that only suit an earthquake: a storm that "struck" somewhere has
// made landfall, which no fact here states.
var seismic = set(`struck hit shook near off`)

// Comparisons have to keep a neighbouring word from the fact as well.
var guarded = set(`more less above below over under exceed exceeds exceeded exceeding`)

var denials = set(`no not never none cannot without neither nor`)

var same = map[string]string{
	"quake": "earthquake", "quakes": "earthquake", "wildfire": "fire", "wildfires": "fire", "outage": "disruption", "outages": "disruption", "velocity": "speed", "center": "centre", "centers": "centre",
	"color": "colour", "colors": "colour", "yearly": "year", "annual": "year", "emitted": "radiated", "emitting": "radiated", "emits": "radiated", "underway": "ongoing",
	"north": "n", "south": "s", "east": "e", "west": "w", "northeast": "ne", "northwest": "nw", "southeast": "se", "southwest": "sw",
	"currently": "now", "january": "jan", "february": "feb", "march": "mar", "april": "apr", "june": "jun", "july": "jul", "august": "aug", "september": "sep", "october": "oct", "november": "nov", "december": "dec",
}

// Different ways of writing the same thing, evened out before comparing.
var even = []struct {
	re *regexp.Regexp
	to string
}{
	{regexp.MustCompile(`(?i)\b(?:over|during|throughout|within|in) the (?:past|last)\b`), "in the past"},
	{regexp.MustCompile(`(?i)\b(?:over|above|exceeding|in excess of|greater than)\s+(\d)`), "more than $1"},
	{regexp.MustCompile(`(?i)(\d)\s+or\s+(?:above|higher|greater|stronger|over)\b`), "$1 or more"},
	{regexp.MustCompile(`(?i)\bper ?cent\b`), "%"},
	{regexp.MustCompile(`(?i)\bkilomet(?:re|er)s?\b`), "km"},
	{regexp.MustCompile(`(?i)\bkm per second\b`), "km/s"},
	{regexp.MustCompile(`(?i)\bunder ?way\b`), "ongoing"},
	{regexp.MustCompile(`(?i)\b(north|south)[- ](east|west)\b`), "$1$2"},
	{regexp.MustCompile(`(?i)\bU\.S\.`), "US"},
}

func set(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

// token is a word or a number, with the clause it stands in.
type token struct {
	word   string // folded, one spelling per meaning
	raw    string
	num    string // set for figures, whether in digits or in words
	unit   string // the word or sign directly after a figure
	clause int
}

func (t token) content() bool { return t.num == "" && !plain[t.word] }

var tokenRe = regexp.MustCompile(`\d+(?:[.,:]\d+)*|\p{L}+(?:['’]\p{L}+)*|[.,;:)]`)

func tokens(s string) []token {
	for _, e := range even {
		s = e.re.ReplaceAllString(s, e.to)
	}
	at := tokenRe.FindAllStringIndex(s, -1)
	var out []token
	clause := 0
	for i := 0; i < len(at); {
		raw := s[at[i][0]:at[i][1]]
		end, used := at[i][1], 1
		t := token{raw: raw, clause: clause}
		if strings.ContainsAny(raw[:1], ".,;:)") {
			clause++
			i++
			continue
		} else if raw[0] >= '0' && raw[0] <= '9' {
			t.num = plainNumber(raw)
		} else {
			t.word = geo.Fold(raw)
			if w, ok := same[t.word]; ok {
				t.word = w
			}
			if t.word == "and" || t.word == "while" || t.word == "but" {
				clause++
				t.clause = clause
			}
			var words []string
			for j := i; j < len(at) && j < i+8 && (j == i || strings.Trim(s[at[j-1][1]:at[j][0]], " -") == ""); j++ {
				words = append(words, strings.ToLower(s[at[j][0]:at[j][1]]))
			}
			if v, n := numberWords(words); n > 0 {
				t.num, t.word = strconv.Itoa(v), ""
				used, end = n, at[i+n-1][1]
			}
		}
		if t.num != "" {
			switch rest := s[end:]; {
			case strings.HasPrefix(rest, "°"): // 14.9°S is not 14.9°W
				t.unit = strings.ToLower(rest[:min(3, len(rest))])
			case strings.HasPrefix(rest, "%"), strings.HasPrefix(rest, " %"):
				t.unit = "%"
			case len(rest) > 1 && (rest[0] == ' ' || rest[0] == '-'):
				if r, _ := utf8.DecodeRuneInString(rest[1:]); unicode.IsLetter(r) && i+used < len(at) {
					t.unit = stem(geo.Fold(s[at[i+used][0]:at[i+used][1]]))
				}
			}
		}
		out = append(out, t)
		i += used
	}
	return out
}

var small = map[string]int{"zero": 0, "single": 1, "one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7, "eight": 8, "nine": 9, "ten": 10, "eleven": 11, "twelve": 12, "thirteen": 13,
	"fourteen": 14, "fifteen": 15, "sixteen": 16, "seventeen": 17, "eighteen": 18, "nineteen": 19, "twenty": 20, "thirty": 30, "forty": 40, "fifty": 50, "sixty": 60, "seventy": 70, "eighty": 80, "ninety": 90}

// numberWords reads a number written out, such as "one hundred and forty-two",
// from the start of a list of words. It returns how many words it used.
func numberWords(w []string) (value, used int) {
	total, part := 0, 0
	for i := 0; i < len(w); i++ {
		v, ok := small[w[i]]
		switch {
		case ok && (i == 0 || part%100 == 0 && part+total > 0 || part%100 >= 20 && part%10 == 0 && v > 0 && v < 10):
			part += v
		case w[i] == "hundred" && part > 0 && part < 100:
			part *= 100
		case w[i] == "thousand" && part > 0:
			total, part = total+part*1000, 0
		case w[i] == "million" && part > 0:
			total, part = total+part*1000000, 0
		case w[i] == "and" && i > 0 && (w[i-1] == "hundred" || w[i-1] == "thousand") && i+1 < len(w) && small[w[i+1]] > 0:
			continue
		default:
			return total + part, i
		}
	}
	return total + part, len(w)
}

func plainNumber(n string) string {
	n = strings.ReplaceAll(strings.TrimRight(n, ".,:"), ",", "")
	if strings.Contains(n, ".") && !strings.Contains(n, ":") {
		n = strings.TrimRight(strings.TrimRight(n, "0"), ".")
	}
	return n
}

func stem(w string) string {
	for _, s := range []string{"ing", "ies", "ied", "ed", "es", "s", "e"} {
		if len(w)-len(s) >= 3 && strings.HasSuffix(w, s) {
			w = w[:len(w)-len(s)]
			break
		}
	}
	if n := len(w); n > 3 && w[n-1] == w[n-2] && !strings.ContainsAny(w[n-1:], "aeiou") {
		w = w[:n-1]
	}
	return w
}

// akin tells whether two words are forms of one: listed and lists, volcano
// and volcanic.
func akin(a, b string) bool {
	if a == b || stem(a) == stem(b) {
		return true
	}
	n := 0
	for n < len(a) && n < len(b) && a[n] == b[n] {
		n++
	}
	return n >= 4 && 4*n >= 3*max(len(a), len(b))
}

func has(l []token, w string) bool {
	return slices.ContainsFunc(l, func(t token) bool { return t.num == "" && akin(t.word, w) })
}

// verify checks one machine-written sentence against the facts it cites.
func verify(s string, facts map[string]Fact) (Line, error) {
	line := Line{AI: true}
	var cited []Fact
	var basis strings.Builder
	for _, m := range citeRe.FindAllStringSubmatch(s, -1) {
		for _, id := range strings.Split(m[1], ",") {
			id = strings.TrimSpace(id)
			f, ok := facts[id]
			if !ok {
				return line, fmt.Errorf("cites %s, which does not exist", id)
			}
			if !slices.Contains(line.Cites, id) {
				line.Cites = append(line.Cites, id)
				cited = append(cited, f)
				basis.WriteString(f.Text + "\n")
			}
		}
	}
	text := strings.TrimSpace(strings.Join(strings.Fields(citeRe.ReplaceAllString(s, " ")), " "))
	line.Text = strings.NewReplacer(" .", ".", " ,", ",", "**", "").Replace(text)
	if len(cited) == 0 {
		return line, fmt.Errorf("has no citation")
	}
	if len(line.Text) < 12 || len(line.Text) > 420 {
		return line, fmt.Errorf("is not a usable sentence")
	}
	if err := correlate.CheckAgainst(line.Text, basis.String()); err != nil {
		return line, err
	}
	said := tokens(line.Text)
	from := make([][]token, len(cited))
	var every []token
	quakes := true
	for i, f := range cited {
		from[i] = tokens(f.Text)
		every = append(every, from[i]...)
		quakes = quakes && f.Topic == "seismic" && has(from[i], "earthquake")
	}
	for _, check := range []func([]token, []token) error{figures, func(a, b []token) error { return words(a, b, quakes) }, comparisons} {
		if err := check(said, every); err != nil {
			return line, err
		}
	}
	if err := contexts(said, from); err != nil {
		return line, err
	}
	if err := negations(said, cited); err != nil {
		return line, err
	}
	return line, mixing(said, from, line.Cites)
}

// figures allows only numbers the facts contain, attached to the same unit.
func figures(said, facts []token) error {
	for _, t := range said {
		if t.num == "" {
			continue
		}
		known, fits, taken := false, false, false
		for _, f := range facts {
			if f.num == t.num {
				known = true
				fits = fits || f.unit == t.unit
			} else if f.num != "" && f.unit != "" && f.unit == t.unit {
				taken = true
			}
		}
		if !known {
			return fmt.Errorf("says %s, which the cited facts do not", t.raw)
		}
		if taken && !fits {
			return fmt.Errorf("attaches %s to something else than the facts do", t.raw)
		}
	}
	return nil
}

// words allows only the facts' own words and plain ones.
func words(said, facts []token, quakes bool) error {
	for i, t := range said {
		if t.num != "" || plain[t.word] || quakes && seismic[t.word] || has(facts, t.word) {
			continue
		}
		if slices.ContainsFunc(licence[t.word], func(w string) bool { return has(facts, w) }) {
			continue
		}
		if r, _ := utf8.DecodeRuneInString(t.raw); i > 0 && unicode.IsUpper(r) {
			return fmt.Errorf("names %s, which the cited facts do not", t.raw)
		}
		return fmt.Errorf("says %q, which the cited facts do not", t.raw)
	}
	return nil
}

func comparisons(said, facts []token) error {
	next := func(l []token, i int) string {
		if i < 0 || i >= len(l) {
			return ""
		}
		return l[i].num + stem(l[i].word)
	}
	for i, t := range said {
		if !guarded[t.word] {
			continue
		}
		ok := false
		for j, f := range facts {
			if (f.word == t.word || slices.Contains(licence[t.word], f.word)) && (next(facts, j+1) == next(said, i+1) || next(facts, j-1) == next(said, i-1)) {
				ok = true
			}
		}
		if !ok {
			return fmt.Errorf("compares with %q in a way the cited facts do not", t.raw)
		}
	}
	return nil
}

// contexts keeps each figure with the words that describe it. In "peaked at
// 685 and is now 631", nothing may say that 631 was the peak.
func contexts(said []token, from [][]token) error {
	for i, t := range said {
		if t.num == "" {
			continue
		}
		seen, fits, wrong := false, false, ""
		for _, f := range from {
			if !slices.ContainsFunc(f, func(x token) bool { return x.num == t.num }) {
				continue
			}
			seen = true
			if w := clash(said, i, f); w == "" {
				fits = true
			} else {
				wrong = w
			}
		}
		if seen && !fits {
			return fmt.Errorf("puts %s with %q, where the facts have another figure", t.raw, wrong)
		}
	}
	return nil
}

// clash returns a word next to a figure that, in the fact, describes another
// figure. A figure with a unit of its own, such as a time, cannot be confused.
func clash(said []token, i int, fact []token) string {
	t := said[i]
	units := map[string]map[string]bool{}
	for _, x := range fact {
		if x.num != "" {
			if units[x.unit] == nil {
				units[x.unit] = map[string]bool{}
			}
			units[x.unit][x.num] = true
		}
	}
	if t.unit != "" && units[t.unit][t.num] && len(units[t.unit]) == 1 {
		return ""
	}
	telling := func(x token) bool { return x.content() && units[stem(x.word)] == nil || x.word == "now" }
	for _, step := range []int{-1, 1} {
		for j := i + step; j >= 0 && j < len(said) && j >= i-3 && j <= i+2 && said[j].num == "" && said[j].clause == t.clause; j += step {
			if !telling(said[j]) {
				continue
			}
			here, elsewhere := false, false
			for k, x := range fact {
				if x.num != "" || !akin(x.word, said[j].word) {
					continue
				}
				for m, y := range fact {
					if m != k && y.num != "" && y.clause == x.clause {
						here = here || y.num == t.num
						elsewhere = elsewhere || y.num != t.num
					}
				}
			}
			if elsewhere && !here {
				return said[j].raw
			}
		}
	}
	return ""
}

// negations refuses a denial the facts do not make, and the loss of one they
// do.
func negations(said []token, cited []Fact) error {
	denies := func(l []token) bool { return slices.ContainsFunc(l, func(t token) bool { return denials[t.word] }) }
	any := false
	for _, f := range cited {
		for _, s := range split(f.Text) {
			l := tokens(s)
			if !denies(l) {
				continue
			}
			any = true
			all, kept := 0, 0
			for _, t := range l {
				if t.content() && !denials[t.word] {
					all++
					if has(said, t.word) {
						kept++
					}
				}
			}
			if !denies(said) && all > 0 && 10*kept >= 6*all {
				return fmt.Errorf("leaves out a denial")
			}
		}
	}
	if denies(said) && !any {
		return fmt.Errorf("denies something the cited facts do not")
	}
	return nil
}

// mixing refuses a sentence that crosses two facts, such as one city's name
// with another city's figure. Words found in one cited fact only must come
// fact by fact, or run in exact parallel: "A and B recorded 1 and 2".
func mixing(said []token, from [][]token, ids []string) error {
	if len(from) < 2 {
		return nil
	}
	var order []int
	for _, t := range said {
		if t.num == "" && !t.content() {
			continue
		}
		owner := -1
		for i, l := range from {
			if slices.ContainsFunc(l, func(f token) bool { return f.num == t.num && (t.num != "" || akin(f.word, t.word)) }) {
				if owner >= 0 {
					owner = -2
					break
				}
				owner = i
			}
		}
		if owner >= 0 && (len(order) == 0 || order[len(order)-1] != owner) {
			order = append(order, owner)
		}
	}
	first := order
	for i := range order {
		if slices.Contains(order[:i], order[i]) {
			first = order[:i]
			break
		}
	}
	for i, x := range order {
		if x != first[i%len(first)] || len(order)%len(first) != 0 {
			return fmt.Errorf("may mix up %s", strings.Join(ids, " and "))
		}
	}
	return nil
}

// ---------------------------------------------------------------- sentences

var (
	thinking = regexp.MustCompile(`(?s)<think>.*?</think>`)
	bullet   = regexp.MustCompile(`^(?:[-*•#]+|\d{1,2}[.)])\s+`)
)

// sentences cuts a model's answer into pieces that can be checked. A sentence
// without a citation stays with the next cited one on its line, so that both
// are held to the same facts.
func sentences(s string) []string {
	var out []string
	for _, l := range strings.Split(thinking.ReplaceAllString(s, ""), "\n") {
		held := ""
		for _, t := range split(bullet.ReplaceAllString(strings.TrimSpace(l), "")) {
			held = strings.TrimSpace(held + " " + t)
			if citeRe.MatchString(t) {
				out = append(out, held)
				held = ""
			}
		}
		if held != "" {
			out = append(out, held)
		}
	}
	return out
}

// split divides one line at sentence ends, keeping a citation with the
// sentence before it.
func split(s string) (out []string) {
	r := []rune(strings.TrimSpace(s))
	from := 0
	for i := range r {
		if r[i] != '.' && r[i] != '!' && r[i] != '?' && r[i] != ']' {
			continue
		}
		j := i + 1
		for j < len(r) && r[j] == ' ' {
			j++
		}
		switch {
		case j == len(r):
			continue // the rest is added below
		case j == i+1 || !unicode.IsUpper(r[j]) && !unicode.IsDigit(r[j]): // "5.1", "approx. half"
			continue
		case r[i] == ']' && !citeRe.MatchString(string(r[from:i+1])):
			continue
		case r[i] == '.' && i > 1 && unicode.IsUpper(r[i-1]) && !unicode.IsLetter(r[i-2]): // "U.S. waters"
			continue
		}
		out = append(out, strings.TrimSpace(string(r[from:i+1])))
		from = j
	}
	if t := strings.TrimSpace(string(r[from:])); t != "" {
		out = append(out, t)
	}
	return out
}

var pronoun = regexp.MustCompile(`(?i)^(?:it|its|they|their|these|this|those|that|both|he|she)\b`)
