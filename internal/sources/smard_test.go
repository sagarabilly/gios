package sources

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"gios/internal/egress"
)

func TestGermanyWithOneSeriesLate(t *testing.T) {
	rule := egress.Allow["www.smard.de"]
	quick := rule
	quick.Gap = 0
	egress.Allow["www.smard.de"] = quick
	defer func() { egress.Allow["www.smard.de"] = rule }()

	now := time.Date(2026, 12, 29, 6, 0, 0, 0, time.UTC)
	monday := time.Date(2026, 12, 27, 23, 0, 0, 0, time.UTC)
	for _, late := range []string{"wind", "load"} {
		env := &Env{HTTP: egress.New(), Now: func() time.Time { return now }}
		env.HTTP.HTTP.Transport = answers(func(r *http.Request) (int, string) {
			code := strings.Split(r.URL.Path, "/")[3]
			from, to := monday, now.Add(-2*time.Hour)
			if !strings.HasSuffix(r.URL.Path, fmt.Sprintf("_%d.json", monday.UnixMilli())) {
				from, to = monday.AddDate(0, 0, -7), monday
			} else if german[code] == late {
				return 404, ""
			}
			l := []string{}
			for t := from; t.Before(to); t = t.Add(15 * time.Minute) {
				l = append(l, fmt.Sprintf("[%d,100]", t.UnixMilli()))
			}
			return 200, `{"series":[` + strings.Join(l, ",") + `]}`
		})
		g, err := fetchSMARD(context.Background(), env)
		if err != nil || len(g) == 0 {
			t.Fatalf("%s late: %v", late, err)
		}
		if late == "wind" && (len(g[0].Lack) != 1 || g[0].Lack[0] != "wind" || g[0].T < now.Unix()-4*3600) {
			t.Errorf("wind late: %+v", g[0])
		}
		if late == "load" && (g[0].Lack != nil || g[0].T >= monday.Unix()) {
			t.Errorf("load late: %+v", g[0])
		}
	}
}
