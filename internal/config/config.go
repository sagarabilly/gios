// Package config is gios.cfg: a small text file for what the owner of this
// computer may change by hand. The window writes to the same file, so there is
// one place to look, and notes and lines that GIOS does not know stay as they are.
package config

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
)

const first = `# Settings of GIOS
#
# Change a line, save the file, and GIOS follows within a few seconds.
# Lines that begin with # are notes. To start afresh, delete the file and
# start GIOS again.
#
# Everything works without a key. Each of these is free and adds something.
# A key is sent only to the service it belongs to. Keep this file to yourself.
`

// Service is a source that gives a key of their own to whoever asks.
type Service struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	Adds  string `json:"adds"`
	Home  string `json:"home"` // where to get the key
	Feed  string `json:"feed"`
}

// Services are all of them, in the order of the file.
var Services = []Service{
	{"finnhub", "Finnhub", "Prices of the shares themselves from US exchanges, in place of tokens that follow them.", "https://finnhub.io/register", "finnhub"},
	{"aisstream", "aisstream.io", "Ships on most coasts of the world, live.", "https://aisstream.io/", "ships-world"},
	{"nasa", "NASA", "Solar eruptions sooner. Without it GIOS uses the key that everybody shares.", "https://api.nasa.gov/", "donki"},
}

var shape = regexp.MustCompile(`^[A-Za-z0-9_-]{16,100}$`)

var (
	ErrUnknown = errors.New("GIOS has no use for this key")
	ErrShape   = errors.New("this does not look like a key: it should be 16 to 100 letters and digits without spaces")
)

func known(name string) bool {
	return slices.ContainsFunc(Services, func(s Service) bool { return s.Name == name })
}

// File is the settings file as it was last read.
type File struct {
	Path string
	mu   sync.Mutex
	text []byte
}

// Open reads the file, or writes a first one that explains itself.
func Open(path string) (*File, error) {
	f := &File{Path: path}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		var s strings.Builder
		s.WriteString(first)
		for _, x := range Services {
			s.WriteString("\n# " + x.Title + ": " + x.Adds + "\n# Free key: " + x.Home + "\n" + x.Name + ".key =\n" + x.Name + ".use = yes\n")
		}
		return f, f.write([]byte(s.String()))
	}
	f.text = b
	return f, err
}

// write replaces the file in one step, so that it is never half there.
func (f *File) write(b []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(f.Path), "gios-*.tmp") // readable by its owner only
	if err != nil {
		return err
	}
	_, err = tmp.Write(b)
	if err = errors.Join(err, tmp.Close()); err == nil {
		err = os.Rename(tmp.Name(), f.Path)
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	f.text = b
	return nil
}

// Reload reads the file again and tells which services have changed. An editor
// may be writing it just now, so a file that is missing or empty changes nothing.
func (f *File) Reload() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	b, err := os.ReadFile(f.Path)
	if err != nil || len(b) == 0 || bytes.Equal(b, f.text) {
		return nil
	}
	was := f.text
	f.text = b
	var out []string
	for _, s := range Services {
		if key(was, s.Name) != key(b, s.Name) {
			out = append(out, s.Name)
		}
	}
	return out
}

func split(line string) (name, value string, ok bool) {
	line = strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
	if line == "" || line[0] == '#' {
		return "", "", false
	}
	name, value, ok = strings.Cut(line, "=")
	return strings.ToLower(strings.TrimSpace(name)), strings.Trim(strings.TrimSpace(value), `"'`), ok
}

// value is the last word on a name, as in most such files.
func value(text []byte, name string) (v string) {
	for line := range strings.Lines(string(text)) {
		if n, x, ok := split(line); ok && n == name {
			v = x
		}
	}
	return v
}

func used(text []byte, name string) bool {
	switch strings.ToLower(value(text, name+".use")) {
	case "no", "off", "false", "0":
		return false
	}
	return true
}

func key(text []byte, name string) string {
	if k := value(text, name+".key"); used(text, name) && shape.MatchString(k) {
		return k
	}
	return ""
}

// Key is the key of a service, or nothing if there is none or it is switched off.
func (f *File) Key(name string) string {
	if f == nil {
		return ""
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return key(f.text, name)
}

// set changes a line where it stands, or adds it at the end.
func (f *File) set(name, v string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if b, err := os.ReadFile(f.Path); err == nil && len(b) > 0 {
		f.text = b // what was typed there a moment ago must not be lost
	}
	end := "\n"
	if bytes.Contains(f.text, []byte("\r\n")) {
		end = "\r\n"
	}
	line, found := strings.TrimSpace(name+" = "+v)+end, false
	var out strings.Builder
	for l := range strings.Lines(string(f.text)) {
		if n, _, ok := split(l); ok && n == name {
			if found {
				continue
			}
			l, found = line, true
		}
		out.WriteString(l)
	}
	if !found {
		if s := out.String(); s != "" && !strings.HasSuffix(s, "\n") {
			out.WriteString(end)
		}
		out.WriteString(line)
	}
	return f.write([]byte(out.String()))
}

// SetKey keeps a key, or forgets it when it is empty. A new key is also used.
func (f *File) SetKey(name, v string) error {
	v = strings.TrimSpace(v)
	if !known(name) {
		return ErrUnknown
	}
	if v != "" && !shape.MatchString(v) {
		return ErrShape
	}
	if err := f.set(name+".key", v); err != nil || v == "" {
		return err
	}
	return f.Use(name, true)
}

// Use switches a service on or off and leaves its key where it is.
func (f *File) Use(name string, on bool) error {
	if !known(name) {
		return ErrUnknown
	}
	return f.set(name+".use", map[bool]string{true: "yes", false: "no"}[on])
}

// State is what the window may know. The keys themselves are not in it.
type State struct {
	Service
	Kept    bool   `json:"kept"`
	Used    bool   `json:"used"`
	Problem string `json:"problem,omitempty"`
}

// List describes every service.
func (f *File) List() []State {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []State{}
	for _, s := range Services {
		k := value(f.text, s.Name+".key")
		x := State{Service: s, Kept: k != "", Used: used(f.text, s.Name)}
		if x.Kept && !shape.MatchString(k) {
			x.Problem = "The key in the file is not used: it should be 16 to 100 letters and digits without spaces."
		}
		out = append(out, x)
	}
	return out
}
