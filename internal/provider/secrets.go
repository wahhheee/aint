package provider

import (
	"fmt"
	"maps"
	"os"
	"strings"
	"sync"

	"github.com/wahhheee/aint/internal/pkg/fsx"
	"github.com/wahhheee/aint/internal/pkg/jsonx"
)

// Secrets 是 <数据目录>/secrets.json。只有用户选择加密迁移时才导出在用的模型凭据。
//
// 单独成文件而不放进数据库，是为了备份或分享数据时可以简单地排除它。
// Unix 下权限 0600；Windows 下依赖用户目录的 ACL（文件位于程序旁的 aint-data/ 中）。
type Secrets struct {
	path string
	mu   sync.Mutex
	data map[string]string
}

// OpenSecrets 打开（不存在时视为空）密钥文件。
func OpenSecrets(path string) (*Secrets, error) {
	s := &Secrets{path: path, data: map[string]string{}}
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("读取 secrets.json 失败: %w", err)
	}
	if err := jsonx.Unmarshal(b, &s.data); err != nil || s.data == nil {
		return nil, fmt.Errorf("secrets.json 格式不正确，请检查本机密钥文件")
	}
	return s, nil
}

// ModelKey 只读取落盘的模型凭据。旧库的引用不能用来读取环境变量或其他本机授权。
func (s *Secrets) ModelKey(ref string) string {
	if !strings.HasPrefix(ref, "provider:") {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data[ref]
}

// ApplyTransfer 在切换资料库时原子写入一批新引用，或清理失效的引用。
// 不覆盖已有密钥，数据库提交前后始终有可用的旧副本。
func (s *Secrets) ApplyTransfer(add map[string]string, drop []string) error {
	if len(add)+len(drop) == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next := maps.Clone(s.data)
	for ref, value := range add {
		if _, exists := next[ref]; exists || !transferRef(ref) {
			return fmt.Errorf("无法分配新的密钥引用")
		}
		next[ref] = value
	}
	for _, ref := range drop {
		if transferRef(ref) {
			delete(next, ref)
		}
	}
	old := s.data
	s.data = next
	if err := s.flush(); err != nil {
		s.data = old
		return err
	}
	return nil
}

func transferRef(ref string) bool {
	return strings.HasPrefix(ref, "provider:") || strings.HasPrefix(ref, "transfer:")
}

// Resolve 解析密钥引用：普通键取自 secrets.json；"env:NAME" 取自环境变量（便于 CI 与开发调试）。
func (s *Secrets) Resolve(ref string) (string, error) {
	if name, ok := strings.CutPrefix(ref, "env:"); ok {
		v := os.Getenv(name)
		if v == "" {
			return "", fmt.Errorf("环境变量 %s 未设置", name)
		}
		return v, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.data[ref]
	if !ok {
		return "", fmt.Errorf("密钥 %s 不存在", ref)
	}
	return v, nil
}

// Set 写入密钥并立即原子落盘。
func (s *Secrets) Set(key, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous, existed := s.data[key]
	s.data[key] = value
	if err := s.flush(); err != nil {
		if existed {
			s.data[key] = previous
		} else {
			delete(s.data, key)
		}
		return err
	}
	return nil
}

// Delete 删除密钥。
func (s *Secrets) Delete(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous, existed := s.data[key]
	delete(s.data, key)
	if err := s.flush(); err != nil {
		if existed {
			s.data[key] = previous
		}
		return err
	}
	return nil
}

func (s *Secrets) flush() error {
	b, err := jsonx.MarshalIndent(s.data)
	if err != nil {
		return err
	}
	return fsx.WriteFileAtomic(s.path, b, 0o600)
}
