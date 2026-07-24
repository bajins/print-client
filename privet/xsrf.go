// 文件名: xsrf.go
// 包名: privet
// 描述: 本文件实现 XSRF 令牌的生成与验证，基于设备密钥和时间戳的 SHA1 哈希，
// 确保本地 HTTP API 请求的跨站请求伪造防护。
package privet

import (
	"bytes"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"time"
)

const (
	deviceSecretLength = 24             // 24 字节 == 192 位
	tokenTimeout       = 24 * time.Hour // Privet 规范规定的令牌有效期
)

// xsrfSecret 生成和验证 XSRF 令牌的设备密钥。
type xsrfSecret []byte

// newXSRFSecret 生成新的随机设备密钥。
// 返回值:
//   - xsrfSecret: 新生成的设备密钥
func newXSRFSecret() xsrfSecret {
	// 生成随机设备密钥
	deviceSecret := make([]byte, deviceSecretLength)
	rand.Read(deviceSecret)
	return deviceSecret
}

// newToken 生成新的 XSRF 令牌，使用当前时间。
// 返回值:
//   - string: Base64 编码的 XSRF 令牌
func (x xsrfSecret) newToken() string {
	t := time.Now()
	return x.newTokenProvideTime(t)
}

// newTokenProvideTime 生成指定时间的 XSRF 令牌，用于测试。
// 参数:
//   - t: 用于生成令牌的时间戳
//
// 返回值:
//   - string: Base64 编码的 XSRF 令牌
func (x xsrfSecret) newTokenProvideTime(t time.Time) string {
	tb := int64ToBytes(t.Unix())
	sum := sha1.Sum(append(x, tb...))
	token := append(sum[:], tb...)
	return base64.StdEncoding.EncodeToString(token)
}

// isTokenValid 验证 XSRF 令牌是否有效，使用当前时间。
// 参数:
//   - token: 待验证的令牌字符串
//
// 返回值:
//   - bool: 令牌是否有效
func (x xsrfSecret) isTokenValid(token string) bool {
	return x.isTokenValidProvideTime(token, time.Now())
}

// isTokenValidProvideTime 验证 XSRF 令牌在指定时间是否有效，用于测试。
// 参数:
//   - token: 待验证的令牌字符串
//   - now: 验证时使用的当前时间
//
// 返回值:
//   - bool: 令牌是否有效
func (x xsrfSecret) isTokenValidProvideTime(token string, now time.Time) bool {
	tokenBytes, err := base64.StdEncoding.DecodeString(token)
	if err != nil {
		return false
	}

	// 令牌长度必须为 SHA1 哈希长度 + 8 字节时间戳
	if len(tokenBytes) != sha1.Size+8 {
		return false
	}

	tb := tokenBytes[sha1.Size:]
	t := time.Unix(bytesToInt64(tb), 0)
	// 令牌已过期
	if now.Sub(t) > tokenTimeout {
		return false
	}
	// 令牌时间在未来，无效
	if t.Sub(now) > 0 {
		return false
	}

	// 验证哈希是否匹配
	sum := sha1.Sum(append(x, tb...))
	if 0 != bytes.Compare(sum[:], tokenBytes[:sha1.Size]) {
		return false
	}

	return true
}

// int64ToBytes 将 int64 转换为小端序 8 字节切片。
// 参数:
//   - v: 待转换的 int64 值
//
// 返回值:
//   - []byte: 小端序字节切片
func int64ToBytes(v int64) []byte {
	b := make([]byte, 8)
	for i := range b {
		b[i] = byte(v >> uint(8*i))
	}
	return b
}

// bytesToInt64 将小端序 8 字节切片转换为 int64。
// 参数:
//   - b: 小端序字节切片，长度必须为 8
//
// 返回值:
//   - int64: 转换后的值，长度不为 8 时返回 0
func bytesToInt64(b []byte) int64 {
	if len(b) != 8 {
		return 0
	}
	var v int64
	for i := range b {
		v |= int64(b[i]) << uint(8*i)
	}
	return v
}
