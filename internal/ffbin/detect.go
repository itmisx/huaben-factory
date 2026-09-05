// Package ffbin 探测系统 ffmpeg / ffprobe。
// 本项目不打包 ffmpeg 二进制（PRD 决策 D4），因此探测的健壮性直接决定第⑤步能否工作。
package ffbin

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"huaben-factory/internal/proc"
)

// Info 是探测结果，直接交给前端渲染安装引导。
type Info struct {
	Found       bool     `json:"found"` // ffmpeg 与 ffprobe 都可用才为真
	FfmpegPath  string   `json:"ffmpegPath"`
	FfprobePath string   `json:"ffprobePath"`
	Version     string   `json:"version"`
	Encoders    []string `json:"encoders"`
	// VideoEncoder 是本机实际会用的视频编码器，由 PickVideoEncoder 选出。
	// 前端拿不到 Go 方法，而「用哪个编码器」正是排查成片问题时最该看的一条。
	VideoEncoder string `json:"videoEncoder"`
	Source       string `json:"source"` // configured | path | wellknown
	Hint         string `json:"hint"`   // 未找到时给前端展示的引导
}

// wellKnownDirs 是 PATH 之外还要翻的目录。
//
// macOS 上从 Finder 启动的 GUI 进程**不继承 shell 的 PATH**，
// 因此 Homebrew 装的 ffmpeg 单靠 exec.LookPath 找不到——这是本项目最容易翻车的地方。
func wellKnownDirs() []string {
	switch runtime.GOOS {
	case "darwin":
		return []string{"/opt/homebrew/bin", "/usr/local/bin", "/opt/local/bin"}
	case "windows":
		var d []string
		if la := os.Getenv("LOCALAPPDATA"); la != "" {
			d = append(d, filepath.Join(la, "Microsoft", "WinGet", "Links"))
		}
		if pf := os.Getenv("ProgramFiles"); pf != "" {
			d = append(d, filepath.Join(pf, "ffmpeg", "bin"))
		}
		return append(d, `C:\ffmpeg\bin`, `C:\ProgramData\chocolatey\bin`)
	default:
		return []string{"/usr/bin", "/usr/local/bin"}
	}
}

func exeName(base string) string {
	if runtime.GOOS == "windows" {
		return base + ".exe"
	}
	return base
}

// find 依次尝试：用户配置 → PATH → 平台常见目录。
func find(base, configured string) (path, source string) {
	if configured != "" {
		if st, err := os.Stat(configured); err == nil && !st.IsDir() {
			return configured, "configured"
		}
	}
	if p, err := exec.LookPath(base); err == nil {
		return p, "path"
	}
	for _, dir := range wellKnownDirs() {
		p := filepath.Join(dir, exeName(base))
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, "wellknown"
		}
	}
	return "", ""
}

// Detect 执行一次探测。ffmpegPath 为用户在设置页手动指定的路径，可为空。
func Detect(ctx context.Context, ffmpegPath string) Info {
	var info Info
	mp, src := find("ffmpeg", ffmpegPath)
	pp, _ := find("ffprobe", probeSibling(ffmpegPath))
	info.FfmpegPath, info.FfprobePath, info.Source = mp, pp, src

	if mp == "" || pp == "" {
		info.Hint = hint()
		return info
	}
	info.Found = true
	info.Version = parseVersion(run(ctx, mp, "-version"))
	info.Encoders = parseEncoders(run(ctx, mp, "-hide_banner", "-encoders"))
	info.VideoEncoder = info.PickVideoEncoder()
	return info
}

// probeSibling 猜测 ffprobe 与手动指定的 ffmpeg 同目录。
func probeSibling(ffmpegPath string) string {
	if ffmpegPath == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(ffmpegPath), exeName("ffprobe"))
}

func run(ctx context.Context, bin string, args ...string) string {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	proc.Hide(cmd)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return string(out)
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

// parseVersion 从 `ffmpeg -version` 首行取出版本号本身。
// 首行形如 "ffmpeg version 8.1.1 Copyright (c) 2000-2026 the FFmpeg developers"，
// 整行塞进侧栏会折成四行，所以只留 "8.1.1"。发行版常带后缀
// （如 "n7.1-Ubuntu"、"7.1.1_1"），一并保留——那是版本的一部分。
func parseVersion(out string) string {
	line := firstLine(out)
	fields := strings.Fields(line)
	for i, f := range fields {
		if f == "version" && i+1 < len(fields) {
			return fields[i+1]
		}
	}
	return line
}

// parseEncoders 从 `ffmpeg -encoders` 输出里提取编码器名。
// 系统 ffmpeg 的编译选项不可控，合成前必须据此挑选可用编码器。
func parseEncoders(s string) []string {
	var out []string
	for _, ln := range strings.Split(s, "\n") {
		f := strings.Fields(ln)
		if len(f) < 2 || len(f[0]) != 6 || !strings.ContainsAny(f[0], "VAS") {
			continue
		}
		// 表头的图例行长得和编码器行一模一样（" V..... = Video"），
		// 只有名字位是 "="。不排掉的话列表开头会凭空多出四个 "=" 编码器。
		if f[1] == "=" {
			continue
		}
		out = append(out, f[1])
	}
	return out
}

// PickVideoEncoder 按优先级挑选可用的视频编码器。
// libx264 并非人人都有——部分发行版的 ffmpeg 因授权原因不含 GPL 组件。
func (i Info) PickVideoEncoder() string {
	prefer := []string{"libx264", "h264_videotoolbox", "libopenh264", "mpeg4"}
	have := map[string]bool{}
	for _, e := range i.Encoders {
		have[e] = true
	}
	for _, p := range prefer {
		if have[p] {
			return p
		}
	}
	return ""
}

func hint() string {
	switch runtime.GOOS {
	case "darwin":
		return "未检出 FFmpeg。安装：brew install ffmpeg；或在应用设置中手动指定可执行文件路径。"
	case "windows":
		return "未检出 FFmpeg。安装：winget install Gyan.FFmpeg；或在应用设置中手动指定可执行文件路径。"
	default:
		return "未检出 FFmpeg，请通过系统包管理器安装，或在应用设置中手动指定路径。"
	}
}

// Cache 缓存探测结果，避免每次进第⑤步都跑一遍子进程。
type Cache struct {
	mu   sync.RWMutex
	info Info
	done bool
}

func (c *Cache) Get() (Info, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.info, c.done
}

func (c *Cache) Refresh(ctx context.Context, ffmpegPath string) Info {
	info := Detect(ctx, ffmpegPath)
	c.mu.Lock()
	c.info, c.done = info, true
	c.mu.Unlock()
	return info
}
