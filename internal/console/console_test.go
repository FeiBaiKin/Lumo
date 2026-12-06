package console

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func TestSPAHandlerGzip(t *testing.T) {
	script := strings.Repeat("console.log('lumo');\n", 200)
	assets := fstest.MapFS{
		"index.html":          {Data: []byte("<!doctype html><div id=root></div>")},
		"assets/index-abc.js": {Data: []byte(script)},
		"assets/logo-abc.png": {Data: []byte("\x89PNG not really")},
	}
	h := spaHandler(assets)

	get := func(target, encoding string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, target, http.NoBody)
		if encoding != "" {
			req.Header.Set("Accept-Encoding", encoding)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	rec := get("/assets/index-abc.js", "gzip, br")
	if rec.Header().Get("Content-Encoding") != "gzip" || rec.Body.Len() >= len(script) {
		t.Fatalf("接受 gzip 的客户端应拿到压缩过的脚本：%v，%d 字节", rec.Header(), rec.Body.Len())
	}
	zr, err := gzip.NewReader(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	plain, _ := io.ReadAll(zr)
	if string(plain) != script {
		t.Fatal("解压后与原文件不一致")
	}
	if !strings.Contains(rec.Header().Get("Vary"), "Accept-Encoding") {
		t.Fatal("压缩过的响应必须带 Vary: Accept-Encoding，否则共享缓存会把 gzip 发给不支持的客户端")
	}

	for _, enc := range []string{"", "identity", "gzip;q=0"} {
		if rec := get("/assets/index-abc.js", enc); rec.Header().Get("Content-Encoding") != "" || rec.Body.String() != script {
			t.Errorf("Accept-Encoding=%q 时应发原文件", enc)
		}
	}
	if rec := get("/assets/logo-abc.png", "gzip"); rec.Header().Get("Content-Encoding") != "" {
		t.Error("图片本身已是压缩格式，不该再压")
	}
	if rec := get("/posts/12", "gzip"); !strings.Contains(rec.Body.String(), "id=root") {
		t.Error("前端路由应回退到 index.html")
	}
	if rec := get("/assets/missing.js", "gzip"); rec.Code != http.StatusNotFound {
		t.Errorf("缺失的静态资源应 404，得到 %d", rec.Code)
	}
}

func TestHandlerFromDisk(t *testing.T) {
	webRoot := t.TempDir()
	// 模拟尚未构建的 Vite 源码根目录（含 index.html 与 src/，无 dist/）
	if err := os.MkdirAll(filepath.Join(webRoot, "src"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(webRoot, "index.html"), []byte("<script src=/src/main.tsx></script>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if Built(webRoot) {
		t.Fatal("未构建的源码根目录不应被判定为已构建")
	}

	distDir := filepath.Join(webRoot, "dist")
	h := Handler(distDir)
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/console/", http.NoBody)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("构建前应返回 501，实际 %d", rec.Code)
	}

	// 构建产物落盘后无需重建 Handler 即可访问，且文件变更后压缩缓存随之更新
	if err := os.MkdirAll(filepath.Join(distDir, "assets"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(distDir, "index.html"), []byte("<!doctype html><div id=app></div>"), 0o600); err != nil {
		t.Fatal(err)
	}
	jsPath := filepath.Join(distDir, "assets", "app.js")
	v1 := strings.Repeat("console.log('v1');\n", 100)
	if err := os.WriteFile(jsPath, []byte(v1), 0o600); err != nil {
		t.Fatal(err)
	}
	if !Built(distDir) || !Built(webRoot) {
		t.Fatal("构建后 Built 应返回 true")
	}

	getJS := func() string {
		r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/console/assets/app.js", http.NoBody)
		r.Header.Set("Accept-Encoding", "gzip")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("读取脚本状态码 %d", w.Code)
		}
		zr, err := gzip.NewReader(bytes.NewReader(w.Body.Bytes()))
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(zr)
		return string(data)
	}
	if got := getJS(); got != v1 {
		t.Fatal("首次读取内容不符")
	}

	v2 := strings.Repeat("console.log('version-2-updated');\n", 120)
	if err := os.WriteFile(jsPath, []byte(v2), 0o600); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(jsPath, future, future)
	if got := getJS(); got != v2 {
		t.Fatal("磁盘文件更新后应返回新版压缩内容")
	}
}
