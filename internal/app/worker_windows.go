package app

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// 从无控制台的桌面应用启动时，模板进程也不能弹出控制台窗口。
func configureWorker(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
}
