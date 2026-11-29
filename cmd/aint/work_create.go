package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/wahhheee/aint/internal/pkg/fsx"
	"github.com/wahhheee/aint/internal/work"
)

func workInit(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("用法：aint work init <新目录或空目录>")
	}
	dir := args[0]
	if _, err := work.InitDirectory(dir, "我的故事"); err != nil {
		return err
	}
	fmt.Printf("已创建作品：%s\n使用 aint work validate 校验，或在书架中链接为开发目录。\n", dir)
	return nil
}

func workPack(args []string) error {
	fs := flag.NewFlagSet("work pack", flag.ContinueOnError)
	out := fs.String("o", "", "输出 zip 路径（默认在作品目录旁；不覆盖已有文件）")
	if err := fs.Parse(reorderFlags(args, "o")); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("用法：aint work pack <目录> [-o file.zip]")
	}
	dir, err := filepath.Abs(fs.Arg(0))
	if err != nil {
		return err
	}
	if *out == "" {
		*out = dir + ".zip"
	}
	output, err := filepath.Abs(*out)
	if err != nil {
		return err
	}
	if rel, err := filepath.Rel(dir, output); err == nil && (rel == "." || filepath.IsLocal(rel)) {
		return fmt.Errorf("输出文件请放在作品目录之外，避免把打包产物收入作品")
	}
	_, rep, set, err := loadWorkFiles(dir)
	if err != nil {
		return err
	}
	for _, issue := range rep.Issues {
		fmt.Println(issue.String())
	}
	if rep.HasErrors() {
		return fmt.Errorf("作品校验失败，无法打包")
	}
	f, err := os.OpenFile(output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fsx.PrivateFilePerm)
	if err != nil {
		return err
	}
	err = work.WriteZip(f, set)
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(output) // 写入失败的包没有可用内容。
		return err
	}
	fmt.Printf("已打包：%s\n文件树哈希：%s\n", output, set.TreeHash())
	return nil
}
