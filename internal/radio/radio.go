// Package radio plays public radio inside GIOS. It has two lists: stations whose
// own stream was found and played by hand, and the open community directory
// Radio Browser for every other country.
//
// The page asks for a station by its identifier, never by address, so nothing
// on a web page can make GIOS open a stream that is not on one of the lists.
// A station is contacted only while someone listens to it.
package radio

import (
	"bufio"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"gios/internal/egress"
	"gios/internal/journal"
	"gios/internal/sources"
)

//go:embed stations.json
var embedded []byte

// Station is one station as the interface sees it. The stream address stays
// here; the page is told only which host would be contacted.
type Station struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	ISO3  string `json:"iso3"`
	Place string `json:"place,omitempty"`
	Lang  string `json:"lang,omitempty"`
	About string `json:"about,omitempty"`
	Home  string `json:"home,omitempty"`
	Kind  string `json:"kind"` // own: the broadcaster's stream; list: from the community directory
	Codec string `json:"codec,omitempty"`
	Rate  int    `json:"rate,omitempty"` // kbit/s
	HLS   bool   `json:"hls,omitempty"`
	Host  string `json:"host"`
	url   string
}

// Playing is the title a station announces inside its stream.
type Playing struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// Radio holds the station lists and relays streams.
type Radio struct {
	env  *sources.Env
	log  *journal.Journal
	Show func(Playing) // told about new titles
	key  []byte        // signs the pieces of a stream, for this run only

	mu     sync.Mutex
	known  map[string]Station
	lists  map[string]cachedList
	last   map[string]time.Time // station -> last request, for the log
	titles map[string]string
}

type cachedList struct {
	at   time.Time
	list []Station
}

// New prepares the player.
func New(env *sources.Env, log *journal.Journal) *Radio {
	r := &Radio{env: env, log: log, Show: func(Playing) {}, key: make([]byte, 32), known: map[string]Station{}, lists: map[string]cachedList{}, last: map[string]time.Time{}, titles: map[string]string{}}
	_, _ = rand.Read(r.key)
	for _, s := range Own() {
		r.known[s.ID] = s
	}
	return r
}

// Own is the hand-checked list.
var Own = sync.OnceValue(func() []Station {
	var raw []struct {
		Station
		URL string `json:"url"`
	}
	if err := json.Unmarshal(embedded, &raw); err != nil {
		panic("radio: " + err.Error())
	}
	out := make([]Station, len(raw))
	for i, x := range raw {
		s := x.Station
		if s.Kind == "" {
			s.Kind = "own"
		}
		s.url, s.Host = x.URL, hostOf(x.URL)
		out[i] = s
	}
	return out
})

func hostOf(s string) string {
	u, err := url.Parse(s)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// ------------------------------------------------------------- the directory

const (
	fresh = 24 * time.Hour
	most  = 90 // stations per country, the most played first
)

var (
	unfit  = regexp.MustCompile(`(?i)\bporn|\bxxx\b|\bsex\b|\berotic`)
	codecs = map[string]bool{"MP3": true, "AAC": true, "AAC+": true, "OGG": true, "OPUS": true, "FLAC": true}
	webURL = regexp.MustCompile(`^https?://[^\s"<>]+$`)
)

// Parse reads the directory's answer for one country.
func Parse(b []byte, iso3 string) ([]Station, error) {
	var in []struct {
		ID    string `json:"stationuuid"`
		Name  string
		URL   string `json:"url_resolved"`
		Home  string `json:"homepage"`
		State string
		Lang  string `json:"language"`
		Tags  string
		Codec string
		Rate  int `json:"bitrate"`
		HLS   int
		OK    int `json:"lastcheckok"`
	}
	if err := json.Unmarshal(b, &in); err != nil {
		return nil, fmt.Errorf("unexpected format: %w", err)
	}
	seen := map[string]bool{}
	out := []Station{}
	for _, x := range in {
		u, err := url.Parse(x.URL)
		name := clean(x.Name, 70)
		if err != nil || egress.CheckStream(u) != nil || x.OK != 1 || seen[x.URL] || seen[strings.ToLower(name)] || name == "" || !uuid.MatchString(x.ID) || unfit.MatchString(name+" "+x.Tags) {
			continue
		}
		if x.HLS == 0 && !codecs[strings.ToUpper(x.Codec)] {
			continue
		}
		seen[x.URL], seen[strings.ToLower(name)] = true, true
		s := Station{ID: x.ID, Name: name, ISO3: iso3, Place: clean(x.State, 40), Lang: title(clean(strings.ReplaceAll(x.Lang, ",", ", "), 40)), About: clean(strings.ReplaceAll(x.Tags, ",", ", "), 80), Kind: "list", Codec: x.Codec, Rate: x.Rate, HLS: x.HLS == 1, Host: u.Hostname(), url: x.URL}
		if webURL.MatchString(x.Home) {
			s.Home = x.Home
		}
		if out = append(out, s); len(out) == most {
			break
		}
	}
	return out, nil
}

var uuid = regexp.MustCompile(`^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

func clean(s string, n int) string {
	s = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if r < 32 || r == '<' || r == '>' || r == utf8.RuneError {
			return ' '
		}
		return sources.Visible(r)
	}, s)), " ")
	if r := []rune(s); len(r) > n {
		s = strings.TrimSpace(string(r[:n])) + "…"
	}
	return s
}

func title(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	return strings.ToUpper(string(r[0])) + string(r[1:])
}

// Stations lists a country's stations: the hand-checked first, then the
// directory. Without an answer from the directory, the last known list serves.
func (r *Radio) Stations(ctx context.Context, iso3 string) (list []Station, note string, err error) {
	list = []Station{}
	seen := map[string]bool{}
	for _, s := range Own() {
		if s.ISO3 == iso3 {
			list = append(list, s)
			seen[s.url] = true
		}
	}
	c := r.env.Geo.ByISO3(iso3)
	if c == nil || len(c.ISO2) != 2 {
		return list, "", nil
	}
	found, note, err := r.directory(ctx, iso3, c.ISO2)
	for _, s := range found {
		if !seen[s.url] {
			list = append(list, s)
		}
	}
	if len(list) > 0 {
		err = nil
	}
	return list, note, err
}

func (r *Radio) directory(ctx context.Context, iso3, iso2 string) ([]Station, string, error) {
	r.mu.Lock()
	have, ok := r.lists[iso3]
	r.mu.Unlock()
	key := "radio:" + iso3
	if !ok && r.env.Store != nil {
		if b, at, err := r.env.Store.GetKV(key); err == nil && b != nil {
			if l, err := Parse(b, iso3); err == nil {
				have = cachedList{time.Unix(at, 0), l}
				r.keep(iso3, have)
				ok = true
			}
		}
	}
	if ok && time.Since(have.at) < fresh {
		return have.list, "", nil
	}
	var last error
	for _, host := range []string{"de1", "fi1"} {
		res, err := r.env.HTTP.Get(ctx, egress.Req{Fresh: true, Timeout: 25 * time.Second, URL: "https://" + host + ".api.radio-browser.info/json/stations/bycountrycodeexact/" + url.PathEscape(iso2) + "?hidebroken=true&order=clickcount&reverse=true&limit=260"})
		if err != nil {
			last = err
			continue
		}
		l, err := Parse(res.Body, iso3)
		if err != nil {
			last = err
			continue
		}
		now := cachedList{time.Now(), l}
		r.keep(iso3, now)
		if r.env.Store != nil {
			_ = r.env.Store.SetKV(key, now.at.Unix(), res.Body)
		}
		return l, "", nil
	}
	if ok {
		return have.list, "The station directory does not answer. This is its list of " + have.at.UTC().Format("2 January") + ".", nil
	}
	return nil, "", last
}

func (r *Radio) keep(iso3 string, l cachedList) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lists[iso3] = l
	for _, s := range l.list {
		r.known[s.ID] = s
	}
}

// find resolves an identifier. The country helps after a restart, when only
// the page still remembers the station.
func (r *Radio) find(ctx context.Context, id, iso3 string) (Station, bool) {
	r.mu.Lock()
	s, ok := r.known[id]
	r.mu.Unlock()
	if !ok && uuid.MatchString(id) && r.env.Geo.ByISO3(iso3) != nil {
		_, _, _ = r.Stations(ctx, iso3)
		r.mu.Lock()
		s, ok = r.known[id]
		r.mu.Unlock()
	}
	return s, ok
}

// ------------------------------------------------------------------ playing

var errSilent = errors.New("the station sent something that is not audio")

// Play relays a station to the page.
func (r *Radio) Play(w http.ResponseWriter, q *http.Request) {
	s, ok := r.find(q.Context(), q.PathValue("id"), q.URL.Query().Get("c"))
	if !ok {
		http.Error(w, "GIOS has no such station.", http.StatusNotFound)
		return
	}
	began := time.Now()
	r.mu.Lock()
	again := time.Since(r.last[s.ID]) < time.Minute
	r.last[s.ID] = began
	r.mu.Unlock()
	fail := func(err error) {
		if q.Context().Err() != nil {
			return
		}
		r.log.Addf("radio", journal.Caution, s.Host, "page:radio", "%s does not play: %v", s.Name, err)
		http.Error(w, "The station does not answer.", http.StatusBadGateway)
	}
	res, err := r.env.HTTP.Stream(q.Context(), s.url, map[string]string{"Icy-MetaData": "1", "Accept": "*/*"})
	if err != nil {
		fail(plainError(err))
		return
	}
	defer func() { res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		fail(fmt.Errorf("it answered HTTP %d", res.StatusCode))
		return
	}
	kind := mediaType(res.Header.Get("Content-Type"))
	if s.HLS || isPlaylist(kind) || strings.HasSuffix(strings.ToLower(res.Request.URL.Path), ".m3u8") {
		b, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
		if err != nil {
			fail(err)
			return
		}
		if bytes.Contains(b, []byte("#EXT-X-")) {
			if !again {
				r.log.Addf("radio", journal.Note, s.Host, "page:radio", "Playing %s", s.Name)
			}
			r.playlist(w, b, res.Request.URL)
			return
		}
		next := firstLine(b)
		if next == "" {
			fail(errSilent)
			return
		}
		res.Body.Close()
		if res, err = r.env.HTTP.Stream(q.Context(), next, map[string]string{"Icy-MetaData": "1", "Accept": "*/*"}); err != nil {
			fail(plainError(err))
			return
		}
		kind = mediaType(res.Header.Get("Content-Type"))
	}
	if !isAudio(kind) {
		fail(errSilent)
		return
	}
	r.log.Addf("radio", journal.Note, s.Host, "page:radio", "Playing %s", s.Name)
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Cache-Control", "no-store")
	var body io.Reader = res.Body
	if n := 0; res.Header.Get("Icy-Metaint") != "" {
		if _, err := fmt.Sscan(res.Header.Get("Icy-Metaint"), &n); err == nil && n > 0 && n < 1<<20 {
			body = &icy{r: bufio.NewReader(res.Body), every: n, left: n, title: func(t string) { r.announce(s.ID, t) }}
		}
	}
	sent, err := relay(w, body)
	line := fmt.Sprintf("%s stopped after %s, %.1f MB", s.Name, time.Since(began).Round(time.Second), float64(sent)/1e6)
	if q.Context().Err() == nil && err != nil {
		r.log.Add("radio", journal.Caution, s.Host, "page:radio", line+": the connection broke")
	} else {
		r.log.Add("radio", journal.Note, s.Host, "page:radio", line)
	}
}

func (r *Radio) announce(id, t string) {
	r.mu.Lock()
	same := r.titles[id] == t
	r.titles[id] = t
	r.mu.Unlock()
	if !same {
		r.Show(Playing{id, t})
	}
}

// relay copies a stream as it arrives, without waiting for a full buffer.
func relay(w http.ResponseWriter, r io.Reader) (n int64, err error) {
	rc := http.NewResponseController(w)
	buf := make([]byte, 16<<10)
	for {
		k, err := r.Read(buf)
		if k > 0 {
			if _, e := w.Write(buf[:k]); e != nil {
				return n, nil // the listener left
			}
			n += int64(k)
			_ = rc.Flush()
		}
		if err == io.EOF {
			return n, nil
		}
		if err != nil {
			return n, err
		}
	}
}

func plainError(err error) error {
	var u *url.Error
	if errors.As(err, &u) {
		return u.Err // without the address
	}
	return err
}

func mediaType(s string) string {
	s, _, _ = strings.Cut(s, ";")
	return strings.ToLower(strings.TrimSpace(s))
}

func isPlaylist(kind string) bool { return strings.Contains(kind, "mpegurl") }

func isAudio(kind string) bool {
	return strings.HasPrefix(kind, "audio/") && !isPlaylist(kind) || kind == "application/ogg"
}

func firstLine(b []byte) string {
	for l := range strings.Lines(string(b)) {
		l = strings.TrimSpace(l)
		if _, v, ok := strings.Cut(l, "="); ok && strings.HasPrefix(strings.ToLower(l), "file") { // PLS
			l = v
		}
		if strings.HasPrefix(l, "https://") {
			return l
		}
	}
	return ""
}

// icy removes the station's announcements from between the sound.
type icy struct {
	r           *bufio.Reader
	every, left int
	title       func(string)
}

func (i *icy) Read(p []byte) (int, error) {
	if i.left == 0 {
		size, err := i.r.ReadByte()
		if err != nil {
			return 0, err
		}
		if size > 0 {
			b := make([]byte, int(size)*16)
			if _, err := io.ReadFull(i.r, b); err != nil {
				return 0, err
			}
			if t, ok := announced(b); ok {
				i.title(t)
			}
		}
		i.left = i.every
	}
	n, err := i.r.Read(p[:min(len(p), i.left)])
	i.left -= n
	return n, err
}

// announced reads StreamTitle='…'; which may be in an old western encoding.
func announced(b []byte) (string, bool) {
	s := string(bytes.TrimRight(b, "\x00"))
	if !utf8.ValidString(s) {
		r := make([]rune, 0, len(s))
		for _, c := range []byte(s) {
			r = append(r, rune(c))
		}
		s = string(r)
	}
	_, s, ok := strings.Cut(s, "StreamTitle='")
	if !ok {
		return "", false
	}
	if k := strings.Index(s, "';"); k >= 0 {
		s = s[:k]
	} else {
		s = strings.TrimSuffix(s, "'")
	}
	return strings.Trim(clean(s, 140), " -"), true
}

// -------------------------------------------------------- streams in pieces

// sign makes a token for one address taken from a station's own playlist.
func (r *Radio) sign(address string) string {
	m := hmac.New(sha256.New, r.key)
	m.Write([]byte(address))
	return hex.EncodeToString(m.Sum(nil)[:12]) + "." + base64.RawURLEncoding.EncodeToString([]byte(address))
}

func (r *Radio) open(token string) (string, bool) {
	_, b, ok := strings.Cut(token, ".")
	if !ok {
		return "", false
	}
	a, err := base64.RawURLEncoding.DecodeString(b)
	if err != nil || !hmac.Equal([]byte(r.sign(string(a))), []byte(token)) {
		return "", false
	}
	return string(a), true
}

var uriAttr = regexp.MustCompile(`URI="([^"]+)"`)

// playlist rewrites every address so that the page fetches it through GIOS.
func (r *Radio) playlist(w http.ResponseWriter, b []byte, base *url.URL) {
	local := func(ref string) string {
		u, err := base.Parse(strings.TrimSpace(ref))
		if err == nil && u.Scheme == "http" && u.Port() == "" {
			u.Scheme = "https" // the BBC's lists name the one and answer to both
		}
		if err != nil || egress.CheckStream(u) != nil {
			return "about:blank"
		}
		ext := strings.ToLower(path.Ext(u.Path))
		if !plainExt.MatchString(ext) {
			ext = ""
		}
		return "/api/radio/part/" + r.sign(u.String()) + "/p" + ext
	}
	var out strings.Builder
	for l := range strings.Lines(string(b)) {
		l = strings.TrimRight(l, "\r\n")
		switch {
		case strings.HasPrefix(l, "#"):
			l = uriAttr.ReplaceAllStringFunc(once(l), func(m string) string { return `URI="` + local(uriAttr.FindStringSubmatch(m)[1]) + `"` })
		case strings.TrimSpace(l) != "":
			l = local(l)
		}
		out.WriteString(l + "\n")
	}
	w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, out.String())
}

var attribute = regexp.MustCompile(`([A-Z0-9-]+)=("[^"]*"|[^",]*)`)

// once keeps the last of an attribute that a line names twice. The standard
// forbids that (RFC 8216, 4.2), some stations do it all the same, and browsers
// then refuse the whole list.
func once(l string) string {
	tag, list, ok := strings.Cut(l, ":")
	if !ok || !strings.HasPrefix(tag, "#EXT-X-") {
		return l
	}
	var names []string
	last := map[string]string{}
	twice := false
	for _, m := range attribute.FindAllStringSubmatch(list, -1) {
		if _, seen := last[m[1]]; seen {
			twice = true
		} else {
			names = append(names, m[1])
		}
		last[m[1]] = m[2]
	}
	if !twice {
		return l
	}
	for i, n := range names {
		names[i] = n + "=" + last[n]
	}
	return tag + ":" + strings.Join(names, ",")
}

var plainExt = regexp.MustCompile(`^\.[a-z0-9]{1,5}$`)

// Part relays one piece that a station's playlist named.
func (r *Radio) Part(w http.ResponseWriter, q *http.Request) {
	address, ok := r.open(q.PathValue("token"))
	if !ok {
		http.NotFound(w, q)
		return
	}
	head := map[string]string{"Accept": "*/*"}
	if v := q.Header.Get("Range"); v != "" {
		head["Range"] = v
	}
	res, err := r.env.HTTP.Stream(q.Context(), address, head)
	if err != nil {
		http.Error(w, "The station does not answer.", http.StatusBadGateway)
		return
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		http.Error(w, "The station does not answer.", http.StatusBadGateway)
		return
	}
	kind := mediaType(res.Header.Get("Content-Type"))
	if isPlaylist(kind) || strings.HasSuffix(strings.ToLower(res.Request.URL.Path), ".m3u8") {
		b, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
		if err != nil || !bytes.HasPrefix(bytes.TrimSpace(b), []byte("#EXTM3U")) {
			http.Error(w, "Not a playlist.", http.StatusBadGateway)
			return
		}
		r.playlist(w, b, res.Request.URL)
		return
	}
	if !strings.HasPrefix(kind, "audio/") && kind != "video/mp2t" && kind != "video/mp4" {
		kind = "application/octet-stream" // never a page or a script
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Cache-Control", "no-store")
	for _, h := range []string{"Content-Length", "Content-Range", "Accept-Ranges"} {
		if v := res.Header.Get(h); v != "" {
			w.Header().Set(h, v)
		}
	}
	w.WriteHeader(res.StatusCode)
	_, _ = relay(w, io.LimitReader(res.Body, 32<<20))
}
