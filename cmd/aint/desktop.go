package main

import (
	"context"
	"flag"
	"os"

	"github.com/wahhheee/aint/internal/app"
	"github.com/wahhheee/aint/internal/hostpipe"
)

// 图形程序独占子进程的标准输入输出；日志和启动失败原因走标准错误。
func runDesktop(args []string) error {
	var opts app.Options
	flags := flag.NewFlagSet("__desktop", flag.ContinueOnError)
	flags.StringVar(&opts.DataDir, "data", "", "数据目录")
	flags.StringVar(&opts.FakeLLM, "fake-llm", "", "演示模型脚本")
	flags.StringVar(&opts.LogLevel, "log-level", "info", "日志级别")
	if err := flags.Parse(args); err != nil {
		return err
	}
	core, err := app.OpenNative(context.Background(), opts)
	if err != nil {
		return err
	}
	if err := hostpipe.Serve(core, os.Stdin, os.Stdout); err != nil {
		_ = core.Close()
		return err
	}
	return core.Close()
}
