package pipeline

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"time"
)

func Request(ctx context.Context, token, query string, body io.Reader) (*http.Response, error) {
	method := "GET"
	if body != nil {
		method = "POST"
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://127.0.0.1:8080"+Path+"?"+query, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	client := http.Client{
		Timeout:       35 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return client.Do(req)
}

func Work(ctx context.Context, token, wid string) {
	for ctx.Err() == nil {
		if err := poll(ctx, token, wid); err != nil && ctx.Err() == nil {
			log.Println("worker:", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

func poll(ctx context.Context, token, wid string) error {
	q := "worker=" + wid
	res, err := Request(ctx, token, q, nil)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode == 204 {
		return nil
	}
	if res.StatusCode != 200 {
		return fmt.Errorf("poll: %s", res.Status)
	}
	var a Assignment
	if err = json.NewDecoder(res.Body).Decode(&a); err != nil {
		return err
	}
	if a.Worker != wid || !UUID.MatchString(a.Attempt) {
		return fmt.Errorf("unexpected assignment")
	}
	log.Printf("task %s attempt %s", a.Task, a.Attempt)
	tmp, err := os.CreateTemp("", "pymgrid-worker-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	q += "&attempt=" + a.Attempt
	if err = execute(ctx, a, tmp); err != nil {
		log.Println("resize:", err)
		q += "&failed=1"
		if err = tmp.Truncate(0); err != nil {
			return err
		}
	}
	if _, err = tmp.Seek(0, 0); err != nil {
		return err
	}
	reply, err := Request(ctx, token, q, tmp)
	if err != nil {
		return err
	}
	defer reply.Body.Close()
	if reply.StatusCode != 204 {
		return fmt.Errorf("result: %s", reply.Status)
	}
	return nil
}

func execute(ctx context.Context, a Assignment, out io.Writer) error {
	f, err := source(a)
	if err != nil {
		return err
	}
	defer f.Close()
	ctx, cancel := context.WithTimeout(ctx, 85*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker",
		"run", "--rm", "-i", "--pull=never", "--network=none", "--read-only",
		"--cap-drop=ALL", "--security-opt=no-new-privileges", "--pids-limit=32",
		"--memory=512m", "--memory-swap=512m", "--cpus=1",
		"pymgrid-resize:local", strconv.Itoa(a.Width), strconv.Itoa(a.Height),
	)
	cmd.Stdin = f
	cmd.Stdout = out
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
