//go:build linux || darwin || freebsd
// +build linux darwin freebsd

// 文件名: log_unix.go
// 包名: log
// 描述: 本文件实现 Unix 平台的日志后端，支持向 io.Writer 输出 CUPS 格式日志，
//       并可选地将日志发送到 systemd journal。核心逻辑包括日志格式化、级别过滤和 journal 集成。

package log

import (
	"fmt"
	"io"
	"os"
	"runtime"
	"strconv"
	"time"

	"github.com/coreos/go-systemd/journal"
)

const (
	logFormat        = "%c [%s] %s\n"
	logJobFormat     = "%c [%s] [Job %s] %s\n"
	logPrinterFormat = "%c [%s] [Printer %s] %s\n"

	dateTimeFormat = "02/Jan/2006:15:04:05 -0700"

	journalJobFormat     = "[Job %s] %s"
	journalPrinterFormat = "[Printer %s] %s"
)

var (
	// levelToInitial 将日志级别映射为 CUPS 格式的首字母标识。
	levelToInitial = map[LogLevel]rune{
		FATAL:   'X', // CUPS 中的 "EMERG" 级别
		ERROR:   'E',
		WARNING: 'W',
		INFO:    'I',
		DEBUG:   'D',
	}

	// logger 是全局日志状态，持有写入器、级别过滤和 journal 开关。
	logger struct {
		writer         io.Writer
		level          LogLevel
		journalEnabled bool
	}
)

// priority 将 LogLevel 转换为 systemd journal 的优先级。
func (l LogLevel) priority() journal.Priority {
	switch l {
	case FATAL:
		return journal.PriCrit
	case ERROR:
		return journal.PriErr
	case WARNING:
		return journal.PriWarning
	case INFO:
		return journal.PriInfo
	case DEBUG:
		return journal.PriDebug
	default:
		return journal.PriDebug
	}
}

func init() {
	logger.writer = os.Stderr
	logger.level = INFO
}

// SetWriter 设置日志输出的 io.Writer，默认为 os.Stderr。
// 参数:
//   - w: 目标写入器
func SetWriter(w io.Writer) {
	logger.writer = w
}

// SetLevel 设置日志输出的最低严重性级别，默认为 INFO。
// 参数:
//   - l: 最低日志级别
func SetLevel(l LogLevel) {
	logger.level = l
}

// SetJournalEnabled 启用或禁用向 systemd journal 写入日志，默认为禁用。
// 参数:
//   - b: 是否启用 journal
func SetJournalEnabled(b bool) {
	logger.journalEnabled = b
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

// logf 是核心格式化日志函数，根据级别、打印机和作业信息格式化输出日志，
// 并在 journal 启用时同步写入 systemd journal。
// 参数:
//   - level: 日志级别
//   - printerID: 打印机标识，为空则不关联打印机
//   - jobID: 作业标识，为空则不关联作业
//   - format: 格式化字符串
//   - args: 格式化参数
func logf(level LogLevel, printerID, jobID, format string, args ...any) {
	// 级别过滤：低于设定级别则忽略
	if level > logger.level {
		return
	}

	levelInitial := levelToInitial[level]
	dateTime := time.Now().Format(dateTimeFormat)
	message := fmt.Sprintf(format, args...)

	journalVars := make(map[string]string)
	var journalMessage string
	if printerID != "" {
		// 打印机维度日志
		fmt.Fprintf(logger.writer, logPrinterFormat, levelInitial, dateTime, printerID, message)
		journalVars["PRINTER_ID"] = printerID
		journalMessage = fmt.Sprintf(journalPrinterFormat, printerID, message)
	} else if jobID != "" {
		// 作业维度日志
		fmt.Fprintf(logger.writer, logJobFormat, levelInitial, dateTime, jobID, message)
		journalVars["JOB_ID"] = jobID
		journalMessage = fmt.Sprintf(journalJobFormat, jobID, message)
	} else {
		// 通用日志
		fmt.Fprintf(logger.writer, logFormat, levelInitial, dateTime, message)
		journalMessage = message
	}

	if logger.journalEnabled {
		// 获取调用者信息，附加到 journal 变量中
		pc := make([]uintptr, 1)
		runtime.Callers(3, pc)
		f := runtime.FuncForPC(pc[0])
		journalVars["CODE_FUNC"] = f.Name()
		file, line := f.FileLine(pc[0])
		journalVars["CODE_FILE"] = file
		journalVars["CODE_LINE"] = strconv.Itoa(line)
		journal.Send(journalMessage, level.priority(), journalVars)
	}
}
