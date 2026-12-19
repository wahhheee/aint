// aint-cli 提供可选的本地服务、数据迁移与创作者工具。
//
//	aint [serve] [选项]           启动服务并打开浏览器（默认命令）
//	aint work validate <目录>     校验作品（也接受 zip 包）
//	aint work prompt <目录>       打印按需组装后的完整提示词与工具定义
//	aint work init <目录>         生成作品模板
//	aint work pack <目录>         确定性打包
//	aint password set|clear       访问密码
//	aint version                  版本信息
package main

import (
	"fmt"
	"os"

	"github.com/wahhheee/aint/internal/app"
	"github.com/wahhheee/aint/internal/cli"
	"github.com/wahhheee/aint/internal/tmpl"
)

// tmplWorkerCommand 是模板渲染工作进程的隐藏子命令（不出现在帮助中）。
const tmplWorkerCommand = app.TemplateWorkerCommand

func main() {
	args := os.Args[1:]
	cmd := "serve"
	if len(args) > 0 && args[0] != "" && args[0][0] != '-' {
		cmd, args = args[0], args[1:]
	}

	var err error
	switch cmd {
	case "serve":
		err = runServe(args)
	case "__desktop":
		err = runDesktop(args)
	case "work":
		err = runWork(args)
	case "data":
		err = cli.Data(args)
	case "password":
		err = runPassword(args)
	case "version":
		runVersion()
	case tmplWorkerCommand: // 隐藏子命令：模板渲染工作进程（D-46），由服务自己启动
		err = tmpl.ServeWorker(os.Stdin, os.Stdout)
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "未知命令：%s\n\n", cmd)
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误：", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `AINT（AINT Is Not Tavern）—— 以作品为单位的 AI 互动小说运行时

用法：
  aint [serve] [选项]          启动服务并打开浏览器（默认命令；aint serve -h 查看选项）
  aint work validate <目录>    校验作品目录或 zip 包（--json 输出机器可读结果）
  aint work prompt <目录>      打印按需组装后的提示词与工具定义（--vision 模拟看图模型）
  aint work init <目录>        生成最小作品模板（目录须为空）
  aint work pack <目录>        确定性打包为 zip（-o 指定输出文件）
  aint data export|import|inspect [--data 目录] [--replace] 文件.aint.zip
                               离线导出、导入或检查数据包
  aint password set|clear      设置或清除访问密码
  aint version                 版本信息
`)
}
