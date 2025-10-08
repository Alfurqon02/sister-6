package main

import (
	"bytes"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const publicDir = "public"

var sizes = map[string]int{
	"10kb":  10 * 1000,
	"100kb": 100 * 1000,
	"1mb":   1 * 1000 * 1000,
	"5mb":   5 * 1000 * 1000,
	"10mb":  10 * 1000 * 1000,
}

type FileMeta struct {
	Name          string `json:"name"`
	Path          string `json:"path"`
	ExpectedBytes int    `json:"expected_bytes"`
	ActualBytes   int64  `json:"actual_bytes"`
	Label         string `json:"label"`
}

var metas = map[string]FileMeta{}

func main() {
	if err := ensureFiles(); err != nil {
		log.Fatalf("ensureFiles: %v", err)
	}

	mux := http.NewServeMux()

	mux.Handle("/api/", http.StripPrefix("/api/", http.FileServer(http.Dir(publicDir))))

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		t, err := template.ParseFiles("templates/index.html")
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		_ = t.Execute(w, nil)
	})

	mux.HandleFunc("/file/", func(w http.ResponseWriter, r *http.Request) {
		sizeKey := strings.ToLower(filepath.Base(r.URL.Path))
		meta, ok := metas[sizeKey]
		if !ok {
			http.NotFound(w, r)
			return
		}
		b, err := os.ReadFile(meta.Path)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<pre style="overflow:auto;max-height:300px;white-space:pre-wrap;word-wrap:break-word;">%s</pre>`,
			template.HTMLEscapeString(string(b)))
	})

	addr := ":8081"
	log.Printf("Server running at http://localhost:8081")
	log.Fatal(http.ListenAndServe(addr, mux))
}

func ensureFiles() error {
	if err := os.MkdirAll(publicDir, 0o755); err != nil {
		return err
	}
	for name, size := range sizes {
		out := filepath.Join(publicDir, name+".html")
		if err := createHTMLFile(out, size, name); err != nil {
			return fmt.Errorf("generate %s: %w", out, err)
		}
		fi, err := os.Stat(out)
		if err != nil {
			return err
		}
		metas[name] = FileMeta{
			Name:          filepath.Base(out),
			Path:          out,
			ExpectedBytes: size,
			ActualBytes:   fi.Size(),
			Label:         name,
		}
		log.Printf("generated %s (%d bytes) label=%s", out, fi.Size(), name)
	}
	return nil
}

func createHTMLFile(path string, totalBytes int, label string) error {
	head := []byte(fmt.Sprintf(
		`<!doctype html><html><head><meta charset="utf-8"><title>%s</title></head><body>`,
		label,
	))
	tail := []byte(`</body></html>`)
	labelBytes := []byte(label)

	payloadBytes := totalBytes - (len(head) + len(tail) + len(labelBytes))
	if payloadBytes < 0 {
		return fmt.Errorf("requested size too small: %d", totalBytes)
	}

	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	if _, err := f.Write(head); err != nil {
		return err
	}
	if _, err := f.Write(labelBytes); err != nil {
		return err
	}

	chunk := bytes.Repeat([]byte("X"), 8192)
	remaining := payloadBytes
	for remaining > 0 {
		n := len(chunk)
		if remaining < n {
			n = remaining
		}
		if _, err := f.Write(chunk[:n]); err != nil {
			return err
		}
		remaining -= n
	}

	if _, err := f.Write(tail); err != nil {
		return err
	}
	return nil
}
