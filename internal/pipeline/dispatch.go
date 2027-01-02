package pipeline

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

type Assignment struct {
	Attempt, Worker, Task, Job, Input string
	Width, Height                     int
}

var UUID = regexp.MustCompile("^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$")

const active = `SELECT a.id,a.worker_id,t.id,t.job_id,t.input_key,j.target_width,j.target_height
 FROM attempts a JOIN tasks t ON a.task_id=t.id JOIN jobs j ON j.id=t.job_id JOIN workers w ON w.id=a.worker_id
 WHERE a.status='running' AND w.status='online' AND w.last_heartbeat_at>clock_timestamp()-interval '15 seconds'
 AND a.started_at>clock_timestamp()-interval '2 minutes'`

func lookup(ctx context.Context, db *sql.DB, wid, aid string) (Assignment, error) {
	var a Assignment
	err := db.QueryRowContext(ctx, active+" AND a.worker_id=$1 AND a.id=$2", wid, aid).Scan(&a.Attempt, &a.Worker, &a.Task, &a.Job, &a.Input, &a.Width, &a.Height)
	return a, err
}

// A bounded stream per worker retains just its latest delivery. Replaying
// the same attempt after a controller restart is safe.
func redis(ctx context.Context, args ...string) (string, error) {
	c, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	prefix := []string{"compose", "exec", "-T", "redis", "redis-cli", "-e", "--raw"}
	cmd := exec.CommandContext(c, "docker", append(prefix, args...)...)
	b, err := cmd.Output()
	return strings.TrimSpace(string(b)), err
}

const publish = `local last=redis.call('XREVRANGE',KEYS[1],'+','-','COUNT',1)
if #last==0 or last[1][2][2]~=ARGV[1] then
 return redis.call('XADD',KEYS[1],'MAXLEN','1','*','attempt',ARGV[1])
end
return last[1][1]`

func tick(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, "SELECT schedule_images()"); err != nil {
		return err
	}
	rows, err := db.QueryContext(ctx, "SELECT worker_id,id FROM attempts WHERE status='running'")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var worker, attempt string
		if err = rows.Scan(&worker, &attempt); err != nil {
			return err
		}
		if _, err = redis(ctx, "EVAL", publish, "1", "pymgrid:worker:"+worker, attempt); err != nil {
			return fmt.Errorf("publish: %w", err)
		}
	}
	return rows.Err()
}

func Run(ctx context.Context, db *sql.DB) {
	for ctx.Err() == nil {
		if err := tick(ctx, db); err != nil {
			log.Println("scheduler:", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}
