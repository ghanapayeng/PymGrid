package pipeline

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/ghanapayeng/PymGrid/internal/jobs"
)

func source(a Assignment) (*os.File, error) {
	if !(jobs.Request{Width: a.Width, Height: a.Height, Inputs: []string{a.Input}}).Valid() {
		return nil, fmt.Errorf("invalid input")
	}
	return os.Open(filepath.Join(jobs.Root, a.Input))
}

func verify(a Assignment, r io.Reader, out *os.File) error {
	f, err := source(a)
	if err != nil {
		return err
	}
	defer f.Close()
	hash := sha256.New()
	if _, err = io.Copy(hash, f); err != nil {
		return err
	}
	var digest [32]byte
	if _, err = io.ReadFull(r, digest[:]); err != nil || !bytes.Equal(digest[:], hash.Sum(nil)) {
		return fmt.Errorf("input digest mismatch")
	}
	if _, err = io.Copy(out, r); err != nil {
		return err
	}
	if _, err = out.Seek(0, 0); err != nil {
		return err
	}
	cfg, err := png.DecodeConfig(out)
	if err != nil || cfg.Width != a.Width || cfg.Height != a.Height {
		return fmt.Errorf("unexpected output dimensions")
	}
	if _, err = out.Seek(0, 0); err != nil {
		return err
	}
	_, err = png.Decode(out)
	return err
}

const bucket = "http://127.0.0.1:9000/pymgrid-results"

func s3(ctx context.Context, output io.Writer, args ...string) error {
	pass := os.Getenv("MINIO_ROOT_PASSWORD")
	if pass == "" || strings.ContainsAny(pass, "\r\n") {
		return fmt.Errorf("missing or invalid MinIO password")
	}
	cmd := exec.CommandContext(ctx, "curl", append([]string{"-q", "--silent", "--show-error", "--fail", "--max-time", "8", "--aws-sigv4", "aws:amz:us-east-1:s3", "--config", "-"}, args...)...)
	cmd.Stdin = strings.NewReader(fmt.Sprintf("user = %q\n", "pymgrid:"+pass))
	cmd.Stdout = output
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func EnsureBucket(ctx context.Context) error {
	if err := s3(ctx, io.Discard, "-I", bucket); err == nil {
		return nil
	}
	return s3(ctx, io.Discard, "-X", "PUT", "-H", fmt.Sprintf("x-amz-content-sha256: %x", sha256.Sum256(nil)), bucket)
}

func store(ctx context.Context, a Assignment, file *os.File) error {
	if _, err := file.Seek(0, 0); err != nil {
		return err
	}
	h := sha256.New()
	if _, err := io.Copy(h, file); err != nil {
		return err
	}
	url := bucket + "/" + a.Job + "/" + a.Task + ".png"
	if err := s3(ctx, io.Discard, "-T", file.Name(), "-H", "Content-Type: image/png", "-H", "x-amz-meta-input-id: "+a.Task, "-H", fmt.Sprintf("x-amz-content-sha256: %x", h.Sum(nil)), url); err != nil {
		return err
	}
	actual := sha256.New()
	if err := s3(ctx, actual, url); err != nil {
		return err
	}
	if !bytes.Equal(h.Sum(nil), actual.Sum(nil)) {
		return fmt.Errorf("MinIO readback mismatch")
	}
	return nil
}
