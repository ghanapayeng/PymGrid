// Package api serves the local PymGrid controller's HTTP endpoints.
package api

import (
	"context"
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"errors"
	"github.com/ghanapayeng/PymGrid/internal/jobs"
	"github.com/ghanapayeng/PymGrid/internal/pipeline"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

//go:embed dashboard.html
var dashboard []byte

type Counts struct {
	Workers  int64 `json:"workers"`
	Jobs     int64 `json:"jobs"`
	Tasks    int64 `json:"tasks"`
	Attempts int64 `json:"attempts"`
}

type Backend interface {
	Submit(context.Context, jobs.Request) (jobs.Result, error)
	Ready(context.Context) error
	Counts(context.Context) (Counts, error)
}

func New(db Backend, token string, handlers ...http.Handler) (http.Handler, error) {
	if len(token) < 32 || strings.ContainsAny(token, " \t\r\n") {
		return nil, errors.New("set PYMGRID_API_TOKEN to a random token of at least 32 characters")
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		route := r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		reply := func(code int, body any) {
			w.WriteHeader(code)
			err := json.NewEncoder(w).Encode(body)
			log.Printf("method=%s route=%s status=%d duration=%s write_error=%t", r.Method, route, code, time.Since(start), err != nil)
		}
		status := func(code int, value string) { reply(code, map[string]string{"status": value}) }
		if route == "/dashboard" && r.Method == "GET" && len(handlers) > 0 {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'; form-action 'none'")
			w.Write(dashboard)
			return
		}
		switch route {
		case "/health", "/ready", "/api/v1/status", "/api/v1/jobs", pipeline.Path:
		default:
			route = "unknown"
			status(404, "not_found")
			return
		}
		method := "GET"
		if route == "/api/v1/jobs" {
			method = "POST"
		}
		if r.Method != method && !(route == pipeline.Path && r.Method == "POST") {
			w.Header().Set("Allow", method)
			status(405, "method_not_allowed")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		switch route {
		case "/health":
			status(200, "ok")
		case "/ready":
			if db.Ready(ctx) != nil {
				status(503, "not_ready")
				return
			}
			status(200, "ready")
		case "/api/v1/status", "/api/v1/jobs", pipeline.Path:
			headers := r.Header.Values("Authorization")
			if len(headers) != 1 || subtle.ConstantTimeCompare([]byte(headers[0]), []byte("Bearer "+token)) != 1 {
				w.Header().Set("WWW-Authenticate", `Bearer realm="pymgrid"`)
				status(401, "unauthorized")
				return
			}
			if route == pipeline.Path {
				if len(handlers) == 0 {
					status(404, "disabled")
					return
				}
				handlers[0].ServeHTTP(w, r)
				return
			}
			if route == "/api/v1/jobs" {
				var job jobs.Request
				dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, jobs.MaxBody))
				dec.DisallowUnknownFields()
				if dec.Decode(&job) != nil || dec.Decode(new(any)) != io.EOF || !job.Valid() {
					status(400, "invalid_job")
					return
				}
				result, err := db.Submit(ctx, job)
				if err != nil {
					status(503, "unavailable")
					return
				}
				reply(201, result)
				return
			}
			counts, err := db.Counts(ctx)
			if err != nil {
				status(503, "unavailable")
				return
			}
			reply(200, counts)
		}
	}), nil
}
