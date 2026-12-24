package report

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"gios/internal/correlate"
	"gios/internal/geo"
)

var (
	citeRe   = regexp.MustCompile(`\[((?:[A-Z]\d+)(?:\s*,\s*[A-Z]\d+)*)\]`)
	numberRe = regexp.MustCompile(`\d+(?:[.,:]\d+)*`)
	ordinal  = regexp.MustCompile(`(?i)\b(one|two|three|four|five|six|seven|eight|nine|ten|eleven|twelve|dozens?|hundreds?|thousands?|millions?|doubled?|tripled?|half|twice)\b`)
	digits   = map[string]string{"one": "1", "two": "2", "three": "3", "four": "4", "five": "5", "six": "6", "seven": "7", "eight": "8", "nine": "9", "ten": "10", "eleven": "11", "twelve": "12"}
)

// Line is one published sentence and the facts behind it.
type Line struct {
	Text  string   `json:"text"`
	Cites []string `json:"cites"`
}

// verify checks one machine-written sentence against the facts it cites. The
// model may choose words and order. It may not add a number, a name or a
// cause, and it may not leave a claim without a source.
func verify(s string, facts map[string]Fact) (Line, error) {
	line := Line{}
	var basis strings.Builder
	for _, m := range citeRe.FindAllStringSubmatch(s, -1) {
		for _, id := range strings.Split(m[1], ",") {
			id = strings.TrimSpace(id)
			f, ok := facts[id]
			if !ok {
				return line, fmt.Errorf("cites %s, which does not exist", id)
			}
			line.Cites = append(line.Cites, id)
			basis.WriteString(" " + f.Text)
		}
	}
	text := strings.TrimSpace(strings.Join(strings.Fields(citeRe.ReplaceAllString(s, "")), " "))
	text = strings.NewReplacer(" .", ".", " ,", ",", "**", "").Replace(text)
	line.Text = text
	if len(line.Cites) == 0 {
		return line, fmt.Errorf("has no citation")
	}
	if len(text) < 12 || len(text) > 420 {
		return line, fmt.Errorf("is not a usable sentence")
	}
	if err := correlate.CheckLanguage(text); err != nil {
		return line, err
	}
	from := basis.String()
	have := map[string]bool{}
	for _, n := range numberRe.FindAllString(from, -1) {
		have[plainNumber(n)] = true
	}
	for _, n := range numberRe.FindAllString(text, -1) {
		if !have[plainNumber(n)] {
			return line, fmt.Errorf("contains %s, which the cited facts do not", n)
		}
	}
	low := geo.Fold(from)
	for _, w := range ordinal.FindAllString(text, -1) {
		w = strings.ToLower(w)
		if !have[digits[w]] && !strings.Contains(low, w) {
			return line, fmt.Errorf("says %q, which the cited facts do not", w)
		}
	}
	for i, w := range strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) && r != '\'' && r != '’' }) {
		if i == 0 || !unicode.IsUpper([]rune(w)[0]) {
			continue
		}
		k := strings.TrimSuffix(strings.TrimSuffix(geo.Fold(w), "s"), "'")
		if !allowed[k] && !strings.Contains(low, k) {
			return line, fmt.Errorf("names %s, which the cited facts do not", w)
		}
	}
	return line, nil
}

// Capitalised words that carry no claim of their own.
var allowed = map[string]bool{"utc": true, "gio": true, "earth": true, "the": true, "a": true, "an": true, "in": true, "no": true, "it": true, "i": true, "both": true, "meanwhile": true, "elsewhere": true, "overall": true, "aqi": true, "kp": true, "us": true, "u": true}

func plainNumber(n string) string {
	n = strings.ReplaceAll(strings.TrimRight(n, ".,:"), ",", "")
	if strings.Contains(n, ".") && !strings.Contains(n, ":") {
		n = strings.TrimRight(strings.TrimRight(n, "0"), ".")
	}
	return n
}

// sentences splits prose at sentence ends, keeping a trailing citation with
// the sentence it supports.
func sentences(s string) []string {
	s = regexp.MustCompile(`(?s)<think>.*?</think>`).ReplaceAllString(s, "")
	s = strings.TrimSpace(s)
	var out []string
	var cur strings.Builder
	r := []rune(s)
	for i := 0; i < len(r); i++ {
		if r[i] == '\n' {
			if t := clean(cur.String()); t != "" {
				out = append(out, t)
			}
			cur.Reset()
			continue
		}
		cur.WriteRune(r[i])
		if r[i] != '.' && r[i] != '!' && r[i] != '?' && r[i] != ']' {
			continue
		}
		// "5.1" and "U.S. waters" are not sentence ends.
		j := i + 1
		for j < len(r) && r[j] == ' ' {
			j++
		}
		if j < len(r) && r[j] != '\n' && (j == i+1 || !(unicode.IsUpper(r[j]) || unicode.IsDigit(r[j]))) {
			continue
		}
		if r[i] == ']' && !citeRe.MatchString(cur.String()) {
			continue
		}
		if r[i] == '.' && i > 1 && unicode.IsUpper(r[i-1]) && !unicode.IsLetter(r[i-2]) {
			continue
		}
		// A full stop directly followed by a citation belongs together.
		if r[i] != ']' && j < len(r) && r[j] == '[' {
			continue
		}
		if t := clean(cur.String()); t != "" {
			out = append(out, t)
		}
		cur.Reset()
	}
	if t := clean(cur.String()); t != "" {
		out = append(out, t)
	}
	return out
}

func clean(s string) string {
	return strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(s), "-*•# "))
}
