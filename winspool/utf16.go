//go:build windows
// +build windows

// 文件名: utf16.go
// 包名: winspool
// 描述: 本文件实现 UTF-16 字符串与 Go 字符串之间的转换工具函数，用于读取 Windows API 返回的 UTF-16 指针字符串。

package winspool

import (
	"reflect"
	"syscall"
	"unsafe"
)

// utf16StringMaxBytes 是 UTF-16 字符串转换时的最大字节数限制。
const utf16StringMaxBytes = 1024

// utf16PtrToStringSize 将 UTF-16 指针转换为 Go 字符串，按指定字节数截取。
// 参数:
//   - s: 指向 UTF-16 字符串的指针
//   - bytes: 要读取的字节数
//
// 返回值:
//   - 转换后的 Go 字符串
func utf16PtrToStringSize(s *uint16, bytes uint32) string {
	if s == nil {
		return ""
	}

	hdr := reflect.SliceHeader{
		Data: uintptr(unsafe.Pointer(s)),
		Len:  int(bytes / 2),
		Cap:  int(bytes / 2),
	}
	c := *(*[]uint16)(unsafe.Pointer(&hdr))

	return syscall.UTF16ToString(c)
}

// utf16PtrToString 将 UTF-16 指针转换为 Go 字符串，使用默认最大字节数。
// 参数:
//   - s: 指向 UTF-16 字符串的指针
//
// 返回值:
//   - 转换后的 Go 字符串
func utf16PtrToString(s *uint16) string {
	return utf16PtrToStringSize(s, utf16StringMaxBytes)
}
