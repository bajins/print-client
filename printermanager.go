// 文件名: printermanager.go
// 包名: main
// 描述: 本文件实现打印机管理器（PrinterManager），协调本机打印系统（NativePrintSystem）
// 与 Privet 本地协议之间的交互。核心逻辑包括：打印机同步、作业接收与分发、
// 本机作业状态轮询与 Privet 状态回写。

package main

import (
	"fmt"
	"hash/adler32"
	"os"
	"reflect"
	"strings"
	"sync"
	"time"

	"print-client/cdd"
	"print-client/lib"
	"print-client/log"
	"print-client/privet"
)

// NativePrintSystem 表示本机打印系统的抽象接口，是上层逻辑与底层打印系统的唯一接缝。
// CUPS（Unix，CGo libcups）和 WinSpool（Windows，syscall + cairo/poppler）分别实现此接口。
type NativePrintSystem interface {
	// GetPrinters 获取本机所有打印机的当前快照。
	// 返回值:
	//   - []lib.Printer: 打印机列表
	//   - error: 获取失败时的错误
	GetPrinters() ([]lib.Printer, error)

	// GetJobState 查询本机打印系统中指定作业的当前状态。
	// 参数:
	//   - printerName: 打印机名称
	//   - jobID: 本机作业ID
	// 返回值:
	//   - *cdd.PrintJobStateDiff: 作业状态差异
	//   - error: 查询失败时的错误
	GetJobState(printerName string, jobID uint32) (*cdd.PrintJobStateDiff, error)

	// Print 向本机打印系统提交一个打印作业。
	// 参数:
	//   - printer: 目标打印机
	//   - fileName: 待打印文件的临时路径
	//   - title: 作业标题
	//   - user: 提交用户
	//   - jobID: 作业ID
	//   - contentType: 内容类型（如 application/pdf）
	//   - ticket: 作业票据（打印参数）
	// 返回值:
	//   - uint32: 本机作业ID
	//   - error: 提交失败时的错误
	Print(printer *lib.Printer, fileName, title, user, jobID, contentType string, ticket *cdd.JobTicket) (uint32, error)

	// ReleaseJob 释放本机打印系统中指定作业的持有。
	// 参数:
	//   - printerName: 打印机名称
	//   - jobID: 本机作业ID
	// 返回值:
	//   - error: 释放失败时的错误
	ReleaseJob(printerName string, jobID uint32) error

	// RemoveCachedPPD 移除指定打印机的缓存 PPD 文件。
	// 参数:
	//   - printerName: 打印机名称
	RemoveCachedPPD(printerName string)
}

// PrinterManager 管理本机打印系统与 Privet 之间的状态和交互，
// 负责打印机同步、作业分发与状态追踪。
type PrinterManager struct {
	// native 是本机打印系统的实现实例
	native NativePrintSystem
	// privet 是 Privet 本地协议的实例
	privet *privet.Privet

	// printers 是当前已知的打印机并发安全映射
	printers *lib.ConcurrentPrinterMap

	// 作业统计信息，用于监控上报
	jobStatsMutex sync.Mutex
	jobsDone      uint
	jobsError     uint

	// jobsInFlight 记录正在处理中的作业ID集合，防止重复处理。
	// 键为作业ID。
	jobsInFlightMutex sync.Mutex
	jobsInFlight      map[string]struct{}

	// nativeJobQueueSize 是本机作业并发队列大小
	nativeJobQueueSize uint
	// jobFullUsername 控制是否使用完整用户名（含域名部分）
	jobFullUsername bool

	// quit 用于通知所有后台 goroutine 退出
	quit chan struct{}
}

// NewPrinterManager 创建并初始化打印机管理器。
// 参数:
//   - native: 本机打印系统实现
//   - privet: Privet 实例
//   - printerPollInterval: 打印机轮询间隔
//   - nativeJobQueueSize: 本机作业并发队列大小
//   - jobFullUsername: 是否使用完整用户名
//   - jobs: 作业接收通道
//
// 返回值:
//   - *PrinterManager: 管理器实例
//   - error: 初始化失败时的错误
func NewPrinterManager(native NativePrintSystem, privet *privet.Privet, printerPollInterval time.Duration, nativeJobQueueSize uint, jobFullUsername bool, jobs <-chan *lib.Job) (*PrinterManager, error) {
	// 本地模式：以空打印机映射启动，打印机在下方 SyncPrinters 中从本机系统填充
	printers := lib.NewConcurrentPrinterMap(nil)

	// 构造管理器实例
	pm := PrinterManager{
		native: native,
		privet: privet,

		printers: printers,

		jobStatsMutex: sync.Mutex{},
		jobsDone:      0,
		jobsError:     0,

		jobsInFlightMutex: sync.Mutex{},
		jobsInFlight:      make(map[string]struct{}),

		nativeJobQueueSize: nativeJobQueueSize,
		jobFullUsername:    jobFullUsername,

		quit: make(chan struct{}),
	}

	// 返回前先同步一次，确保本机打印系统可用。
	// 首次同步忽略 Privet 更新，因为 Privet 启动时还没有打印机。
	if err := pm.SyncPrinters(true); err != nil {
		return nil, err
	}

	// 初始化 Privet 打印机：将已同步的打印机注册到 Privet
	if privet != nil {
		for _, printer := range pm.printers.GetAll() {
			err := privet.AddPrinter(printer, pm.printers.GetByNativeName)
			if err != nil {
				log.WarningPrinterf(printer.Name, "本地注册失败: %s", err)
			} else {
				log.InfoPrinterf(printer.Name, "已本地注册")
			}
		}
	}

	// 启动周期性同步和作业监听
	pm.syncPrintersPeriodically(printerPollInterval)
	pm.listenNotifications(jobs)

	return &pm, nil
}

// Quit 关闭管理器，通知所有后台 goroutine 退出。
func (pm *PrinterManager) Quit() {
	close(pm.quit)
}

// syncPrintersPeriodically 按指定间隔周期性同步打印机状态。
// 参数:
//   - interval: 轮询间隔
func (pm *PrinterManager) syncPrintersPeriodically(interval time.Duration) {
	go func() {
		t := time.NewTimer(interval)
		defer t.Stop()

		for {
			select {
			case <-t.C:
				if err := pm.SyncPrinters(false); err != nil {
					log.Error(err)
				}
				t.Reset(interval)

			case <-pm.quit:
				return
			}
		}
	}()
}

// SyncPrinters 将本机打印系统的打印机快照与当前已知状态进行对比并同步差异。
// 参数:
//   - ignorePrivet: 是否忽略 Privet 侧的更新（首次同步时为 true）
//
// 返回值:
//   - error: 同步失败时的错误
func (pm *PrinterManager) SyncPrinters(ignorePrivet bool) error {
	log.Debug("正在同步打印机，请稍候")

	// 获取本机打印机的当前快照
	nativePrinters, err := pm.native.GetPrinters()
	if err != nil {
		return fmt.Errorf("调用 GetPrinters() 时同步失败: %s", err)
	}

	// 为所有打印机设置 CapsHash（能力哈希）
	for i := range nativePrinters {
		// 计算 Tags 的哈希值
		h := adler32.New()
		lib.DeepHash(nativePrinters[i].Tags, h)
		nativePrinters[i].Tags["tagshash"] = fmt.Sprintf("%x", h.Sum(nil))

		// 计算 Description 的哈希值
		h = adler32.New()
		lib.DeepHash(nativePrinters[i].Description, h)
		nativePrinters[i].CapsHash = fmt.Sprintf("%x", h.Sum(nil))
	}

	// 将快照与当前已知状态进行差异对比
	diffs := lib.DiffPrinters(nativePrinters, pm.printers.GetAll())
	if diffs == nil {
		log.Debugf("打印机已同步，共 %d 台", len(nativePrinters))
		return nil
	}

	// 并发应用差异，收集结果快照
	ch := make(chan lib.Printer, len(diffs))
	for i := range diffs {
		go pm.applyDiff(&diffs[i], ch, ignorePrivet)
	}
	currentPrinters := make([]lib.Printer, 0, len(diffs))
	for _ = range diffs {
		p := <-ch
		if p.Name != "" {
			currentPrinters = append(currentPrinters, p)
		}
	}

	// 更新当前已知状态
	pm.printers.Refresh(currentPrinters)
	log.Debugf("完成同步 %d 台打印机", len(currentPrinters))

	return nil
}

// applyDiff 应用单个打印机差异操作（注册/更新/删除/无变化）。
// 参数:
//   - diff: 打印机差异
//   - ch: 结果输出通道
//   - ignorePrivet: 是否忽略 Privet 侧的更新
func (pm *PrinterManager) applyDiff(diff *lib.PrinterDiff, ch chan<- lib.Printer, ignorePrivet bool) {
	switch diff.Operation {
	case lib.RegisterPrinter:
		// 新增打印机：创建本机作业信号量
		diff.Printer.NativeJobSemaphore = lib.NewSemaphore(pm.nativeJobQueueSize)

		if pm.privet != nil && !ignorePrivet {
			err := pm.privet.AddPrinter(diff.Printer, pm.printers.GetByNativeName)
			if err != nil {
				log.WarningPrinterf(diff.Printer.Name, "本地注册失败: %s", err)
			} else {
				log.InfoPrinterf(diff.Printer.Name, "已本地注册")
			}
		}

		ch <- diff.Printer
		return

	case lib.UpdatePrinter:
		// 更新打印机：仅当显示名称变更时才更新 Privet
		if pm.privet != nil && !ignorePrivet && diff.DefaultDisplayNameChanged {
			err := pm.privet.UpdatePrinter(diff)
			if err != nil {
				log.WarningPrinterf(diff.Printer.Name, "本地更新失败: %s", err)
			} else {
				log.InfoPrinterf(diff.Printer.Name, "已本地更新")
			}
		}

		ch <- diff.Printer
		return

	case lib.DeletePrinter:
		// 删除打印机：先移除缓存的 PPD，再从 Privet 注销
		pm.native.RemoveCachedPPD(diff.Printer.Name)

		if pm.privet != nil && !ignorePrivet {
			err := pm.privet.DeletePrinter(diff.Printer.Name)
			if err != nil {
				log.WarningPrinterf(diff.Printer.Name, "删除失败: %s", err)
			} else {
				log.InfoPrinterf(diff.Printer.Name, "已本地删除")
			}
		}

	case lib.NoChangeToPrinter:
		// 无变化：直接传递当前打印机
		ch <- diff.Printer
		return
	}

	// 删除操作不传递打印机（发送空值表示移除）
	ch <- lib.Printer{}
}

// listenNotifications 监听作业通道和退出信号，处理接收到的打印作业。
// 参数:
//   - jobs: 作业接收通道
func (pm *PrinterManager) listenNotifications(jobs <-chan *lib.Job) {
	go func() {
		for {
			select {
			case <-pm.quit:
				return

			case job := <-jobs:
				log.DebugJobf(job.JobID, "收到作业: %+v", job)
				go pm.printJob(job.NativePrinterName, job.Filename, job.Title, job.User, job.JobID, job.JobType, job.Ticket, job.UpdateJob)
			}
		}
	}()
}

// incrementJobsProcessed 递增已处理作业的统计计数。
// 参数:
//   - success: 作业是否成功完成
func (pm *PrinterManager) incrementJobsProcessed(success bool) {
	pm.jobStatsMutex.Lock()
	defer pm.jobStatsMutex.Unlock()

	if success {
		pm.jobsDone += 1
	} else {
		pm.jobsError += 1
	}
}

// addInFlightJob 将作业ID添加到处理中集合。
// 参数:
//   - jobID: 作业ID
//
// 返回值:
//   - bool: 添加成功返回 true，作业已存在返回 false
func (pm *PrinterManager) addInFlightJob(jobID string) bool {
	pm.jobsInFlightMutex.Lock()
	defer pm.jobsInFlightMutex.Unlock()

	if _, exists := pm.jobsInFlight[jobID]; exists {
		return false
	}

	pm.jobsInFlight[jobID] = struct{}{}

	return true
}

// deleteInFlightJob 从处理中集合中移除指定作业ID。
// 参数:
//   - jobID: 作业ID
func (pm *PrinterManager) deleteInFlightJob(jobID string) {
	pm.jobsInFlightMutex.Lock()
	defer pm.jobsInFlightMutex.Unlock()

	delete(pm.jobsInFlight, jobID)
}

// printJob 向本机打印机提交作业，然后轮询本机作业状态并回写 Privet 作业状态，
// 直到作业状态变为 DONE 或 ABORTED 时返回。
// 所有错误均在函数内部报告和记录。
// 参数:
//   - nativePrinterName: 本机打印机名称
//   - filename: 待打印文件的临时路径
//   - title: 作业标题
//   - user: 提交用户
//   - jobID: 作业ID
//   - contentType: 内容类型
//   - ticket: 作业票据
//   - updateJob: 作业状态更新回调函数
func (pm *PrinterManager) printJob(nativePrinterName, filename, title, user, jobID, contentType string, ticket *cdd.JobTicket, updateJob func(string, *cdd.PrintJobStateDiff) error) {
	// 函数返回时删除临时文件
	defer os.Remove(filename)
	if !pm.addInFlightJob(jobID) {
		// 该作业已被接收过，可能是因为首次实例仍处于 QUEUED 状态（未进入 IN_PROGRESS），
		// 丢弃重复实例即可。
		return
	}
	defer pm.deleteInFlightJob(jobID)

	// 如果不使用完整用户名，则截取 @ 前的部分
	if !pm.jobFullUsername {
		user = strings.Split(user, "@")[0]
	}

	// 查找目标打印机
	printer, exists := pm.printers.GetByNativeName(nativePrinterName)
	if !exists {
		// 打印机不存在，标记作业为中止
		pm.incrementJobsProcessed(false)
		state := cdd.PrintJobStateDiff{
			State: &cdd.JobState{
				Type:               cdd.JobStateAborted,
				ServiceActionCause: &cdd.ServiceActionCause{ErrorCode: cdd.ServiceActionCausePrinterDeleted},
			},
		}
		if err := updateJob(jobID, &state); err != nil {
			log.ErrorJob(jobID, err)
		}
		return
	}

	// 提交作业到本机打印系统
	nativeJobID, err := pm.native.Print(&printer, filename, title, user, jobID, contentType, ticket)
	if err != nil {
		pm.incrementJobsProcessed(false)
		log.ErrorJobf(jobID, "提交到本机打印系统失败: %s", err)
		state := cdd.PrintJobStateDiff{
			State: &cdd.JobState{
				Type:              cdd.JobStateAborted,
				DeviceActionCause: &cdd.DeviceActionCause{ErrorCode: cdd.DeviceActionCausePrintFailure},
			},
		}
		if err := updateJob(jobID, &state); err != nil {
			log.ErrorJob(jobID, err)
		}
		return
	}

	log.InfoJobf(jobID, "已提交为本机作业 %d", nativeJobID)

	var state cdd.PrintJobStateDiff

	// 每秒轮询本机作业状态，直到作业完成或中止
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	// 函数返回时释放本机作业
	defer pm.releaseJob(printer.Name, nativeJobID, jobID)

	for _ = range ticker.C {
		nativeState, err := pm.native.GetJobState(printer.Name, nativeJobID)
		if err != nil {
			log.WarningJobf(jobID, "获取本机作业 %d 状态失败: %s", nativeJobID, err)

			// 查询失败，标记作业为中止
			state = cdd.PrintJobStateDiff{
				State: &cdd.JobState{
					Type:              cdd.JobStateAborted,
					DeviceActionCause: &cdd.DeviceActionCause{ErrorCode: cdd.DeviceActionCauseOther},
				},
				PagesPrinted: state.PagesPrinted,
			}
			if err := updateJob(jobID, &state); err != nil {
				log.ErrorJob(jobID, err)
			}
			pm.incrementJobsProcessed(false)
			return
		}

		// 状态有变化时更新 Privet 侧
		if !reflect.DeepEqual(*nativeState, state) {
			state = *nativeState
			if err = updateJob(jobID, &state); err != nil {
				log.ErrorJob(jobID, err)
			}
			log.InfoJobf(jobID, "状态: %s", state.State.Type)
		}

		// 作业不再进行中或已停止时退出轮询
		if state.State.Type != cdd.JobStateInProgress && state.State.Type != cdd.JobStateStopped {
			if state.State.Type == cdd.JobStateDone {
				pm.incrementJobsProcessed(true)
			} else {
				pm.incrementJobsProcessed(false)
			}
			return
		}
	}
}

// releaseJob 释放本机打印系统中指定作业的持有。
// 参数:
//   - printerName: 打印机名称
//   - nativeJobID: 本机作业ID
//   - jobID: 作业ID（用于日志记录）
func (pm *PrinterManager) releaseJob(printerName string, nativeJobID uint32, jobID string) {
	if err := pm.native.ReleaseJob(printerName, nativeJobID); err != nil {
		log.ErrorJob(jobID, err)
	}
}

// GetJobStats 返回用于监控客户端的作业统计信息。
// 返回值:
//   - uint: 已完成作业数
//   - uint: 出错作业数
//   - uint: 正在处理中的作业数
//   - error: 查询失败时的错误
func (pm *PrinterManager) GetJobStats() (uint, uint, uint, error) {
	var processing uint

	// 统计所有打印机上正在处理的作业数
	for _, printer := range pm.printers.GetAll() {
		processing += printer.NativeJobSemaphore.Count()
	}

	pm.jobStatsMutex.Lock()
	defer pm.jobStatsMutex.Unlock()

	return pm.jobsDone, pm.jobsError, processing, nil
}
