package pipeline

import (
	"bytes"
	"crypto/sha256"
	"image"
	"image/png"
	"os"
	"testing"
)

func TestResultValidation(t *testing.T) {
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(old)
	if err = os.MkdirAll(".pymgrid/inputs/batch-1", 0700); err != nil {
		t.Fatal(err)
	}
	b := []byte("source")
	if err = os.WriteFile(".pymgrid/inputs/batch-1/x.jpg", b, 0600); err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(b)
	var data bytes.Buffer
	data.Write(h[:])
	png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 4, 3)))
	for _, tc := range []struct {
		width, offset int
		valid         bool
	}{{4, 0, true}, {3, 0, false}, {4, 1, false}} {
		f, err := os.CreateTemp(".", "out")
		if err != nil {
			t.Fatal(err)
		}
		err = verify(Assignment{Input: "batch-1/x.jpg", Width: tc.width, Height: 3}, bytes.NewReader(data.Bytes()[tc.offset:]), f)
		f.Close()
		if (err == nil) != tc.valid {
			t.Fatalf("%v: %v", tc, err)
		}
	}
}

func TestAuditKeys(t *testing.T) {
	expected := map[string]bool{"a": true, "b": true}
	if err := checkKeys(expected, []string{"b", "a"}); err != nil {
		t.Fatal(err)
	}
	for _, keys := range [][]string{{"a"}, {"a", "a"}, {"a", "b", "c"}} {
		if checkKeys(expected, keys) == nil {
			t.Fatal(keys)
		}
	}
}
