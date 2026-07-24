// 文件名: config.go
// 包名: lib
// 描述: 本文件实现配置的通用逻辑，包括配置读取、写入、回填与精简的公共部分，
//
//	以及客户端名称、构建日期等全局常量和变量。
package lib

import (
	"encoding/json"
	"io/ioutil"
	"reflect"
	"runtime"

	"github.com/urfave/cli"
)

const (
	// ClientName 客户端名称，不翻译。
	ClientName = "Print Client"

	// ClientHomeURL 客户端主页 URL，不翻译。
	ClientHomeURL = "https://print-client"
)

var (
	// ConfigFilenameFlag 配置文件名的 CLI 标志。
	ConfigFilenameFlag = cli.StringFlag{
		Name:  "config-filename",
		Usage: "客户端配置文件名",
		Value: defaultConfigFilename,
	}

	// BuildDate 构建日期，通过 ldflags 注入，默认 "DEV" 不翻译。
	// 注入方式示例：
	// go install -ldflags "-X print-client/lib.BuildDate=`date +%Y.%m.%d`"
	BuildDate = "DEV"

	// ShortName 客户端短名称，由平台名、构建日期和操作系统组成。
	ShortName = platformName + " Client " + BuildDate + "-" + runtime.GOOS

	// FullName 客户端全名称，包含客户端名、平台名、版本和操作系统。
	FullName = ClientName + " for " + platformName + " version " + BuildDate + "-" + runtime.GOOS
)

// PointerToBool 将布尔值（常量）转换为布尔指针。
// 参数:
//   - b: 需要转换为指针的布尔值
//
// 返回值:
//   - *bool: 指向传入布尔值的指针
func PointerToBool(b bool) *bool {
	return &b
}

// GetConfig 从配置文件标志所指示的文件中读取配置对象。若文件不存在，则返回默认配置。
// 参数:
//   - context: CLI 上下文，用于获取配置文件名
//
// 返回值:
//   - *Config: 读取到的配置对象
//   - string: 配置文件的绝对路径
//   - error: 读取或解析过程中的错误
func GetConfig(context *cli.Context) (*Config, string, error) {
	cf, exists := getConfigFilename(context)
	if !exists {
		return &DefaultConfig, "", nil
	}

	configRaw, err := ioutil.ReadFile(cf)
	if err != nil {
		return nil, "", err
	}

	config := new(Config)
	if err = json.Unmarshal(configRaw, config); err != nil {
		return nil, "", err
	}

	// 将配置解析为 map，以便检测缺失的键
	var configMap map[string]interface{}
	if err = json.Unmarshal(configRaw, &configMap); err != nil {
		return nil, "", err
	}

	// 用默认值回填缺失的键
	b := config.Backfill(configMap)

	return b, cf, nil
}

// ToFile 将配置对象写入 ConfigFile 所指示的配置文件。
// 参数:
//   - context: CLI 上下文，用于获取配置文件名
//
// 返回值:
//   - string: 写入的配置文件路径
//   - error: 序列化或写入过程中的错误
func (c *Config) ToFile(context *cli.Context) (string, error) {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return "", err
	}

	cf, _ := getConfigFilename(context)
	if err = ioutil.WriteFile(cf, b, 0600); err != nil {
		return "", err
	}
	return cf, nil
}

// commonSparse 返回配置的精简副本，移除与默认值相同的公共字段。
// 仅当 CLI 未显式设置对应标志且字段值等于默认值时，才将该字段置零。
// 参数:
//   - context: CLI 上下文，用于判断标志是否被显式设置
//
// 返回值:
//   - *Config: 精简后的配置副本
func (c *Config) commonSparse(context *cli.Context) *Config {
	s := *c

	if !context.IsSet("native-job-queue-size") &&
		s.NativeJobQueueSize == DefaultConfig.NativeJobQueueSize {
		s.NativeJobQueueSize = 0
	}
	if !context.IsSet("native-printer-poll-interval") &&
		s.NativePrinterPollInterval == DefaultConfig.NativePrinterPollInterval {
		s.NativePrinterPollInterval = ""
	}
	if !context.IsSet("cups-job-full-username") &&
		reflect.DeepEqual(s.CUPSJobFullUsername, DefaultConfig.CUPSJobFullUsername) {
		s.CUPSJobFullUsername = nil
	}
	if !context.IsSet("prefix-job-id-to-job-title") &&
		reflect.DeepEqual(s.PrefixJobIDToJobTitle, DefaultConfig.PrefixJobIDToJobTitle) {
		s.PrefixJobIDToJobTitle = nil
	}
	if !context.IsSet("display-name-prefix") &&
		s.DisplayNamePrefix == DefaultConfig.DisplayNamePrefix {
		s.DisplayNamePrefix = ""
	}
	if !context.IsSet("local-port-low") &&
		s.LocalPortLow == DefaultConfig.LocalPortLow {
		s.LocalPortLow = 0
	}
	if !context.IsSet("local-port-high") &&
		s.LocalPortHigh == DefaultConfig.LocalPortHigh {
		s.LocalPortHigh = 0
	}

	return &s
}

// commonBackfill 返回配置的回填副本，将 configMap 中缺失的公共键设为默认值。
// 参数:
//   - configMap: 原始配置的 map 表示，用于检测缺失的键
//
// 返回值:
//   - *Config: 回填后的配置副本
func (c *Config) commonBackfill(configMap map[string]interface{}) *Config {
	b := *c

	if _, exists := configMap["cups_job_queue_size"]; !exists {
		b.NativeJobQueueSize = DefaultConfig.NativeJobQueueSize
	}
	if _, exists := configMap["cups_printer_poll_interval"]; !exists {
		b.NativePrinterPollInterval = DefaultConfig.NativePrinterPollInterval
	}
	if _, exists := configMap["cups_job_full_username"]; !exists {
		b.CUPSJobFullUsername = DefaultConfig.CUPSJobFullUsername
	}
	if _, exists := configMap["prefix_job_id_to_job_title"]; !exists {
		b.PrefixJobIDToJobTitle = DefaultConfig.PrefixJobIDToJobTitle
	}
	if _, exists := configMap["display_name_prefix"]; !exists {
		b.DisplayNamePrefix = DefaultConfig.DisplayNamePrefix
	}
	if _, exists := configMap["printer_blacklist"]; !exists {
		b.PrinterBlacklist = DefaultConfig.PrinterBlacklist
	}
	if _, exists := configMap["printer_whitelist"]; !exists {
		b.PrinterWhitelist = DefaultConfig.PrinterWhitelist
	}
	if _, exists := configMap["local_printing_enable"]; !exists {
		b.LocalPrintingEnable = DefaultConfig.LocalPrintingEnable
	}
	if _, exists := configMap["log_level"]; !exists {
		b.LogLevel = DefaultConfig.LogLevel
	}
	if _, exists := configMap["local_port_low"]; !exists {
		b.LocalPortLow = DefaultConfig.LocalPortLow
	}
	if _, exists := configMap["local_port_high"]; !exists {
		b.LocalPortHigh = DefaultConfig.LocalPortHigh
	}

	return &b
}
