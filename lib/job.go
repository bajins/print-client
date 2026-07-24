// 文件名: job.go
// 包名: lib
// 描述: 本文件定义作业（Job）结构体，表示一个打印作业的数据模型，
//
//	包含打印机名称、文件名、标题、用户、作业ID、作业类型、票据及状态更新回调。
package lib

import "print-client/cdd"

// Job 表示一个打印作业。
type Job struct {
	NativePrinterName string                                     // 本机打印机名称
	Filename          string                                     // 打印文件路径
	Title             string                                     // 作业标题
	User              string                                     // 提交作业的用户
	JobID             string                                     // 作业 ID
	JobType           string                                     // 作业类型
	Ticket            *cdd.JobTicket                             // 作业票据（打印设置）
	UpdateJob         func(string, *cdd.PrintJobStateDiff) error // 作业状态更新回调函数
}
