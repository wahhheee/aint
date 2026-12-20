// Package zipx 在分配 ZIP 目录之前做规模检查，供作品包和迁移包共用。
package zipx

import (
	"archive/zip"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// Name 兼容中文 Windows 旧版压缩工具使用的 GBK 文件名。调用方仍须验证路径和文件类型。
func Name(f *zip.File) (string, error) {
	if utf8.ValidString(f.Name) {
		return f.Name, nil
	}
	if f.NonUTF8 {
		name, err := simplifiedchinese.GB18030.NewDecoder().String(f.Name)
		if err == nil && utf8.ValidString(name) {
			return name, nil
		}
	}
	return "", fmt.Errorf("zip 中的文件名编码无法识别：%q（请用支持 UTF-8 文件名的工具重新打包）", f.Name)
}

// EntryCount 从目录结束记录读出条目总数，在 zip.NewReader 把整个中央目录读进内存之前拒绝条目数异常的包。
// 读不出来时返回 false，由 zip.NewReader 报告格式错误。解析方式与 archive/zip 一致。
func EntryCount(r io.ReaderAt, size int64) (uint64, bool) {
	const (
		endLen      = 22 // 目录结束记录（不含注释）
		end64LocLen = 20 // zip64 目录结束定位记录
		end64Len    = 56 // zip64 目录结束记录
	)
	if size < endLen {
		return 0, false
	}
	n := min(size, endLen+math.MaxUint16)
	buf := make([]byte, n)
	if _, err := r.ReadAt(buf, size-n); err != nil && !errors.Is(err, io.EOF) {
		return 0, false
	}
	i := -1
	for j := len(buf) - endLen; j >= 0; j-- {
		if string(buf[j:j+4]) == "PK\x05\x06" && j+endLen+int(binary.LittleEndian.Uint16(buf[j+20:])) <= len(buf) {
			i = j
			break
		}
	}
	if i < 0 {
		return 0, false
	}
	count := uint64(binary.LittleEndian.Uint16(buf[i+10:]))
	dirSize, dirOffset := binary.LittleEndian.Uint32(buf[i+12:]), binary.LittleEndian.Uint32(buf[i+16:])
	if count != 0xffff && dirSize != 0xffffffff && dirOffset != 0xffffffff {
		return count, true
	}
	// zip64：定位记录紧挨在目录结束记录之前
	locAt := size - n + int64(i) - end64LocLen
	if locAt < 0 {
		return count, true
	}
	loc := make([]byte, end64LocLen)
	if _, err := r.ReadAt(loc, locAt); err != nil || string(loc[:4]) != "PK\x06\x07" {
		return count, true // 没有 zip64 记录：archive/zip 同样按 32 位字段处理
	}
	at := binary.LittleEndian.Uint64(loc[8:])
	if size < end64Len || at > uint64(size-end64Len) {
		return 0, false
	}
	rec := make([]byte, end64Len)
	if _, err := r.ReadAt(rec, int64(at)); err != nil || string(rec[:4]) != "PK\x06\x06" { //nolint:gosec // 上面已确认 at < size
		return 0, false
	}
	return binary.LittleEndian.Uint64(rec[32:]), true
}
