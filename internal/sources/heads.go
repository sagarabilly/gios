package sources

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"gios/internal/egress"
	"gios/internal/geo"
	"gios/internal/lands"
)

// Who leads a country is read from two places. Wikipedia's list of current
// heads of state and government is closed to newcomers and corrected within
// hours, so the names come from there. Wikidata knows since when and for which
// party, but may name somebody long out of office: where it disagrees, that
// is told instead of hidden.

// Leader is one person at the head of a state or a government.
type Leader struct {
	ID    string `json:"id,omitempty"` // Wikidata's number
	Name  string `json:"name"`
	Role  string `json:"role,omitempty"`
	Page  string `json:"page,omitempty"`  // the title of their article
	Since string `json:"since,omitempty"` // the day they took office, where it is known
	Party string `json:"party,omitempty"`
}

// Heads are those who lead one country. Some have several at once.
type Heads struct {
	State []Leader `json:"state,omitempty"`
	Gov   []Leader `json:"gov,omitempty"`
	Other []string `json:"other,omitempty"` // whom Wikidata names instead
}

type binding = map[string]struct{ Value string }

const wikidata = "https://query.wikidata.org/sparql?format=json&query="

func askWikidata(ctx context.Context, env *Env, q string) ([]binding, error) {
	for try := 0; ; try++ {
		r, err := env.HTTP.Get(ctx, egress.Req{Fresh: true, Timeout: 58 * time.Second, URL: wikidata + url.QueryEscape(q)})
		if err != nil {
			return nil, err
		}
		// When it is busy, Wikidata breaks off in the middle of an answer.
		if rows, err := parseSparql(r.Body); err == nil || try > 0 {
			return rows, err
		}
	}
}

func parseSparql(b []byte) ([]binding, error) {
	var d struct{ Results struct{ Bindings []binding } }
	if err := readJSON(b, &d); err != nil {
		return nil, err
	}
	return d.Results.Bindings, nil
}

// The way Wikipedia offers to programs: one page with its source text.
const headsPage = "https://en.wikipedia.org/w/rest.php/v1/page/List_of_current_heads_of_state_and_government"

const headsQuery = `SELECT ?iso ?p ?pLabel ?start ?end WHERE { ?c wdt:P298 ?iso; p:%[1]s ?s. ?s ps:%[1]s ?p; a wikibase:BestRank. OPTIONAL{?s pq:P580 ?start} OPTIONAL{?s pq:P582 ?end} SERVICE wikibase:label{bd:serviceParam wikibase:language "en,mul"} }`

// ---------------------------------------------------------------- Wikipedia's list

var (
	wikiRemark = regexp.MustCompile(`(?s)<!--.*?-->`)
	wikiRef    = regexp.MustCompile(`(?s)<ref[^>/]*/>|<ref.*?</ref>`)
	wikiWrap   = regexp.MustCompile(`(?i)\{\{\s*(success|operational|small|smalldiv|nowrap|nobold|center)\s*\|`)
	wikiAttr   = regexp.MustCompile(`^\s*((?:(?:align|rowspan|colspan|style|class|scope)\s*=\s*"?[\w\-:; ]+?"?\s*)+)\|`)
	wikiPlace  = regexp.MustCompile(`(?:(?:rowspan|colspan)\s*=\s*"?\d"?\s*)|align\s*=\s*"?\w+"?\s*\|`)
	wikiSpan   = regexp.MustCompile(`(rowspan|colspan)\s*=\s*"?(\d)`)
	wikiFlag   = regexp.MustCompile(`\{\{flag(?:country|deco)?\|([^|}]+)`)
	wikiLink   = regexp.MustCompile(`\[\[([^\]|]+)(?:\|([^\]]+))?\]\]`)
	wikiSoon   = regexp.MustCompile(`''[^']*\[\[[^']*''`)
	wikiAside  = regexp.MustCompile(`\(([^()]*)\)`)
)

// withoutNotes takes out templates such as {{efn |…}}, which may hold others.
func withoutNotes(s, name string) string {
	for {
		i := strings.Index(s, "{{"+name)
		if i < 0 {
			return s
		}
		depth, end := 0, len(s)
		for j := i; j < len(s)-1; j++ {
			switch s[j : j+2] {
			case "{{":
				depth++
				j++
			case "}}":
				depth--
				j++
			}
			if depth == 0 {
				end = j + 1
				break
			}
		}
		s = s[:i] + s[end:]
	}
}

func unlink(s string) string {
	s = wikiLink.ReplaceAllStringFunc(s, func(l string) string {
		m := wikiLink.FindStringSubmatch(l)
		return cmp.Or(m[2], m[1])
	})
	return strings.TrimSpace(plain(strings.NewReplacer("''", "", "{", "", "}", "").Replace(s), 90))
}

// peopleIn reads "Role – Name" or a list of names out of one cell.
func peopleIn(cell string) []Leader {
	cell = wikiSoon.ReplaceAllString(cell, "") // in italics stand those who are yet to take office
	cell = wikiWrap.ReplaceAllString(cell, "")
	var out []Leader
	if i := strings.LastIndex(cell, " – "); i >= 0 {
		role, who := unlink(cell[:i]), cell[i+len(" – "):]
		links := wikiLink.FindAllStringSubmatch(who, -1)
		for _, m := range links {
			out = append(out, Leader{Name: unlink(m[0]), Page: m[1], Role: role})
		}
		if name := unlink(who); len(links) == 0 && name != "" && !strings.Contains(strings.ToLower(who), "vacant") && !strings.Contains(who, "''") {
			out = append(out, Leader{Name: name, Role: role})
		}
		return out
	}
	// A council: one member on each line, some with their office in brackets.
	for l := range strings.Lines(cell) {
		l = strings.TrimLeft(strings.TrimSpace(l), "*| ")
		m := wikiLink.FindStringSubmatchIndex(l)
		if m == nil || m[0] != 0 || strings.HasSuffix(strings.TrimSpace(l), ":") {
			continue
		}
		p := wikiLink.FindStringSubmatch(l)
		x := Leader{Name: unlink(p[0]), Page: p[1]}
		if a := wikiAside.FindStringSubmatch(unlink(l[m[1]:])); a != nil {
			x.Role = a[1]
		}
		out = append(out, x)
	}
	if len(out) < 2 { // a single link without a dash is the name of an office or a council
		return nil
	}
	return out
}

// readHeadsPage reads the tables of the list. A country may fill several
// rows, so cells that reach down over the next ones have to be kept in mind.
func readHeadsPage(text string, g *geo.DB) map[string]*Heads {
	if i := strings.Index(text, "==Alternative governments=="); i > 0 {
		text = text[:i] // those who claim to govern, but do not
	}
	text = wikiRef.ReplaceAllString(wikiRemark.ReplaceAllString(text, ""), "")
	text = withoutNotes(text, "efn")
	out := map[string]*Heads{}
	var land *Heads
	var reach [2]int // how many more rows the cells of the two columns fill
	for _, row := range regexp.MustCompile(`(?m)^\|(?:-.*|\})$`).Split(text, -1) {
		if head, _, ok := strings.Cut(row, "{{flag|"); ok && strings.Contains(head, "!") {
			land, reach = nil, [2]int{}
			name := strings.TrimSpace(wikiFlag.FindStringSubmatch(row)[1])
			c := g.ByName(name)
			if c == nil {
				c = g.ByName(strings.TrimPrefix(name, "The "))
			}
			if c == nil && strings.HasSuffix(name, " (country)") {
				c = g.ByName(strings.TrimSuffix(name, " (country)"))
			}
			if c != nil && out[c.ISO3] == nil {
				land = &Heads{}
				out[c.ISO3] = land
			}
		}
		col, above := 0, reach
		for k := range reach {
			reach[k] = max(0, reach[k]-1)
		}
		for _, cell := range cellsOf(row) {
			for col < 2 && above[col] > 0 {
				col++
			}
			if col > 1 {
				break
			}
			wide, tall := 1, 1
			if a := wikiAttr.FindStringSubmatch(cell); a != nil {
				for _, m := range wikiSpan.FindAllStringSubmatch(a[1], -1) {
					if n := int(m[2][0] - '0'); m[1] == "colspan" {
						wide = n
					} else {
						tall = n
					}
				}
				cell = cell[len(a[0]):]
			} else if at := strings.Index(cell, "{{"); at > 0 { // "rowspan=2 {{success |…"
				for _, m := range wikiSpan.FindAllStringSubmatch(cell[:at], -1) {
					if n := int(m[2][0] - '0'); m[1] == "colspan" {
						wide = n
					} else {
						tall = n
					}
				}
			}
			who := peopleIn(wikiPlace.ReplaceAllString(cell, ""))
			for k := col; k < min(2, col+wide); k++ {
				reach[k] = tall - 1
				if land == nil {
					continue
				}
				if k == 0 {
					land.State = append(land.State, who...)
				} else {
					land.Gov = append(land.Gov, who...)
				}
			}
			col += wide
		}
	}
	for iso, h := range out {
		h.State, h.Gov = h.State[:min(len(h.State), 9)], h.Gov[:min(len(h.Gov), 9)]
		if len(h.State)+len(h.Gov) == 0 {
			delete(out, iso)
		}
	}
	return out
}

// cellsOf splits a row where a line begins with a bar, but not inside of
// brackets, where lists have bars of their own.
func cellsOf(row string) []string {
	var out []string
	depth := 0
	for l := range strings.Lines(row) {
		if depth == 0 && strings.HasPrefix(l, "|") {
			out = append(out, l[1:])
		} else if len(out) > 0 && !strings.HasPrefix(l, "!") {
			out[len(out)-1] += l
		}
		depth += strings.Count(l, "{{") - strings.Count(l, "}}")
	}
	return out
}

// ---------------------------------------------------------------- Wikidata

var item = regexp.MustCompile(`^Q\d+$`)

// itemOf is the number at the end of a Wikidata address.
func itemOf(address string) string { return address[strings.LastIndexByte(address, '/')+1:] }

// readHeads keeps, for each country, those whose time has begun and not ended.
func readHeads(rows []binding, env *Env) map[string][]Leader {
	out := map[string][]Leader{}
	today := env.Now().UTC().Format(time.DateOnly)
	// A day that nobody knows is written as a number of its own, which is no date.
	day := func(s string) (string, bool) {
		s = s[:min(len(s), 10)]
		_, err := time.Parse(time.DateOnly, s)
		return s, err == nil
	}
	for _, r := range rows {
		iso, id, name := r["iso"].Value, itemOf(r["p"].Value), r["pLabel"].Value
		start, known := day(r["start"].Value)
		end, dated := day(r["end"].Value)
		if !known {
			start = ""
		}
		if env.Geo.ByISO3(iso) == nil || !item.MatchString(id) || name == "" || item.MatchString(name) || end != "" && (!dated || end <= today) || start > today {
			continue
		}
		l := out[iso]
		if i := slices.IndexFunc(l, func(x Leader) bool { return x.ID == id }); i >= 0 {
			// Somebody who came back is entered twice. The present term is the later one.
			l[i].Since = max(l[i].Since, start)
			continue
		}
		out[iso] = append(l, Leader{ID: id, Name: name, Since: start})
	}
	return out
}

// samePerson compares names that two sources may spell differently.
func samePerson(a, b string) bool {
	x, y := strings.Fields(geo.Fold(a)), strings.Fields(geo.Fold(b))
	if len(x) == 0 || len(y) == 0 {
		return false
	}
	same := 0
	for _, w := range x {
		if slices.Contains(y, w) && len(w) > 2 {
			same++
		}
	}
	return same >= 2 || same == 1 && (len(x) == 1 || len(y) == 1) || strings.Join(x, "") == strings.Join(y, "")
}

var sinceDay = regexp.MustCompile(`\(since (?:(\d{1,2}) )?([A-Z][a-z]{2})[a-z]* (\d{4})\)`)

// sinceLand reads the day out of the World Factbook's line about an office,
// if the same person still holds it.
func sinceLand(line, name string) string {
	who, _, _ := strings.Cut(line, "(since")
	m := sinceDay.FindStringSubmatch(line)
	if m == nil || m[1] == "" || !samePerson(who, name) {
		return ""
	}
	t, err := time.Parse("2 Jan 2006", m[1]+" "+m[2]+" "+m[3])
	if err != nil {
		return ""
	}
	return t.Format(time.DateOnly)
}

func quoted(s string) string {
	return `"` + strings.NewReplacer(`\`, ``, `"`, `\"`, "\n", " ").Replace(s) + `"@en`
}

func fetchLeaders(ctx context.Context, env *Env) (*Result, error) {
	var missing []error
	out := map[string]*Heads{}
	r, err := env.HTTP.Get(ctx, egress.Req{Fresh: true, Timeout: 40 * time.Second, URL: headsPage})
	if err == nil {
		var page struct{ Source string }
		if err = readJSON(r.Body, &page); err == nil {
			if out = readHeadsPage(page.Source, env.Geo); len(out) < 170 {
				err = fmt.Errorf("unexpected format: leaders of only %d countries", len(out))
			}
		}
	}
	if err != nil {
		// A list that is some hours old beats one with people long out of office.
		if old, _, _ := env.Store.GetKV("blob:leaders"); old != nil {
			return nil, err
		}
		out = map[string]*Heads{}
		missing = append(missing, fmt.Errorf("without Wikipedia's list some names may be out of date: %w", err))
	}
	var titles []string
	for _, h := range out {
		for _, x := range append(slices.Clone(h.State), h.Gov...) {
			if x.Page != "" {
				titles = append(titles, quoted(x.Page))
			}
		}
	}
	slices.Sort(titles)
	titles = slices.Compact(titles)

	// Who they are in Wikidata, and their parties. An office held for several
	// parties at once is left without one: which counts is not ours to say.
	ids, was := map[string]string{}, map[string][]membership{}
	for part := range slices.Chunk(titles, 90) {
		rows, err := askWikidata(ctx, env, `SELECT ?t ?p ?name ?rank ?from ?to WHERE { VALUES ?t {`+strings.Join(part, " ")+`} ?a schema:name ?t; schema:isPartOf <https://en.wikipedia.org/>; schema:about ?p. OPTIONAL{ ?p p:P102 ?s. ?s ps:P102 ?q; wikibase:rank ?rank. OPTIONAL{?s pq:P580 ?from} OPTIONAL{?s pq:P582 ?to} ?q rdfs:label ?name. FILTER(LANG(?name)="en") } }`)
		if err != nil {
			missing = append(missing, err)
			break
		}
		for _, r := range rows {
			page, name := r["t"].Value, r["name"].Value
			ids[page] = itemOf(r["p"].Value)
			if name != "" {
				was[page] = append(was[page], membership{name, r["from"].Value, r["to"].Value, itemOf(r["rank"].Value)})
			}
		}
	}
	party := map[string]string{}
	for page, l := range was {
		party[page] = partyNow(l)
	}
	known := [2]map[string][]Leader{}
	for i, p := range []string{"P35", "P6"} { // head of state, head of government
		rows, err := askWikidata(ctx, env, fmt.Sprintf(headsQuery, p))
		if err != nil {
			missing = append(missing, err)
			break
		}
		known[i] = readHeads(rows, env)
	}
	if len(out) == 0 {
		for i, office := range []string{"Head of state", "Head of government"} {
			for iso, l := range known[i] {
				if out[iso] == nil {
					out[iso] = &Heads{}
				}
				for j := range l {
					l[j].Role = office
				}
				*[]*[]Leader{&out[iso].State, &out[iso].Gov}[i] = l
			}
		}
		if len(out) < 150 {
			return nil, missing[0]
		}
	}
	for iso, h := range out {
		land := lands.All()[iso]
		both := append(slices.Clone(known[0][iso]), known[1][iso]...)
		for i, l := range [][]Leader{h.State, h.Gov} {
			for j := range l {
				x := &l[j]
				x.ID, x.Party = ids[x.Page], party[x.Page]
				for _, y := range append(slices.Clone(known[i][iso]), both...) {
					if x.Since == "" && (x.ID != "" && y.ID == x.ID || samePerson(x.Name, y.Name)) {
						x.ID, x.Since = cmp.Or(x.ID, y.ID), y.Since
					}
				}
				if land != nil && x.Since == "" {
					x.Since = sinceLand([]string{land.State, land.Gov}[i], x.Name)
				}
			}
			for _, y := range known[i][iso] {
				if len(l) > 0 && !slices.ContainsFunc(l, func(x Leader) bool { return x.ID == y.ID || samePerson(x.Name, y.Name) }) && !strings.Contains(y.Name, "Council") && !slices.Contains(h.Other, y.Name) {
					h.Other = append(h.Other, y.Name)
				}
			}
		}
	}
	res, err := jsonBlob("leaders", out, env.Now().Unix(), len(out))
	if err == nil && len(missing) > 0 {
		res.Note, res.Retry = fmt.Sprintf("Not everything arrived, and it will be asked for again (%v).", errors.Join(missing...)), 30*time.Minute
	}
	return res, err
}

// membership is one line of Wikidata about a person and a party.
type membership struct{ name, from, to, rank string }

// partyNow picks the party somebody is in. Old memberships often lack their
// end. So one that began before another, or whose beginning is unknown while
// that of another is known, is not taken for the present one. Where that
// leaves a doubt, no party is named.
func partyNow(l []membership) string {
	newest := ""
	for _, m := range l {
		if !strings.HasSuffix(m.rank, "DeprecatedRank") {
			newest = max(newest, m.from)
		}
	}
	best := map[bool]map[string]bool{true: {}, false: {}}
	for _, m := range l {
		if m.to != "" || strings.HasSuffix(m.rank, "DeprecatedRank") {
			continue
		}
		if preferred := strings.HasSuffix(m.rank, "PreferredRank"); preferred || m.from == newest {
			best[preferred][m.name] = true
		}
	}
	for _, preferred := range []bool{true, false} {
		if len(best[preferred]) == 1 {
			for name := range best[preferred] {
				return name
			}
		}
		if len(best[preferred]) > 1 {
			return ""
		}
	}
	return ""
}
