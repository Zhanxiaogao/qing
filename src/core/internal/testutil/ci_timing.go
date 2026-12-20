package testutil

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// defaultCloudTimingScale 是云端 CI（共享 Runner CPU 抖动较大）下的默认耗时上限放宽倍率。
const defaultCloudTimingScale = 3.0

// IsCloudCI 判断当前测试是否运行在云端 CI 环境（如 GitHub Actions）。
func IsCloudCI() bool {
	return isTruthyEnv("CI") || isTruthyEnv("GITHUB_ACTIONS")
}

// TimingScale 返回当前环境的时序上限倍率：
//   - 若显式设置 QING_TEST_TIMING_SCALE（合法正数，如 "2" 或 "3.5"），优先采用；
//   - 否则在云端 CI（CI / GITHUB_ACTIONS）下返回 3.0；
//   - 本地开发机默认返回 1.0，保留严格性能回归感知。
func TimingScale() float64 {
	if raw := strings.TrimSpace(os.Getenv("QING_TEST_TIMING_SCALE")); raw != "" {
		if v, err := strconv.ParseFloat(raw, 64); err == nil && v >= 1.0 && v <= 20.0 {
			return v
		}
	}
	if IsCloudCI() {
		return defaultCloudTimingScale
	}
	return 1.0
}

// RelaxUpper 对耗时上限或并发等待超时按云端倍率放宽（本地原样返回，云端放大）。
// 仅用于「上限 / 超时」判据；下限判据（防提前返回）严禁使用本函数。
func RelaxUpper(localLimit time.Duration) time.Duration {
	if localLimit <= 0 {
		return localLimit
	}
	scale := TimingScale()
	if scale <= 1.0 {
		return localLimit
	}
	return time.Duration(float64(localLimit) * scale)
}

// RelaxSlack 对「期望耗时 + 抖动容差」形式的上限判据，仅放宽抖动容差部分。
// 例如期望等待 200ms、本地允许 +120ms 抖动（总上限 320ms），在云端 3x 下变为 200ms + 360ms = 560ms。
func RelaxSlack(expected, localMargin time.Duration) time.Duration {
	return expected + RelaxUpper(localMargin)
}

func isTruthyEnv(key string) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	switch v {
	case "", "0", "false", "no", "off":
		return false
	default:
		return true
	}
}
