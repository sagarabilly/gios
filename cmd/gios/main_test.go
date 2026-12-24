package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestListen(t *testing.T) {
	other, err := net.Listen("tcp", "127.0.0.1:0") // some other program's port
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	go http.Serve(other, http.NotFoundHandler())
	port := other.Addr().(*net.TCPAddr).Port

	ln, url, err := listen(port)
	if err != nil || ln == nil {
		t.Fatalf("a taken port should lead to the next one, got %v %q %v", ln, url, err)
	}
	// Once GIOS answers there, a second launch finds it instead of a new port.
	app := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{"app":"gios"}`)) }))
	app.Listener.Close()
	app.Listener = ln
	app.Start()
	defer app.Close()
	again, same, err := listen(port)
	if err != nil || again != nil || same != url {
		t.Fatalf("second launch: got %v %q %v, want the running copy at %q", again, same, err, url)
	}
}
