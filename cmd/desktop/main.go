// PymGrid desktop runs on a private loopback port and uses the system browser.
package main

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ghanapayeng/PymGrid/internal/resize"
)

//go:embed index.html
var page []byte

const version = "0.1.0"

type app struct {
	key, host, root string
	busy            atomic.Bool
	done            atomic.Int32
	stop            chan struct{}
	once            sync.Once
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--version" {
		fmt.Println("PymGrid", version)
		return
	}
	root, err := os.MkdirTemp("", "pymgrid-session-*")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(root)
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	var secret [32]byte
	if _, err = rand.Read(secret[:]); err != nil {
		log.Fatal(err)
	}
	a := &app{key: hex.EncodeToString(secret[:]), host: l.Addr().String(), root: root, stop: make(chan struct{})}
	s := &http.Server{Handler: a, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 5 * time.Minute, IdleTimeout: 60 * time.Second}
	go func() { <-a.stop; time.Sleep(300 * time.Millisecond); s.Close() }()
	url := "http://" + a.host + "/#" + a.key
	fmt.Println("Open this private link in your browser:", url)
	var c *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		c = exec.Command("open", url)
	case "windows":
		c = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url)
	default:
		c = exec.Command("xdg-open", url)
	}
	if os.Getenv("PYMGRID_HEADLESS") == "" {
		go func() {
			if err := c.Run(); err != nil {
				log.Print(err)
			}
		}()
	}
	if err = s.Serve(l); err != http.ErrServerClosed {
		log.Print(err)
	}
}
func (a *app) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; connect-src 'self'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src blob:; frame-ancestors 'none'; form-action 'none'")
	if r.Host != a.host {
		w.WriteHeader(403)
		return
	}
	if r.URL.Path == "/" && r.Method == "GET" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(page)
		return
	}
	if r.Header.Get("Authorization") != "Bearer "+a.key || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+a.host) {
		w.WriteHeader(403)
		return
	}
	switch r.Method + " " + r.URL.Path {
	case "GET /progress":
		fmt.Fprint(w, a.done.Load())
	case "POST /quit":
		w.WriteHeader(204)
		a.once.Do(func() { close(a.stop) })
	case "POST /batch":
		if !a.busy.CompareAndSwap(false, true) {
			http.Error(w, "Another batch is running", 409)
			return
		}
		defer a.busy.Store(false)
		a.done.Store(0)
		a.batch(w, r)
	default:
		w.WriteHeader(404)
	}
}
func (a *app) batch(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 256<<20)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		http.Error(w, "Invalid upload or batch exceeds 256 MiB", 400)
		return
	}
	defer r.MultipartForm.RemoveAll()
	width, _ := strconv.Atoi(r.FormValue("width"))
	height, _ := strconv.Atoi(r.FormValue("height"))
	files := r.MultipartForm.File["images"]
	if width < 1 || height < 1 || width > 8192 || height > 8192 || width*height > 16000000 || len(files) < 1 || len(files) > 100 {
		http.Error(w, "Choose 1–100 images and an output up to 16 megapixels", 400)
		return
	}
	dir, err := os.MkdirTemp(a.root, "batch-")
	if err != nil {
		http.Error(w, "Cannot create temporary folder", 500)
		return
	}
	defer os.RemoveAll(dir)
	paths := make([]string, len(files))
	for i, h := range files {
		f, e := h.Open()
		if e != nil {
			http.Error(w, "Cannot read file", 400)
			return
		}
		cfg, format, e := image.DecodeConfig(f)
		if e != nil || cfg.Width > 16384 || cfg.Height > 16384 || int64(cfg.Width)*int64(cfg.Height) > 40000000 || (format != "png" && format != "jpeg") {
			f.Close()
			http.Error(w, fmt.Sprintf("Image %d is invalid or over 40 megapixels", i+1), 400)
			return
		}
		paths[i] = filepath.Join(dir, fmt.Sprintf("%03d.%s", i+1, format))
		e = save(f, paths[i])
		f.Close()
		if e != nil {
			http.Error(w, "Cannot stage input", 500)
			return
		}
	}
	if token := r.Header.Get("X-Cluster-Token"); token != "" {
		if err = a.submit(w, r, token, paths, width, height); err != nil {
			http.Error(w, err.Error(), 502)
		}
		return
	}
	workers := min(3, runtime.NumCPU(), len(paths))
	queue := make(chan int, len(paths))
	for i := range paths {
		queue <- i
	}
	close(queue)
	var wg sync.WaitGroup
	errs := make([]error, len(paths))
	for n := 0; n < workers; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range queue {
				if r.Context().Err() != nil {
					return
				}
				errs[i] = convert(paths[i], width, height)
				if errs[i] == nil {
					a.done.Add(1)
				}
			}
		}()
	}
	wg.Wait()
	if r.Context().Err() != nil {
		return
	}
	for i, e := range errs {
		if e != nil {
			http.Error(w, fmt.Sprintf("Image %d could not be resized", i+1), 422)
			return
		}
	}
	w.Header().Set("Content-Type", "application/zip")
	z := zip.NewWriter(w)
	for i, path := range paths {
		name := fmt.Sprintf("%03d.png", i+1)
		dest, e := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if e != nil {
			return
		}
		f, e := os.Open(path + ".out")
		if e != nil {
			return
		}
		_, e = io.Copy(dest, f)
		f.Close()
		if e != nil {
			return
		}
	}
	z.Close()
}
func save(in io.ReadSeeker, path string) error {
	if _, err := in.Seek(0, 0); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, in)
	if err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
func convert(path string, w, h int) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	var b bytes.Buffer
	if err = resize.Encode(f, &b, w, h); err != nil {
		return err
	}
	return os.WriteFile(path+".out", b.Bytes()[32:], 0600)
}
func (a *app) submit(w http.ResponseWriter, r *http.Request, token string, paths []string, width, height int) error {
	client := &http.Client{Timeout: 35 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	var keys []string
	for _, p := range paths {
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(r.Context(), "POST", "http://127.0.0.1:8080/api/v1/pipeline?upload=1", f)
		if err != nil {
			f.Close()
			return err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		res, err := client.Do(req)
		if err != nil {
			return fmt.Errorf("Start the local PymGrid controller first")
		}
		var item struct{ Key string }
		err = json.NewDecoder(res.Body).Decode(&item)
		res.Body.Close()
		if err != nil || res.StatusCode != 201 || item.Key == "" {
			return fmt.Errorf("Upload rejected. Check the controller version and API token")
		}
		keys = append(keys, item.Key)
		a.done.Add(1)
	}
	b, _ := json.Marshal(map[string]any{"inputs": keys, "width": width, "height": height})
	req, err := http.NewRequestWithContext(r.Context(), "POST", "http://127.0.0.1:8080/api/v1/jobs", bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("Submission unconfirmed. Check the dashboard before retrying")
	}
	defer res.Body.Close()
	if res.StatusCode != 201 {
		return fmt.Errorf("Controller rejected the batch")
	}
	w.Header().Set("Content-Type", "application/json")
	_, err = io.Copy(w, io.LimitReader(res.Body, 4096))
	return err
}
