// 文件名: monitor.go
// 包名: main
// 描述: 本文件实现 Unix 平台的监控服务，通过 Unix 域套接字提供客户端运行状态查询。
// 核心逻辑包括：监听监控套接字连接、收集 CUPS/Privet/作业统计信息并格式化输出。

//go:build linux || darwin || freebsd
// +build linux darwin freebsd

package main

import (
	"fmt"
	"net"

	"print-client/cups"
	"print-client/lib"
	"print-client/log"
	"print-client/privet"
)

// monitorFormat 是监控响应的格式化模板，键名保持英文（监控协议约定）
const monitorFormat = `cups-printers=%d
cups-raw-printers=%d
local-printers=%d
cups-conn-qty=%d
cups-conn-max-qty=%d
jobs-done=%d
jobs-error=%d
jobs-in-progress=%d
`

// Monitor 表示监控服务，通过 Unix 域套接字对外提供运行状态查询。
type Monitor struct {
	// cups 是 CUPS 实例，用于获取打印机统计
	cups *cups.CUPS
	// p 是 Privet 实例，用于获取本地注册打印机数量
	p *privet.Privet
	// pm 是打印机管理器，用于获取作业统计
	pm *PrinterManager
	// listenerQuit 用于通知监听 goroutine 退出并确认
	listenerQuit chan bool
}

// NewMonitor 创建并启动监控服务。
// 参数:
//   - cups: CUPS 实例
//   - p: Privet 实例
//   - pm: 打印机管理器
//   - socketFilename: Unix 域套接字文件路径
//
// 返回值:
//   - *Monitor: 监控实例
//   - error: 创建失败时的错误
func NewMonitor(cups *cups.CUPS, p *privet.Privet, pm *PrinterManager, socketFilename string) (*Monitor, error) {
	m := Monitor{cups, p, pm, make(chan bool)}

	// 在指定路径创建 Unix 域套接字并监听
	listener, err := net.ListenUnix("unix", &net.UnixAddr{socketFilename, "unix"})
	if err != nil {
		return nil, err
	}

	// 启动后台监听 goroutine
	go m.listen(listener)

	return &m, nil
}

// listen 在后台持续监听监控套接字连接，处理请求后返回统计信息。
// 参数:
//   - listener: 套接字监听器
func (m *Monitor) listen(listener net.Listener) {
	// 连接接收通道
	ch := make(chan net.Conn)
	// 退出请求与确认通道
	quitReq := make(chan bool, 1)
	quitAck := make(chan bool)

	// 后台 goroutine 负责接受新连接
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				select {
				case <-quitReq:
					// 收到退出请求，确认后返回
					quitAck <- true
					return
				}
				log.Errorf("监听监控套接字出错: %s", err)
			} else {
				ch <- conn
			}
		}
	}()

	// 主循环：处理连接请求或退出信号
	for {
		select {
		case conn := <-ch:
			log.Info("收到监控请求")
			stats, err := m.getStats()
			if err != nil {
				log.Warningf("监控请求失败: %s", err)
				// "error" 是监控协议约定的错误响应值，保持英文
				conn.Write([]byte("error"))
			} else {
				conn.Write([]byte(stats))
			}
			conn.Close()

		case <-m.listenerQuit:
			// 通知接受连接的 goroutine 退出
			quitReq <- true
			listener.Close()
			<-quitAck
			// 确认退出完成
			m.listenerQuit <- true
			return
		}
	}
}

// Quit 通知监控服务停止监听并等待退出确认。
func (m *Monitor) Quit() {
	m.listenerQuit <- true
	<-m.listenerQuit
}

// getStats 收集并格式化当前运行状态统计信息。
// 返回值:
//   - string: 格式化后的统计信息
//   - error: 收集失败时的错误
func (m *Monitor) getStats() (string, error) {
	var cupsPrinterQuantity, rawPrinterQuantity, privetPrinterQuantity int

	// 获取 CUPS 打印机数量统计
	if cupsPrinters, err := m.cups.GetPrinters(); err != nil {
		return "", err
	} else {
		cupsPrinterQuantity = len(cupsPrinters)
		_, rawPrinters := lib.FilterRawPrinters(cupsPrinters)
		rawPrinterQuantity = len(rawPrinters)
	}

	// 获取 CUPS 连接数统计
	cupsConnOpen := m.cups.ConnQtyOpen()
	cupsConnMax := m.cups.ConnQtyMax()

	// 获取 Privet 本地注册打印机数量
	if m.p != nil {
		privetPrinterQuantity = m.p.Size()
	}

	// 获取作业统计
	jobsDone, jobsError, jobsProcessing, err := m.pm.GetJobStats()
	if err != nil {
		return "", err
	}

	// 按监控协议格式化输出
	stats := fmt.Sprintf(
		monitorFormat,
		cupsPrinterQuantity, rawPrinterQuantity, privetPrinterQuantity,
		cupsConnOpen, cupsConnMax,
		jobsDone, jobsError, jobsProcessing)

	return stats, nil
}
