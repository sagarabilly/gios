package sources

import (
	"os"
	"regexp"
	"testing"
)

// TestFeedNamesAreReal: the report and the screen say "nothing happened" only
// on the word of certain feeds, which they know by name. A misspelt name would
// hide a sentence, or leave a lamp dark for ever, without any error.
func TestFeedNamesAreReal(t *testing.T) {
	real := map[string]bool{"emsc-live": true}
	for _, s := range All() {
		real[s.ID] = true
	}
	word := regexp.MustCompile(`["']([a-z0-9-]+)["']`)
	for _, c := range []struct {
		file, block string
		least       int
	}{
		{"../report/facts.go", `\.heard\(([^)]*)\)`, 10},
		{"../../web/src/state.ts", `(?s)const SPEAKS[^{]*\{(.*?)\n\}`, 20},
		{"../../web/src/ui/Strip.tsx", `awake\(([^)]*)\)`, 1},
		{"../../web/src/ui/Strip.tsx", `fed\(([^)]*)\)`, 5},
		{"../../web/src/pages/Society.tsx", `fed\(([^)]*)\)`, 2},
		{"../../web/src/pages/Space.tsx", `fed\(([^)]*)\)`, 3},
	} {
		b, err := os.ReadFile(c.file)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, m := range regexp.MustCompile(c.block).FindAllSubmatch(b, -1) {
			for _, w := range word.FindAllSubmatch(m[1], -1) {
				if n++; !real[string(w[1])] {
					t.Errorf("%s speaks of the feed %q, which does not exist", c.file, w[1])
				}
			}
		}
		if n < c.least {
			t.Errorf("%s: only %d feed names found, so this test looks in the wrong place", c.file, n)
		}
	}
}
