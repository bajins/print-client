//go:build linux || darwin || freebsd
// +build linux darwin freebsd

// 文件名: config_unix.go
// 包名: lib
// 描述: 本文件实现 Unix 平台（Linux/macOS/FreeBSD）的配置定义，包括 Config 结构体、
//
//	默认配置、配置文件路径查找（支持 XDG 规范）、以及回填与精简的 Unix 特有逻辑。
package lib

import (
	"os"
	"path/filepath"
	"reflect"

	"github.com/adrg/xdg"
	"github.com/urfave/cli"
)

const (
	// platformName 平台名称，不翻译。
	platformName = "CUPS"

	// defaultConfigFilename 默认配置文件名，不翻译。
	defaultConfigFilename = "print-client.config.json"
)

// Config 表示 Unix 平台的客户端配置结构体。
type Config struct {
	// 启用本地发现和打印
	LocalPrintingEnable bool `json:"local_printing_enable"`

	// CUPS 作业队列大小，必须大于零
	// TODO: 重命名时移除 cups_ 前缀
	NativeJobQueueSize uint `json:"cups_job_queue_size,omitempty"`

	// CUPS 打印机状态轮询间隔（如 10s、1m）
	// TODO: 重命名时移除 cups_ 前缀
	NativePrinterPollInterval string `json:"cups_printer_poll_interval,omitempty"`

	// 在作业中使用完整用户名（如 joe@example.com）
	// TODO: 重命名时移除 cups_ 前缀
	CUPSJobFullUsername *bool `json:"cups_job_full_username,omitempty"`

	// 将作业 ID 添加到作业标题开头，便于调试
	PrefixJobIDToJobTitle *bool `json:"prefix_job_id_to_job_title,omitempty"`

	// 此客户端托管的所有打印机的前缀
	DisplayNamePrefix string `json:"display_name_prefix,omitempty"`

	// 忽略具有本机名称的打印机
	PrinterBlacklist []string `json:"printer_blacklist,omitempty"`

	// 允许具有本机名称的打印机
	PrinterWhitelist []string `json:"printer_whitelist,omitempty"`

	// 日志的最低严重级别
	LogLevel string `json:"log_level"`

	// 本地模式：HTTP API 端口范围下限
	LocalPortLow uint16 `json:"local_port_low,omitempty"`

	// 本地模式：HTTP API 端口范围上限
	LocalPortHigh uint16 `json:"local_port_high,omitempty"`

	// CUPS 专用：日志文件存放路径
	LogFileName string `json:"log_file_name"`

	// CUPS 专用：日志文件最大大小（兆字节）
	LogFileMaxMegabytes uint `json:"log_file_max_megabytes,omitempty"`

	// CUPS 专用：日志文件最大数量
	LogMaxFiles uint `json:"log_max_files,omitempty"`

	// CUPS 专用：是否将日志写入 systemd journal 而非文件
	LogToJournal *bool `json:"log_to_journal,omitempty"`

	// CUPS 专用：client-check 与 client 通信的 Unix 套接字文件名
	MonitorSocketFilename string `json:"monitor_socket_filename,omitempty"`

	// CUPS 专用：最大 CUPS 连接数
	CUPSMaxConnections uint `json:"cups_max_connections,omitempty"`

	// CUPS 专用：打开新连接的超时时间
	CUPSConnectTimeout string `json:"cups_connect_timeout,omitempty"`

	// CUPS 专用：要复制到打印机的打印机属性列表
	CUPSPrinterAttributes []string `json:"cups_printer_attributes,omitempty"`

	// CUPS 专用：要添加为厂商能力的非标准 PPD 选项
	CUPSVendorPPDOptions []string `json:"cups_vendor_ppd_options,omitempty"`

	// CUPS 专用：忽略 make/model 为 'Local Raw Printer' 的打印机
	CUPSIgnoreRawPrinters *bool `json:"cups_ignore_raw_printers,omitempty"`

	// CUPS 专用：忽略 make/model 为 'Local Printer Class' 的打印机
	CUPSIgnoreClassPrinters *bool `json:"cups_ignore_class_printers,omitempty"`

	// CUPS 专用：将 CUPS 打印机的 printer-info 属性复制到打印机的 defaultDisplayName
	// TODO: 重命名时添加 cups_ 前缀
	CUPSCopyPrinterInfoToDisplayName *bool `json:"copy_printer_info_to_display_name,omitempty"`
}

// DefaultConfig 表示 Config 字段的合理默认值。
// 未列出的字段是有意省略的，因为它们因客户端实例而异。
var DefaultConfig = Config{
	LocalPrintingEnable: true,

	NativeJobQueueSize:        3,
	NativePrinterPollInterval: "1m",
	PrefixJobIDToJobTitle:     PointerToBool(false),
	DisplayNamePrefix:         "",
	PrinterBlacklist:          []string{},
	PrinterWhitelist:          []string{},
	LogLevel:                  "INFO",

	LocalPortLow:  26000,
	LocalPortHigh: 26999,

	LogFileName:         "/tmp/print-client",
	LogFileMaxMegabytes: 1,
	LogMaxFiles:         3,
	LogToJournal:        PointerToBool(false),

	MonitorSocketFilename: "/tmp/print-client-monitor.sock",

	CUPSMaxConnections: 50,
	CUPSConnectTimeout: "5s",
	CUPSPrinterAttributes: []string{
		"cups-version",
		"device-uri",
		"document-format-supported",
		"print-color-mode-default",
		"print-color-mode-supported",
		"printer-name",
		"printer-info",
		"printer-location",
		"printer-make-and-model",
		"printer-state",
		"printer-state-reasons",
		"printer-uuid",
		"marker-names",
		"marker-types",
		"marker-levels",
		"copies-default",
		"copies-supported",
		"number-up-default",
		"number-up-supported",
		"orientation-requested-default",
		"orientation-requested-supported",
		"pdf-versions-supported",
	},
	CUPSJobFullUsername:              PointerToBool(false),
	CUPSIgnoreRawPrinters:            PointerToBool(true),
	CUPSIgnoreClassPrinters:          PointerToBool(true),
	CUPSCopyPrinterInfoToDisplayName: PointerToBool(true),
}

// getConfigFilename 获取配置文件标志所指示的配置文件的绝对路径，以及该文件是否存在。
//
// 若（相对或绝对）ConfigFilename 存在，则返回其绝对路径。
// 若 ConfigFilename 存在于有效的 XDG 路径中，则返回该路径。
// 若以上均不存在，则返回（相对或绝对）ConfigFilename 的绝对路径。
// 参数:
//   - context: CLI 上下文，用于获取 config-filename 标志值
//
// 返回值:
//   - string: 配置文件的绝对路径
//   - bool: 文件是否存在
func getConfigFilename(context *cli.Context) (string, bool) {
	cf := context.String("config-filename")

	if filepath.IsAbs(cf) {
		// 指定了绝对路径，用户明确知道文件位置
		_, err := os.Stat(cf)
		return cf, err == nil
	}

	absCF, err := filepath.Abs(cf)
	if err != nil {
		// 系统调用失败，视为文件不存在
		return cf, false
	}
	if _, err := os.Stat(absCF); err == nil {
		// 文件在相对路径上存在
		return absCF, true
	}

	if xdgCF, err := xdg.SearchConfigFile(cf); err == nil {
		// 文件存在于 XDG 目录中
		return xdgCF, true
	}

	// 默认返回相对路径的绝对形式，这是用户在其他位置都找不到时的预期行为
	return absCF, false
}

// Backfill 返回配置的回填副本，将所有缺失的键设为默认值。
// 参数:
//   - configMap: 原始配置的 map 表示，用于检测缺失的键
//
// 返回值:
//   - *Config: 回填后的配置副本
func (c *Config) Backfill(configMap map[string]interface{}) *Config {
	b := *c.commonBackfill(configMap)

	if _, exists := configMap["log_file_name"]; !exists {
		b.LogFileName = DefaultConfig.LogFileName
	}
	if _, exists := configMap["log_file_max_megabytes"]; !exists {
		b.LogFileMaxMegabytes = DefaultConfig.LogFileMaxMegabytes
	}
	if _, exists := configMap["log_max_files"]; !exists {
		b.LogMaxFiles = DefaultConfig.LogMaxFiles
	}
	if _, exists := configMap["log_to_journal"]; !exists {
		b.LogToJournal = DefaultConfig.LogToJournal
	}
	if _, exists := configMap["monitor_socket_filename"]; !exists {
		b.MonitorSocketFilename = DefaultConfig.MonitorSocketFilename
	}
	if _, exists := configMap["cups_max_connections"]; !exists {
		b.CUPSMaxConnections = DefaultConfig.CUPSMaxConnections
	}
	if _, exists := configMap["cups_connect_timeout"]; !exists {
		b.CUPSConnectTimeout = DefaultConfig.CUPSConnectTimeout
	}
	if _, exists := configMap["cups_printer_attributes"]; !exists {
		b.CUPSPrinterAttributes = DefaultConfig.CUPSPrinterAttributes
	} else {
		// 确保所有必需的属性都存在
		s := make(map[string]struct{}, len(b.CUPSPrinterAttributes))
		for _, a := range b.CUPSPrinterAttributes {
			s[a] = struct{}{}
		}
		for _, a := range DefaultConfig.CUPSPrinterAttributes {
			if _, exists := s[a]; !exists {
				b.CUPSPrinterAttributes = append(b.CUPSPrinterAttributes, a)
			}
		}
	}
	if _, exists := configMap["cups_job_full_username"]; !exists {
		b.CUPSJobFullUsername = DefaultConfig.CUPSJobFullUsername
	}
	if _, exists := configMap["cups_ignore_raw_printers"]; !exists {
		b.CUPSIgnoreRawPrinters = DefaultConfig.CUPSIgnoreRawPrinters
	}
	if _, exists := configMap["cups_ignore_class_printers"]; !exists {
		b.CUPSIgnoreClassPrinters = DefaultConfig.CUPSIgnoreClassPrinters
	}
	if _, exists := configMap["copy_printer_info_to_display_name"]; !exists {
		b.CUPSCopyPrinterInfoToDisplayName = DefaultConfig.CUPSCopyPrinterInfoToDisplayName
	}

	return &b
}

// Sparse 返回配置的精简副本，移除与默认值相同的字段。
// 参数:
//   - context: CLI 上下文，用于判断标志是否被显式设置
//
// 返回值:
//   - *Config: 精简后的配置副本
func (c *Config) Sparse(context *cli.Context) *Config {
	s := *c.commonSparse(context)

	if !context.IsSet("log-file-max-megabytes") &&
		s.LogFileMaxMegabytes == DefaultConfig.LogFileMaxMegabytes {
		s.LogFileMaxMegabytes = 0
	}
	if !context.IsSet("log-max-files") &&
		s.LogMaxFiles == DefaultConfig.LogMaxFiles {
		s.LogMaxFiles = 0
	}
	if !context.IsSet("log-to-journal") &&
		reflect.DeepEqual(s.LogToJournal, DefaultConfig.LogToJournal) {
		s.LogToJournal = nil
	}
	if !context.IsSet("monitor-socket-filename") &&
		s.MonitorSocketFilename == DefaultConfig.MonitorSocketFilename {
		s.MonitorSocketFilename = ""
	}
	if !context.IsSet("cups-max-connections") &&
		s.CUPSMaxConnections == DefaultConfig.CUPSMaxConnections {
		s.CUPSMaxConnections = 0
	}
	if !context.IsSet("cups-connect-timeout") &&
		s.CUPSConnectTimeout == DefaultConfig.CUPSConnectTimeout {
		s.CUPSConnectTimeout = ""
	}
	if reflect.DeepEqual(s.CUPSPrinterAttributes, DefaultConfig.CUPSPrinterAttributes) {
		s.CUPSPrinterAttributes = nil
	}
	if !context.IsSet("cups-job-full-username") &&
		reflect.DeepEqual(s.CUPSJobFullUsername, DefaultConfig.CUPSJobFullUsername) {
		s.CUPSJobFullUsername = nil
	}
	if !context.IsSet("cups-ignore-raw-printers") &&
		reflect.DeepEqual(s.CUPSIgnoreRawPrinters, DefaultConfig.CUPSIgnoreRawPrinters) {
		s.CUPSIgnoreRawPrinters = nil
	}
	if !context.IsSet("cups-ignore-class-printers") &&
		reflect.DeepEqual(s.CUPSIgnoreClassPrinters, DefaultConfig.CUPSIgnoreClassPrinters) {
		s.CUPSIgnoreClassPrinters = nil
	}
	if !context.IsSet("copy-printer-info-to-display-name") &&
		reflect.DeepEqual(s.CUPSCopyPrinterInfoToDisplayName, DefaultConfig.CUPSCopyPrinterInfoToDisplayName) {
		s.CUPSCopyPrinterInfoToDisplayName = nil
	}

	return &s
}
