// 文件名: windows.go
// 包名: privet
// 描述: 本文件实现 Windows 平台的 mDNS 发现占位，Windows 上 mDNS 发现未实现，
// 客户端需直连 HTTP API 端口（见 local_port_low/high）。所有 zeroconf 方法为空操作，
// 使本地 Privet 打印在无 mDNS 广播时仍可工作。
//go:build windows
// +build windows

package privet

// zeroconf 是 Windows 平台的 mDNS 发现空实现，所有方法为空操作。
type zeroconf struct{}

// newZeroconf 创建 Windows 平台的 zeroconf 空实例。
// 返回值:
//   - *zeroconf: 空实现实例
//   - error: 始终返回 nil
func newZeroconf() (*zeroconf, error) {
	return &zeroconf{}, nil
}

// addPrinter 空操作，Windows 不支持 mDNS 发现。
func (z *zeroconf) addPrinter(name string, port uint16, ty, note, url, id string, online bool) error {
	return nil
}

// updatePrinterTXT 空操作，Windows 不支持 mDNS 发现。
func (z *zeroconf) updatePrinterTXT(name, ty, note, url, id string, online bool) error {
	return nil
}

// removePrinter 空操作，Windows 不支持 mDNS 发现。
func (z *zeroconf) removePrinter(name string) error {
	return nil
}

// quit 空操作，Windows 不支持 mDNS 发现。
func (z *zeroconf) quit() {}
