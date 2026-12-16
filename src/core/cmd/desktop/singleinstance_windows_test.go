//go:build windows

package main

import (
	"fmt"
	"os"
	"testing"
	"time"
)

// TestSingleInstanceTaken_FirstWinsSecondLoses 是 A20 的行为探针。
//
// 同一个进程里连续调两次就等价于「第二个实例启动」：CreateMutexW 会返回
// LastError == ERROR_ALREADY_EXISTS（第一次则不会）。所以本用例能真实地
// 验证判定逻辑，不需要真的拉起第二个 exe。
//
// 这里刻意只测 singleInstanceTaken（纯判定）而**不测** notifyAlreadyRunning：
// 后者会 FindWindowW + MessageBoxW，在无人值守的测试里会永久阻塞。
func TestSingleInstanceTaken_FirstWinsSecondLoses(t *testing.T) {
	// 换成本次测试独有的名字，避免与本机正在运行的 qing（占着默认名）互相干扰。
	old := activeMutexName
	activeMutexName = fmt.Sprintf("qing-single-instance-test-%d-%d", os.Getpid(), time.Now().UnixNano())
	defer func() { activeMutexName = old }()

	if singleInstanceTaken() {
		t.Fatalf("第一次调用应为「本进程取得唯一身份」，实际报告已有实例在运行")
	}
	if singleInstanceMutex == 0 {
		t.Fatalf("第一次调用后应持有互斥体句柄，实际为 0")
	}
	if !singleInstanceTaken() {
		t.Fatalf("第二次调用应报告已有实例在运行（同名互斥体已存在），实际报告可以启动")
	}
}

// TestSingleInstanceTaken_DifferentNameIsIndependent 反向对照：
// 换一个名字就该重新判为「可用」，说明判定确实由名字决定，
// 而不是被某个进程级的全局状态卡死。
func TestSingleInstanceTaken_DifferentNameIsIndependent(t *testing.T) {
	old := activeMutexName
	defer func() { activeMutexName = old }()

	activeMutexName = fmt.Sprintf("qing-single-instance-test-a-%d-%d", os.Getpid(), time.Now().UnixNano())
	if singleInstanceTaken() {
		t.Fatalf("名字 A 首次调用不应报告已有实例")
	}

	activeMutexName = fmt.Sprintf("qing-single-instance-test-b-%d-%d", os.Getpid(), time.Now().UnixNano())
	if singleInstanceTaken() {
		t.Fatalf("换到名字 B 后应判为可用（与 A 互不影响），实际报告已有实例")
	}
}
