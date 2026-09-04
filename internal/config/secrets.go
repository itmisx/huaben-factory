package config

import (
	"os"
	"sync"

	"github.com/zalando/go-keyring"

	"huaben-factory/internal/store"
)

const keyringService = "com.huaben.factory"

// Secrets 优先用系统钥匙串（macOS Keychain / Windows 凭据管理器）。
// 钥匙串不可用时（无桌面会话、CI、某些 Linux 环境）降级为 0600 文件，
// 并通过 Storage() 让 UI 明示当前存储方式——降级必须让用户知情。
type Secrets struct {
	mu        sync.RWMutex
	filePath  string
	fallback  map[string]string
	useFile   bool
	probed    bool
	noKeyring bool // 测试根目录：钥匙串是机器全局的，隔离不了，直接不用
}

func NewSecrets(paths store.Paths) *Secrets {
	return &Secrets{
		filePath:  paths.Secrets(),
		fallback:  map[string]string{},
		noKeyring: !paths.UsesSystemKeyring(),
	}
}

// probe 探测钥匙串是否可用。只探一次：每次读写都试会拖慢启动。
func (s *Secrets) probe() {
	if s.probed {
		return
	}
	s.probed = true
	if s.noKeyring {
		s.useFile = true
		s.loadFile()
		return
	}
	const canary = "__probe__"
	if err := keyring.Set(keyringService, canary, "1"); err != nil {
		s.useFile = true
		s.loadFile()
		return
	}
	_ = keyring.Delete(keyringService, canary)
}

func (s *Secrets) loadFile() {
	var m map[string]string
	if err := store.ReadJSON(s.filePath, &m); err == nil {
		s.fallback = m
	}
}

func (s *Secrets) saveFile() error {
	if err := store.WriteJSON(s.filePath, s.fallback); err != nil {
		return err
	}
	return os.Chmod(s.filePath, 0o600)
}

func (s *Secrets) Get(key string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.probe()
	if s.useFile {
		return s.fallback[key]
	}
	v, err := keyring.Get(keyringService, key)
	if err != nil {
		return ""
	}
	return v
}

func (s *Secrets) Set(key, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.probe()
	if s.useFile {
		s.fallback[key] = value
		return s.saveFile()
	}
	return keyring.Set(keyringService, key, value)
}

func (s *Secrets) Delete(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.probe()
	if s.useFile {
		delete(s.fallback, key)
		return s.saveFile()
	}
	if err := keyring.Delete(keyringService, key); err != nil && err != keyring.ErrNotFound {
		return err
	}
	return nil
}

func (s *Secrets) Storage() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.probe()
	if s.useFile {
		return "file" // UI 需标注「当前以文件方式存储」
	}
	return "keyring"
}

// Mask 把密钥掩码成可回显的形式。
// 界面只展示掩码，绝不回读原值——这是 PRD 的安全要求。
func Mask(v string) string {
	if v == "" {
		return ""
	}
	r := []rune(v)
	if len(r) <= 8 {
		return "****"
	}
	return string(r[:4]) + "****" + string(r[len(r)-4:])
}
