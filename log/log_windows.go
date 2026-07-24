//go:build windows
// +build windows

// 文件名: log_windows.go
// 包名: log
// 描述: 本文件实现 Windows 平台的日志后端，支持向 Windows 事件日志或控制台输出日志，
//       核心逻辑包括日志启动/停止、级别过滤和 Windows 事件日志级别映射。

package log

import (
	"fmt"

	"print-client/lib"

	"golang.org/x/sys/windows/svc/debug"
	"golang.org/x/sys/windows/svc/eventlog"
)

const (
	logJobFormat     = "[Job %s] %s"
	logPrinterFormat = "[Printer %s] %s"

	dateTimeFormat = "2006-Jan-02 15:04:05"
)

// logger 是全局日志状态，持有级别过滤和 Windows 事件日志句柄。
var logger struct {
	level LogLevel
	elog  debug.Log
}

func init() {
	logger.level = INFO
}

// SetLevel 设置日志输出的最低严重性级别，默认为 INFO。
// 参数:
//   - l: 最低日志级别
func SetLevel(l LogLevel) {
	logger.level = l
}

// Start 初始化 Windows 日志后端，根据参数选择控制台模式或事件日志模式。
// 参数:
//   - logToConsole: 为 true 时使用控制台输出，为 false 时使用 Windows 事件日志
func Start(logToConsole bool) error {
	if logToConsole {
		// 控制台模式：使用 debug.Log 输出到标准输出
		logger.elog = debug.New(lib.ClientName)

	} else {
		// 事件日志模式：打开 Windows 事件日志
		l, err := eventlog.Open(lib.ClientName)
		if err != nil {
			return err
		}
		logger.elog = l
	}

	return nil
}

// Stop 关闭日志后端，释放事件日志句柄。
func Stop() {
	err := logger.elog.Close()
	if err != nil {
		panic("关闭日志失败")
	}
}

// log 是非格式化日志入口，将 args 拼接后委托给 logf。
// 参数:
//   - level: 日志级别
//   - printerID: 打印机标识，为空则不关联打印机
//   - jobID: 作业标识，为空则不关联作业
//   - args: 日志内容参数
func log(level LogLevel, printerID, jobID string, args ...any) {
	logf(level, printerID, jobID, "%s", fmt.Sprint(args...))
}

// logf 是核心格式化日志函数，根据级别和打印机/作业信息格式化消息后写入 Windows 事件日志。
// 参数:
//   - level: 日志级别
//   - printerID: 打印机标识，为空则不关联打印机
//   - jobID: 作业标识，为空则不关联作业
//   - format: 格式化字符串
//   - args: 格式化参数
func logf(level LogLevel, printerID, jobID, format string, args ...any) {
	if logger.elog == nil {
		panic("在调用 Start() 之前尝试记录日志")
	}

	// 级别过滤：低于设定级别则忽略
	if level > logger.level {
		return
	}

	message := fmt.Sprintf(format, args...)

	// 按维度添加前缀
	if printerID != "" {
		message = fmt.Sprintf(logPrinterFormat, printerID, message)
	} else if jobID != "" {
		message = fmt.Sprintf(logJobFormat, jobID, message)
	}

	if level == DEBUG || level == FATAL {
		// Windows 事件日志仅有三个级别，DEBUG 和 FATAL 需在消息前附加级别标识
		message = fmt.Sprintf("%s %s", stringByLevel[level], message)
	}

	// 将日志级别映射到 Windows 事件日志的三个级别
	switch level {
	case FATAL, ERROR:
		err := logger.elog.Error(1, message)
		if err != nil {
			return
		}
	case WARNING:
		err := logger.elog.Warning(2, message)
		if err != nil {
			return
		}
	case INFO, DEBUG:
		err := logger.elog.Info(3, message)
		if err != nil {
			return
		}
	}
}
