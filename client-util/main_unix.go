//go:build linux || darwin || freebsd
// +build linux darwin freebsd

// 文件名: main_unix.go
// 包名: main
// 描述: 本文件实现 Unix 平台（Linux/macOS/FreeBSD）的 client-util 入口及命令定义，
//
//	核心逻辑包括 Unix 专用初始化标志、init/monitor 子命令注册、
//	main() 入口以及 createLocalConfig 构建本地模式配置。
package main

import (
	"os"
	"time"

	"print-client/lib"

	"github.com/urfave/cli"
)

// unixInitFlags 定义 Unix 平台专用的初始化命令行标志。
var unixInitFlags = []cli.Flag{
	&cli.StringFlag{
		Name:  "log-file-name",
		Usage: "日志文件名，完整路径",
		Value: lib.DefaultConfig.LogFileName,
	},
	&cli.IntFlag{
		Name:  "log-file-max-megabytes",
		Usage: "日志文件最大大小（兆字节）",
		Value: int(lib.DefaultConfig.LogFileMaxMegabytes),
	},
	&cli.IntFlag{
		Name:  "log-max-files",
		Usage: "滚动前最大日志文件数量",
		Value: int(lib.DefaultConfig.LogMaxFiles),
	},
	&cli.BoolFlag{
		Name:  "log-to-journal",
		Usage: "记录到 systemd journal（如可用）而非 log-file-name",
	},
	&cli.StringFlag{
		Name:  "monitor-socket-filename",
		Usage: "client-check 与客户端通信的 Unix 套接字文件名",
		Value: lib.DefaultConfig.MonitorSocketFilename,
	},
	&cli.IntFlag{
		Name:  "cups-max-connections",
		Usage: "CUPS 服务器最大连接数",
		Value: int(lib.DefaultConfig.CUPSMaxConnections),
	},
	&cli.StringFlag{
		Name:  "cups-connect-timeout",
		Usage: "CUPS 打开新连接的超时时间",
		Value: lib.DefaultConfig.CUPSConnectTimeout,
	},
	&cli.BoolFlag{
		Name:  "cups-job-full-username",
		Usage: "是否在 CUPS 作业中使用完整用户名 (joe@example.com)",
	},
	// 以下三个 BoolFlag 默认值均为 false（cli.BoolFlag 无 Value 字段），
	// 原代码使用 DefaultText 是 urfave/cli v2 的特性，v1 不支持，已移除。
	&cli.BoolFlag{
		Name:  "cups-ignore-raw-printers",
		Usage: "是否忽略 CUPS 原始打印机",
	},
	&cli.BoolFlag{
		Name:  "cups-ignore-class-printers",
		Usage: "是否忽略 CUPS 类打印机",
	},
	&cli.BoolFlag{
		Name:  "copy-printer-info-to-display-name",
		Usage: "是否将 CUPS 打印机的 printer-info 属性复制到打印机的 defaultDisplayName",
	},
}

// unixCommands 定义 Unix 平台的 CLI 子命令（init 和 monitor）。
var unixCommands = []cli.Command{
	cli.Command{
		Name:    "init",
		Aliases: []string{"i"},
		Usage:   "创建配置文件",
		Action:  initConfigFile,
		Flags:   append(commonInitFlags, unixInitFlags...),
	},
	cli.Command{
		Name:    "monitor",
		Aliases: []string{"m"},
		Usage:   "读取运行中客户端的统计信息",
		Action:  monitorClient,
		Flags: []cli.Flag{
			&cli.DurationFlag{
				Name:  "monitor-timeout",
				Usage: "等待监控响应的最长时间",
				Value: 10 * time.Second,
			},
		},
	},
}

// main 是 Unix 平台的程序入口，创建 CLI 应用并注册命令。
func main() {
	app := cli.NewApp()
	app.Name = "client-util"
	app.Usage = lib.ClientName + " for CUPS utility tools"
	app.Version = lib.BuildDate
	app.Flags = []cli.Flag{
		&lib.ConfigFilenameFlag,
	}
	app.Commands = append(unixCommands, commonCommands...)

	app.Run(os.Args)
}

// createLocalConfig 根据命令行标志创建支持本地模式的配置对象。
// 参数:
//   - context: CLI 上下文，包含所有命令行标志值
//
// 返回值:
//   - *lib.Config: 填充了本地模式及 Unix 专用字段的配置对象
func createLocalConfig(context *cli.Context) *lib.Config {
	return &lib.Config{
		LocalPrintingEnable: true,

		NativeJobQueueSize:        uint(context.Int("native-job-queue-size")),
		NativePrinterPollInterval: context.String("native-printer-poll-interval"),
		PrefixJobIDToJobTitle:     lib.PointerToBool(context.Bool("prefix-job-id-to-job-title")),
		DisplayNamePrefix:         context.String("display-name-prefix"),
		PrinterBlacklist:          lib.DefaultConfig.PrinterBlacklist,
		PrinterWhitelist:          lib.DefaultConfig.PrinterWhitelist,
		LogLevel:                  context.String("log-level"),

		LocalPortLow:  uint16(context.Int("local-port-low")),
		LocalPortHigh: uint16(context.Int("local-port-high")),

		LogFileName:                      context.String("log-file-name"),
		LogFileMaxMegabytes:              uint(context.Int("log-file-max-megabytes")),
		LogMaxFiles:                      uint(context.Int("log-max-files")),
		LogToJournal:                     lib.PointerToBool(context.Bool("log-to-journal")),
		MonitorSocketFilename:            context.String("monitor-socket-filename"),
		CUPSMaxConnections:               uint(context.Int("cups-max-connections")),
		CUPSConnectTimeout:               context.String("cups-connect-timeout"),
		CUPSPrinterAttributes:            lib.DefaultConfig.CUPSPrinterAttributes,
		CUPSJobFullUsername:              lib.PointerToBool(context.Bool("cups-job-full-username")),
		CUPSIgnoreRawPrinters:            lib.PointerToBool(context.Bool("cups-ignore-raw-printers")),
		CUPSIgnoreClassPrinters:          lib.PointerToBool(context.Bool("cups-ignore-class-printers")),
		CUPSCopyPrinterInfoToDisplayName: lib.PointerToBool(context.Bool("copy-printer-info-to-display-name")),
	}
}
