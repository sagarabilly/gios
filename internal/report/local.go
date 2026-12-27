package report

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// local drives an optional language model on this computer through llama.cpp.
// It runs only while a report is being written and listens on loopback only.
type local struct {
	bin, model, name string
	log              func(string, ...any)
	mu               sync.Mutex
	cmd              *exec.Cmd
}

// findLocal looks for what scripts/get-model.ps1 puts in dir.
func findLocal(dir string, logf func(string, ...any)) *local {
	bin := ""
	exe := "llama-server"
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	if p := filepath.Join(dir, "llama", exe); exists(p) {
		bin = p
	}
	models, _ := filepath.Glob(filepath.Join(dir, "model", "*.gguf"))
	if bin == "" || len(models) == 0 {
		return nil
	}
	return &local{bin: bin, model: models[0], name: strings.TrimSuffix(filepath.Base(models[0]), ".gguf"), log: logf}
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func (l *local) stop() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.cmd != nil && l.cmd.Process != nil {
		_ = l.cmd.Process.Kill()
		_ = l.cmd.Wait()
	}
	l.cmd = nil
}

// roomy is how much memory must be free before the model starts. It takes 3.1
// GB, and a report nobody asked for must not leave other programs short.
const roomy = 5 << 30

var freeMemory = available // the tests pretend

func (l *local) start(ctx context.Context) (string, error) {
	if free := freeMemory(); free > 0 && free < roomy {
		return "", fmt.Errorf("only %.1f GB of memory was free, too little to start it", float64(free)/(1<<30))
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	threads := max(2, min(8, runtime.NumCPU()*2/5))
	cmd := exec.Command(l.bin, "-m", l.model, "--host", "127.0.0.1", "--port", fmt.Sprint(port), "-c", "4096", "-t", fmt.Sprint(threads), "-np", "1", "--no-webui", "--reasoning-budget", "0",
		"-cram", "0", "-lm", "none") // no prompt cache and no second copy of the model in memory
	cmd.Dir = filepath.Dir(l.bin)
	background(cmd)
	var tail tailBuffer
	cmd.Stdout, cmd.Stderr = &tail, &tail
	if err := cmd.Start(); err != nil {
		return "", err
	}
	tie(cmd.Process)
	l.mu.Lock()
	l.cmd = cmd
	l.mu.Unlock()
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	c := http.Client{Timeout: 2 * time.Second}
	for deadline := time.Now().Add(2 * time.Minute); time.Now().Before(deadline); {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if r, err := c.Get(base + "/health"); err == nil {
			r.Body.Close()
			if r.StatusCode == http.StatusOK {
				return base, nil
			}
		}
		time.Sleep(400 * time.Millisecond)
	}
	return "", fmt.Errorf("the model did not start: %s", tail.String())
}

// tailBuffer keeps the end of a program's output for error messages.
type tailBuffer struct {
	mu sync.Mutex
	b  []byte
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.b = append(t.b, p...)
	if len(t.b) > 600 {
		t.b = t.b[len(t.b)-600:]
	}
	return len(p), nil
}

func (t *tailBuffer) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.b)
}

func ask(ctx context.Context, base, system, user string, most int) (string, error) {
	body, err := json.Marshal(map[string]any{
		"messages":    []map[string]string{{"role": "system", "content": system}, {"role": "user", "content": user}},
		"temperature": 0.2, "top_p": 0.9, "max_tokens": most, "seed": 7,
		"chat_template_kwargs": map[string]any{"enable_thinking": false},
	})
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return "", err
	}
	var d struct {
		Choices []struct {
			Message struct{ Content string }
		}
	}
	if json.Unmarshal(raw, &d) != nil || len(d.Choices) == 0 {
		return "", errors.New("unexpected answer from the model")
	}
	return d.Choices[0].Message.Content, nil
}

const house = `You write a daily global situation report for a monitoring centre. You receive numbered facts. Turn them into short, plain, professional prose.

Rules:
- Use only the facts given and reuse their own words. Add nothing, even if you know more.
- Use every fact once. Each sentence covers one or two facts.
- End every sentence with the numbers of the facts it uses in square brackets, before the full stop. Example: Two strong earthquakes struck off Japan [S2, S3].
- Copy every figure exactly and keep it next to the place or thing it belongs to.
- Never say or suggest that one event caused, triggered, led to or explains another.
- No headings, lists, greetings, advice or closing remarks.`

// rewrite replaces the rule-based text with the model's wording wherever a
// sentence survives the checks. The facts never change, and none goes missing.
func (l *local) rewrite(ctx context.Context, r *Report, phase func(string)) error {
	if err := checkFacts(r.Facts); err != nil {
		return err
	}
	phase("Starting the local model")
	base, err := l.start(ctx)
	defer l.stop()
	if err != nil {
		return err
	}
	write := func(facts []Fact, task string) ([]Line, error) {
		var b strings.Builder
		b.WriteString(task + "\n\nFacts:\n")
		allowed := map[string]Fact{}
		for _, f := range facts {
			allowed[f.ID] = f
			fmt.Fprintf(&b, "[%s] %s\n", f.ID, f.Text)
		}
		answer, err := ask(ctx, base, house, b.String(), 120+70*len(facts))
		if err != nil {
			return nil, err
		}
		good, bad := review(answer, allowed)
		r.Kept += len(good)
		r.Dropped = append(r.Dropped, bad...)
		return good, nil
	}
	wrote := false
	for i := range r.Sections {
		s := &r.Sections[i]
		if s.ID == "links" || s.ID == "gaps" || s.ID == "trade" { // exact wording: the engine's, and prices that could be turned upside down
			continue
		}
		var facts []Fact
		for _, f := range r.Facts {
			if f.Topic == s.ID {
				facts = append(facts, f)
			}
		}
		phase("Writing: " + s.Title)
		lines, err := write(facts, fmt.Sprintf("Rewrite these facts as the report's paragraph on %s.", strings.ToLower(s.Title[:1])+s.Title[1:]))
		if err != nil {
			return err
		}
		if len(lines) > 0 {
			s.Lines, s.Writer, wrote = complete(lines, facts), "local-ai", true
		}
	}
	phase("Writing the summary")
	top := lead(r.Facts, 7)
	lines, err := write(top, "Rewrite these facts as the opening paragraph of the report.")
	if err != nil {
		return err
	}
	if len(lines) > 0 {
		r.Summary, wrote = complete(lines, top), true
	}
	if wrote {
		r.Writer, r.Model = "local-ai", l.name
	}
	return nil
}

// review sorts a model's answer into sentences fit to publish and refusals.
func review(answer string, facts map[string]Fact) (good []Line, bad []Reject) {
	kept := false // whether the sentence before was published
	for _, s := range sentences(answer) {
		if heading(s) {
			continue
		}
		line, err := verify(s, facts)
		if err == nil && !kept && pronoun.MatchString(line.Text) {
			err = errors.New("refers to a sentence that was left out")
		}
		if kept = err == nil; kept {
			good = append(good, line)
		} else {
			bad = append(bad, Reject{line.Text, err.Error()})
		}
	}
	return good, bad
}

// heading spots a section title the model repeated although it was told not to.
func heading(s string) bool {
	s = strings.ToLower(strings.Trim(s, " :.*#"))
	for _, t := range Topics {
		if s == strings.ToLower(t.Title) {
			return true
		}
	}
	return false
}

// complete adds every fact the model passed over in its own wording, so a
// rewrite can never hide anything, and keeps the order of the facts.
func complete(lines []Line, facts []Fact) []Line {
	at, used := map[string]int{}, map[string]bool{}
	for i, f := range facts {
		at[f.ID] = i
	}
	for _, l := range lines {
		for _, c := range l.Cites {
			used[c] = true
		}
	}
	for _, f := range facts {
		if !used[f.ID] {
			lines = append(lines, Line{Text: f.Text, Cites: []string{f.ID}})
		}
	}
	sort.SliceStable(lines, func(i, j int) bool { return at[lines[i].Cites[0]] < at[lines[j].Cites[0]] })
	return lines
}
