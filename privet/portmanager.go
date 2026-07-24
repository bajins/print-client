// 文件名: portmanager.go
// 包名: privet
// 描述: 本文件实现端口管理器和可退出的 TCP 监听器，在指定端口范围内分配端口，
// 并支持优雅关闭监听器以释放端口资源。
package privet

import (
	"errors"
	"net"
	"os"
	"sync"
	"syscall"
	"time"
)

// NoPortsAvailable 表示端口范围内无可用端口的错误。
var NoPortsAvailable = errors.New("无可用端口")

// portManager 在 [low, high] 范围内管理端口分配，从 low 开始依次尝试。
type portManager struct {
	low  uint16
	high uint16

	// 缓存已用端口可将基准测试性能提升 100 倍以上
	m sync.Mutex
	p map[uint16]struct{}
}

// newPortManager 创建新的端口管理器。
// 参数:
//   - low: 端口范围下限（含）
//   - high: 端口范围上限（含）
//
// 返回值:
//   - *portManager: 新创建的端口管理器
func newPortManager(low, high uint16) *portManager {
	return &portManager{
		low:  low,
		high: high,
		p:    make(map[uint16]struct{}),
	}
}

// listen 查找可用端口并返回该端口上的监听器。
// 返回值:
//   - *quittableListener: 可退出的 TCP 监听器
//   - error: 无可用端口或监听失败时返回的错误
func (p *portManager) listen() (*quittableListener, error) {
	for port := p.nextAvailablePort(p.low); port != 0; port = p.nextAvailablePort(port) {
		if l, err := newQuittableListener(port, p); err == nil {
			return l, nil
		} else {
			// 非地址占用错误直接返回
			if !isAddrInUse(err) {
				return nil, err
			}
		}
	}

	return nil, NoPortsAvailable
}

// nextAvailablePort 从 p 映射中查找下一个可用端口。
// p 仅跟踪客户端使用的端口，start 参数用于跳过被其他进程占用的端口。
// 返回值:
//   - uint16: 可用端口号，无可用端口时返回 0
func (p *portManager) nextAvailablePort(start uint16) uint16 {
	p.m.Lock()
	defer p.m.Unlock()

	for port := start; port <= p.high; port++ {
		if _, exists := p.p[port]; !exists {
			p.p[port] = struct{}{}
			return port
		}
	}

	return 0
}

// freePort 释放指定端口，将其从已用端口映射中移除。
// 参数:
//   - port: 要释放的端口号
func (p *portManager) freePort(port uint16) {
	p.m.Lock()
	defer p.m.Unlock()

	delete(p.p, port)
}

// isAddrInUse 判断错误是否为地址已占用错误。
// 参数:
//   - err: 待检查的错误
//
// 返回值:
//   - bool: 是否为 EADDRINUSE 错误
func isAddrInUse(err error) bool {
	if err, ok := err.(*net.OpError); ok {
		if err, ok := err.Err.(*os.SyscallError); ok {
			return err.Err == syscall.EADDRINUSE
		}
	}
	return false
}

// quittableListener 是可优雅退出的 TCP 监听器，关闭时释放端口资源。
type quittableListener struct {
	*net.TCPListener

	pm *portManager

	// q 关闭时表示监听器正在退出
	q chan struct{}
}

// newQuittableListener 在指定端口创建可退出的 TCP 监听器。
// 参数:
//   - port: 监听端口号
//   - pm: 端口管理器，用于释放端口
//
// 返回值:
//   - *quittableListener: 新创建的监听器
//   - error: 监听失败时返回的错误
func newQuittableListener(port uint16, pm *portManager) (*quittableListener, error) {
	l, err := net.ListenTCP("tcp", &net.TCPAddr{Port: int(port)})
	if err != nil {
		return nil, err
	}
	return &quittableListener{l, pm, make(chan struct{}, 0)}, nil
}

// Accept 接受新的 TCP 连接，支持在监听器退出时返回 closed 错误以中断 Serve 循环。
// 返回值:
//   - net.Conn: 新接受的连接
//   - error: 接受连接或退出时的错误
func (l *quittableListener) Accept() (net.Conn, error) {
	conn, err := l.AcceptTCP()

	select {
	case <-l.q:
		if err == nil {
			conn.Close()
		}
		// 监听器被主动关闭，返回非 net.Error 的错误使 net.Server.Serve() 退出
		return nil, closed
	default:
	}

	// 清理僵尸连接
	conn.SetKeepAlive(true)
	conn.SetKeepAlivePeriod(time.Minute)

	return conn, err
}

// Close 关闭 TCP 监听器并释放端口资源。
// 返回值:
//   - error: 关闭失败时返回的错误
func (l *quittableListener) Close() error {
	err := l.TCPListener.Close()
	if err != nil {
		return err
	}
	l.pm.freePort(l.port())
	return nil
}

// port 返回监听器的端口号。
// 返回值:
//   - uint16: 端口号
func (l *quittableListener) port() uint16 {
	return uint16(l.Addr().(*net.TCPAddr).Port)
}

// quit 通知监听器退出并关闭，通过关闭 q 通道中断 Accept。
func (l *quittableListener) quit() {
	close(l.q)
	l.Close()
}
