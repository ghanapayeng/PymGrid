// The native UI uses a private child process. No listening socket or web view.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ghanapayeng/PymGrid/internal/jobs"
)

const base = "http://127.0.0.1:8080/api/v1/"

var client = http.Client{
	Timeout:       35 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func call(token, path string, body io.Reader, v any) error {
	method := "GET"
	if body != nil {
		method = "POST"
	}
	req, err := http.NewRequestWithContext(context.Background(), method, base+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if path == "jobs" {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("Local controller unavailable on port 8080")
	}
	defer res.Body.Close()
	if res.StatusCode == 401 {
		return fmt.Errorf("Controller rejected the API token")
	}
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("Controller returned %s", res.Status)
	}
	return json.NewDecoder(res.Body).Decode(v)
}

type snapshot struct {
	Workers []struct {
		Name, Status, Task       string
		Cores, Mib, Age, Attempt int
	}
	Jobs []struct {
		ID, Status                                                   string
		Width, Height, Total, Done, Failed, Queued, Elapsed, Retries int
	}
}

func run(in io.Reader, out io.Writer, args []string) error {
	r := bufio.NewScanner(in)
	if !r.Scan() || len(args) == 0 {
		return fmt.Errorf("Expected token and action")
	}
	token := r.Text()
	switch args[0] {
	case "check":
		fmt.Fprintln(out, "ready")
	case "snapshot":
		var s snapshot
		if err := call(token, "pipeline?view=cluster", nil, &s); err != nil {
			return err
		}
		for _, w := range s.Workers {
			fmt.Fprintf(out, "W\t%s\t%s\t%d\t%d\t%d\t%s\t%d\n", w.Name, w.Status, w.Cores, w.Mib, w.Age, w.Task, w.Attempt)
		}
		for _, j := range s.Jobs {
			fmt.Fprintf(out, "J\t%s\t%s\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\n", j.ID, j.Status, j.Width, j.Height, j.Total, j.Done, j.Failed, j.Queued, j.Elapsed, j.Retries)
		}
	case "submit":
		if len(args) != 3 {
			return fmt.Errorf("Missing dimensions")
		}
		var j jobs.Request
		j.Width, _ = strconv.Atoi(args[1])
		j.Height, _ = strconv.Atoi(args[2])
		for r.Scan() {
			path := r.Text()
			f, err := os.Open(path)
			if err != nil {
				return err
			}
			var result struct{ Key string }
			err = call(token, "pipeline?upload=1", f, &result)
			f.Close()
			if err != nil {
				return err
			}
			j.Inputs = append(j.Inputs, result.Key)
		}
		if r.Err() != nil || !j.Valid() {
			return fmt.Errorf("Invalid batch")
		}
		b, _ := json.Marshal(j)
		var res jobs.Result
		if err := call(token, "jobs", strings.NewReader(string(b)), &res); err != nil {
			return err
		}
		fmt.Fprintln(out, res.ID)
	default:
		return fmt.Errorf("Unknown action")
	}
	return nil
}

func main() {
	if err := run(os.Stdin, os.Stdout, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
