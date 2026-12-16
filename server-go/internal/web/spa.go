// Package web 托管管理端静态资源（Vite 构建产物）。
package web

import (
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// SPA 从根目录提供前端。找不到文件时回落 index.html（前端路由）。
// 同路径若有 .gz 且客户端接受 gzip，直接返回预压缩文件。
type SPA struct {
	root string
}

func NewSPA(dir string) *SPA {
	if dir == "" {
		return nil
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return &SPA{root: dir}
	}
	return &SPA{root: abs}
}

func (s *SPA) Handler() http.Handler {
	if s == nil {
		return http.NotFoundHandler()
	}
	return http.HandlerFunc(s.serve)
}

func (s *SPA) serve(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	urlPath := path.Clean("/" + r.URL.Path)
	rel := strings.TrimPrefix(urlPath, "/")
	if rel == "" || strings.HasSuffix(urlPath, "/") {
		s.index(w, r)
		return
	}
	full := filepath.Join(s.root, filepath.FromSlash(rel))
	if !isInside(s.root, full) {
		http.NotFound(w, r)
		return
	}
	info, err := os.Stat(full)
	if err != nil || info.IsDir() {
		s.index(w, r)
		return
	}
	s.file(w, r, full, rel)
}

func (s *SPA) index(w http.ResponseWriter, r *http.Request) {
	full := filepath.Join(s.root, "index.html")
	if _, err := os.Stat(full); err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	s.file(w, r, full, "index.html")
}

func (s *SPA) file(w http.ResponseWriter, r *http.Request, full, rel string) {
	ctype := mime.TypeByExtension(path.Ext(rel))
	if ctype == "" {
		ctype = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ctype)
	if strings.HasPrefix(rel, "assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else if rel == "index.html" {
		w.Header().Set("Cache-Control", "no-cache")
	}

	gz := full + ".gz"
	if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		if st, err := os.Stat(gz); err == nil && !st.IsDir() {
			w.Header().Set("Content-Encoding", "gzip")
			w.Header().Set("Vary", "Accept-Encoding")
			http.ServeFile(w, r, gz)
			return
		}
	}
	http.ServeFile(w, r, full)
}

func isInside(root, full string) bool {
	rel, err := filepath.Rel(root, full)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}

// Exists 判断构建产物是否存在。
func Exists(dir string) bool {
	if dir == "" {
		return false
	}
	_, err := os.Stat(filepath.Join(dir, "index.html"))
	return err == nil
}