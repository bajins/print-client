//go:build linux || darwin || freebsd
// +build linux darwin freebsd

// 文件名: logroller_test.go
// 包名: log
// 描述: 本文件测试日志滚动器的 sortableNumberStrings 排序功能，
//       验证数字字符串按数值大小正确排序。

package log

import (
	"sort"
	"strconv"
	"testing"
)

// checkSort 检查 sortableNumberStrings 是否已按数值升序排列。
// 参数:
//   - s: 待检查的数字字符串切片
//
// 返回值:
//   - bool: 是否已正确排序
//   - error: 解析数字时遇到的错误
func checkSort(s sortableNumberStrings) (bool, error) {
	for i := 0; i < s.Len()-1; i++ {
		a, err := strconv.Atoi(s[i])
		if err != nil {
			return false, err
		}
		b, err := strconv.Atoi(s[i+1])
		if err != nil {
			return false, err
		}
		if a > b {
			return false, nil
		}
	}
	return true, nil
}

// testSort 对 sortableNumberStrings 执行排序并验证结果。
// 参数:
//   - t: 测试上下文
//   - s: 待排序的数字字符串切片
func testSort(t *testing.T, s sortableNumberStrings) {
	sort.Sort(s)
	res, err := checkSort(s)
	if err != nil {
		t.Log(err)
		t.Fail()
	} else if !res {
		t.Logf("排序失败: %v", s)
		t.Fail()
	}
}

// TestSortableNumberStrings 测试多组数字字符串的排序正确性。
func TestSortableNumberStrings(t *testing.T) {
	s := sortableNumberStrings{"2", "1"}
	testSort(t, s)

	s = sortableNumberStrings{"100", "10", "1", "11"}
	testSort(t, s)

	s = sortableNumberStrings{"0100", "10", "01", "11"}
	testSort(t, s)

	s = sortableNumberStrings{"0100", "10", "11", "10"}
	testSort(t, s)
}
