// Package jobs stages immutable input copies for the single-laptop demo.
package jobs

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/lib/pq"
)

const Root = ".pymgrid/inputs"
const MaxBody = 2 << 20

type Request struct {
	Width  int      `json:"width"`
	Height int      `json:"height"`
	Inputs []string `json:"inputs"`
}

type Result struct {
	ID    string `json:"job_id"`
	Tasks int    `json:"tasks"`
}

func supported(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg", ".png":
		return true
	}
	return false
}

func (r Request) Valid() bool {
	if r.Width < 1 || r.Height < 1 || r.Width > 16384 || r.Height > 16384 || int64(r.Width)*int64(r.Height) > 40_000_000 || len(r.Inputs) == 0 || len(r.Inputs) > 10000 {
		return false
	}
	seen := map[string]bool{}
	for _, k := range r.Inputs {
		if !fs.ValidPath(k) || !strings.HasPrefix(k, "batch-") || !strings.Contains(k, "/") || strings.ContainsAny(k, "\x00\\") || len(k) > 1024 || seen[k] || !supported(k) {
			return false
		}
		seen[k] = true
	}
	return true
}

func Stage(folder string) (string, []string, error) {
	info, err := os.Lstat(folder)
	if err != nil {
		return "", nil, err
	}
	if !info.IsDir() {
		return "", nil, errors.New("expected an image directory")
	}
	if err = os.MkdirAll(Root, 0700); err != nil {
		return "", nil, err
	}
	batch, err := os.MkdirTemp(Root, "batch-")
	if err != nil {
		return "", nil, err
	}
	var keys []string
	err = filepath.WalkDir(folder, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".pymgrid" {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !supported(path) {
			return nil
		}
		rel, err := filepath.Rel(folder, path)
		if err != nil {
			return err
		}
		key := filepath.ToSlash(filepath.Join(filepath.Base(batch), rel))
		if len(keys) >= 10000 || !utf8.ValidString(key) || len(key) > 1024 {
			return fmt.Errorf("input limit exceeded at %q", path)
		}
		if err = copyImage(path, filepath.Join(batch, rel)); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		keys = append(keys, key)
		return nil
	})
	if err == nil && len(keys) == 0 {
		err = errors.New("no JPEG or PNG images found")
	}
	if err != nil {
		os.RemoveAll(batch)
		return "", nil, err
	}
	return batch, keys, nil
}

func copyImage(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err = os.MkdirAll(filepath.Dir(dst), 0700); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err = io.Copy(out, in); err != nil {
		return err
	}
	if _, err = out.Seek(0, 0); err != nil {
		return err
	}
	cfg, _, err := image.DecodeConfig(out)
	if err != nil {
		return err
	}
	if cfg.Width > 16384 || cfg.Height > 16384 || int64(cfg.Width)*int64(cfg.Height) > 40_000_000 {
		return errors.New("image too large")
	}
	if _, err = out.Seek(0, 0); err != nil {
		return err
	}
	_, _, err = image.Decode(out)
	return err
}

// A single statement rolls back the job if any input fails.
const insert = `WITH job AS (
 INSERT INTO public.jobs(target_width,target_height) VALUES ($1,$2) RETURNING id
), added AS (
 INSERT INTO public.tasks(job_id,input_key)
 SELECT job.id,k FROM job CROSS JOIN unnest($3::text[]) AS inputs(k)
 RETURNING job_id
) SELECT job_id,count(*) FROM added GROUP BY job_id`

func Create(ctx context.Context, db *sql.DB, r Request) (Result, error) {
	var result Result
	if !r.Valid() {
		return result, errors.New("invalid job")
	}
	err := db.QueryRowContext(ctx, insert, r.Width, r.Height, pq.Array(r.Inputs)).Scan(&result.ID, &result.Tasks)
	return result, err
}
