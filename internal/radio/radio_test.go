package radio

import (
	"bufio"
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"gios/internal/egress"
	"gios/internal/geo"
	"gios/internal/sources"
)

func player(t *testing.T) *Radio {
	t.Helper()
	g, err := geo.Load()
	if err != nil {
		t.Fatal(err)
	}
	return New(&sources.Env{HTTP: egress.New(), Geo: g}, nil)
}

func TestOwnStationsAreSound(t *testing.T) {
	r := player(t)
	seen, per := map[string]bool{}, map[string]int{}
	for _, s := range Own() {
		u, err := url.Parse(s.url)
		if err != nil || egress.CheckStream(u) != nil || s.Host == "" {
			t.Errorf("%s: %s would be blocked", s.ID, s.url)
		}
		if s.ID == "" || seen[s.ID] || s.Name == "" || s.Lang == "" || s.About == "" || !strings.HasPrefix(s.Home, "https://") {
			t.Errorf("incomplete or repeated: %+v", s)
		}
		if s.ISO3 != "" && r.env.Geo.ByISO3(s.ISO3) == nil {
			t.Errorf("%s: no country %s", s.ID, s.ISO3)
		}
		if s.HLS != strings.HasSuffix(u.Path, ".m3u8") {
			t.Errorf("%s: stream kind does not fit its address", s.ID)
		}
		seen[s.ID] = true
		per[s.ISO3]++
	}
	for _, iso := range geo.Theatres {
		if per[iso] == 0 {
			t.Errorf("no station for %s", iso)
		}
	}
}

func TestDirectoryIsFiltered(t *testing.T) {
	const id = "566306b4-6f54-4ab6-a238-adcef2b645f"
	in := `[
	 {"stationuuid":"` + id + `0","name":"  Good <b>FM</b> ","url_resolved":"https://a.example/x","codec":"MP3","bitrate":128,"lastcheckok":1,"language":"amharic,english","homepage":"javascript:alert(1)"},
	 {"stationuuid":"` + id + `1","name":"Plain","url_resolved":"http://a.example/x","codec":"MP3","lastcheckok":1},
	 {"stationuuid":"` + id + `2","name":"Good b FM /b","url_resolved":"https://a.example/x","codec":"MP3","lastcheckok":1},
	 {"stationuuid":"` + id + `3","name":"Broken","url_resolved":"https://a.example/3","codec":"MP3","lastcheckok":0},
	 {"stationuuid":"` + id + `4","name":"Video","url_resolved":"https://a.example/4","codec":"H264","lastcheckok":1},
	 {"stationuuid":"` + id + `5","name":"Sex Radio","url_resolved":"https://a.example/5","codec":"MP3","lastcheckok":1},
	 {"stationuuid":"x","name":"No id","url_resolved":"https://a.example/6","codec":"MP3","lastcheckok":1},
	 {"stationuuid":"` + id + `7","name":"Pie\u202ec\u200bes","url_resolved":"https://a.example/7.m3u8","codec":"UNKNOWN","hls":1,"lastcheckok":1}]`
	l, err := Parse([]byte(in), "ETH")
	if err != nil || len(l) != 2 {
		t.Fatalf("%+v, %v", l, err)
	}
	if l[0].Lang != "Amharic, english" || l[0].Home != "" || strings.ContainsAny(l[0].Name, "<>") || l[0].Host != "a.example" || l[1].Name != "Pieces" || !l[1].HLS {
		t.Errorf("%+v", l)
	}
	if _, err := Parse([]byte("<html>"), "ETH"); err == nil {
		t.Error("accepted a web page as a list")
	}
}

func TestAnnouncementsAreCutOut(t *testing.T) {
	var b bytes.Buffer
	b.WriteString("AAAABBBB")
	meta := "StreamTitle='Adele - Hello, it's me';StreamUrl='x';"
	b.WriteByte(byte((len(meta) + 15) / 16))
	b.WriteString(meta + strings.Repeat("\x00", (16-len(meta)%16)%16))
	b.WriteString("CCCCDDDD\x00EEEE")
	var got []string
	out, err := io.ReadAll(&icy{r: bufio.NewReader(&b), every: 8, left: 8, title: func(s string) { got = append(got, s) }})
	if err != nil || string(out) != "AAAABBBBCCCCDDDDEEEE" {
		t.Errorf("%q, %v", out, err)
	}
	if len(got) != 1 || got[0] != "Adele - Hello, it's me" {
		t.Errorf("titles %q", got)
	}
	if s, _ := announced([]byte("StreamTitle='Caf\xe9';")); s != "Café" {
		t.Errorf("old encoding: %q", s)
	}
}

func TestPlaylistsStayInside(t *testing.T) {
	r := player(t)
	base, _ := url.Parse("https://radio.example/live/index.m3u8")
	w := httptest.NewRecorder()
	r.playlist(w, []byte("#EXTM3U\r\n#EXT-X-KEY:METHOD=AES-128,URI=\"key.bin\"\n#EXTINF:6,\nseg1.ts?a=1\nhttp://plain.example/seg2.ts\nhttp://plain.example:8000/seg2.ts\nhttps://cdn.example/3.aac\n"), base)
	body := w.Body.String()
	if strings.Contains(body, "example") {
		t.Errorf("an outside address was left in:\n%s", body)
	}
	if strings.Count(body, "/api/radio/part/") != 4 || strings.Count(body, "about:blank") != 1 || !strings.Contains(body, r.sign("https://plain.example/seg2.ts")) {
		t.Errorf("rewritten as:\n%s", body)
	}
	token := r.sign("https://cdn.example/3.aac")
	if a, ok := r.open(token); !ok || a != "https://cdn.example/3.aac" {
		t.Error("its own token was refused")
	}
	forged := "000000000000000000000000." + strings.SplitN(token, ".", 2)[1]
	for _, bad := range []string{"", "x", forged, player(t).sign("https://cdn.example/3.aac")} {
		if _, ok := r.open(bad); ok {
			t.Errorf("accepted token %q", bad)
		}
		q := httptest.NewRequest("GET", "/", nil)
		q.SetPathValue("token", bad)
		w := httptest.NewRecorder()
		if r.Part(w, q); w.Code != http.StatusNotFound {
			t.Errorf("token %q answered %d", bad, w.Code)
		}
	}
}

func TestRepeatedAttributesAreDropped(t *testing.T) {
	for in, want := range map[string]string{
		`#EXT-X-STREAM-INF:PROGRAM-ID=1,BANDWIDTH=32000,CODECS="mp4a.40.29",CODECS="mp4a.40.5"`: `#EXT-X-STREAM-INF:PROGRAM-ID=1,BANDWIDTH=32000,CODECS="mp4a.40.5"`,
		`#EXT-X-STREAM-INF:BANDWIDTH=64000,CODECS="mp4a.40.2,avc1.4d401f"`:                      `#EXT-X-STREAM-INF:BANDWIDTH=64000,CODECS="mp4a.40.2,avc1.4d401f"`,
		`#EXT-X-PROGRAM-DATE-TIME:2026-12-25T08:47:55Z`:                                         `#EXT-X-PROGRAM-DATE-TIME:2026-12-25T08:47:55Z`,
		`#EXTINF:9.75,A=1,A=2`: `#EXTINF:9.75,A=1,A=2`,
	} {
		if got := once(in); got != want {
			t.Errorf("%s\nbecame %s", in, got)
		}
	}
}

func TestUnknownStationsAreRefused(t *testing.T) {
	r := player(t)
	for _, id := range []string{"nothing", "https://evil.example/x", "../npr"} {
		q := httptest.NewRequest("GET", "/", nil)
		q.SetPathValue("id", id)
		w := httptest.NewRecorder()
		if r.Play(w, q); w.Code != http.StatusNotFound {
			t.Errorf("%q answered %d", id, w.Code)
		}
	}
}

func TestRadioDoorRules(t *testing.T) {
	for s, ok := range map[string]bool{"https://a.example:8000/x": true, "http://a.example/x": false, "https://user:pw@a.example/": false, "file:///etc/passwd": false, "https:///x": false} {
		u, err := url.Parse(s)
		if err != nil {
			t.Fatal(err)
		}
		if (egress.CheckStream(u) == nil) != ok {
			t.Errorf("%s: want allowed %v", s, ok)
		}
	}
	// Even an address on the lists may not lead into the home network.
	for _, s := range []string{"https://127.0.0.1:9/", "https://192.168.0.1/", "https://[::1]:9/"} {
		if res, err := egress.New().Stream(t.Context(), s, nil); err == nil {
			res.Body.Close()
			t.Errorf("%s was contacted", s)
		} else if !strings.Contains(err.Error(), egress.ErrPrivate.Error()) {
			t.Errorf("%s: %v", s, err)
		}
	}
}
