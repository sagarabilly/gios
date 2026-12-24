package correlate

import (
	"fmt"
	"regexp"
	"strings"
)

// causal matches wording that asserts one thing produced another. GIOS can
// measure timing, distance and rarity; it cannot observe causation, so its own
// sentences may never use these words. The one exception is a denial, such as
// "this does not show that one caused the other".
var causal = regexp.MustCompile(`(?i)\b(` + strings.Join([]string{
	`caus(?:e|es|ed|ing|al|ally|ation)`, `because(?: of)?`, `due to`, `owing to`, `trigger(?:s|ed|ing)?`, `led to`, `leads? to`, `leading to`,
	`result(?:s|ed|ing)? (?:in|from)`, `as a result`, `provok(?:e|es|ed|ing)`, `spark(?:s|ed|ing)`, `induc(?:e|es|ed|ing)`, `spawn(?:s|ed|ing)?`, `gave rise to`,
	`brought (?:on|about)`, `responsible for`, `to blame`, `blamed (?:on|for)`, `attributable to`, `stem(?:s|med|ming)? from`, `the reason (?:for|why)`,
	`consequence of`, `consequently`, `thereby`, `thus`, `hence`, `therefore`, `explains? (?:the|why)`, `drove`, `driven by`, `unleash(?:es|ed|ing)?`, `set off`,
	`knocked out`, `effect of`, `contribut(?:e|es|ed|ing) to`, `made worse by`, `fuel(?:led|ed|s|ling)(?: by)?`,
}, "|") + `)\b`)

var denial = regexp.MustCompile(`(?i)\b(?:not|never|no|cannot|can't|doesn't|does not|isn't|without|neither|nor)\b[^.;:]{0,60}$`)

// CheckLanguage returns an error if a sentence claims causation. Text inside
// double quotes belongs to a cited source and is not GIOS speaking.
func CheckLanguage(s string) error { return CheckAgainst(s, "") }

// CheckAgainst is CheckLanguage for a sentence that rewords a source. Causal
// words may stay if they stand in the source with the same words around them,
// as in the disease name "Ebola disease caused by Bundibugyo virus".
func CheckAgainst(s, source string) error {
	own := quoted.ReplaceAllString(s, `""`)
	src := strings.Join(word.FindAllString(strings.ToLower(source), -1), " ")
	for _, m := range causal.FindAllStringIndex(own, -1) {
		if denial.MatchString(own[:m[0]]) {
			continue
		}
		before, after := word.FindAllString(strings.ToLower(own[:m[0]]), -1), word.FindAllString(strings.ToLower(own[m[1]:]), -1)
		if len(before) > 0 && len(after) > 1 {
			phrase := before[len(before)-1] + " " + strings.ToLower(own[m[0]:m[1]]) + " " + after[0] + " " + after[1]
			if strings.Contains(" "+src+" ", " "+phrase+" ") {
				continue
			}
		}
		return fmt.Errorf("claims causation with %q", own[m[0]:m[1]])
	}
	return nil
}

var word = regexp.MustCompile(`[\p{L}\p{N}]+`)

var quoted = regexp.MustCompile(`"[^"]*"|“[^”]*”`)
