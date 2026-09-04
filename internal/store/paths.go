package store

import (
	"os"
	"path/filepath"
)

// AppDirName 是应用数据根目录名。macOS 与 Windows 使用同一路径形态（~/.huaben-factory），
// 刻意不走 os.UserConfigDir()——那会在 macOS 返回 Application Support、Windows 返回 %AppData%，
// 正是我们要绕开的分叉。代价是牺牲 macOS 惯例，换来跨平台单一路径、可直接 cd 进去排查、
// 备份迁移只需拷一个目录（PRD §7.2）。
const AppDirName = ".huaben-factory"

// Paths 集中所有磁盘路径的推导，避免各处硬编码。
type Paths struct {
	Root string // ~/.huaben-factory

	// isolated 标记这是测试用的临时根目录。系统钥匙串是**机器全局**命名空间，
	// 不随 Root 变化，因此仅隔离目录并不能隔离密钥——测试跑一次就会把
	// 用户真实凭据覆盖成测试值。置位后密钥一律走临时目录下的文件。
	isolated bool
}

func NewPaths() (Paths, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Paths{}, err
	}
	return Paths{Root: filepath.Join(home, AppDirName)}, nil
}

// NewPathsAt 用于测试：根目录指向临时目录，且不触碰系统钥匙串。
func NewPathsAt(root string) Paths { return Paths{Root: root, isolated: true} }

// UsesSystemKeyring 报告密钥是否应存入系统钥匙串。
// 测试环境返回 false，避免污染用户的真实凭据。
func (p Paths) UsesSystemKeyring() bool { return !p.isolated }

func (p Paths) Registry() string        { return filepath.Join(p.Root, "registry.json") }
func (p Paths) Settings() string        { return filepath.Join(p.Root, "settings.json") }
func (p Paths) Secrets() string         { return filepath.Join(p.Root, "secrets.json") }
func (p Paths) CacheDir() string        { return filepath.Join(p.Root, "cache") }
func (p Paths) LogDir() string          { return filepath.Join(p.Root, "logs") }
func (p Paths) DefaultProjects() string { return filepath.Join(p.Root, "projects") }

// DefaultWorkDir 是未自定义目录时项目的落地位置。
func (p Paths) DefaultWorkDir(projectID string) string {
	return filepath.Join(p.DefaultProjects(), projectID)
}

// EnsureRoot 创建根目录及其固定子目录，并在 Windows 上打隐藏属性
// （Windows 靠文件属性而非点号前缀判断隐藏，否则用户主目录里会平白多一个可见文件夹）。
func (p Paths) EnsureRoot() error {
	for _, d := range []string{p.Root, p.CacheDir(), p.LogDir(), p.DefaultProjects()} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	return hideIfNeeded(p.Root)
}

// ── 故事目录布局 ──
// <work_dir>/project.json
// <work_dir>/stories/<story_id>/{story.json,storyboard.json,panels/,audio/,input/,output/}

func StoriesDir(workDir string) string { return filepath.Join(workDir, "stories") }

func StoryDir(workDir, storyID string) string {
	return filepath.Join(StoriesDir(workDir), storyID)
}

func ProjectFile(workDir string) string { return filepath.Join(workDir, "project.json") }

func StoryFile(workDir, storyID string) string {
	return filepath.Join(StoryDir(workDir, storyID), "story.json")
}

func StoryboardFile(workDir, storyID string) string {
	return filepath.Join(StoryDir(workDir, storyID), "storyboard.json")
}

func OutputFile(workDir, storyID string) string {
	return filepath.Join(StoryDir(workDir, storyID), "output", "project.mp4")
}

// StorySubdirs 是创建故事时预建的子目录。
func StorySubdirs() []string { return []string{"panels", "audio", "input", "output"} }
