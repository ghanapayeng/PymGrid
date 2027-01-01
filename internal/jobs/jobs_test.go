package jobs

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestStage(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(wd)
	if err = os.MkdirAll("pics/sub", 0700); err != nil {
		t.Fatal(err)
	}
	if _, _, err = Stage("pics"); err == nil {
		t.Fatal("accepted empty folder")
	}
	for _, p := range []string{"pics/x.PNG", "pics/sub/x.PNG"} {
		f, err := os.Create(p)
		if err != nil {
			t.Fatal(err)
		}
		if err = png.Encode(f, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
	if err = os.WriteFile("pics/info.txt", nil, 0600); err != nil {
		t.Fatal(err)
	}
	batch, keys, err := Stage("pics")
	if err != nil || len(keys) != 2 || !(Request{1, 1, keys}).Valid() {
		t.Fatal(keys, err)
	}
	for _, k := range keys {
		if _, err = os.Stat(filepath.Join(Root, k)); err != nil {
			t.Fatal(err)
		}
	}
	os.RemoveAll(batch)
	if err = os.WriteFile("pics/z.jpg", []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err = Stage("pics"); err == nil {
		t.Fatal("accepted broken image")
	}
	if list, err := os.ReadDir(Root); err != nil || len(list) != 0 {
		t.Fatal("leaked batch", list, err)
	}
}
