//go:build darwin

package main

// 单实例的第二实例聚焦（工单 #2 快赢之二）。
//
// 首实例拿到 flock 后把自己的 PID 写进 qing.lock；第二实例 flock 失败后读出
// PID，用 System Events 按 unix id 找到首实例并 set frontmost，然后退出。
//
// 为什么必须按 unix id：`open -a qing` / 按 bundle id activate 只认 .app 包，
// 对裸二进制（go build 直接跑出来的 qing）无效——unix id 是对 .app 与裸二进制
// 两种形态都成立的唯一定位方式。
//
// 失败路径全部降级为日志（fail-open）：PID 缺失 / 进程已死 / osascript 报错
// 都不改变「第二实例退出」的语义，退化为没有聚焦的旧行为。

import (
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// writeLockPID 把首实例 PID 写进锁文件（先截断再写，覆盖上一轮的残留 PID）。
// 写失败只影响「第二实例能否聚焦」，不影响单实例语义，调用处仅记日志。
func writeLockPID(f *os.File, pid int) error {
	if err := f.Truncate(0); err != nil {
		return err
	}
	if _, err := f.Seek(0, 0); err != nil {
		return err
	}
	_, err := fmt.Fprintf(f, "%d\n", pid)
	return err
}

// readLockPID 从锁文件读首实例 PID；空 / 坏数据 / 非正数返回 0（= 不聚焦）。
func readLockPID(r io.Reader) int {
	data, err := io.ReadAll(io.LimitReader(r, 32))
	if err != nil {
		return 0
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 0 {
		return 0
	}
	return pid
}

// focusScript 构造 System Events 聚焦脚本（纯函数，见 singleinstance_darwin_test.go）。
func focusScript(pid int) string {
	return fmt.Sprintf(
		`tell application "System Events" to set frontmost of (first process whose unix id is %d) to true`,
		pid)
}

// focusFirstInstance 读锁文件里的 PID 并把首实例置前。
// 锁文件缺失 / 内容为空都静默跳过；osascript 失败（进程已死、无辅助自动化
// 权限等）只记日志——聚焦是锦上添花，不能挡住退出。
func focusFirstInstance(lockPath string) {
	f, err := os.Open(lockPath)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	pid := readLockPID(f)
	if pid <= 0 {
		return
	}
	out, err := exec.Command("osascript", "-e", focusScript(pid)).CombinedOutput()
	if err != nil {
		log.Printf("聚焦首实例失败（pid=%d）: %v\n%s", pid, err, strings.TrimSpace(string(out)))
	}
}
