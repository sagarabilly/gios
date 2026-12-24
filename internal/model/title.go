package model

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	serial   = regexp.MustCompile(` \d{5,}$`)
	erupts   = regexp.MustCompile(`^Eruption (.+)$`)
	season   = regexp.MustCompile(`^(.*\b)([A-Z][A-Z-]{2,})-\d\d$`)
	dashed   = regexp.MustCompile(`^(.*[a-z)\d]) ?[-–] ?([A-Z][a-z].*)$`)
	formal   = strings.NewReplacer("Islamic Republic of Iran", "Iran", "Russian Federation", "Russia", "United States of America", "United States", "Syrian Arab Republic", "Syria", ", , ", ", ")
	manyWord = map[Kind]string{Drought: "Drought", Flood: "Flood", Fire: "Wildfire"}
)

// Tidy turns names built for machines into names for people: it drops serial
// numbers, spells storm names normally and shortens long lists of countries.
func Tidy(k Kind, s string) string {
	s = formal.Replace(s)
	switch k {
	case Volcano:
		if m := erupts.FindStringSubmatch(s); m != nil {
			return m[1] + " volcano eruption"
		}
		return strings.Replace(s, " Volcano,", " volcano,", 1)
	case Storm:
		if m := season.FindStringSubmatch(s); m != nil {
			return m[1] + m[2][:1] + strings.ToLower(m[2][1:])
		}
	case Health:
		if m := dashed.FindStringSubmatch(s); m != nil {
			return m[1] + ", " + m[2]
		}
	case Drought, Flood, Fire:
		s = serial.ReplaceAllString(s, "")
		if places, ok := strings.CutPrefix(s, manyWord[k]+" in "); ok {
			if l := strings.Split(places, ", "); len(l) > 3 {
				return fmt.Sprintf("%s in %s, %s and %d more countries", manyWord[k], l[0], l[1], len(l)-2)
			}
		}
	}
	return s
}
