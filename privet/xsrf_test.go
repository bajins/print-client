// 文件名: xsrf_test.go
// 包名: privet
// 描述: 本文件实现 XSRF 令牌生成与验证的单元测试，以及 int64 与字节切片
// 互转函数的测试，验证令牌时效性、格式校验和边界条件。
package privet

import (
	"bytes"
	"testing"
	"time"
)

var (
	deviceSecret xsrfSecret = []byte("secretsecretsecretsecret")
	testTime                = time.Unix(1234567890123456789, 0)
	testToken               = "/8IVybcmeL9NPBBJgaZEa0r+GIkVgel99BAiEQ=="
)

// TestNewToken 测试令牌生成是否产生预期的令牌值。
func TestNewToken(t *testing.T) {
	x := deviceSecret
	token := x.newTokenProvideTime(testTime)
	if token != testToken {
		t.Errorf("新令牌为 %s，应为 %s", token, testToken)
	}
}

// TestIsTokenValid 测试令牌在不同时间偏移下的有效性验证。
func TestIsTokenValid(t *testing.T) {
	x := deviceSecret
	if !x.isTokenValidProvideTime(testToken, testTime) {
		t.Errorf("有效令牌被报告为无效 (+0ns)")
	}

	altTime := testTime.Add(time.Minute)
	if !x.isTokenValidProvideTime(testToken, altTime) {
		t.Errorf("有效令牌被报告为无效 (+1m)")
	}

	altTime = testTime.Add(time.Hour)
	if !x.isTokenValidProvideTime(testToken, altTime) {
		t.Errorf("有效令牌被报告为无效 (+1h)")
	}

	altTime = testTime.Add(23 * time.Hour)
	if !x.isTokenValidProvideTime(testToken, altTime) {
		t.Errorf("有效令牌被报告为无效 (+23h)")
	}

	// 超过 24 小时有效期，令牌应无效
	altTime = testTime.Add(25 * time.Hour)
	if x.isTokenValidProvideTime(testToken, altTime) {
		t.Errorf("无效令牌被报告为有效 (+25h)")
	}

	// 时间在令牌时间之前，令牌应无效
	altTime = testTime.Add(-time.Minute)
	if x.isTokenValidProvideTime(testToken, altTime) {
		t.Errorf("无效令牌被报告为有效 (-1m)")
	}
}

// TestIsBadFormatTokenValid 测试空令牌是否被正确识别为无效。
func TestIsBadFormatTokenValid(t *testing.T) {
	x := deviceSecret
	if x.isTokenValidProvideTime("", testTime) {
		t.Errorf("空令牌被报告为有效")
	}
}

// TestInt64ToBytes 测试 int64 到字节切片的转换。
func TestInt64ToBytes(t *testing.T) {
	var v int64 = 0
	b := []byte{0, 0, 0, 0, 0, 0, 0, 0}
	if got := int64ToBytes(v); bytes.Compare(b, got) != 0 {
		t.Errorf("期望 %v 实际 %v", b, got)
	}

	v = 1234567890123456789
	b = []byte{21, 129, 233, 125, 244, 16, 34, 17}
	if got := int64ToBytes(v); bytes.Compare(b, got) != 0 {
		t.Errorf("期望 %v 实际 %v", b, got)
	}
}

// TestBytesToInt64 测试字节切片到 int64 的转换，包括长度不足的边界条件。
func TestBytesToInt64(t *testing.T) {
	var v int64 = 0
	b := []byte{0, 0, 0, 0, 0, 0, 0, 0}
	if got := bytesToInt64(b); v != got {
		t.Errorf("期望 %d 实际 %d", v, got)
	}

	v = 1234567890123456789
	b = []byte{21, 129, 233, 125, 244, 16, 34, 17}
	if got := bytesToInt64(b); v != got {
		t.Errorf("期望 %d 实际 %d", v, got)
	}

	// 长度不足 8 字节时应返回 0
	v = 0
	b = []byte{1, 2, 3, 4}
	if got := bytesToInt64(b); v != got {
		t.Errorf("期望 %d 实际 %d", v, got)
	}
}
