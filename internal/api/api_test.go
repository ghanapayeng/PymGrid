package api

import (
	"context"
	"errors"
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
