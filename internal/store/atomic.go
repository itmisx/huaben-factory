package store

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// 这几个接缝都是为了让重试逻辑在 macOS 上被测到——
// 真实故障只在 Windows 上发生，没有注入点就等于改完无从验证。
var (
	osRename        = os.Rename
	osReadFile      = os.ReadFile
	renameTransient = isTransientRename

	// 退避 10/20/40/80/160/320ms，约 630ms 封顶。
	// 上限比下限更要紧：ERROR_ACCESS_DENIED 同样是真正权限问题的返回值，
	// 那种情况永远不会成功，为它干等几十秒会把界面卡死在一次本该 5ms 的保存上。
	renameBackoff = []time.Duration{
		10 * time.Millisecond, 20 * time.Millisecond, 40 * time.Millisecond,
		80 * time.Millisecond, 160 * time.Millisecond, 320 * time.Millisecond,
	}
)

// renameWithRetry 处理 Windows 上的文件占用。
//
// os.Rename 在 Windows 上是 MoveFileEx，若目标或源正被第三方进程持有句柄就会失败。
// 最常见的持有者恰恰是被我们自己刚写完的临时文件：Defender / 索引器 / OneDrive
// 会在 Close 之后的毫秒级窗口里扫描新建文件，此时 rename 撞上 SHARING_VIOLATION。
// 类 Unix 的 rename(2) 对打开的句柄无感，因此 renameTransient 在那边恒为 false，
// 循环一次就退出，行为与从前完全一致。
func renameWithRetry(from, to string) error {
	err := osRename(from, to)
	for i := 0; err != nil && renameTransient(err) && i < len(renameBackoff); i++ {
		time.Sleep(renameBackoff[i])
		err = osRename(from, to)
	}
	// 原样返回最后一次的错误：errno 必须能透出，否则排查时看不到是哪种占用
	return err
}

// writeAtomic 写同目录临时文件 → fsync → rename。
// 进程被强杀时目标文件要么是旧内容要么是新内容，不会出现半截 JSON。
// 临时文件必须与目标同目录：跨文件系统 rename 不是原子的。
// Windows 上 os.Rename 覆盖已存在文件是允许的（内部走 MoveFileEx），无需特判。
func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp) // rename 成功后这里是 no-op

	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return renameWithRetry(tmp, path)
}

// WriteJSON 以人可读的缩进格式原子写入。
// 产物是要能手工查看和二次编辑的，所以不压缩。
func WriteJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(path, append(data, '\n'))
}

// ParseError 表示文件读到了，但内容不是合法 JSON。
//
// 与「读不出来」必须分得开：两者的原因、处理方式、给用户的话都不一样。
// 先前二者混在一起，Windows 上一次瞬时的文件占用会被报成「解析失败」，
// 让人以为数据坏了——而数据好端端的。
type ParseError struct {
	Path string
	Err  error
}

func (e *ParseError) Error() string { return e.Err.Error() }
func (e *ParseError) Unwrap() error { return e.Err }

// IsParseError 判断错误是否为「内容不是合法 JSON」。
func IsParseError(err error) bool {
	var pe *ParseError
	return errors.As(err, &pe)
}

// ReadJSON 读取并解析。
//
// 文件不存在时返回 fs.ErrNotExist，调用方据此区分"没有"与"坏了"；
// 内容非法时返回 *ParseError，据此再分出"读不到"与"读坏了"。
//
// 读取带退避重试，与 renameWithRetry 同因：Windows 上 Defender / 索引器 /
// OneDrive 会在文件刚落盘的毫秒级窗口里持有句柄，此时 ReadFile 撞上
// SHARING_VIOLATION。这条路径上读写并发是常态——一个阶段刚结束，界面就会
// 回来重新拉一次故事，而编排器正在写下一个阶段的状态。
func ReadJSON(path string, v any) error {
	data, err := osReadFile(path)
	for i := 0; err != nil && renameTransient(err) && i < len(renameBackoff); i++ {
		time.Sleep(renameBackoff[i])
		data, err = osReadFile(path)
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, v); err != nil {
		return &ParseError{Path: path, Err: err}
	}
	return nil
}

// IsNotExist 判断是否为"文件不存在"。
func IsNotExist(err error) bool { return errors.Is(err, fs.ErrNotExist) }

// Exists 探测路径是否存在。用于判断 output/project.mp4 这类产物。
func Exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
