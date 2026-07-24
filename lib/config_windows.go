//go:build windows
// +build windows

// 文件名: config_windows.go
// 包名: lib
// 描述: 本文件实现 Windows 平台的配置定义，包括 Config 结构体、默认配置、
//
//	配置文件路径查找（支持可执行文件相对路径）、以及回填与精简的 Windows 特有逻辑。
package lib

import (
	"os"
	"path/filepath"

	"github.com/urfave/cli"
)

const (
	// platformName 平台名称，不翻译。
	platformName = "Windows"

	// defaultConfigFilename 默认配置文件名，不翻译。
	defaultConfigFilename = "print-client.config.json"
)

// Config 表示 Windows 平台的客户端配置结构体。
type Config struct {
	// 启用本地发现和打印
	LocalPrintingEnable bool `json:"local_printing_enable"`

	// Windows Spooler 作业队列大小，必须大于零
	// TODO: 重命名时移除 cups_ 前缀
	NativeJobQueueSize uint `json:"cups_job_queue_size,omitempty"`

	// Windows Spooler 打印机状态轮询间隔（如 10s、1m）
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
}

// DefaultConfig 表示 Config 字段的合理默认值。
// 未列出的字段是有意省略的，因为它们因客户端实例而异。
var DefaultConfig = Config{
	NativeJobQueueSize:        3,
	NativePrinterPollInterval: "1m",
	CUPSJobFullUsername:       PointerToBool(false),
	PrefixJobIDToJobTitle:     PointerToBool(false),
	DisplayNamePrefix:         "",
	PrinterBlacklist: []string{
		"Fax",
		"CutePDF Writer",
		"Microsoft XPS Document Writer",
	},
	PrinterWhitelist:    []string{},
	LocalPrintingEnable: true,
	LogLevel:            "INFO",

	LocalPortLow:  26000,
	LocalPortHigh: 26999,
}

// getConfigFilename 获取配置文件标志所指示的配置文件的绝对路径，以及该文件是否存在。
//
// 若 ConfigFilename 存在，则返回其绝对路径。
// 若以上均不存在，则返回 ConfigFilename 的绝对路径。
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

	// 检查可执行文件相对路径下是否存在配置文件
	exeFile := os.Args[0]
	exeDir := filepath.Dir(exeFile)
	absCF = filepath.Join(exeDir, cf)
	if _, err := os.Stat(absCF); err == nil {
		return absCF, true
	}

	// 默认返回可执行文件相对路径，这是用户在其他位置都找不到时的预期行为
	return absCF, false
}

// Backfill 返回配置的回填副本，将所有缺失的键设为默认值。
// Windows 平台无额外特有字段，直接委托给 commonBackfill。
// 参数:
//   - configMap: 原始配置的 map 表示，用于检测缺失的键
//
// 返回值:
//   - *Config: 回填后的配置副本
func (c *Config) Backfill(configMap map[string]interface{}) *Config {
	return c.commonBackfill(configMap)
}

// Sparse 返回配置的精简副本，移除与默认值相同的字段。
// Windows 平台无额外特有字段，直接委托给 commonSparse。
// 参数:
//   - context: CLI 上下文，用于判断标志是否被显式设置
//
// 返回值:
//   - *Config: 精简后的配置副本
func (c *Config) Sparse(context *cli.Context) *Config {
	return c.commonSparse(context)
}
