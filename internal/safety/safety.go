// Package safety holds the emergency numbers of every country, with the list
// each number came from. The data is made by tools/prep-numbers.mjs and read by
// people before it is released; nothing here is guessed.
package safety

import (
	_ "embed"
	"encoding/json"
	"html"
	"regexp"
	"strings"
	"sync"
)

//go:embed numbers.json
var raw []byte

// JSON is the whole list, as the interface reads it.
func JSON() []byte { return raw }

// Number is one telephone number and the lists that name it.
type Number struct {
	N  string   `json:"n"`
	By []string `json:"by"`
}

// Line is a number for one special purpose.
type Line struct {
	N    string `json:"n"`
	For  string `json:"for"`
	Src  string `json:"src"`
	Year int    `json:"year,omitempty"`
}

// Entry is one country.
type Entry struct {
	Slug   string              `json:"slug,omitempty"` // its page under GOV.UK travel advice
	Core   map[string][]Number `json:"core"`           // any, police, ambulance, fire
	More   []Line              `json:"more,omitempty"`
	Differ []Line              `json:"differ,omitempty"` // numbers the ITU has and GOV.UK does not
	Notes  []string            `json:"notes,omitempty"`
	ITU    int                 `json:"itu,omitempty"` // year of the state's latest report
}

// Source is where a number was read.
type Source struct {
	Name  string `json:"name"`
	URL   string `json:"url"`
	Terms string `json:"terms,omitempty"`
}

// List is the whole file.
type List struct {
	Checked   string            `json:"checked"`
	Sources   map[string]Source `json:"sources"`
	Countries map[string]*Entry `json:"countries"`
}

// All reads the embedded list once.
var All = sync.OnceValue(func() *List {
	var l List
	if err := json.Unmarshal(raw, &l); err != nil {
		panic("safety: " + err.Error())
	}
	return &l
})

var bySlug = sync.OnceValue(func() map[string][]string {
	m := map[string][]string{}
	for iso, e := range All().Countries {
		if e.Slug != "" {
			m[e.Slug] = append(m[e.Slug], iso)
		}
	}
	return m
})

// BySlug names the countries one GOV.UK page covers; a few cover several.
func BySlug(slug string) []string { return bySlug()[slug] }

var (
	section = regexp.MustCompile(`(?is)<h[23][^>]*>\s*Emergency services[^<]*</h[23]>(.*?)(?:<h2|$)`)
	breaks  = regexp.MustCompile(`(?i)</?(?:p|li|h\d|br|ul|ol|div)\b[^>]*>`)
	tags    = regexp.MustCompile(`<[^>]+>`)
)

// Lines returns what GOV.UK's page says under "Emergency services in …", in its
// own words, so the interface can show the current text beside the stored list.
func Lines(body string) []string {
	m := section.FindStringSubmatch(body)
	if m == nil {
		return nil
	}
	var out []string
	for l := range strings.SplitSeq(tags.ReplaceAllString(breaks.ReplaceAllString(m[1], "\n"), ""), "\n") {
		if l = strings.Join(strings.Fields(html.UnescapeString(l)), " "); l != "" && len(out) < 24 {
			out = append(out, l)
		}
	}
	return out
}
