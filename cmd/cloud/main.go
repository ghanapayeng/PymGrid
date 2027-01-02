// PymGrid's public API is isolated from the private Docker controller.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	_ "github.com/lib/pq"
)

var env = os.Getenv
var uuid = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")
var client = &http.Client{
	Timeout:       8 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

var db *sql.DB

func has(keys ...string) bool {
	for _, k := range keys {
		if env(k) == "" {
			return false
		}
	}
	return true
}

func config() map[string]bool {
	return map[string]bool{
		"auth":     has("SUPABASE_URL", "SUPABASE_PUBLISHABLE_KEY"),
		"postgres": db != nil,
		"queue":    has("UPSTASH_REDIS_REST_URL", "UPSTASH_REDIS_REST_TOKEN"),
		"objects": has("SUPABASE_STORAGE_BUCKET", "SUPABASE_URL", "SUPABASE_PUBLISHABLE_KEY") ||
			has("R2_ACCOUNT_ID", "R2_BUCKET", "R2_ACCESS_KEY_ID", "R2_SECRET_ACCESS_KEY"),
	}
}

func owner(r *http.Request) string {
	auth := r.Header.Get("Authorization")
	if !strings.HasPrefix(auth, "Bearer ") || len(auth) < 16 || len(r.Header.Values("Authorization")) != 1 {
		return ""
	}
	req, err := http.NewRequestWithContext(r.Context(), "GET", strings.TrimRight(env("SUPABASE_URL"), "/")+"/auth/v1/user", nil)
	if err != nil || req.URL.Scheme != "https" {
		return ""
	}
	req.Header.Set("apikey", env("SUPABASE_PUBLISHABLE_KEY"))
	req.Header.Set("Authorization", auth)
	res, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer res.Body.Close()
	var user struct {
		ID        string
		Anonymous bool `json:"is_anonymous"`
	}
	if res.StatusCode != 200 || json.NewDecoder(res.Body).Decode(&user) != nil || user.Anonymous || !uuid.MatchString(user.ID) {
		return ""
	}
	return user.ID
}

func enqueue(ctx context.Context, user, id string) error {
	data, _ := json.Marshal([]string{"XADD", "pymgrid:" + user, "MAXLEN", "~", "1000", "*", "job", id})
	req, err := http.NewRequestWithContext(ctx, "POST", env("UPSTASH_REDIS_REST_URL"), bytes.NewReader(data))
	if err != nil || req.URL.Scheme != "https" {
		return fmt.Errorf("invalid queue URL")
	}
	req.Header.Set("Authorization", "Bearer "+env("UPSTASH_REDIS_REST_TOKEN"))
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	var reply struct{ Result string }
	if res.StatusCode != 200 || json.NewDecoder(res.Body).Decode(&reply) != nil || reply.Result == "" {
		return fmt.Errorf("stream unavailable")
	}
	return nil
}

func object(ctx context.Context, auth, key string, data []byte, out io.Writer) error {
	bucket := env("SUPABASE_STORAGE_BUCKET")
	if bucket == "" {
		return r2Object(ctx, key, data, out)
	}
	path := strings.TrimRight(env("SUPABASE_URL"), "/") + "/storage/v1/object/"
	method := http.MethodPost
	if data == nil {
		method = http.MethodGet
		path += "authenticated/"
	}
	req, err := http.NewRequestWithContext(ctx, method, path+bucket+"/"+key, bytes.NewReader(data))
	if err != nil || req.URL.Scheme != "https" {
		return fmt.Errorf("invalid storage URL")
	}
	// Use the caller's session so bucket policies also apply to API requests.
	req.Header.Set("Authorization", auth)
	req.Header.Set("apikey", env("SUPABASE_PUBLISHABLE_KEY"))
	if data != nil {
		req.Header.Set("Content-Type", http.DetectContentType(data))
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("storage returned %d", res.StatusCode)
	}
	n, err := io.Copy(out, io.LimitReader(res.Body, (8<<20)+1))
	if n > 8<<20 {
		return fmt.Errorf("storage response exceeds 8 MiB")
	}
	return err
}

func r2Object(ctx context.Context, key string, data []byte, out io.Writer) error {
	url := "https://" + env("R2_ACCOUNT_ID") + ".r2.cloudflarestorage.com/" + env("R2_BUCKET") + "/" + key
	args := []string{"-q", "--fail", "--silent", "--max-time", "12", "--aws-sigv4", "aws:amz:auto:s3", "--config", "-"}
	if data != nil {
		f, err := os.CreateTemp("", "input-")
		if err != nil {
			return err
		}
		defer os.Remove(f.Name())
		_, err = f.Write(data)
		if f.Close() != nil || err != nil {
			return fmt.Errorf("stage failed")
		}
		args = append(args, "-T", f.Name(), "-H", fmt.Sprintf("x-amz-content-sha256: %x", sha256.Sum256(data)))
	}
	cmd := exec.CommandContext(ctx, "curl", append(args, url)...)
	// Avoid exposing credentials in process arguments.
	cmd.Stdin = strings.NewReader(fmt.Sprintf("user = %q\n", env("R2_ACCESS_KEY_ID")+":"+env("R2_SECRET_ACCESS_KEY")))
	cmd.Stdout = out
	return cmd.Run()
}

const schema = `CREATE TABLE IF NOT EXISTS pymgrid_cloud_jobs(
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id uuid NOT NULL,
    state text NOT NULL DEFAULT 'staging',
    created_at timestamptz DEFAULT now()
)`

func api(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	reply := json.NewEncoder(w)
	cfg := config()
	if r.URL.Path == "/health" {
		reply.Encode(map[string]any{"service": "pymgrid", "configured": cfg})
		return
	}
	if !cfg["auth"] {
		http.Error(w, "Authentication is not configured", 503)
		return
	}
	user := owner(r)
	if user == "" {
		w.WriteHeader(401)
		return
	}
	if r.URL.Path == "/v1/me" {
		reply.Encode(map[string]string{"id": user})
		return
	}
	for _, ok := range cfg {
		if !ok {
			w.WriteHeader(503)
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	if _, err := db.ExecContext(ctx, schema); err != nil {
		w.WriteHeader(503)
		return
	}
	if r.URL.Path == "/v1/jobs" && r.Method == "GET" {
		var data []byte
		err := db.QueryRowContext(ctx, `SELECT coalesce(json_agg(j), '[]')
 FROM (
     SELECT id, state, created_at
     FROM pymgrid_cloud_jobs
     WHERE owner_id=$1
     ORDER BY created_at DESC LIMIT 100
 ) j`, user).Scan(&data)
		if err != nil {
			w.WriteHeader(503)
			return
		}
		w.Write(data)
		return
	}
	if r.URL.Path == "/v1/jobs" && r.Method == "POST" {
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 8<<20))
		if err != nil {
			w.WriteHeader(413)
			return
		}
		img, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || img.Width > 16384 || img.Height > 16384 || int64(img.Width)*int64(img.Height) > 40_000_000 {
			w.WriteHeader(422)
			return
		}
		var id string
		if db.QueryRowContext(ctx, "INSERT INTO pymgrid_cloud_jobs(owner_id) VALUES ($1) RETURNING id", user).Scan(&id) != nil {
			w.WriteHeader(503)
			return
		}
		// Publish only after the worker can fetch the input.
		err = object(ctx, r.Header.Get("Authorization"), user+"/"+id, data, io.Discard)
		if err == nil {
			err = enqueue(ctx, user, id)
		}
		state := "queued"
		if err != nil {
			state = "failed"
		}
		_, dbErr := db.ExecContext(ctx, "UPDATE pymgrid_cloud_jobs SET state=$1 WHERE owner_id=$2 AND id=$3", state, user, id)
		if err != nil || dbErr != nil {
			w.WriteHeader(503)
			return
		}
		w.WriteHeader(201)
		reply.Encode(map[string]string{"job_id": id, "state": state})
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/v1/inputs/")
	if r.Method == "GET" && uuid.MatchString(id) {
		var b bytes.Buffer
		if object(ctx, r.Header.Get("Authorization"), user+"/"+id, nil, &b) != nil {
			w.WriteHeader(404)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Write(b.Bytes())
		return
	}
	w.WriteHeader(404)
}

func routes() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "website/index.html")
	})
	m.HandleFunc("GET /health", api)
	m.HandleFunc("/v1/", api)
	return m
}

func main() {
	if dsn := env("DATABASE_URL"); dsn != "" {
		var err error
		db, err = sql.Open("postgres", dsn)
		if err != nil {
			log.Fatal("database configuration error")
		}
		db.SetMaxOpenConns(4)
	}
	port := env("PORT")
	if port == "" {
		port = "10000"
	}
	server := http.Server{
		Addr:              ":" + port,
		Handler:           routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      45 * time.Second,
	}
	log.Fatal(server.ListenAndServe())
}
