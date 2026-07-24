// 文件名: privet.go
// 包名: privet
// 描述: 本文件实现 Privet 本地发现与打印的核心编排结构，管理打印机注册、mDNS 发现、
// 本地 HTTP API 及作业通道的协调。
package privet

import (
	"sync"

	"print-client/lib"
)

// Privet 管理本地发现与打印功能，协调 mDNS 发现、HTTP API 和作业通道。
type Privet struct {
	xsrf      xsrfSecret
	apis      map[string]*privetAPI
	apisMutex sync.RWMutex // 保护 apis 映射的读写锁
	zc        *zeroconf
	pm        *portManager

	jobs chan<- *lib.Job
	jc   jobCache
}

// NewPrivet 构造新的 Privet 对象。
// 参数:
//   - jobs: 接收通过本地 HTTP API 提交的打印作业的通道
//   - portLow: 本地 API 可绑定的 TCP 端口范围下限（含）
//   - portHigh: 本地 API 可绑定的 TCP 端口范围上限（含）
//
// 返回值:
//   - *Privet: 新构造的 Privet 对象
//   - error: 初始化 mDNS 发现失败时返回的错误
func NewPrivet(jobs chan<- *lib.Job, portLow, portHigh uint16) (*Privet, error) {
	zc, err := newZeroconf()
	if err != nil {
		return nil, err
	}

	p := Privet{
		xsrf: newXSRFSecret(),
		apis: make(map[string]*privetAPI),
		zc:   zc,
		pm:   newPortManager(portLow, portHigh),

		jobs: jobs,
		jc:   *newJobCache(),
	}

	return &p, nil
}

// AddPrinter 使打印机在本地可用。
// 参数:
//   - printer: 要通过本地 Privet HTTP API 暴露的打印机
//   - getPrinter: 按名称获取打印机最新快照的函数，供 API 处理器使用
//
// 返回值:
//   - error: 端口监听、API 创建或 mDNS 注册失败时返回的错误
func (p *Privet) AddPrinter(printer lib.Printer, getPrinter func(string) (lib.Printer, bool)) error {
	listener, err := p.pm.listen()
	if err != nil {
		return err
	}

	api, err := newPrivetAPI(printer.Name, p.xsrf, &p.jc, p.jobs, getPrinter, listener)
	if err != nil {
		return err
	}

	// 仅本地模式：以离线状态广播，外部 URL/id 为空
	err = p.zc.addPrinter(printer.Name, api.port(), printer.DefaultDisplayName, "", "", "", false)
	if err != nil {
		api.quit()
		return err
	}

	p.apisMutex.Lock()
	defer p.apisMutex.Unlock()

	p.apis[printer.Name] = api

	return nil
}

// UpdatePrinter 更新打印机的 mDNS TXT 记录。
// 参数:
//   - diff: 描述打印机变更的差异；仅使用打印机名称和显示名称刷新本地 mDNS TXT 记录（始终离线，外部 URL/id 为空）
//
// 返回值:
//   - error: mDNS TXT 记录更新失败时返回的错误
func (p *Privet) UpdatePrinter(diff *lib.PrinterDiff) error {
	return p.zc.updatePrinterTXT(diff.Printer.Name, diff.Printer.DefaultDisplayName, "", "", "", false)
}

// DeletePrinter 从 Privet 中移除打印机。
// 参数:
//   - cupsPrinterName: 要移除的打印机名称
//
// 返回值:
//   - error: mDNS 移除失败时返回的错误
func (p *Privet) DeletePrinter(cupsPrinterName string) error {
	p.apisMutex.Lock()
	defer p.apisMutex.Unlock()

	err := p.zc.removePrinter(cupsPrinterName)
	if api, ok := p.apis[cupsPrinterName]; ok {
		api.quit()
		delete(p.apis, cupsPrinterName)
	}
	return err
}

// Quit 停止所有 Privet 服务，关闭 mDNS 发现和所有 API 服务器。
func (p *Privet) Quit() {
	p.apisMutex.Lock()
	defer p.apisMutex.Unlock()

	p.zc.quit()
	for cupsPrinterName, api := range p.apis {
		api.quit()
		delete(p.apis, cupsPrinterName)
	}
}

// Size 返回当前注册的打印机数量。
// 返回值:
//   - int: 已注册的打印机数量
func (p *Privet) Size() int {
	p.apisMutex.RLock()
	defer p.apisMutex.RUnlock()

	return len(p.apis)
}
