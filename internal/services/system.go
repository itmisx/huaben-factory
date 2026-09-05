package services

import (
	"context"
	"os"
	"path/filepath"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"

	"huaben-factory/internal/ffbin"
	"huaben-factory/internal/model"
	"huaben-factory/internal/orchestr"
	"huaben-factory/internal/proc"
)

// SystemService 提供桌面端特有的能力：原生对话框、文件管理器跳转、依赖自检。
type SystemService struct {
	deps      *Deps
	app       *application.App
	version   string
	buildTime string
}

// NewSystemServiceLazy 先建实例，app 稍后注入。
// application.New 求值 Services 时 app 尚不存在，故不能在构造期传入。
func NewSystemServiceLazy(d *Deps) *SystemService { return &SystemService{deps: d} }

// AttachApp 在 application.New 之后注入 app 与版本信息。
//
// 刻意做成包级函数而非方法：Wails 会为 Service 的**所有导出方法**生成前端绑定，
// 而这个入口收的是 *application.App，前端既拿不到也不该调用它。
func AttachApp(s *SystemService, app *application.App, version, buildTime string) {
	s.app, s.version, s.buildTime = app, version, buildTime
}

// ServiceStartup 异步探测 ffmpeg：探测要起子进程，放同步路径会拖慢冷启动，
// 而 ServiceStartup 返回 error 会阻止应用启动。
func (s *SystemService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	go func() {
		// 不重探：bootstrap 已经探过并填好缓存，这里只负责把结果广播给前端。
		// 冷启动少起两个子进程，Windows 上也少闪两下。
		info := s.deps.FFInfo(ctx)
		s.deps.Bus.Emit(orchestr.TopicFfmpeg, info)
	}()
	return nil
}

// PickDirectory 唤起系统目录选择对话框。用户取消时返回空串而非错误。
func (s *SystemService) PickDirectory(title string) (string, error) {
	dir, err := s.app.Dialog.OpenFileWithOptions(&application.OpenFileDialogOptions{
		Title:                title,
		CanChooseDirectories: true,
		CanChooseFiles:       false,
		CanCreateDirectories: true,
	}).PromptForSingleSelection()
	if err != nil {
		return "", model.Wrap(err, model.CodeInternal, "打开目录对话框失败")
	}
	return dir, nil
}

// RevealInFolder 在系统文件管理器中定位到该路径。
// Wails v3 没有内置此能力，只能起子进程。
func (s *SystemService) RevealInFolder(path string) error {
	if path == "" {
		return model.Errf(model.CodeInvalidInput, "路径为空")
	}
	// 必须是存在的绝对路径。调用方曾传过相对路径：open(1) 以应用自身的工作目录
	// 去解析，必然落空；而下面只 Start 不 Wait，启动之后的失败无从得知，
	// 于是表现为「点了没反应，也没有任何报错」。这两条校验把失败提前暴露出来。
	if !filepath.IsAbs(path) {
		return model.Errf(model.CodeInvalidInput, "需要绝对路径，实得 %q", path)
	}
	if _, err := os.Stat(path); err != nil {
		return model.Errf(model.CodeNotFound, "路径不存在：%s", path)
	}
	var cmd *proc.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = proc.Command("open", "-R", path)
	case "windows":
		// explorer 的 /select 语法要求逗号后紧跟路径，中间不能有空格
		cmd = proc.Command("explorer", "/select,"+path)
	default:
		cmd = proc.Command("xdg-open", path)
	}
	if err := cmd.Start(); err != nil {
		return model.Wrap(err, model.CodeInternal, "无法打开文件管理器")
	}
	return nil
}

// FfmpegStatus 返回缓存的探测结果；尚未探测完时即时探一次。
func (s *SystemService) FfmpegStatus() ffbin.Info {
	if info, ok := s.deps.FF.Get(); ok {
		return info
	}
	return s.deps.RefreshFF(context.Background())
}

// RedetectFfmpeg 供设置页的「重新检测」按钮调用。
// ffmpegPath 为用户手动指定的可执行文件路径，可为空。
func (s *SystemService) RedetectFfmpeg(ffmpegPath string) ffbin.Info {
	info := s.deps.FF.Refresh(context.Background(), ffmpegPath)
	s.deps.Bus.Emit(orchestr.TopicFfmpeg, info)
	return info
}

// OpenLogDir 打开日志目录，供用户在报问题时取现场。
func (s *SystemService) OpenLogDir() error {
	return s.RevealInFolder(s.deps.Store.Paths().LogDir())
}

// AppInfo 供关于页展示。
type AppInfo struct {
	Version   string `json:"version"`
	BuildTime string `json:"buildTime"`
	DataDir   string `json:"dataDir"`
	OS        string `json:"os"`
	Arch      string `json:"arch"`
}

func (s *SystemService) AppInfo() AppInfo {
	return AppInfo{
		Version: s.version, BuildTime: s.buildTime,
		DataDir: s.deps.Store.Paths().Root,
		OS:      runtime.GOOS, Arch: runtime.GOARCH,
	}
}
