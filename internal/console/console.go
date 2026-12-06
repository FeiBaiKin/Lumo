// Package console 从外部静态目录提供 Console SPA 的静态资源与前端路由回退。
//
// 本包的 Handler 期望被挂载在 MountPath 下，内部已处理前缀剥离。
package console

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// MountPath 是 Console 的挂载前缀，必须与 web/vite.config.ts 的 base 一致。
const MountPath = "/console/"

// DefaultWebDir 是后台前端构建产物的默认目录。
const DefaultWebDir = "./web/dist"

// Built 报告指定目录下的 Console 前端产物是否已就绪。
// 未构建时后端仍可启动，Console 路由返回构建提示。
func Built(dir string) bool {
	_, ok := resolveBuiltDir(dir)
	return ok
}

// ResolveDir 返回实际提供静态文件的目录路径（兼容指向 web 根目录或 web/dist 目录）。
func ResolveDir(dir string) string {
	if resolved, ok := resolveBuiltDir(dir); ok {
		return resolved
	}
	trimmed := strings.TrimSpace(dir)
	if trimmed == "" {
		return DefaultWebDir
	}
	return trimmed
}

func resolveBuiltDir(dir string) (string, bool) {
	trimmed := strings.TrimSpace(dir)
	if trimmed == "" {
		trimmed = DefaultWebDir
	}
	distSub := filepath.Join(trimmed, "dist")
	if hasBuiltIndex(distSub) {
		return distSub, true
	}
	if hasBuiltIndex(trimmed) {
		return trimmed, true
	}
	return "", false
}

func hasBuiltIndex(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, "index.html"))
	if err != nil || info.IsDir() {
		return false
	}
	// 排除尚未构建的 Vite 源码根目录（含 src/ 但无 assets/）
	if isDir(filepath.Join(dir, "src")) && !isDir(filepath.Join(dir, "assets")) {
		return false
	}
	return true
}

func isDir(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

// Handler 返回从磁盘目录提供 Console SPA 的静态资源处理器（已含 MountPath 前缀剥离）。
//
// 行为：命中真实文件则直接返回；未命中且请求不带扩展名时回退到 index.html，
// 以支持前端的 history 路由。前端产物不存在时返回 501 提示；后续构建完成后无需重启即可生效。
func Handler(dir string) http.Handler {
	compressed := &gzipCache{files: map[string]gzipEntry{}}
	prefix := strings.TrimSuffix(MountPath, "/")
	return http.StripPrefix(prefix, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resolved, ok := resolveBuiltDir(dir)
		if !ok {
			notBuilt(w, r)
			return
		}
		serveSPA(w, r, os.DirFS(resolved), compressed)
	}))
}

// spaHandler 在给定文件系统上实现 SPA 静态服务与 history 路由回退。
func spaHandler(assets fs.FS) http.Handler {
	compressed := &gzipCache{files: map[string]gzipEntry{}}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		serveSPA(w, r, assets, compressed)
	})
}

func serveSPA(w http.ResponseWriter, r *http.Request, assets fs.FS, compressed *gzipCache) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if name == "" {
		name = "index.html"
	}

	info, statErr := fs.Stat(assets, name)
	if statErr != nil {
		if !errors.Is(statErr, fs.ErrNotExist) {
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
		// 带扩展名的请求视为静态资源，缺失即 404，不回退到 index.html
		if path.Ext(name) != "" {
			http.NotFound(w, r)
			return
		}
		serveIndex(w, r, assets)
		return
	}
	if info.IsDir() {
		serveIndex(w, r, assets)
		return
	}

	// 带内容哈希的构建产物可长期缓存；index.html 必须每次回源校验
	if strings.HasPrefix(name, "assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		if compressible(name) {
			w.Header().Add("Vary", "Accept-Encoding")
			if acceptsGzip(r) {
				if data, ok := compressed.get(assets, name, info); ok {
					serveGzip(w, r, name, data)
					return
				}
			}
		}
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	http.FileServer(http.FS(assets)).ServeHTTP(w, r)
}

type gzipEntry struct {
	size    int64
	modTime int64
	data    []byte
}

// gzipCache 按文件大小与修改时间缓存压缩后的静态资源，磁盘文件更新后自动重算。
type gzipCache struct {
	mu    sync.Mutex
	files map[string]gzipEntry
}

func (c *gzipCache) get(assets fs.FS, name string, info fs.FileInfo) ([]byte, bool) {
	size := info.Size()
	modTime := info.ModTime().UnixNano()

	c.mu.Lock()
	if entry, ok := c.files[name]; ok && entry.size == size && entry.modTime == modTime {
		c.mu.Unlock()
		return entry.data, entry.data != nil
	}
	c.mu.Unlock()

	raw, err := fs.ReadFile(assets, name)
	if err != nil {
		return nil, false
	}
	var buf bytes.Buffer
	zw, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		return nil, false
	}
	var compressed []byte
	if _, err := zw.Write(raw); err == nil && zw.Close() == nil && buf.Len() < len(raw) {
		compressed = buf.Bytes()
	}

	c.mu.Lock()
	c.files[name] = gzipEntry{size: size, modTime: modTime, data: compressed}
	c.mu.Unlock()
	return compressed, compressed != nil
}

func compressible(name string) bool {
	switch path.Ext(name) {
	case ".js", ".css", ".svg", ".json", ".map":
		return true
	}
	return false
}

func acceptsGzip(r *http.Request) bool {
	for _, part := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		coding, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		if strings.EqualFold(strings.TrimSpace(coding), "gzip") {
			return strings.ReplaceAll(strings.TrimSpace(params), " ", "") != "q=0"
		}
	}
	return false
}

func serveGzip(w http.ResponseWriter, r *http.Request, name string, data []byte) {
	if ctype := mime.TypeByExtension(path.Ext(name)); ctype != "" {
		w.Header().Set("Content-Type", ctype)
	}
	w.Header().Set("Content-Encoding", "gzip")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(data)
}

func serveIndex(w http.ResponseWriter, r *http.Request, assets fs.FS) {
	data, err := fs.ReadFile(assets, "index.html")
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(data)
}

func notBuilt(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusNotImplemented)
	_, _ = w.Write([]byte("Console 前端尚未构建，请先执行：task web:build\n"))
}
