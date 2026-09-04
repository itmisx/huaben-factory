package store

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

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
	return os.Rename(tmp, path)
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

// ReadJSON 读取并解析。文件不存在时返回 fs.ErrNotExist，调用方据此区分"没有"与"坏了"。
func ReadJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

// IsNotExist 判断是否为"文件不存在"。
func IsNotExist(err error) bool { return errors.Is(err, fs.ErrNotExist) }

// Exists 探测路径是否存在。用于判断 output/project.mp4 这类产物。
func Exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
