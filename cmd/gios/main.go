// Command gios runs the Global Intelligence Overseer System: one program that
// gathers public data, looks for relationships and shows the result in its
// own window. Closing the window stops it.
package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"gios/internal/api"
	"gios/internal/config"
	"gios/internal/egress"
	"gios/internal/geo"
	"gios/internal/hub"
	"gios/internal/journal"
	"gios/internal/radio"
	"gios/internal/report"
	"gios/internal/sources"
	"gios/internal/store"
	"gios/web"
)

func main() {
	exe, _ := os.Executable()
	port := flag.Int("port", 4600, "local port")
	data := flag.String("data", filepath.Join(filepath.Dir(exe), "data"), "folder for the database, tile cache and log")
	models := flag.String("runtime", filepath.Join(filepath.Dir(exe), "runtime"), "folder with the optional local AI writer")
	serve := flag.Bool("serve", false, "keep running without opening a window")
	only := flag.String("only", "", "run only these feeds, by their ids with commas between, while working on one")
	flag.Parse()
	if *only != "" {
		sources.Only(strings.Split(*only, ","))
	}
	if err := run(*port, *data, *models, *serve); err != nil {
		if !*serve {
			complain(err.Error())
		}
		log.Fatal(err)
	}
}

const unwritable = "GIOS cannot write to its data folder %s. Move the program to a folder of your own, such as Documents. (%w)"

func run(port int, data, models string, serve bool) (failed error) {
	if err := os.MkdirAll(data, 0o755); err != nil {
		return fmt.Errorf(unwritable, data, err)
	}
	ln, url, there, err := listen(port)
	if err != nil {
		return err
	}
	build := stamp()
	switch {
	case there == nil:
	case serve:
		return fmt.Errorf("GIOS %s is already running at %s. Stop it first.", there.Version, url)
	case there.Version == api.Version && there.Build == build: // a second launch just opens another view
		window(url, data)
		return nil
	default: // the window would show the other one, and an update would seem to change nothing
		news := fmt.Sprintf("GIOS %s is still running, and this is GIOS %s.", there.Version, api.Version)
		if there.Version == api.Version {
			news = fmt.Sprintf("Another build of GIOS %s is still running.", api.Version)
		}
		if !asks {
			return errors.New(news + " Stop it, then start this one again.")
		}
		if !ask(news + " Its window may be closed already.\n\nStop it and start this one?\n\nIf you choose No, you will see the one that is running.") {
			window(url, data)
			return nil
		}
		if err := dismiss(url, there.port); err != nil {
			return fmt.Errorf("The other GIOS could not be stopped. End it in the Task Manager or restart the computer, then start this one again. (%w)", err)
		}
		if ln, url, there, err = listen(port); err != nil {
			return err
		} else if there != nil {
			return fmt.Errorf("Yet another GIOS is running at %s.", url)
		}
	}
	logFile := filepath.Join(data, "gios.log")
	if st, err := os.Stat(logFile); err == nil && st.Size() > 4<<20 {
		_ = os.Rename(logFile, logFile+".old")
	}
	if f, err := os.OpenFile(logFile, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		log.SetOutput(io.MultiWriter(f, quiet{os.Stderr}))
		defer func() {
			if failed != nil {
				log.Print(failed)
			}
			log.SetOutput(io.Discard) // main has the last word on the screen
			f.Close()
		}()
	}
	log.SetFlags(log.LstdFlags)

	g, err := geo.Load()
	if err != nil {
		return err
	}
	key := os.Getenv("NASA_API_KEY")
	if key == "" {
		key = "DEMO_KEY"
	}
	env := &sources.Env{HTTP: egress.New(), Geo: g, Now: time.Now, NASA: key}
	h, err := remember(env, filepath.Join(data, "gios.db"))
	if errors.Is(err, errDamaged) {
		return err
	} else if err != nil {
		return fmt.Errorf(unwritable, data, err)
	}
	defer env.Store.Close()
	if env.Config, err = config.Open(filepath.Join(data, "gios.cfg")); err != nil { // only the optional keys depend on it
		log.Printf("the settings file cannot be used: %v", err)
	}
	if err := env.MoveKeys(); err != nil {
		log.Printf("the key of an older version cannot be moved: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	book, err := journal.Open(env.Store, env.Now)
	if err != nil {
		log.Printf("the journal cannot be read: %v", err) // the instruments work without it
	}
	h.Journal = book
	defer book.Flush()
	both := func(cat string, level int) func(string, ...any) {
		return func(format string, args ...any) {
			log.Printf(format, args...)
			book.Addf(cat, level, "", "", format, args...)
		}
	}
	say := both("system", journal.Note)
	desk := report.NewDesk(h, env, models, both("report", journal.Caution))
	player := radio.New(env, book)
	player.Show = func(p radio.Playing) { h.Push("playing", p) }
	cache := filepath.Join(data, "tiles")
	s := &api.Server{Hub: h, Env: env, Desk: desk, Radio: player, UI: web.Files(), Cache: cache, DB: filepath.Join(data, "gios.db"), Build: build, Quit: stop, Edit: edit, Log: log.Printf}
	srv := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second, BaseContext: func(net.Listener) context.Context { return ctx }}
	go func() {
		if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
			log.Printf("server: %v", err)
			stop()
		}
	}()
	say("GIOS %s is running at %s", api.Version, url)

	finished := make(chan struct{})
	go func() { h.Run(ctx); close(finished) }()
	go desk.Run(ctx)
	go func() { // whoever edits the file by hand should not need to start again
		tick := time.NewTicker(2 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if l := env.Config.Reload(); len(l) > 0 {
					say("gios.cfg has changed for %s", strings.Join(l, ", "))
					s.Rekey(l)
				}
			}
		}
	}()
	go book.Run(ctx, func(l []journal.Entry) { h.Push("log", l) })
	go func() {
		if n := api.TrimCache(cache, 800<<20); n > 0 {
			say("freed %d MB of old tiles", n>>20)
		}
	}()
	if !serve {
		go func() {
			alone(window(url, data), h.Watched)
			say("the window was closed")
			stop()
		}()
	}
	<-ctx.Done()
	say("stopping")
	bye, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	_ = srv.Shutdown(bye)
	desk.Stop()
	select {
	case <-finished:
	case <-time.After(8 * time.Second):
	}
	log.Print("stopped")
	return nil
}

var errDamaged = errors.New("the database is damaged")

// remember opens the record of past events. A damaged one is set aside and a
// new one begins, since nearly all of it can be downloaded again.
func remember(env *sources.Env, path string) (*hub.Hub, error) {
	h, err := load(env, path)
	if !store.Damaged(err) {
		return h, err
	}
	log.Printf("the record is damaged: %v", err)
	old, err := store.SetAside(path, time.Now())
	if err != nil {
		return nil, fmt.Errorf("%w and could not be set aside. Rename or delete %s and start GIOS again. (%v)", errDamaged, path, err)
	}
	log.Printf("it was set aside as %s and a new one begins", old)
	return load(env, path)
}

func load(env *sources.Env, path string) (*hub.Hub, error) {
	st, err := store.Open(path)
	if err != nil {
		return nil, err
	}
	env.Store = st
	if err := env.Recall(); err != nil { // only the first twelve countries are watched then
		log.Printf("the added countries cannot be read: %v", err)
	}
	h := hub.New(env, log.Printf)
	h.RestoreBudget()
	if err := h.Load(context.Background()); err != nil {
		st.Close()
		return nil, err
	}
	return h, nil
}

// quiet swallows write errors: a program started by double-click has no
// console to write to.
type quiet struct{ w io.Writer }

func (q quiet) Write(b []byte) (int, error) { _, _ = q.w.Write(b); return len(b), nil }

// stamp tells this build from another one of the same version.
func stamp() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	st, err := os.Stat(exe)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%x-%x", st.Size(), st.ModTime().Unix())
}

// other is a GIOS that is running already.
type other struct {
	App, Version, Build string
	port                int
}

// listen takes the wanted port, or one of the next few if another program has
// it. If GIOS itself is running there, it returns that one instead.
func listen(port int) (ln net.Listener, url string, there *other, err error) {
	var first error
	for p := port; p < port+10; p++ {
		addr := fmt.Sprintf("127.0.0.1:%d", p)
		url := "http://" + addr + "/"
		ln, err := net.Listen("tcp", addr)
		if err == nil {
			return ln, url, nil, nil
		}
		if o := running(url); o != nil {
			o.port = p
			return nil, url, o, nil
		}
		if first == nil {
			first = err
		}
	}
	return nil, "", nil, fmt.Errorf("ports %d to %d are all taken by other programs. (%w)", port, port+9, first)
}

// running tells which GIOS answers at an address, or nothing if none does.
func running(url string) *other {
	c := http.Client{Timeout: 8 * time.Second} // it may still be starting
	r, err := c.Get(url + "api/boot")
	if err != nil {
		return nil
	}
	defer r.Body.Close()
	var o other
	if json.NewDecoder(r.Body).Decode(&o) != nil || o.App != "gios" {
		return nil
	}
	o.Version = cmp.Or(o.Version, "1") // the first release did not say
	return &o
}

// quit asks the GIOS at an address to save its work and stop.
func quit(url string) error {
	q, err := http.NewRequest(http.MethodPost, url+"api/quit", nil)
	if err != nil {
		return err
	}
	q.Header.Set("X-GIOS", "1")
	c := http.Client{Timeout: 5 * time.Second}
	r, err := c.Do(q)
	if err != nil {
		return err
	}
	r.Body.Close()
	if r.StatusCode != http.StatusNoContent {
		return errors.New(r.Status)
	}
	return nil
}

// edit opens a text file in an editor.
func edit(path string) error {
	path, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	switch runtime.GOOS {
	case "windows":
		return exec.Command("notepad.exe", path).Start()
	case "darwin":
		return exec.Command("open", "-t", path).Start()
	}
	return exec.Command("xdg-open", path).Start()
}

// window opens GIOS in an app-style browser window with a profile of its own,
// so extensions and personal tabs stay out of it. It returns the folder of that
// profile, or nothing if it had to ask the usual browser.
func window(url, data string) (profile string) {
	var found string
	for _, p := range browsers() {
		if _, err := os.Stat(p); err == nil {
			found = p
			break
		}
	}
	if found == "" {
		open := map[string][]string{"windows": {"rundll32", "url.dll,FileProtocolHandler"}, "darwin": {"open"}}[runtime.GOOS]
		if open == nil {
			open = []string{"xdg-open"}
		}
		if err := exec.Command(open[0], append(open[1:], url)...).Start(); err != nil {
			log.Printf("open %s in a browser to see GIOS", url)
		}
		return ""
	}
	profile, _ = filepath.Abs(filepath.Join(data, "window"))
	cmd := exec.Command(found, "--app="+url, "--user-data-dir="+profile, "--no-first-run", "--no-default-browser-check", "--start-maximized",
		"--disable-extensions", "--disable-sync", "--disable-background-networking", "--disable-background-mode", "--autoplay-policy=no-user-gesture-required",
		"--disable-component-update") // or Edge fetches hundreds of megabytes for features that this window never uses
	if err := cmd.Start(); err != nil {
		log.Printf("window: %v", err)
	} else {
		go cmd.Wait()
	}
	return profile
}

var beat = time.Second

// alone waits until nobody has GIOS open any more. The browser that was started
// says little about that. It hands over to another process and ends if a window
// with this profile is open already, and Edge also does so when Windows runs
// GIOS in a "compatibility layer", which happens to programs it has not seen
// before. But a browser keeps its profile locked for as long as it runs.
func alone(profile string, looking func() bool) {
	for sure, quiet := false, 0; ; time.Sleep(beat) {
		held := profile != "" && locked(profile)
		sure = sure || held
		if quiet++; held || looking() {
			quiet = 0
		}
		if sure && quiet >= 5 || quiet >= 600 { // a tab of the usual browser may be asleep, so it gets ten minutes
			return
		}
	}
}

func browsers() []string {
	switch runtime.GOOS {
	case "windows":
		var out []string
		for _, root := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"), os.Getenv("LocalAppData")} {
			out = append(out, filepath.Join(root, `Microsoft\Edge\Application\msedge.exe`), filepath.Join(root, `Google\Chrome\Application\chrome.exe`))
		}
		return out
	case "darwin":
		return []string{"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", "/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge"}
	}
	return []string{"/usr/bin/google-chrome", "/usr/bin/chromium", "/usr/bin/chromium-browser", "/usr/bin/microsoft-edge"}
}
