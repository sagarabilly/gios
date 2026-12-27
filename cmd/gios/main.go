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
	if there == api.Version { // a second launch just opens another view
		window(url, data)
		return nil
	} else if there != "" { // or an update would seem to change nothing
		return fmt.Errorf("GIOS %s is still open, and this is GIOS %s. Close the window of the other one, then start this one again.", there, api.Version)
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
	s := &api.Server{Hub: h, Env: env, Desk: desk, Radio: player, UI: web.Files(), Cache: cache, DB: filepath.Join(data, "gios.db"), Log: log.Printf}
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
	go book.Run(ctx, func(l []journal.Entry) { h.Push("log", l) })
	go func() {
		if n := api.TrimCache(cache, 800<<20); n > 0 {
			say("freed %d MB of old tiles", n>>20)
		}
	}()
	if !serve {
		go func() {
			if window(url, data) {
				stop() // the window was closed
			}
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

// listen takes the wanted port, or one of the next few if another program has
// it. If GIOS itself is running there, it returns that one's version instead.
func listen(port int) (ln net.Listener, url, there string, err error) {
	var first error
	for p := port; p < port+10; p++ {
		addr := fmt.Sprintf("127.0.0.1:%d", p)
		url := "http://" + addr + "/"
		ln, err := net.Listen("tcp", addr)
		if err == nil {
			return ln, url, "", nil
		}
		if v := running(url); v != "" {
			return nil, url, v, nil
		}
		if first == nil {
			first = err
		}
	}
	return nil, "", "", fmt.Errorf("ports %d to %d are all taken by other programs. (%w)", port, port+9, first)
}

// running tells which GIOS answers at an address, or nothing if none does.
func running(url string) string {
	c := http.Client{Timeout: 8 * time.Second} // it may still be starting
	r, err := c.Get(url + "api/boot")
	if err != nil {
		return ""
	}
	defer r.Body.Close()
	var b struct{ App, Version string }
	if json.NewDecoder(r.Body).Decode(&b) != nil || b.App != "gios" {
		return ""
	}
	return cmp.Or(b.Version, "1") // the first release did not say
}

// window opens GIOS in an app-style browser window with a profile of its own,
// so extensions and personal tabs stay out of it. It returns true when that
// window has been closed, false if GIOS cannot tell.
func window(url, data string) bool {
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
		return false
	}
	profile, _ := filepath.Abs(filepath.Join(data, "window"))
	began := time.Now()
	cmd := exec.Command(found, "--app="+url, "--user-data-dir="+profile, "--no-first-run", "--no-default-browser-check", "--start-maximized",
		"--disable-extensions", "--disable-sync", "--disable-background-networking", "--disable-background-mode", "--autoplay-policy=no-user-gesture-required",
		"--disable-component-update") // or Edge fetches hundreds of megabytes for features that this window never uses
	if err := cmd.Run(); err != nil {
		log.Printf("window: %v", err)
	}
	return time.Since(began) > 5*time.Second // a quick exit means it handed over to a running browser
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
