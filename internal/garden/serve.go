package garden

import (
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Handler serves a built site from dir. http.FileServer already maps /foo/ to
// /foo/index.html; this adds the site's 404.html for missing paths and strips
// baseURL, so a site built with --base-url previews correctly.
func Handler(dir, baseURL string) http.Handler {
	files := http.FileServer(http.Dir(dir))
	prefix := basePath(baseURL)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if prefix != "" {
			if p != prefix && !strings.HasPrefix(p, prefix+"/") {
				notFound(w, dir)
				return
			}
			p = strings.TrimPrefix(p, prefix)
			if p == "" {
				p = "/"
			}
		}

		full := filepath.Join(dir, filepath.FromSlash(path.Clean("/"+p)))
		info, err := os.Stat(full)
		if err != nil || (info.IsDir() && !exists(filepath.Join(full, "index.html"))) {
			notFound(w, dir)
			return
		}

		r2 := r.Clone(r.Context())
		r2.URL.Path = p
		files.ServeHTTP(w, r2)
	})
}

func notFound(w http.ResponseWriter, dir string) {
	b, err := os.ReadFile(filepath.Join(dir, "404.html"))
	if err != nil {
		http.NotFound(w, nil)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	w.Write(b)
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// Serve builds the site, then serves it on addr until the server fails.
func Serve(cfg Config, addr string) error {
	stats, err := Build(cfg)
	if err != nil {
		return err
	}
	fmt.Println(stats)
	fmt.Printf("Serving %s at http://%s%s/\n", cfg.OutDir, displayAddr(addr), basePath(cfg.BaseURL))
	fmt.Println("Press Ctrl+C to stop. Re-run to rebuild.")
	return http.ListenAndServe(addr, Handler(cfg.OutDir, cfg.BaseURL))
}

func displayAddr(addr string) string {
	if strings.HasPrefix(addr, ":") {
		return "localhost" + addr
	}
	return addr
}

// basePath is the path part of a base URL: "https://x.org/garden/" and
// "garden" both give "/garden".
func basePath(baseURL string) string {
	s := normalizeBaseURL(baseURL)
	if i := strings.Index(s, "://"); i >= 0 {
		rest := s[i+3:]
		j := strings.IndexByte(rest, '/')
		if j < 0 {
			return ""
		}
		return rest[j:]
	}
	return s
}
