package transfer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/wahhheee/aint/internal/pkg/jsonx"
	"github.com/wahhheee/aint/internal/provider"
	"github.com/wahhheee/aint/internal/store"
)

// 密钥只在内存中与预览关联，不进入普通数据包、清单、日志或宿主响应。
type Credentials struct{ entries map[string]credential }

type credential struct {
	Binding string `json:"binding"`
	Value   string `json:"value"`
}

func (c Credentials) Count() int { return len(c.entries) }

// 同一供应商 ID 在导入后会分配新引用。先核对请求实际发往的地址和配置，
// 不能把预览时取出的密钥交给被替换过的供应商。
func eachProvider(ctx context.Context, db store.Querier, visit func(id, ref, binding string) error) error {
	rows, err := db.QueryContext(ctx, `SELECT id,secret_ref,protocol,base_url,COALESCE(headers,'{}'),COALESCE(options,'null') FROM providers`)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id, ref, proto, url, headers, options string
		if err = rows.Scan(&id, &ref, &proto, &url, &headers, &options); err != nil {
			return err
		}
		config, err := jsonx.Marshal([]string{id, proto, url, headers, options})
		if err != nil {
			return errors.New("供应商配置包含无效的文本")
		}
		sum := sha256.Sum256(config)
		if err = visit(id, ref, hex.EncodeToString(sum[:])); err != nil {
			return err
		}
	}
	return rows.Err()
}

func collectCredentials(ctx context.Context, db store.Querier, get func(string) string) (Credentials, []string, error) {
	c := Credentials{entries: make(map[string]credential)}
	var refs []string
	err := eachProvider(ctx, db, func(id, ref, binding string) error {
		if !strings.HasPrefix(ref, "provider:") {
			return nil
		}
		if key := get(ref); strings.TrimSpace(key) != "" {
			c.entries[id] = credential{Binding: binding, Value: key}
			refs = append(refs, ref)
		}
		return nil
	})
	return c, refs, err
}

func rollbackRef(path string) string { return "transfer:" + filepath.Base(path) }

// 只有从本机“恢复导入前的数据”入口选中的备份才能取回密钥，外部同名文件没有此能力。
func PreviousCredentials(secrets *provider.Secrets, path string) Credentials {
	var c Credentials
	if value, err := secrets.Resolve(rollbackRef(path)); err == nil {
		if jsonx.Unmarshal([]byte(value), &c.entries) != nil {
			return Credentials{}
		}
	}
	return c
}

type keyChange struct {
	secrets  *provider.Secrets
	incoming Credentials
	add      map[string]string
	retire   []string
}

func (l *Library) prepareKeys(ctx context.Context, secrets *provider.Secrets, incoming Credentials, backup string, old []string) (*keyChange, error) {
	if secrets == nil {
		return nil, nil
	}
	current, refs, err := collectCredentials(ctx, l.db.Read(), secrets.ModelKey)
	if err != nil {
		return nil, err
	}
	change := &keyChange{secrets: secrets, incoming: incoming, add: map[string]string{}, retire: refs}
	// 自动回退包仍是普通 ZIP。与它配套的凭据只保存在本机的密钥文件中。
	if current.Count() > 0 {
		b, err := jsonx.Marshal(current.entries)
		if err != nil {
			return nil, err
		}
		change.add[rollbackRef(backup)] = string(b)
	}
	for _, name := range old {
		ref := rollbackRef(name)
		if _, err := secrets.Resolve(ref); err == nil {
			change.retire = append(change.retire, ref)
		}
	}
	return change, nil
}

func (c *keyChange) stage(ctx context.Context, db store.Querier) error {
	if c == nil {
		return nil
	}
	if c.incoming.Count() > 0 {
		count := 0
		err := eachProvider(ctx, db, func(id, ref, binding string) error {
			entry, ok := c.incoming.entries[id]
			if !ok {
				return nil
			}
			if binding != entry.Binding || strings.TrimSpace(entry.Value) == "" {
				return errors.New("密钥与供应商配置不匹配，已取消导入")
			}
			c.add[ref] = entry.Value
			count++
			return nil
		})
		if err != nil {
			return err
		}
		if count != c.incoming.Count() {
			return errors.New("数据包中的密钥没有对应的供应商")
		}
	}
	return c.secrets.ApplyTransfer(c.add, nil)
}

// 先把新引用落盘，再提交数据库，最后清理旧引用。中途断电最多留下无引用的条目。
func (c *keyChange) finish(committed bool) {
	if c == nil {
		return
	}
	drop := c.retire
	if !committed {
		drop = slices.Collect(maps.Keys(c.add))
	}
	if err := c.secrets.ApplyTransfer(nil, drop); err != nil {
		slog.Warn("未能清理无引用的旧凭据")
	}
}
