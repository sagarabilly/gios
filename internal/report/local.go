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

func (l *local) start(ctx context.Context) (string, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	threads := max(2, min(8, runtime.NumCPU()*2/5))
	cmd := exec.Command(l.bin, "-m", l.model, "--host", "127.0.0.1", "--port", fmt.Sprint(port), "-c", "6144", "-t", fmt.Sprint(threads), "-np", "1", "--no-webui", "--reasoning-budget", "0")
	cmd.Dir = filepath.Dir(l.bin)
	background(cmd)
	var tail tailBuffer
	cmd.Stdout, cmd.Stderr = &tail, &tail
	if err := cmd.Start(); err != nil {
		return "", err
	}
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

const house = `You write a daily global situation report for a monitoring centre. You receive numbered facts. Rewrite them as short, plain, professional prose.

Rules:
- Use only the facts given. Add nothing, even if you know more.
- Every sentence ends with the number of each fact it uses, in square brackets, before the full stop. Example: Two strong earthquakes struck off Japan [S2, S3].
- Copy every number and place name exactly as written.
- Never say or suggest that one event caused, triggered, led to or explains another. Describe timing only.
- Each sentence covers one or two facts. No headings, lists, greetings or closing remarks.`

// rewrite replaces the rule-based text with the model's wording wherever the
// model's sentences survive the checks. The facts never change.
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
	all := map[string]Fact{}
	for _, f := range r.Facts {
		all[f.ID] = f
	}
	write := func(facts []Fact, task string, most int) ([]Line, error) {
		var b strings.Builder
		b.WriteString(task + "\n\nFacts:\n")
		for _, f := range facts {
			fmt.Fprintf(&b, "[%s] %s\n", f.ID, f.Text)
		}
		answer, err := ask(ctx, base, house, b.String(), most)
		if err != nil {
			return nil, err
		}
		allowed := map[string]Fact{}
		for _, f := range facts {
			allowed[f.ID] = f
		}
		var good []Line
		for _, s := range sentences(answer) {
			line, err := verify(s, allowed)
			if err != nil {
				r.Dropped = append(r.Dropped, Reject{line.Text, err.Error()})
				continue
			}
			good = append(good, line)
		}
		r.Kept += len(good)
		return good, nil
	}
	covers := func(lines []Line, facts []Fact) bool {
		used := map[string]bool{}
		for _, x := range lines {
			for _, c := range x.Cites {
				used[c] = true
			}
		}
		for _, f := range facts { // nothing serious may go missing in the rewrite
			if f.Level >= 2 && !used[f.ID] {
				return false
			}
		}
		return len(used)*2 >= len(facts)
	}
	wrote := false
	for i := range r.Sections {
		s := &r.Sections[i]
		if s.ID == "links" || s.ID == "gaps" { // the engine's exact wording stands
			continue
		}
		var facts []Fact
		for _, f := range r.Facts {
			if f.Topic == s.ID {
				facts = append(facts, f)
			}
		}
		phase(fmt.Sprintf("Writing: %s", s.Title))
		lines, err := write(facts, "Write the section \""+s.Title+"\" in 2 to 6 sentences.", 420)
		if err != nil {
			return err
		}
		if covers(lines, facts) {
			s.Lines, s.Writer, wrote = lines, "local-ai", true
		}
	}
	phase("Writing the summary")
	top := lead(r.Facts, 7)
	lines, err := write(top, "Write the opening summary in 3 to 5 sentences, most serious first.", 380)
	if err != nil {
		return err
	}
	if covers(lines, top) {
		r.Summary, wrote = lines, true
	}
	if wrote {
		r.Writer, r.Model = "local-ai", l.name
	}
	return nil
}
