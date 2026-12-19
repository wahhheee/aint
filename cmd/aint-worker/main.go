// Android 把模板工作进程作为单独的原生可执行文件安装。渲染超时可直接结束进程。
package main

import (
	"os"

	"github.com/wahhheee/aint/internal/tmpl"
)

func main() {
	if err := tmpl.ServeWorker(os.Stdin, os.Stdout); err != nil {
		os.Exit(1)
	}
}
