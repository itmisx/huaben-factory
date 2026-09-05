package services

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"huaben-factory/internal/config"
	"huaben-factory/internal/ffbin"
	"huaben-factory/internal/provider/composer"
	"huaben-factory/internal/store"
)

// posterRel 是成片封面的固定相对路径，前后端共用同一个约定。
const posterRel = "output/poster.jpg"

// videoRel 是成片本身。
const videoRel = "output/project.mp4"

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
	fi, statErr := os.Stat(full)
	missing := statErr != nil || fi.IsDir()
	// 封面缺失、或者存下来的是一张黑图时，就地补一张。
	// 封面是后加的功能，此前合成的成片目录里根本没有 poster.jpg；而早期版本
	// 抽的又是第 0 帧，正好落在淡入的纯黑处。两种都不该让用户重跑整条流水线。
	if missing || (isPoster(rel) && composer.NearlyBlack(full)) {
		if !a.ensurePoster(r.Context(), dir, rel) && missing {
			http.NotFound(w, r)
			return
		}
	}
	// 单格重绘后文件同名内容已变，禁用缓存避免 WebView 显示旧图
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, full)
}

// ensurePoster 在封面缺失时从成片里抽一帧补上，成功返回 true。
//
// 只认 posterRel 这一个路径：其余产物缺失就是真的缺失，不该在读取路径上做副作用。
func (a *ArtifactService) ensurePoster(ctx context.Context, dir, rel string) bool {
	if !isPoster(rel) {
		return false
	}
	video := filepath.Join(dir, filepath.FromSlash(videoRel))
	if fi, err := os.Stat(video); err != nil || fi.IsDir() {
		return false
	}
	bin := a.ffmpegPath(ctx)
	if bin == "" {
		return false
	}
	// 抽帧是十几毫秒的事，但 ffmpeg 卡住时不能把这个 HTTP 请求一起挂死。
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	out := filepath.Join(dir, filepath.FromSlash(posterRel))
	return composer.ExtractPoster(ctx, bin, video, out) == nil
}

func isPoster(rel string) bool {
	return filepath.ToSlash(filepath.Clean(rel)) == posterRel
}

// ffmpegPath 优先用启动时探测好的缓存；缓存未就绪才现探一次。
func (a *ArtifactService) ffmpegPath(ctx context.Context) string {
	cfgPath := ""
	if a.deps.Cfg != nil {
		cfgPath = a.deps.Cfg.Get(config.KeyFfmpegPath)
	}
	if a.deps.FF != nil {
		if info, ok := a.deps.FF.Get(); ok && info.Found {
			return info.FfmpegPath
		}
		return a.deps.FF.Refresh(ctx, cfgPath).FfmpegPath
	}
	return ffbin.Detect(ctx, cfgPath).FfmpegPath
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
