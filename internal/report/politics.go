package report

import (
	"slices"
	"strings"
	"time"

	"gios/internal/model"
	"gios/internal/sources"
)

// governments tells who came into office and which parliaments were elected in
// the past seven days. Such things reach the lists with some delay, so a day's
// report would often miss them.
func (p *pack) governments() {
	since := time.Unix(p.now-7*86400, 0).UTC().Format(time.DateOnly)
	today := time.Unix(p.now, 0).UTC().Format(time.DateOnly)
	day := func(s string) string {
		t, _ := time.Parse(time.DateOnly, s)
		return t.Format("2 January")
	}
	name := func(iso string) string {
		if c := p.env.Geo.ByISO3(iso); c != nil {
			return the(c.Name)
		}
		return ""
	}
	if all, ok := told[map[string]sources.Heads](p, "leaders", "leaders"); ok {
		var isos []string
		for iso := range all {
			isos = append(isos, iso)
		}
		slices.Sort(isos)
		n := 0
		for _, iso := range isos {
			seen := map[string]bool{}
			for _, x := range append(slices.Clone(all[iso].Gov), all[iso].State...) {
				if x.Since < since || x.Since > today || seen[x.Name] || name(iso) == "" || n == 5 {
					continue
				}
				seen[x.Name] = true
				n++
				p.add("society", model.Info, false, "", []string{"Wikipedia", "Wikidata"}, "%s took office in %s on %s as %s.", x.Name, name(iso), day(x.Since), strings.ToLower(x.Role))
			}
		}
	}
	if all, ok := told[[]sources.Election](p, "elections", "elections"); ok {
		n := 0
		for _, e := range all {
			if e.Day < since || e.Day > today || e.Chamber == "" || name(e.ISO3) == "" || n == 4 {
				continue
			}
			n++
			chamber := strings.TrimPrefix(e.Chamber, "The ")
			if len(e.By) > 0 && e.Seats > 0 {
				p.add("society", model.Info, false, "", []string{"Inter-Parliamentary Union"}, "The %s of %s was elected on %s. The most seats went to %s, with %d of %d.", chamber, name(e.ISO3), day(e.Day), e.By[0].Party, e.By[0].Seats, e.Seats)
			} else {
				p.add("society", model.Info, false, "", []string{"Inter-Parliamentary Union"}, "The %s of %s was elected on %s. The IPU has not published the result yet.", chamber, name(e.ISO3), day(e.Day))
			}
		}
	}
}
