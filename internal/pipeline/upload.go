package pipeline

import (
	"encoding/json"
	"fmt"
	"image"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/ghanapayeng/PymGrid/internal/jobs"
)

// Stage only image bytes. Clients never supply filesystem paths.
func upload(w http.ResponseWriter, r *http.Request) {
	if err := os.MkdirAll(jobs.Root, 0700); err != nil {
		w.WriteHeader(500)
		return
	}
	dir, err := os.MkdirTemp(jobs.Root, "batch-")
	if err != nil {
		w.WriteHeader(500)
		return
	}
	keep := false
	defer func() {
		if !keep {
			os.RemoveAll(dir)
		}
	}()
	tmp := filepath.Join(dir, "source")
	f, err := os.Create(tmp)
	if err != nil {
		w.WriteHeader(500)
		return
	}
	defer f.Close()
	if _, err = io.Copy(f, http.MaxBytesReader(w, r.Body, 256<<20)); err != nil {
		w.WriteHeader(413)
		return
	}
	if _, err = f.Seek(0, 0); err != nil {
		w.WriteHeader(500)
		return
	}
	c, format, err := image.DecodeConfig(f)
	if err != nil || (format != "jpeg" && format != "png") || c.Width > 16384 || c.Height > 16384 || int64(c.Width)*int64(c.Height) > 40000000 {
		w.WriteHeader(422)
		return
	}
	name := fmt.Sprintf("source.%s", format)
	if f.Close() != nil || os.Rename(tmp, filepath.Join(dir, name)) != nil {
		w.WriteHeader(500)
		return
	}
	keep = true
	w.WriteHeader(201)
	json.NewEncoder(w).Encode(map[string]string{"key": filepath.Base(dir) + "/" + name})
}
