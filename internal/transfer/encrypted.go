package transfer

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"filippo.io/age"

	"github.com/wahhheee/aint/internal/pkg/fsx"
	"github.com/wahhheee/aint/internal/pkg/jsonx"
	"github.com/wahhheee/aint/internal/provider"
)

const (
	// 两端使用相同的 scrypt 参数，限制外来文件可以要求的内存。
	workFactor     = 17
	maxCredentials = 8 << 20
	MaxInputSize   = MaxFileSize + maxCredentials + 4<<20
	ageHeader      = "age-encryption.org/v1\n"
)

type sealedInfo struct {
	Format  string                `json:"format"`
	Version int                   `json:"version"`
	Keys    map[string]credential `json:"keys"`
}

func Encrypted(path string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer func() { _ = f.Close() }()
	var magic [len(ageHeader)]byte
	_, err = io.ReadFull(f, magic[:])
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return false, nil
	}
	return string(magic[:]) == ageHeader, err
}

// 加密流内容为四字节大端长度、受限的凭据头和标准数据包。
// 写入选择器的始终是密文，凭据不经过 ZIP 和临时文件。调用方持有导出锁。
func (l *Library) WriteEncrypted(ctx context.Context, dst io.Writer, password string, secrets *provider.Secrets) error {
	if utf8.RuneCountInString(password) < 8 || strings.TrimSpace(password) == "" || len(password) > 1024 {
		return errors.New("请设置至少 8 个字符的备份密码，最长 1024 字节")
	}
	var c Credentials
	if secrets != nil {
		var err error
		c, _, err = collectCredentials(ctx, l.db.Read(), secrets.ModelKey)
		if err != nil {
			return err
		}
	}
	header, err := jsonx.Marshal(sealedInfo{Format: "aint-backup", Version: 1, Keys: c.entries})
	if err != nil || len(header) > maxCredentials {
		return errors.New("模型凭据过大，无法导出")
	}
	recipient, err := age.NewScryptRecipient(password)
	if err != nil {
		return err
	}
	recipient.SetWorkFactor(workFactor)
	stream, err := age.Encrypt(dst, recipient)
	if err != nil {
		return err
	}
	size := uint32(len(header)) //nolint:gosec // 凭据头上限为 8 MiB。
	if err = binary.Write(stream, binary.BigEndian, size); err != nil {
		return err
	}
	if _, err = stream.Write(header); err != nil {
		return err
	}
	if err = l.Write(ctx, stream); err != nil {
		return err
	}
	return stream.Close()
}

var errUnlock = errors.New("备份密码不正确或加密文件已损坏")

func Unlock(ctx context.Context, source, dest, password string) (Summary, error) {
	if len(password) > 1024 {
		return Summary{}, errUnlock
	}
	identity, err := age.NewScryptIdentity(password)
	if err != nil {
		return Summary{}, errUnlock
	}
	identity.SetMaxWorkFactor(workFactor)
	f, err := os.Open(source)
	if err != nil {
		return Summary{}, err
	}
	defer func() { _ = f.Close() }()
	r, err := age.Decrypt(f, identity)
	if err != nil {
		return Summary{}, errUnlock
	}
	var size uint32
	if err = binary.Read(r, binary.BigEndian, &size); err != nil || size == 0 || size > maxCredentials {
		return Summary{}, errUnlock
	}
	data := make([]byte, size)
	if _, err = io.ReadFull(r, data); err != nil {
		return Summary{}, errUnlock
	}
	var info sealedInfo
	if jsonx.Unmarshal(data, &info) != nil || info.Format != "aint-backup" || info.Version != 1 {
		return Summary{}, errors.New("无法识别加密备份版本，请检查两端的应用版本")
	}
	// 必须读到经过认证的 EOF 后才提供预览。截断、错误密码和写满磁盘均不替换本机数据。
	err = fsx.WriteAtomic(dest, fsx.PrivateFilePerm, func(w io.Writer) error {
		n, err := io.Copy(w, io.LimitReader(r, MaxFileSize+1))
		if err != nil {
			return errors.New("加密备份不完整或暂存失败，请检查文件和可用空间")
		}
		if n > MaxFileSize {
			return errors.New("数据包过大")
		}
		return ctx.Err()
	})
	if err != nil {
		return Summary{}, err
	}
	s, err := Inspect(dest)
	if err != nil {
		_ = os.Remove(dest)
		return Summary{}, err
	}
	s.Keys = Credentials{entries: info.Keys}
	return s, nil
}
