// 文件名: log.go
// 包名: log
// 描述: 本文件定义日志级别类型及各级别的快捷日志函数，支持按打印机/作业维度输出日志。

package log

import "strings"

// LogLevel 表示 CUPS 所定义的严重性级别的子集。
type LogLevel uint8

const (
	FATAL LogLevel = iota
	ERROR
	WARNING
	INFO
	DEBUG
)

var (
	// stringByLevel 将日志级别映射为其字符串表示。
	stringByLevel = map[LogLevel]string{
		FATAL:   "FATAL",
		ERROR:   "ERROR",
		WARNING: "WARNING",
		INFO:    "INFO",
		DEBUG:   "DEBUG",
	}
	// levelByString 将字符串映射为日志级别。
	levelByString = map[string]LogLevel{
		"FATAL":   FATAL,
		"ERROR":   ERROR,
		"WARNING": WARNING,
		"INFO":    INFO,
		"DEBUG":   DEBUG,
	}
)

// LevelFromString 将字符串转换为 LogLevel，不区分大小写。
// 参数:
//   - level: 日志级别字符串，如 "INFO"、"debug"
//
// 返回值:
//   - LogLevel: 对应的日志级别
//   - bool: 是否匹配成功
func LevelFromString(level string) (LogLevel, bool) {
	v, ok := levelByString[strings.ToUpper(level)]
	if !ok {
		return 0, false
	}
	return v, true
}

// Fatal 以 FATAL 级别记录日志。
func Fatal(args ...any) { log(FATAL, "", "", args...) }

// Fatalf 以 FATAL 级别记录格式化日志。
func Fatalf(format string, args ...any) { logf(FATAL, "", "", format, args...) }

// FatalJob 以 FATAL 级别记录与指定作业相关的日志。
func FatalJob(jobID string, args ...any) { log(FATAL, "", jobID, args...) }

// FatalJobf 以 FATAL 级别记录与指定作业相关的格式化日志。
func FatalJobf(jobID string, format string, args ...any) { logf(FATAL, "", jobID, format, args...) }

// FatalPrinter 以 FATAL 级别记录与指定打印机相关的日志。
func FatalPrinter(printerID string, args ...any) { log(FATAL, printerID, "", args...) }

// FatalPrinterf 以 FATAL 级别记录与指定打印机相关的格式化日志。
func FatalPrinterf(printerID string, format string, args ...any) {
	logf(FATAL, printerID, "", format, args...)
}

// Error 以 ERROR 级别记录日志。
func Error(args ...any) { log(ERROR, "", "", args...) }

// Errorf 以 ERROR 级别记录格式化日志。
func Errorf(format string, args ...any) { logf(ERROR, "", "", format, args...) }

// ErrorJob 以 ERROR 级别记录与指定作业相关的日志。
func ErrorJob(jobID string, args ...any) { log(ERROR, "", jobID, args...) }

// ErrorJobf 以 ERROR 级别记录与指定作业相关的格式化日志。
func ErrorJobf(jobID string, format string, args ...any) { logf(ERROR, "", jobID, format, args...) }

// ErrorPrinter 以 ERROR 级别记录与指定打印机相关的日志。
func ErrorPrinter(printerID string, args ...any) { log(ERROR, printerID, "", args...) }

// ErrorPrinterf 以 ERROR 级别记录与指定打印机相关的格式化日志。
func ErrorPrinterf(printerID string, format string, args ...any) {
	logf(ERROR, printerID, "", format, args...)
}

// Warning 以 WARNING 级别记录日志。
func Warning(args ...any) { log(WARNING, "", "", args...) }

// Warningf 以 WARNING 级别记录格式化日志。
func Warningf(format string, args ...any) { logf(WARNING, "", "", format, args...) }

// WarningJob 以 WARNING 级别记录与指定作业相关的日志。
func WarningJob(jobID string, args ...any) { log(WARNING, "", jobID, args...) }

// WarningJobf 以 WARNING 级别记录与指定作业相关的格式化日志。
func WarningJobf(jobID string, format string, args ...any) { logf(WARNING, "", jobID, format, args...) }

// WarningPrinter 以 WARNING 级别记录与指定打印机相关的日志。
func WarningPrinter(printerID string, args ...any) { log(WARNING, printerID, "", args...) }

// WarningPrinterf 以 WARNING 级别记录与指定打印机相关的格式化日志。
func WarningPrinterf(printerID string, format string, args ...any) {
	logf(WARNING, printerID, "", format, args...)
}

// Info 以 INFO 级别记录日志。
func Info(args ...any) { log(INFO, "", "", args...) }

// Infof 以 INFO 级别记录格式化日志。
func Infof(format string, args ...any) { logf(INFO, "", "", format, args...) }

// InfoJob 以 INFO 级别记录与指定作业相关的日志。
func InfoJob(jobID string, args ...any) { log(INFO, "", jobID, args...) }

// InfoJobf 以 INFO 级别记录与指定作业相关的格式化日志。
func InfoJobf(jobID string, format string, args ...any) { logf(INFO, "", jobID, format, args...) }

// InfoPrinter 以 INFO 级别记录与指定打印机相关的日志。
func InfoPrinter(printerID string, args ...any) { log(INFO, printerID, "", args...) }

// InfoPrinterf 以 INFO 级别记录与指定打印机相关的格式化日志。
func InfoPrinterf(printerID string, format string, args ...any) {
	logf(INFO, printerID, "", format, args...)
}

// Debug 以 DEBUG 级别记录日志。
func Debug(args ...any) { log(DEBUG, "", "", args...) }

// Debugf 以 DEBUG 级别记录格式化日志。
func Debugf(format string, args ...any) { logf(DEBUG, "", "", format, args...) }

// DebugJob 以 DEBUG 级别记录与指定作业相关的日志。
func DebugJob(jobID string, args ...any) { log(DEBUG, "", jobID, args...) }

// DebugJobf 以 DEBUG 级别记录与指定作业相关的格式化日志。
func DebugJobf(jobID string, format string, args ...any) { logf(DEBUG, "", jobID, format, args...) }

// DebugPrinter 以 DEBUG 级别记录与指定打印机相关的日志。
func DebugPrinter(printerID string, args ...any) { log(DEBUG, printerID, "", args...) }

// DebugPrinterf 以 DEBUG 级别记录与指定打印机相关的格式化日志。
func DebugPrinterf(printerID string, format string, args ...any) {
	logf(DEBUG, printerID, "", format, args...)
}
