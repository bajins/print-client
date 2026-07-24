// Package lib 文件名: backoff.go
// 包名: lib
// 描述: 本文件实现指数退避算法，用于在重试操作前计算合理的等待时间，
//
//	支持随机化抖动、最大间隔上限和最大累计时间限制。
package lib

import (
	"math/rand"
	"time"
)

const (
	initialRetryInterval = 500 * time.Millisecond // 初始重试间隔
	maxInterval          = 1 * time.Minute        // 最大重试间隔
	maxElapsedTime       = 15 * time.Minute       // 最大累计等待时间
	multiplier           = 1.5                    // 间隔乘数
	randomizationFactor  = 0.5                    // 随机化因子
)

// Backoff 提供一种机制，用于确定重试操作前的合理等待时间。
type Backoff struct {
	interval    time.Duration // 当前重试间隔
	elapsedTime time.Duration // 累计等待时间
}

// Pause 返回重试操作前的等待时间，以及是否应继续重试。
// 参数: 无
// 返回值:
//   - time.Duration: 等待时间
//   - bool: 是否可以继续重试（false 表示应放弃操作）
func (b *Backoff) Pause() (time.Duration, bool) {
	if b.interval == 0 {
		// 首次调用，初始化间隔
		b.interval = initialRetryInterval
		b.elapsedTime = 0
	}

	// 在 [1 - randomizationFactor, 1 + randomizationFactor) 范围内随机化间隔
	randomizedInterval := time.Duration((rand.Float64()*(2*randomizationFactor) + (1 - randomizationFactor)) * float64(b.interval))
	b.elapsedTime += randomizedInterval

	// 累计时间超过上限，放弃重试
	if b.elapsedTime > maxElapsedTime {
		return 0, false
	}

	// 按乘数增大间隔，但不超过上限
	b.interval = time.Duration(float64(b.interval) * multiplier)
	if b.interval > maxInterval {
		b.interval = maxInterval
	}

	return randomizedInterval, true
}
