package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/wahhheee/aint/internal/app"
	"github.com/wahhheee/aint/internal/store"
	"github.com/wahhheee/aint/internal/transfer"
)

// runData 供旧版目录和无图形界面的环境迁移数据。与 password 命令一样，需要本机文件访问权。
func runData(args []string) error {
	if len(args) == 0 || args[0] != "export" && args[0] != "import" && args[0] != "inspect" {
		return errors.New("用法：aint-cli data export|import|inspect [--data 目录] [--replace] 文件.aint.zip")
	}
	action := args[0]
	flags := flag.NewFlagSet("data "+action, flag.ContinueOnError)
	dir := flags.String("data", "", "数据目录")
	replace := flags.Bool("replace", false, "确认替换当前数据或覆盖已有的导出文件")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 1 {
		return errors.New("请指定一个数据包路径")
	}
	path := flags.Arg(0)
	if action != "export" {
		s, err := transfer.Inspect(path)
		if err != nil {
			return err
		}
		fmt.Printf("包含 %d 部作品、%d 个存档、%d 个历史节点和 %d 份稿件。\n", s.Works, s.Saves, s.Nodes, s.Drafts)
		if action == "inspect" {
			return nil
		}
		if !*replace {
			return errors.New("导入会替换当前库，确认后请在文件名前加 --replace")
		}
	} else {
		if !strings.HasSuffix(strings.ToLower(path), ".aint.zip") {
			return errors.New("导出文件名应以 .aint.zip 结尾")
		}
		if _, err := os.Lstat(path); err == nil && !*replace { //nolint:gosec // 本地命令行用户明确指定导出目标，允许绝对路径
			return errors.New("目标文件已存在，覆盖请加 --replace")
		} else if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	ctx := context.Background()
	dirs, err := app.ResolveDirs(*dir)
	if err != nil {
		return err
	}
	if app.RunningInstance(ctx, dirs) != "" {
		return app.ErrInUse
	}
	unlock, err := app.LockData(dirs)
	if err != nil {
		return err
	}
	defer unlock()
	if action == "export" {
		if _, err := os.Stat(dirs.DB); err != nil {
			return fmt.Errorf("找不到待导出的数据库：%w", err)
		}
	}
	db, err := store.Open(ctx, dirs.DB)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	if err := db.Migrate(ctx, dirs.Backup); err != nil {
		return err
	}
	lib := transfer.New(db)
	if action == "export" {
		if err := lib.Export(ctx, path); err != nil {
			return err
		}
		fmt.Println("已导出到", path)
	} else {
		if err := lib.Replace(ctx, path); err != nil {
			return err
		}
		previous, _ := lib.Previous()
		fmt.Println("导入完成。原数据已备份到", previous)
	}
	fmt.Println("数据包包含正文和创作内容，请妥善保存。密钥、访问密码和开发目录链接仅留在原设备。")
	return nil
}
