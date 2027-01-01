package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/ghanapayeng/PymGrid/internal/jobs"
	"github.com/ghanapayeng/PymGrid/internal/pipeline"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/ghanapayeng/PymGrid/internal/command"
)

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "status" || os.Args[1] == "verify") {
		if err := progress(os.Args[2:], os.Args[1] == "verify"); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "submit" {
		if err := submit(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	os.Exit(command.Run("pymgrid", os.Args[1:], os.Stdout, os.Stderr))
}

func submit(args []string) error {
	flags := flag.NewFlagSet("submit", flag.ContinueOnError)
	w := flags.Int("width", 800, "target width")
	h := flags.Int("height", 600, "target height")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 1 || *w < 1 || *h < 1 || *w > 16384 || *h > 16384 || int64(*w)*int64(*h) > 40000000 {
		return fmt.Errorf("usage: pymgrid submit [--width 800 --height 600] FOLDER (dimensions 1–16384, at most 40 megapixels)")
	}
	token := os.Getenv("PYMGRID_API_TOKEN")
	if token == "" {
		b, err := os.ReadFile(".env.api-token")
		if err != nil {
			return err
		}
		token = strings.TrimSpace(string(b))
	}
	batch, keys, err := jobs.Stage(flags.Arg(0))
	if err != nil {
		return err
	}
	job := jobs.Request{Width: *w, Height: *h, Inputs: keys}
	data, err := json.Marshal(job)
	if err != nil || !job.Valid() || len(data) > jobs.MaxBody {
		os.RemoveAll(batch)
		return fmt.Errorf("invalid or oversized manifest")
	}
	req, err := http.NewRequest("POST", "http://127.0.0.1:8080/api/v1/jobs", bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("submission unconfirmed, retained %s: %w", batch, err)
	}
	defer res.Body.Close()
	if res.StatusCode != 201 {
		if res.StatusCode >= 400 && res.StatusCode < 500 {
			os.RemoveAll(batch)
		}
		return fmt.Errorf("submission failed: %s", res.Status)
	}
	var result jobs.Result
	if err = json.NewDecoder(res.Body).Decode(&result); err != nil {
		return err
	}
	fmt.Printf("Queued job %s with %d tasks (%dx%d)\n", result.ID, result.Tasks, *w, *h)
	return nil
}

func progress(args []string, verify bool) error {
	flags := flag.NewFlagSet("status", flag.ContinueOnError)
	watch := flags.Bool("watch", false, "refresh every two seconds")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 1 || !pipeline.UUID.MatchString(flags.Arg(0)) {
		return fmt.Errorf("usage: pymgrid status [--watch] JOB_UUID")
	}
	token := os.Getenv("PYMGRID_API_TOKEN")
	if token == "" {
		b, err := os.ReadFile(".env.api-token")
		if err != nil {
			return err
		}
		token = strings.TrimSpace(string(b))
	}
	if verify {
		res, err := pipeline.Request(context.Background(), token, "job="+flags.Arg(0)+"&verify=1", nil)
		if err != nil {
			return err
		}
		defer res.Body.Close()
		var report struct {
			Verified int
			Error    string
		}
		if err = json.NewDecoder(res.Body).Decode(&report); err != nil {
			return err
		}
		if res.StatusCode != 200 {
			return fmt.Errorf("verification failed: %s", report.Error)
		}
		fmt.Printf("Verified %d PNG outputs, input IDs and dimensions\n", report.Verified)
		return nil
	}
	for {
		res, err := pipeline.Request(context.Background(), token, "job="+flags.Arg(0), nil)
		if err != nil {
			return err
		}
		if res.StatusCode != 200 {
			res.Body.Close()
			return fmt.Errorf("status: %s", res.Status)
		}
		var p pipeline.Progress
		err = json.NewDecoder(res.Body).Decode(&p)
		res.Body.Close()
		if err != nil {
			return err
		}
		fmt.Printf("%s %s | %d/%d succeeded | %d running | %d failed | %d retries | %ds elapsed\n", p.Job, p.Status, p.Done, p.Total, p.Running, p.Failed, p.Retries, p.Seconds)
		if p.Assignments != "" {
			fmt.Println(p.Assignments)
		}
		if !*watch || p.Status != "running" && p.Status != "queued" {
			if p.Outputs != "" {
				fmt.Println(p.Outputs)
			}
			if p.Status == "failed" {
				return fmt.Errorf("job failed")
			}
			return nil
		}
		time.Sleep(2 * time.Second)
	}
}
