// Android 从安装器提供的只读路径启动独立核心。以普通进程启动时运行时可以直接读取
// 内核提供的辅助向量，避免共享库在受限系统进程内误判物理页大小。
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime/debug"
	"strconv"

	"github.com/wahhheee/aint/internal/app"
	"github.com/wahhheee/aint/internal/hostpipe"
	"github.com/wahhheee/aint/internal/tmpl"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 1 && args[0] == app.TemplateWorkerCommand {
		return tmpl.ServeWorker(os.Stdin, os.Stdout)
	}
	if len(args) != 3 {
		return errors.New("启动参数无效")
	}
	// 启动时检查宿主与核心报告的页大小，发生异常时不打开数据库。
	if strconv.Itoa(os.Getpagesize()) != args[1] {
		return fmt.Errorf("设备与运行时内存页大小不一致（%s / %d）", args[1], os.Getpagesize())
	}
	debug.SetMemoryLimit(192 << 20)
	opts := app.Options{DataDir: args[0], Sandboxed: true}
	if args[2] == "demo" {
		opts.FakeLLM = "demo"
	}
	core, err := app.OpenNative(context.Background(), opts)
	if err != nil {
		return err
	}
	err = hostpipe.Serve(core, os.Stdin, os.Stdout)
	return errors.Join(err, core.Close())
}
