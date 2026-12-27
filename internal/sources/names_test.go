package sources

import (
	"os"
	"path/filepath"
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
		files, block string
		least        int
	}{
		{"../report/facts.go", `\.heard\(([^)]*)\)`, 10},
		{"../../web/src/state.ts", `(?s)const SPEAKS[^{]*\{(.*?)\n\}`, 20},
		{"../../web/src/ui/Strip.tsx", `\b(?:awake|fed)\(([^)]*)\)`, 5},
		{"../../web/src/*/*.tsx", `\b(?:asleep|fed)\(([^)]*)\)`, 40},
	} {
		files, err := filepath.Glob(c.files)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, file := range files {
			b, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range regexp.MustCompile(c.block).FindAllSubmatch(b, -1) {
				for _, w := range word.FindAllSubmatch(m[1], -1) {
					if n++; !real[string(w[1])] {
						t.Errorf("%s speaks of the feed %q, which does not exist", file, w[1])
					}
				}
			}
		}
		if n < c.least {
			t.Errorf("%s: only %d feed names found, so this test looks in the wrong place", c.files, n)
		}
	}
}

func TestZonesByName(t *testing.T) {
	for s, want := range map[string]int64{
		"Tue, 15 Sep 2026 03:27:10 PDT": 1789468030, "Tue, 03 Mar 2026 08:40:00 PST": 1772556000,
		"Tue, 15 Sep 2026 10:27:10 GMT": 1789468030, "2026-09-15T10:27:10Z": 1789468030, "Tue, 15 Sep 2026 12:27:10 CEST": 1789468030,
	} {
		if got := unix(s); got != want {
			t.Errorf("%s is %d, want %d", s, got, want)
		}
	}
}
