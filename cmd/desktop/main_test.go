package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestDesktop(t *testing.T) {
	a := &app{host: "127.0.0.1:1234", key: "secret", root: t.TempDir(), stop: make(chan struct{})}
	for _, tc := range []struct {
		auth, host, origin string
		code               int
	}{
		{"", "127.0.0.1:1234", "", 403}, {"Bearer secret", "wrong", "", 403}, {"Bearer secret", a.host, "http://other", 403}, {"Bearer secret", a.host, "", 200},
	} {
		req := httptest.NewRequest("GET", "http://"+tc.host+"/progress", nil)
		req.Header.Set("Authorization", tc.auth)
		req.Header.Set("Origin", tc.origin)
		w := httptest.NewRecorder()
		a.ServeHTTP(w, req)
		if w.Code != tc.code {
			t.Fatal(w.Code)
		}
	}
	var body bytes.Buffer
	m := multipart.NewWriter(&body)
	m.WriteField("width", "8")
	m.WriteField("height", "6")
	for i := 0; i < 4; i++ {
		f, err := m.CreateFormFile("images", "same.png")
		if err != nil {
			t.Fatal(err)
		}
		if err = png.Encode(f, image.NewRGBA(image.Rect(0, 0, 12, 12))); err != nil {
			t.Fatal(err)
		}
	}
	m.Close()
	req := httptest.NewRequest("POST", "http://"+a.host+"/batch", &body)
	req.Header.Set("Content-Type", m.FormDataContentType())
	req.Header.Set("Authorization", "Bearer secret")
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)
	if w.Code != 200 || a.done.Load() != 4 {
		t.Fatal(w.Code, w.Body.String())
	}
	z, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	if err != nil || len(z.File) != 4 {
		t.Fatal(err)
	}
	for i, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(r)
		if err != nil || img.Bounds() != image.Rect(0, 0, 8, 6) || f.Name != fmt.Sprintf("%03d.png", i+1) {
			t.Fatal(f.Name, err)
		}
		if _, err = io.Copy(io.Discard, r); err != nil {
			t.Fatal(err)
		}
		r.Close()
	}
}
func TestBrowserSession(t *testing.T) {
	if os.Getenv("PYMGRID_SOCKET_TEST") != "1" {
		t.Skip("enabled on native release runners")
	}
	a := &app{key: "secret", root: t.TempDir(), stop: make(chan struct{})}
	srv := httptest.NewUnstartedServer(a)
	a.host = srv.Listener.Addr().String()
	srv.Start()
	defer srv.Close()
	r, err := http.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	data, err := io.ReadAll(r.Body)
	if err != nil || !bytes.Contains(data, []byte("Resize a batch")) {
		t.Fatal("missing desktop UI")
	}
}
