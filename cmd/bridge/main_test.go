package main

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fake func(*http.Request) (*http.Response, error)

func (f fake) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestBridge(t *testing.T) {
	old := client.Transport
	defer func() { client.Transport = old }()
	client.Transport = fake(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Authorization") != "Bearer test" {
			t.Fatal("auth")
		}
		data := ""
		switch r.URL.RequestURI() {
		case "/api/v1/pipeline?view=cluster":
			data = `{"workers":[{"name":"worker-1","status":"online","cores":1,"mib":512}],"jobs":[{"id":"job","status":"running","total":2}]}`
		case "/api/v1/pipeline?upload=1":
			data = `{"key":"batch-1/image.png"}`
		case "/api/v1/jobs":
			data = `{"job_id":"321"}`
		default:
			t.Fatal(r.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data))}, nil
	})
	var b bytes.Buffer
	if err := run(strings.NewReader("test\n"), &b, []string{"snapshot"}); err != nil || !strings.HasPrefix(b.String(), "W\tworker-1\tonline\t1\t512") || !strings.Contains(b.String(), "J\tjob\trunning") {
		t.Fatal(b.String(), err)
	}
	path := filepath.Join(t.TempDir(), "image.png")
	if err := os.WriteFile(path, []byte("png"), 0600); err != nil {
		t.Fatal(err)
	}
	b.Reset()
	if err := run(strings.NewReader("test\n"+path+"\n"), &b, []string{"submit", "800", "600"}); err != nil || b.String() != "321\n" {
		t.Fatal(err, b.String())
	}
}
