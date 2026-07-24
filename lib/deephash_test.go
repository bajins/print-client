// 文件名: deephash_test.go
// 包名: lib
// 描述: 本文件实现深度哈希（DeepHash）的单元测试，覆盖布尔、整数、浮点、
//
//	复数、Map、指针、切片和字符串等类型的哈希正确性验证。
package lib

import (
	"bytes"
	"crypto/md5"
	"encoding/binary"
	"io"
	"testing"
)

// check 验证 DeepHash 结果是否与期望值一致。
// 参数:
//   - t: 测试上下文
//   - expected: 期望的哈希字节
//   - data: 待哈希的数据
func check(t *testing.T, expected []byte, data interface{}) {
	h := md5.New()
	DeepHash(data, h)
	got := h.Sum(nil)

	if bytes.Compare(expected, got) != 0 {
		t.Logf("期望 %x 实际 %x", expected, got)
		t.Fail()
	}
}

// TestBool 测试布尔类型的深度哈希。
func TestBool(t *testing.T) {
	h := md5.New()
	binary.Write(h, binary.BigEndian, uint8(0))
	expected := h.Sum(nil)
	check(t, expected, false)

	h = md5.New()
	binary.Write(h, binary.BigEndian, uint8(1))
	expected2 := h.Sum(nil)
	check(t, expected2, true)
}

// TestInt 测试整数类型（int、int8、byte/rune、uint64）的深度哈希。
func TestInt(t *testing.T) {
	i := int(123456789)
	h := md5.New()
	binary.Write(h, binary.BigEndian, i)
	expected := h.Sum(nil)
	check(t, expected, i)

	i8 := int8(123)
	h = md5.New()
	binary.Write(h, binary.BigEndian, i8)
	expected = h.Sum(nil)
	check(t, expected, i8)

	// byte 是 uint8 的别名
	b := byte('Q')
	h = md5.New()
	binary.Write(h, binary.BigEndian, b)
	expected = h.Sum(nil)
	check(t, expected, b)

	// rune 是 int32 的别名
	r := rune('龍')
	h = md5.New()
	binary.Write(h, binary.BigEndian, r)
	expected = h.Sum(nil)
	check(t, expected, r)

	ui64 := uint64(123456789123456789)
	h = md5.New()
	binary.Write(h, binary.BigEndian, ui64)
	expected = h.Sum(nil)
	check(t, expected, ui64)
}

// TestFloat 测试浮点类型（float32、float64）的深度哈希。
func TestFloat(t *testing.T) {
	f32 := float32(123456.789)
	h := md5.New()
	binary.Write(h, binary.BigEndian, f32)
	expected := h.Sum(nil)
	check(t, expected, f32)

	f64 := float64(123456789.123456789)
	h = md5.New()
	binary.Write(h, binary.BigEndian, f64)
	expected = h.Sum(nil)
	check(t, expected, f64)
}

// TestComplex 测试复数类型（complex64、complex128）的深度哈希。
func TestComplex(t *testing.T) {
	var c64 complex64 = complex(123456.789, 654321.987)
	h := md5.New()
	binary.Write(h, binary.BigEndian, float32(real(c64)))
	binary.Write(h, binary.BigEndian, float32(imag(c64)))
	expected := h.Sum(nil)
	check(t, expected, c64)

	var c128 complex128 = complex(123456789.123456789, 987654321.987654321)
	h = md5.New()
	binary.Write(h, binary.BigEndian, float64(real(c128)))
	binary.Write(h, binary.BigEndian, float64(imag(c128)))
	expected = h.Sum(nil)
	check(t, expected, c128)
}

// TestMap 测试 Map 类型的深度哈希（键需排序后写入）。
func TestMap(t *testing.T) {
	m := map[string]string{"b": "B", "a": "A"}
	h := md5.New()
	io.WriteString(h, "a")
	io.WriteString(h, "A")
	io.WriteString(h, "b")
	io.WriteString(h, "B")
	expected := h.Sum(nil)
	check(t, expected, m)
}

// TestPtr 测试指针类型的深度哈希，验证值与指针的哈希结果一致。
func TestPtr(t *testing.T) {
	i := int8(1)
	h := md5.New()
	binary.Write(h, binary.BigEndian, i)
	expected := h.Sum(nil)

	// DeepHash(值) 与 DeepHash(&值) 的结果应相同
	check(t, expected, i)
	check(t, expected, &i)
}

// TestPtrNil 测试 nil 指针的深度哈希。
func TestPtrNil(t *testing.T) {
	h := md5.New()
	h.Write([]byte{0})
	expected := h.Sum(nil)
	check(t, expected, nil)
}

// TestSlice 测试切片和指针切片类型的深度哈希。
func TestSlice(t *testing.T) {
	a := []string{"abc", "def"}
	h := md5.New()
	io.WriteString(h, a[0])
	io.WriteString(h, a[1])
	expected := h.Sum(nil)
	check(t, expected, a)

	b := []int{1, 2, 3}
	h = md5.New()
	binary.Write(h, binary.BigEndian, b[0])
	binary.Write(h, binary.BigEndian, b[1])
	binary.Write(h, binary.BigEndian, b[2])
	expected = h.Sum(nil)
	check(t, expected, b)

	// 包含指针和 nil 的切片
	p := []*int{}
	x, y, z := int(1), int(2), int(3)
	p = append(p, &x, &y, &z, nil)
	h = md5.New()
	binary.Write(h, binary.BigEndian, x)
	binary.Write(h, binary.BigEndian, y)
	binary.Write(h, binary.BigEndian, z)
	h.Write([]byte{0})
	expected = h.Sum(nil)
	check(t, expected, p)
}

// TestString 测试字符串类型及自定义字符串类型的深度哈希。
func TestString(t *testing.T) {
	s := "just a string"
	h := md5.New()
	io.WriteString(h, s)
	expected := h.Sum(nil)
	check(t, expected, s)

	// 自定义字符串类型应产生相同的哈希
	type myString string
	var ms myString = myString(s)
	check(t, expected, ms)
}
