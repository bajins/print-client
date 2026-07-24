// 文件名: semaphore.go
// 包名: lib
// 描述: 本文件实现信号量（Semaphore），用于限制并发作业数量，
//
//	提供获取（阻塞/非阻塞）、释放、计数和容量查询等操作。
package lib

// Semaphore 表示一个信号量，基于带缓冲的 channel 实现。
type Semaphore struct {
	ch chan struct{}
}

// NewSemaphore 创建指定大小的信号量。
// 参数:
//   - size: 信号量的最大容量
//
// 返回值:
//   - *Semaphore: 新创建的信号量实例
func NewSemaphore(size uint) *Semaphore {
	s := make(chan struct{}, size)
	return &Semaphore{s}
}

// Acquire 获取信号量，若当前已满则阻塞等待。
// 参数: 无
// 返回值: 无
func (s *Semaphore) Acquire() {
	s.ch <- struct{}{}
}

// TryAcquire 尝试获取信号量，不阻塞。
// 参数: 无
// 返回值:
//   - bool: 是否成功获取（false 表示信号量已满）
func (s *Semaphore) TryAcquire() bool {
	select {
	case s.ch <- struct{}{}:
		return true
	default:
		return false
	}
}

// Release 释放信号量。若信号量在未获取的情况下被释放，则触发 panic。
// 参数: 无
// 返回值: 无
func (s *Semaphore) Release() {
	select {
	case _ = <-s.ch:
		return
	default:
		panic("信号量在未获取的情况下被释放")
	}
}

// Count 返回信号量的当前已获取数量。
// 参数: 无
// 返回值:
//   - uint: 当前已获取的数量
func (s *Semaphore) Count() uint {
	return uint(len(s.ch))
}

// Size 返回信号量的最大容量。
// 参数: 无
// 返回值:
//   - uint: 信号量的最大容量
func (s *Semaphore) Size() uint {
	return uint(cap(s.ch))
}
