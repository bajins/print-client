// 文件名: concprintermap.go
// 包名: lib
// 描述: 本文件实现线程安全的打印机映射（ConcurrentPrinterMap），
//
//	基于读写锁（sync.RWMutex）保护内部 map，支持刷新、按名称查询和获取全部打印机。
package lib

import "sync"

// ConcurrentPrinterMap 是类似 map 的数据结构，同时保证线程安全。
// 打印机以 Printer.Name 为键。
type ConcurrentPrinterMap struct {
	byNativeName map[string]Printer // 以本机名称为键的打印机映射
	mutex        sync.RWMutex       // 读写锁，保护并发访问
}

// NewConcurrentPrinterMap 初始化一个空的 ConcurrentPrinterMap。
// 参数:
//   - printers: 初始打印机列表
//
// 返回值:
//   - *ConcurrentPrinterMap: 新创建的并发打印机映射实例
func NewConcurrentPrinterMap(printers []Printer) *ConcurrentPrinterMap {
	cpm := ConcurrentPrinterMap{}
	// TODO: 传入 nil 是否会失败？
	cpm.Refresh(printers)
	return &cpm
}

// Refresh 用新打印机列表替换内部（非并发安全的）map。
// 参数:
//   - newPrinters: 新的打印机列表
//
// 返回值: 无
func (cpm *ConcurrentPrinterMap) Refresh(newPrinters []Printer) {
	c := make(map[string]Printer, len(newPrinters))
	for _, printer := range newPrinters {
		c[printer.Name] = printer
	}

	cpm.mutex.Lock()
	defer cpm.mutex.Unlock()

	cpm.byNativeName = c
}

// GetByNativeName 使用本机名称作为键获取打印机。
// 参数:
//   - name: 打印机的本机名称
//
// 返回值:
//   - Printer: 找到的打印机
//   - bool: 是否存在该条目
func (cpm *ConcurrentPrinterMap) GetByNativeName(name string) (Printer, bool) {
	cpm.mutex.RLock()
	defer cpm.mutex.RUnlock()

	if p, exists := cpm.byNativeName[name]; exists {
		return p, true
	}
	return Printer{}, false
}

// GetAll 返回所有打印机的切片。
// 参数: 无
// 返回值:
//   - []Printer: 所有打印机的切片
func (cpm *ConcurrentPrinterMap) GetAll() []Printer {
	cpm.mutex.RLock()
	defer cpm.mutex.RUnlock()

	printers := make([]Printer, len(cpm.byNativeName))
	i := 0
	for _, printer := range cpm.byNativeName {
		printers[i] = printer
		i++
	}

	return printers
}
