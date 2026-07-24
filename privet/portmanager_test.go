// 文件名: portmanager_test.go
// 包名: privet
// 描述: 本文件实现端口管理器的单元测试和基准测试，验证端口分配、释放、
// 端口耗尽场景以及不同端口范围和可用数量下的性能表现。
package privet

import "testing"

// portLow 测试用端口范围下限
const portLow = 26000

// TestListen_available1 测试单端口范围下的端口分配和耗尽场景。
func TestListen_available1(t *testing.T) {
	pm := newPortManager(portLow, portLow)

	l1, err := pm.listen()
	if err != nil {
		t.Fatal(err)
	}
	if l1.port() != portLow {
		t.Logf("期望端口 %d，实际端口 %d", portLow, l1.port())
		l1.Close()
		t.FailNow()
	}

	l2, err := pm.listen()
	if err == nil {
		l1.Close()
		l2.Close()
		t.Fatal("打开过多端口时期望返回错误")
	}

	err = l1.Close()
	if err != nil {
		t.Fatal(err)
	}

	// 验证端口释放后可重新分配
	l3, err := pm.listen()
	if err != nil {
		t.Fatal(err)
	}
	if l3.port() != portLow {
		t.Logf("期望端口 %d，实际端口 %d", portLow, l3.port())
	}
	l3.Close()
}

// TestListen_available2 测试双端口范围下的端口分配、释放和重用场景。
func TestListen_available2(t *testing.T) {
	pm := newPortManager(portLow, portLow+1)

	l1, err := pm.listen()
	if err != nil {
		t.Fatal(err)
	}
	if l1.port() != portLow {
		t.Logf("期望端口 %d，实际端口 %d", portLow, l1.port())
		l1.Close()
		t.FailNow()
	}

	l2, err := pm.listen()
	if err != nil {
		t.Fatal(err)
	}
	if l2.port() != portLow+1 {
		t.Logf("期望端口 %d，实际端口 %d", portLow+1, l2.port())
		l2.Close()
		t.FailNow()
	}

	// 两个端口都已占用，期望返回错误
	l3, err := pm.listen()
	if err == nil {
		l1.Close()
		l2.Close()
		l3.Close()
		t.Fatal("打开过多端口时期望返回错误")
	}

	err = l2.Close()
	if err != nil {
		l1.Close()
		t.Fatal(err)
	}

	// 验证释放的端口可重新分配
	l4, err := pm.listen()
	if err != nil {
		t.Fatal(err)
	}
	if l4.port() != portLow+1 {
		t.Logf("期望端口 %d，实际端口 %d", portLow+1, l4.port())
	}

	// 再次耗尽端口
	l5, err := pm.listen()
	if err == nil {
		l1.Close()
		l4.Close()
		l5.Close()
		t.Fatal("打开过多端口时期望返回错误")
	}

	err = l1.Close()
	if err != nil {
		l4.Close()
		t.Fatal(err)
	}

	// 验证第一个端口释放后可重新分配
	l6, err := pm.listen()
	if err != nil {
		t.Fatal(err)
	}
	if l6.port() != portLow {
		t.Logf("期望端口 %d，实际端口 %d", portLow, l6.port())
	}
	l4.Close()
	l6.Close()
}

// openPorts 尝试打开 n 个端口，其中 m 个可用，用于基准测试。
// 参数:
//   - n: 尝试打开的端口数量
//   - m: 可用端口数量
func openPorts(n, m uint16) {
	pm := newPortManager(portLow, portLow+m-1)
	for i := uint16(0); i < n; i++ {
		l, err := pm.listen()
		if err == nil {
			defer l.Close()
		}
	}
}

// BenchmarkListen_range1_available1 基准测试：1 端口范围、1 可用端口。
func BenchmarkListen_range1_available1(*testing.B) {
	openPorts(1, 1)
}

// BenchmarkListen_range10_available10 基准测试：10 端口范围、10 可用端口。
func BenchmarkListen_range10_available10(*testing.B) {
	openPorts(10, 10)
}

// BenchmarkListen_range100_available100 基准测试：100 端口范围、100 可用端口。
func BenchmarkListen_range100_available100(*testing.B) {
	openPorts(100, 100)
}

// BenchmarkListen_range1000_available1000 基准测试：1000 端口范围、1000 可用端口。
func BenchmarkListen_range1000_available1000(*testing.B) {
	openPorts(1000, 1000)
}

// BenchmarkListen_range10_available1 基准测试：10 端口范围、1 可用端口。
func BenchmarkListen_range10_available1(*testing.B) {
	openPorts(10, 1)
}

// BenchmarkListen_range100_available10 基准测试：100 端口范围、10 可用端口。
func BenchmarkListen_range100_available10(*testing.B) {
	openPorts(100, 10)
}

// BenchmarkListen_range1000_available100 基准测试：1000 端口范围、100 可用端口。
func BenchmarkListen_range1000_available100(*testing.B) {
	openPorts(1000, 100)
}
