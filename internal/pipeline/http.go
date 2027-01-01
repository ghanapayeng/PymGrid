package pipeline

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

const Path = "/api/v1/pipeline"

type Progress struct {
	Job, Status                                    string
	Total, Done, Failed, Running, Retries, Seconds int
	Assignments, Outputs                           string
}

const progressSQL = `SELECT j.id,j.status,count(*),count(*) FILTER(WHERE t.status='succeeded'),
 count(*) FILTER(WHERE t.status='failed'),count(*) FILTER(WHERE t.status='running'),
 (SELECT count(*) FROM attempts x JOIN tasks y ON y.id=x.task_id WHERE y.job_id=j.id AND x.attempt_no>1),
 floor(extract(epoch from coalesce(j.finished_at,clock_timestamp())-j.created_at)),
 coalesce(string_agg(w.name||' -> '||t.id::text||' #'||a.attempt_no::text,E'\n' ORDER BY w.name),''),
 coalesce(string_agg(t.input_key||' -> '||t.output_key,E'\n' ORDER BY t.input_key),'')
 FROM jobs j JOIN tasks t ON j.id=t.job_id LEFT JOIN attempts a ON a.task_id=t.id AND a.status='running'
 LEFT JOIN workers w ON w.id=a.worker_id WHERE j.id=$1 GROUP BY j.id`

func Handler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		q := r.URL.Query()
		if r.Method == "POST" && q.Get("upload") == "1" {
			upload(w, r)
			return
		}
		fail := func(err error) { log.Println("pipeline:", err); w.WriteHeader(503) }
		if r.Method == "GET" && q.Get("view") == "cluster" {
			var data []byte
			if err := db.QueryRowContext(ctx, overviewSQL).Scan(&data); err != nil {
				fail(err)
				return
			}
			w.Write(data)
			return
		}
		if id := q.Get("job"); r.Method == "GET" && UUID.MatchString(id) {
			if q.Get("verify") == "1" {
				n, err := audit(ctx, db, id)
				if err != nil {
					log.Println("audit:", err)
					w.WriteHeader(422)
					json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
					return
				}
				json.NewEncoder(w).Encode(map[string]int{"verified": n})
				return
			}
			var p Progress
			err := db.QueryRowContext(ctx, progressSQL, id).Scan(&p.Job, &p.Status, &p.Total, &p.Done, &p.Failed, &p.Running, &p.Retries, &p.Seconds, &p.Assignments, &p.Outputs)
			if errors.Is(err, sql.ErrNoRows) {
				w.WriteHeader(404)
				return
			}
			if err != nil {
				fail(err)
				return
			}
			json.NewEncoder(w).Encode(p)
			return
		}
		wid := q.Get("worker")
		if !UUID.MatchString(wid) {
			w.WriteHeader(400)
			return
		}
		if r.Method == "GET" {
			raw, err := redis(ctx, "XREVRANGE", "pymgrid:worker:"+wid, "+", "-", "COUNT", "1")
			if err != nil {
				fail(err)
				return
			}
			fields := strings.Fields(raw)
			if len(fields) != 3 || fields[1] != "attempt" || !UUID.MatchString(fields[2]) {
				w.WriteHeader(204)
				return
			}
			a, err := lookup(ctx, db, wid, fields[2])
			if errors.Is(err, sql.ErrNoRows) {
				w.WriteHeader(204)
				return
			}
			if err != nil {
				fail(err)
				return
			}
			json.NewEncoder(w).Encode(a)
			return
		}
		aid := q.Get("attempt")
		if r.Method != "POST" || !UUID.MatchString(aid) {
			w.WriteHeader(400)
			return
		}
		a, err := lookup(ctx, db, wid, aid)
		if errors.Is(err, sql.ErrNoRows) {
			w.WriteHeader(409)
			return
		}
		if err != nil {
			fail(err)
			return
		}
		var ok bool
		if q.Get("failed") == "1" {
			err = db.QueryRowContext(ctx, "SELECT finish_attempt($1,$2,'failed')", aid, wid).Scan(&ok)
		} else {
			file, e := os.CreateTemp("", "pymgrid-*.png")
			if e != nil {
				fail(e)
				return
			}
			defer os.Remove(file.Name())
			defer file.Close()
			if e = verify(a, http.MaxBytesReader(w, r.Body, 180<<20), file); e != nil {
				log.Println(e)
				w.WriteHeader(422)
				return
			}
			ok, err = commitOutput(ctx, db, a, file)
		}
		if err != nil {
			fail(err)
			return
		}
		if !ok {
			w.WriteHeader(409)
			return
		}
		w.WriteHeader(204)
	}
}

// Fence before writing the canonical key. A failed readback rolls back the
// database transition; a retry replaces the same object rather than appending.
func commitOutput(ctx context.Context, db *sql.DB, a Assignment, file *os.File) (bool, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var ok bool
	if err = tx.QueryRowContext(ctx, "SELECT finish_attempt($1,$2,'succeeded')", a.Attempt, a.Worker).Scan(&ok); err != nil || !ok {
		return false, err
	}
	if err = store(ctx, a, file); err != nil {
		return false, fmt.Errorf("store: %w", err)
	}
	return true, tx.Commit()
}
