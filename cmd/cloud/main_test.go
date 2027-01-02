package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClosed(t *testing.T) {
	t.Setenv("SUPABASE_URL", "")
	for path, code := range map[string]int{"/health": 200, "/v1/jobs": 503, "/api/v1/status": 404, "/.env": 404, "/dashboard": 404} {
		r := httptest.NewRequest("GET", path, nil)
		w := httptest.NewRecorder()
		routes().ServeHTTP(w, r)
		if w.Code != code || strings.Contains(w.Body.String(), "SECRET") {
			t.Fatal(path, w.Code)
		}
	}
}

type transport func(*http.Request) (*http.Response, error)

func (send transport) RoundTrip(r *http.Request) (*http.Response, error) {
	return send(r)
}

func TestIdentity(t *testing.T) {
	t.Setenv("SUPABASE_URL", "https://auth.example/")
	t.Setenv("SUPABASE_PUBLISHABLE_KEY", "test-key")
	old := client
	defer func() { client = old }()
	const token = "Bearer test-access-token"
	const id = "9d330346-433a-4172-acf3-2dc93c4a19e2"
	for _, tc := range []struct {
		body string
		want int
	}{
		{`{"id":"` + id + `"}`, 200},
		{`{"id":"` + id + `","is_anonymous":true}`, 401},
		{`{"id":"invalid"}`, 401},
		{"", 401},
	} {
		client = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
			if r.URL.String() != "https://auth.example/auth/v1/user" || r.Header.Get("apikey") != "test-key" || r.Header.Get("Authorization") != token {
				t.Fatal("unexpected auth request")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
		})}
		r := httptest.NewRequest("GET", "/v1/me", nil)
		r.Header.Set("Authorization", token)
		w := httptest.NewRecorder()
		routes().ServeHTTP(w, r)
		if w.Code != tc.want || (w.Code == 200 && !strings.Contains(w.Body.String(), id)) {
			t.Errorf("response %q gave %d %s", tc.body, w.Code, w.Body.String())
		}
		r.Header.Add("Authorization", token)
		if owner(r) != "" {
			t.Fatal("accepted duplicate credentials")
		}
	}
}

func TestQueue(t *testing.T) {
	t.Setenv("UPSTASH_REDIS_REST_URL", "https://queue.example")
	t.Setenv("UPSTASH_REDIS_REST_TOKEN", "test-token")
	old := client
	defer func() { client = old }()
	for _, body := range []string{`{"result":"1-0"}`, `{"error":"unavailable"}`} {
		client = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
			data, err := io.ReadAll(r.Body)
			if err != nil || string(data) != `["XADD","pymgrid:alice","MAXLEN","~","1000","*","job","123"]` || r.Header.Get("Authorization") != "Bearer test-token" {
				t.Fatal("unexpected queue request")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
		})}
		err := enqueue(context.Background(), "alice", "123")
		if (err != nil) != strings.Contains(body, "error") {
			t.Errorf("queue reply %s gave %v", body, err)
		}
	}
}

func TestPrivateStorage(t *testing.T) {
	t.Setenv("SUPABASE_URL", "https://project.example/")
	t.Setenv("SUPABASE_PUBLISHABLE_KEY", "publishable")
	t.Setenv("SUPABASE_STORAGE_BUCKET", "pymgrid-inputs")
	old := client
	defer func() { client = old }()
	const token = "Bearer user-session"
	const path = "/storage/v1/object/"
	const name = "pymgrid-inputs/alice/job"
	png := []byte("\x89PNG\r\n\x1a\n")
	for _, tc := range []struct {
		method, url string
		data        []byte
		status      int
	}{
		{"POST", path + name, png, 200},
		{"GET", path + "authenticated/" + name, nil, 200},
		{"GET", path + "authenticated/" + name, nil, 403},
	} {
		client = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
			if r.URL.Path != tc.url || r.Method != tc.method || r.Header.Get("Authorization") != token || r.Header.Get("apikey") != "publishable" {
				t.Fatal("wrong storage request")
			}
			if tc.data != nil && r.Header.Get("Content-Type") != "image/png" {
				t.Fatal("wrong MIME type")
			}
			return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader("body"))}, nil
		})}
		var out strings.Builder
		err := object(context.Background(), token, "alice/job", tc.data, &out)
		if tc.status == 200 && (err != nil || out.String() != "body") {
			t.Fatal("missing object", err)
		}
		if tc.status == 403 && (err == nil || out.Len() != 0) {
			t.Fatal("unauthorized read")
		}
	}
}
