package api

import (
	"context"
	"errors"
	"github.com/ghanapayeng/PymGrid/internal/jobs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fake struct {
	err   error
	calls int
}

func (f *fake) Ready(context.Context) error            { f.calls++; return f.err }
func (f *fake) Counts(context.Context) (Counts, error) { f.calls++; return Counts{Workers: 3}, f.err }

func TestAPI(t *testing.T) {
	token := strings.Repeat("x", 64)
	auth := "Bearer " + token
	for _, tc := range []struct {
		method, path, header string
		down                 bool
		code, calls          int
		want                 string
	}{
		{"GET", "/health", "", true, 200, 0, "ok"},
		{"GET", "/ready", "", false, 200, 1, "ready"},
		{"GET", "/ready", "", true, 503, 1, "not_ready"},
		{"GET", "/api/v1/status", "", false, 401, 0, "unauthorized"},
		{"GET", "/api/v1/status", "Bearer wrong", false, 401, 0, "unauthorized"},
		{"GET", "/api/v1/status", auth, false, 200, 1, `"workers":3`},
		{"GET", "/api/v1/status", auth, true, 503, 1, "unavailable"},
		{"POST", "/health", "", false, 405, 0, "method_not_allowed"},
		{"GET", "/missing", "", false, 404, 0, "not_found"},
	} {
		t.Run(tc.path+"/"+tc.want, func(t *testing.T) {
			db := &fake{}
			if tc.down {
				db.err = errors.New("private detail")
			}
			h, err := New(db, token)
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(tc.method, tc.path, nil)
			if tc.header != "" {
				req.Header.Set("Authorization", tc.header)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			body := w.Body.String()
			if w.Code != tc.code || db.calls != tc.calls || !strings.Contains(body, tc.want) || strings.Contains(body, "private detail") {
				t.Fatalf("status=%d calls=%d body=%s", w.Code, db.calls, body)
			}
		})
	}
}

func TestRejectMissingToken(t *testing.T) {
	for _, token := range []string{"", "short", strings.Repeat(" ", 64)} {
		if _, err := New(&fake{}, token); err == nil {
			t.Fatal("accepted invalid token")
		}
	}
}

func (f *fake) Submit(ctx context.Context, r jobs.Request) (jobs.Result, error) {
	f.calls++
	return jobs.Result{ID: "test", Tasks: len(r.Inputs)}, f.err
}

func TestJobs(t *testing.T) {
	token := strings.Repeat("a", 32)
	good := `{"width":800,"height":600,"inputs":["batch-1/a.jpg","batch-1/b.png"]}`
	for _, tc := range []struct {
		auth, body string
		code       int
	}{
		{"", good, 401}, {token, good, 201}, {token, good + "{}", 400}, {token, strings.Replace(good, "b.png", "a.jpg", 1), 400}, {token, strings.Replace(good, "b.png", "../b.png", 1), 400}, {token, strings.Replace(good, "800", "0", 1), 400},
	} {
		f := &fake{}
		h, err := New(f, token)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("POST", "/api/v1/jobs", strings.NewReader(tc.body))
		req.Header.Set("Authorization", "Bearer "+tc.auth)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != tc.code || (tc.code == 201 && !strings.Contains(w.Body.String(), `"tasks":2`)) || (tc.code != 201 && f.calls != 0) {
			t.Fatal(w.Code, w.Body.String())
		}
	}
}

func TestDashboard(t *testing.T) {
	token := strings.Repeat("z", 32)
	h, err := New(&fake{}, token, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("live")) }))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path, auth, want string
		code             int
	}{
		{"/dashboard", "", "Cluster overview", 200},
		{"/api/v1/pipeline?view=cluster", "", "unauthorized", 401},
		{"/api/v1/pipeline?view=cluster", "Bearer " + token, "live", 200},
	} {
		req := httptest.NewRequest("GET", tc.path, nil)
		req.Header.Set("Authorization", tc.auth)
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		if res.Code != tc.code || !strings.Contains(res.Body.String(), tc.want) || strings.Contains(res.Body.String(), token) {
			t.Fatal(tc.path, res.Code)
		}
	}
}
