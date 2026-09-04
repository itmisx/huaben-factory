package services

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"huaben-factory/internal/store"
)

// ArtifactService 以 Route "/artifacts" 注册，供 WebView 直接加载分镜、音频与成片。
// 走 http.ServeFile 而非读成 base64：视频拖动进度依赖 Range，标准库已经处理好。
//
// URL 形如 /artifacts/<project_id>/<story_id>/<相对路径>
type ArtifactService struct {
	deps *Deps
}

func NewArtifactService(d *Deps) *ArtifactService { return &ArtifactService{deps: d} }

func (a *ArtifactService) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	projectID, storyID, rel, ok := parseArtifactPath(r.URL.Path)
	if !ok {
		http.NotFound(w, r)
		return
	}
	p, err := a.deps.Store.Project(projectID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	dir := store.StoryDir(p.WorkDir, storyID)
	full, ok := safeJoin(dir, rel)
	if !ok {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if fi, err := os.Stat(full); err != nil || fi.IsDir() {
		http.NotFound(w, r)
		return
	}
	// 单格重绘后文件同名内容已变，禁用缓存避免 WebView 显示旧图
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, full)
}

// parseArtifactPath 拆出 /artifacts/<pid>/<sid>/<rel...>。
func parseArtifactPath(p string) (projectID, storyID, rel string, ok bool) {
	p = strings.TrimPrefix(p, "/")
	p = strings.TrimPrefix(p, "artifacts/")
	parts := strings.SplitN(p, "/", 3)
	if len(parts) < 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return "", "", "", false
	}
	return parts[0], parts[1], parts[2], true
}

// safeJoin 拼接并确保结果仍在 base 内。
// 防的是 ../../ 这类穿越——URL 里的相对路径来自前端，不能信任。
func safeJoin(base, rel string) (string, bool) {
	full := filepath.Join(base, filepath.Clean("/"+rel))
	baseClean := filepath.Clean(base)
	if full != baseClean && !strings.HasPrefix(full, baseClean+string(os.PathSeparator)) {
		return "", false
	}
	return full, true
}
