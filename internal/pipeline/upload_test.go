package pipeline

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/ghanapayeng/PymGrid/internal/jobs"
)

func TestStageUpload(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(wd)
	var b bytes.Buffer
	png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 8, 6)))
	for _, valid := range []bool{true, false} {
		data := b.Bytes()
		if !valid {
			data = []byte("no image")
		}
		req := httptest.NewRequest("POST", Path+"?upload=1", bytes.NewReader(data))
		w := httptest.NewRecorder()
		Handler(nil).ServeHTTP(w, req)
		if !valid {
			if w.Code != 422 {
				t.Fatal(w.Code)
			}
			continue
		}
		var result struct{ Key string }
		if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &result) != nil {
			t.Fatal(w.Code)
		}
		staged, err := os.ReadFile(filepath.Join(jobs.Root, result.Key))
		if err != nil || !bytes.Equal(staged, data) {
			t.Fatal(err)
		}
	}
}
