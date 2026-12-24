// Command gios runs the Global Intelligence Overseer System: one program that
// gathers public data, looks for relationships and shows the result in its
// own window. Closing the window stops it.
package main

import (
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
	"syscall"
	"time"

	"gios/internal/api"
	"gios/internal/egress"
	"gios/internal/geo"
	"gios/internal/hub"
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
	flag.Parse()
	if err := run(*port, *data, *models, *serve); err != nil {
		if !*serve {
			complain(err.Error())
		}
		log.Fatal(err)
	}
}

func run(port int, data, models string, serve bool) error {
	if err := os.MkdirAll(data, 0o755); err != nil {
		return fmt.Errorf("GIOS cannot write to its data folder %s. Move the program to a folder of your own, such as Documents. (%w)", data, err)
	}
	ln, url, err := listen(port)
	if err != nil {
		return err
	}
	if ln == nil { // a second launch just opens another view
		window(url, data)
		return nil
	}
	logFile := filepath.Join(data, "gios.log")
	if st, err := os.Stat(logFile); err == nil && st.Size() > 4<<20 {
		_ = os.Rename(logFile, logFile+".old")
	}
	if f, err := os.OpenFile(logFile, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		defer f.Close()
		log.SetOutput(io.MultiWriter(f, quiet{os.Stderr}))
	}
	log.SetFlags(log.LstdFlags)

	g, err := geo.Load()
	if err != nil {
		return err
	}
	st, err := store.Open(filepath.Join(data, "gios.db"))
	if err != nil {
		return err
	}
	defer st.Close()
	key := os.Getenv("NASA_API_KEY")
	if key == "" {
		key = "DEMO_KEY"
	}
	env := &sources.Env{HTTP: egress.New(), Geo: g, Store: st, Now: time.Now, NASA: key}
	h := hub.New(env, log.Printf)
	h.RestoreBudget()
	if err := h.Load(context.Background()); err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	desk := report.NewDesk(h, env, models, log.Printf)
	cache := filepath.Join(data, "tiles")
	s := &api.Server{Hub: h, Env: env, Desk: desk, UI: web.Files(), Cache: cache, Log: log.Printf}
	srv := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second, BaseContext: func(net.Listener) context.Context { return ctx }}
	go func() {
		if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
			log.Printf("server: %v", err)
			stop()
		}
	}()
	log.Printf("GIOS is running at %s", url)

	finished := make(chan struct{})
	go func() { h.Run(ctx); close(finished) }()
	go desk.Run(ctx)
	go func() {
		if n := api.TrimCache(cache, 800<<20); n > 0 {
			log.Printf("freed %d MB of old tiles", n>>20)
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
	log.Print("stopping")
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

// quiet swallows write errors: a program started by double-click has no
// console to write to.
type quiet struct{ w io.Writer }

func (q quiet) Write(b []byte) (int, error) { _, _ = q.w.Write(b); return len(b), nil }

// listen takes the wanted port, or one of the next few if another program has
// it. No listener and no error means that GIOS is running there already.
func listen(port int) (net.Listener, string, error) {
	var first error
	for p := port; p < port+10; p++ {
		addr := fmt.Sprintf("127.0.0.1:%d", p)
		url := "http://" + addr + "/"
		ln, err := net.Listen("tcp", addr)
		if err == nil || alreadyRunning(url) {
			return ln, url, nil
		}
		if first == nil {
			first = err
		}
	}
	return nil, "", fmt.Errorf("ports %d to %d are all taken by other programs. (%w)", port, port+9, first)
}

func alreadyRunning(url string) bool {
	c := http.Client{Timeout: 8 * time.Second} // it may still be starting
	r, err := c.Get(url + "api/boot")
	if err != nil {
		return false
	}
	defer r.Body.Close()
	var b struct{ App string }
	return json.NewDecoder(r.Body).Decode(&b) == nil && b.App == "gios"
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
		"--disable-extensions", "--disable-sync", "--disable-background-networking", "--disable-background-mode", "--autoplay-policy=no-user-gesture-required")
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
