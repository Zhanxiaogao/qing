package testutil

import (
	"testing"
	"time"
)

func TestTimingScale_LocalAndCloudCI(t *testing.T) {
	t.Setenv("CI", "")
	t.Setenv("GITHUB_ACTIONS", "")
	t.Setenv("QING_TEST_TIMING_SCALE", "")

	if IsCloudCI() {
		t.Fatal("未设置 CI 环境变量时不应判定为云端 CI")
	}
	if got := TimingScale(); got != 1.0 {
		t.Fatalf("本地默认倍率应为 1.0，实际 %v", got)
	}
	if got := RelaxUpper(100 * time.Millisecond); got != 100*time.Millisecond {
		t.Fatalf("本地 RelaxUpper 不应放大，实际 %v", got)
	}
	if got := RelaxSlack(200*time.Millisecond, 120*time.Millisecond); got != 320*time.Millisecond {
		t.Fatalf("本地 RelaxSlack 应为 320ms，实际 %v", got)
	}

	t.Setenv("CI", "true")
	if !IsCloudCI() {
		t.Fatal("CI=true 应判定为云端 CI")
	}
	if got := TimingScale(); got != 3.0 {
		t.Fatalf("CI=true 默认倍率应为 3.0，实际 %v", got)
	}
	if got := RelaxUpper(100 * time.Millisecond); got != 300*time.Millisecond {
		t.Fatalf("CI=true RelaxUpper(100ms) 应为 300ms，实际 %v", got)
	}
	if got := RelaxSlack(200*time.Millisecond, 120*time.Millisecond); got != 560*time.Millisecond {
		t.Fatalf("CI=true RelaxSlack(200ms, 120ms) 应为 560ms，实际 %v", got)
	}

	t.Setenv("CI", "false")
	t.Setenv("GITHUB_ACTIONS", "true")
	if !IsCloudCI() {
		t.Fatal("GITHUB_ACTIONS=true 应判定为云端 CI")
	}

	t.Setenv("QING_TEST_TIMING_SCALE", "2.5")
	if got := TimingScale(); got != 2.5 {
		t.Fatalf("显式 QING_TEST_TIMING_SCALE=2.5 应生效，实际 %v", got)
	}
	if got := RelaxUpper(100 * time.Millisecond); got != 250*time.Millisecond {
		t.Fatalf("2.5x RelaxUpper(100ms) 应为 250ms，实际 %v", got)
	}

	// 非法倍率值回退默认策略，不得触发 0 或负数超时。
	t.Setenv("QING_TEST_TIMING_SCALE", "0.2")
	if got := TimingScale(); got != 3.0 {
		t.Fatalf("非法倍率(<1)应回退云端默认 3.0，实际 %v", got)
	}
}
