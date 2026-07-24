// 文件名: backoff_test.go
// 包名: lib
// 描述: 本文件实现退避（Backoff）算法的单元测试，验证多次暂停不超时和超时后停止的行为。
package lib

import (
	"testing"
	"time"
)

// TestBackoffMultiple 测试多次暂停后不会触发超时。
func TestBackoffMultiple(t *testing.T) {
	b := &Backoff{}
	// 使用当前参数，至少可以暂停 19 次而不会达到最大超时
	for i := 0; i < 19; i++ {
		p, ok := b.Pause()
		t.Logf("迭代 %d 暂停 %s", i, p)
		if !ok {
			t.Fatalf("在 %d 次暂停后达到暂停超时", i)
		}
	}
}

// TestBackoffTimeout 测试达到最大累计时间后暂停返回不可继续。
func TestBackoffTimeout(t *testing.T) {
	var elapsed time.Duration
	b := &Backoff{}
	// 使用当前参数，在 40 次暂停之前或之时将达到超时
	for i := 0; i < 40; i++ {
		p, ok := b.Pause()
		elapsed += p
		t.Logf("迭代 %d 暂停 %s（累计 %s）", i, p, elapsed)
		if !ok {
			break
		}
	}
	if _, ok := b.Pause(); ok {
		t.Fatalf("未达到暂停超时")
	}

	if elapsed > maxElapsedTime {
		t.Fatalf("等待时间过长: %s > %s", elapsed, maxElapsedTime)
	}
}
