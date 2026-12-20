// release-assets 校验并打包发布包内的示例作品，不写入运行时数据。
package main

import (
	"archive/zip"
	"bytes"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/wahhheee/aint/examples"
	"github.com/wahhheee/aint/internal/pkg/fsx"
	"github.com/wahhheee/aint/internal/work"
)

func main() {
	windows := flag.Bool("windows", false, "生成 Windows 桌面应用便携包")
	flag.Parse()
	err := prepare()
	if err == nil && *windows {
		err = packWindows("dist/aint-windows-x64.zip")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// 打包目录里可能已经有玩家的 aint-data，始终只加入构建所需的指定文件。
func packWindows(output string) error {
	return fsx.WriteAtomic(output, fsx.PrivateFilePerm, func(w io.Writer) error {
		archive := zip.NewWriter(w)
		for _, pattern := range []string{
			"bin/windows/aint.exe", "bin/windows/aint-cli.exe", "LICENSE",
			".release/使用说明.md", ".release/创作指南.md", ".release/examples/*.zip",
			"skills/aint-work/SKILL.md", "skills/aint-work/references/*.md", "skills/aint-work/agents/openai.yaml",
			"schemas/*.md", "schemas/*.json",
		} {
			files, err := filepath.Glob(pattern)
			if err != nil || len(files) == 0 {
				return fmt.Errorf("找不到发布文件 %s", pattern)
			}
			for _, file := range files {
				name := strings.TrimPrefix(strings.TrimPrefix(filepath.ToSlash(file), "bin/windows/"), ".release/")
				if err := addFile(archive, file, "AINT/"+name); err != nil {
					return err
				}
			}
		}
		return archive.Close()
	})
}

func addFile(archive *zip.Writer, file, name string) error {
	info, err := os.Lstat(file)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return fmt.Errorf("发布文件无效 %s", file)
	}
	src, err := os.Open(file)
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()
	dst, err := archive.Create(name)
	if err != nil {
		return err
	}
	_, err = io.Copy(dst, src)
	return err
}

func prepare() error {
	// 发布暂存目录仅存放本次随包分发的作品。
	if err := os.RemoveAll(".release/examples"); err != nil {
		return err
	}
	if err := os.MkdirAll(".release/examples", fsx.DirPerm); err != nil {
		return err
	}
	usage, err := os.ReadFile("docs/usage.md")
	if err != nil {
		return err
	}
	if err := os.WriteFile(".release/使用说明.md", usage, fsx.PrivateFilePerm); err != nil { //nolint:gosec // 输出路径是固定的发布暂存文件，不包含外部路径输入。
		return err
	}
	authoring, err := os.ReadFile("docs/authoring.md")
	if err != nil {
		return err
	}
	guide := strings.NewReplacer(
		"(../skills/", "(skills/",
		"(../schemas/", "(schemas/",
		"(../examples/", "(https://github.com/wahhheee/aint/tree/main/examples/",
		"(../testdata/", "(https://github.com/wahhheee/aint/tree/main/testdata/",
	).Replace(string(authoring))
	if err := os.WriteFile(".release/创作指南.md", []byte(guide), fsx.PrivateFilePerm); err != nil { //nolint:gosec // 输出路径为固定的发布暂存文件，指南内容不参与路径构造。
		return err
	}
	entries, err := fs.ReadDir(examples.Works(), ".")
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		sub, err := fs.Sub(examples.Works(), e.Name())
		if err != nil {
			return err
		}
		set, err := work.FromFS(sub, work.DefaultLimits)
		if err != nil {
			return err
		}
		_, report := work.Compile(set)
		if report.HasErrors() {
			return fmt.Errorf("示例 %s 校验失败：%v", e.Name(), report.Issues)
		}
		var out bytes.Buffer
		if err := work.WriteZip(&out, set); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(".release/examples", e.Name()+".zip"), out.Bytes(), fsx.PrivateFilePerm); err != nil {
			return err
		}
	}
	return nil
}
