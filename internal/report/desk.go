package report

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"sync"
	"time"

	"gios/internal/correlate"
	"gios/internal/fusion"
	"gios/internal/hub"
	"gios/internal/journal"
	"gios/internal/model"
	"gios/internal/sources"
)

type agency = fusion.Agency

// Report is one day's situation report.
type Report struct {
	Day      string      `json:"day"`
	At       int64       `json:"at"`
	From     int64       `json:"from"`
	Final    bool        `json:"final"`  // covers the whole day
	Writer   string      `json:"writer"` // rules or local-ai
	Model    string      `json:"model,omitempty"`
	Seconds  float64     `json:"seconds"`
	Level    model.Level `json:"level"`
	Summary  []Line      `json:"summary"`
	Sections []Section   `json:"sections"`
	Facts    []Fact      `json:"facts"`
	Kept     int         `json:"kept"`    // AI sentences that passed the checks
	Dropped  []Reject    `json:"dropped"` // and those that did not
}

// Section is one topic.
type Section struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Writer string `json:"writer"`
	Lines  []Line `json:"lines"`
}

// Reject is an AI sentence the checks refused, kept for transparency.
type Reject struct {
	Text string `json:"text"`
	Why  string `json:"why"`
}

// Status is what the desk is doing.
type Status struct {
	Busy  bool   `json:"busy"`
	Phase string `json:"phase"`
	AI    bool   `json:"ai"`
	Model string `json:"model,omitempty"`
	Err   string `json:"err,omitempty"`
}

// Desk writes reports on schedule and on request.
type Desk struct {
	hub  *hub.Hub
	env  *sources.Env
	dir  string // where a local model may be
	ai   *local
	log  func(string, ...any)
	ask  chan struct{}
	mu   sync.Mutex
	stat Status
}

// NewDesk prepares the desk. dir may hold a local model; without one the
// rule-based writer does all the work.
func NewDesk(h *hub.Hub, env *sources.Env, dir string, logf func(string, ...any)) *Desk {
	return &Desk{hub: h, env: env, dir: dir, log: logf, ask: make(chan struct{}, 1)}
}

// Status reports progress to the interface.
func (d *Desk) Status() Status {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.stat.Busy {
		d.look()
	}
	return d.stat
}

// look notices when a model has been added or deleted, so neither needs a
// restart. The caller holds the lock.
func (d *Desk) look() {
	found := findLocal(d.dir, d.log)
	if found == nil {
		d.ai, d.stat.AI, d.stat.Model = nil, false, ""
	} else if d.ai == nil || d.ai.model != found.model {
		d.ai, d.stat.AI, d.stat.Model = found, true, found.name
	}
}

// writer is the local model, if there is one.
func (d *Desk) writer() *local {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.look()
	return d.ai
}

func (d *Desk) phase(busy bool, s string, err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.stat.Busy, d.stat.Phase = busy, s
	if d.stat.Err = ""; err != nil {
		d.stat.Err = err.Error()
	}
}

// Request asks for a fresh report now; false if one is already on the way.
func (d *Desk) Request() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.stat.Busy {
		return false
	}
	select {
	case d.ask <- struct{}{}:
		d.stat.Busy, d.stat.Phase = true, "Gathering facts"
	default:
		return false
	}
	return true
}

// Run writes the reports that are due. They wait for the feeds: a report made
// without them says nothing, and must not replace one that did.
func (d *Desk) Run(ctx context.Context) {
	launch, launched := time.Now(), true
	var waiting time.Time // since when today's report is due
	var rest time.Time    // after a slip, which would only happen again
	tick := time.NewTicker(20 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-d.ask:
			d.write(ctx, false)
		case <-tick.C:
			if time.Since(launch) < 3*time.Minute || time.Now().Before(rest) {
				continue // the feeds are still coming in
			}
			now := d.env.Now().UTC()
			asked, heard := answering(d.hub.Health(), now.Unix())
			most := 4*heard >= 3*asked
			closing, opening := d.due(now, launched)
			if !opening {
				waiting = time.Time{}
			} else if waiting.IsZero() {
				waiting = time.Now()
			}
			switch {
			case closing && most, opening && d.hub.Analysis() != nil && (most || heard > 0 && time.Since(waiting) > 12*time.Minute):
				if !d.write(ctx, closing) {
					rest = time.Now().Add(time.Hour)
					continue
				}
			case closing || opening:
				continue // not yet
			}
			launched = false
		}
	}
}

// answering counts the live feeds, and those that have delivered lately. What
// is kept inside the program always delivers, which proves nothing.
func answering(feeds []hub.Health, now int64) (asked, heard int) {
	for _, f := range feeds {
		if f.Every == 0 || f.State == "idle" || f.Own { // history, or read only while someone watches
			continue
		}
		asked++
		if fresh(f, now) {
			heard++
		}
	}
	return asked, heard
}

// due says which report should be written. The first hour of a day (UTC) is
// there to close yesterday; later, "the past 24 hours" would hold too much of
// today. Today's report is begun after a launch, or when nobody closed
// yesterday because the computer was asleep.
func (d *Desk) due(now time.Time, launched bool) (closing, opening bool) {
	_, closed := d.filed(now.AddDate(0, 0, -1))
	if now.Hour() == 0 {
		return now.Minute() >= 3 && !closed, false
	}
	begun, _ := d.filed(now)
	return false, !begun && (launched || !closed)
}

// filed says whether a day has a report, and whether that is its closing one.
func (d *Desk) filed(day time.Time) (any, final bool) {
	b, _ := d.env.Store.Report(day.Format(time.DateOnly))
	var r Report
	return b != nil, json.Unmarshal(b, &r) == nil && r.Final
}

// Stop ends the local model if one is running.
func (d *Desk) Stop() {
	d.mu.Lock()
	ai := d.ai
	d.mu.Unlock()
	if ai != nil {
		ai.stop()
	}
}

// write makes a report and tells whether that worked. What goes wrong in here
// must not end the whole program.
func (d *Desk) write(ctx context.Context, closing bool) bool {
	err := model.Guard(func() error { d.make(ctx, closing); return nil })
	if err != nil {
		d.log("no report was written, because of an error in GIOS itself: %v", err)
		d.phase(false, "", fmt.Errorf("no report was written, because of an error in GIOS itself: %w", err))
	}
	return err == nil
}

func (d *Desk) make(ctx context.Context, closing bool) {
	began := time.Now()
	d.phase(true, "Gathering facts", nil)
	ai := d.writer()
	now := d.env.Now().UTC()
	day := now
	if closing {
		day = now.AddDate(0, 0, -1)
	}
	facts := gather(ctx, d.hub, d.env, now.Unix())
	r := Compose(facts)
	r.Day, r.At, r.From, r.Final = day.Format(time.DateOnly), now.Unix(), now.Unix()-86400, closing
	var trouble error
	if ai != nil {
		if err := ai.rewrite(ctx, r, func(s string) { d.phase(true, s, nil) }); err != nil {
			d.log("local AI writer: %v; the rule-based text stands", err)
			trouble = fmt.Errorf("the AI writer did not take part in the latest report: %w", err)
		}
	}
	r.Seconds = time.Since(began).Seconds()
	b, err := json.Marshal(r)
	if err == nil {
		err = d.env.Store.PutReport(r.Day, r.At, b)
	}
	if err != nil {
		trouble = fmt.Errorf("the latest report could not be saved: %w", err)
		d.log("filing the report: %v", err)
	}
	d.phase(false, "", trouble)
	if err == nil {
		writer := "from the facts alone"
		if r.Writer == "local-ai" {
			writer = fmt.Sprintf("with the local AI, %d sentences refused", len(r.Dropped))
		}
		d.hub.Journal.Addf("report", journal.Note, "", "page:report", "Report for %s written %s: %d facts, %.1f s", day.Format("2 January"), writer, len(r.Facts), r.Seconds)
	}
	d.hub.Push("report", map[string]any{"day": r.Day, "at": r.At})
}

// Compose writes the report from facts alone.
func Compose(facts []Fact) *Report {
	r := &Report{Writer: "rules", Facts: facts, Dropped: []Reject{}, Summary: []Line{}}
	by := map[string][]Fact{}
	for _, f := range facts {
		by[f.Topic] = append(by[f.Topic], f)
	}
	for _, t := range Topics {
		s := Section{ID: t.ID, Title: t.Title, Writer: "rules", Lines: []Line{}}
		for _, f := range by[t.ID] {
			s.Lines = append(s.Lines, Line{Text: f.Text, Cites: []string{f.ID}})
		}
		if len(s.Lines) > 0 {
			r.Sections = append(r.Sections, s)
		}
	}
	for _, f := range lead(facts, 6) {
		r.Level = max(r.Level, f.Level)
		r.Summary = append(r.Summary, Line{Text: f.Text, Cites: []string{f.ID}})
	}
	return r
}

// lead picks the facts that belong at the top: the most serious first, but
// never more than two from one topic, so one busy field cannot hide the rest.
func lead(facts []Fact, n int) []Fact {
	var keys []Fact
	for _, f := range facts {
		if f.key {
			keys = append(keys, f)
		}
	}
	sort.SliceStable(keys, func(i, j int) bool { return keys[i].Level > keys[j].Level })
	used := map[string]int{}
	var out []Fact
	for _, f := range keys {
		if len(out) < n && used[f.Topic] < 2 {
			used[f.Topic]++
			out = append(out, f)
		}
	}
	return out
}

// checkFacts makes sure the evidence itself respects the causation rule.
func checkFacts(facts []Fact) error {
	for _, f := range facts {
		if err := correlate.CheckLanguage(f.Text); err != nil {
			return fmt.Errorf("%s: %w", f.ID, err)
		}
	}
	return nil
}
