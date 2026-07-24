//go:build windows
// +build windows

// 文件名: main_windows.go
// 包名: main
// 描述: 本文件实现 Windows 平台的 client-util 入口及命令定义，核心逻辑包括
//
//	Windows 专用子命令（init、事件日志注册表管理、服务管理）、main() 入口
//	以及 createLocalConfig 构建本地模式配置。
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/urfave/cli"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/eventlog"
	"golang.org/x/sys/windows/svc/mgr"
	"print-client/lib"
)

// windowsCommands 定义 Windows 平台的 CLI 子命令。
var windowsCommands = []cli.Command{
	cli.Command{
		Name:    "init",
		Aliases: []string{"i"},
		Usage:   "创建配置文件",
		Action:  initConfigFile,
		Flags:   commonInitFlags,
	},
	cli.Command{
		Name:   "install-event-log",
		Usage:  "安装事件日志的注册表项",
		Action: installEventLog,
	},
	cli.Command{
		Name:   "remove-event-log",
		Usage:  "移除事件日志的注册表项",
		Action: removeEventLog,
	},
	cli.Command{
		Name:   "create-service",
		Usage:  "在本地服务控制管理器中创建服务",
		Action: createService,
	},
	cli.Command{
		Name:   "delete-service",
		Usage:  "在本地服务控制管理器中删除现有服务",
		Action: deleteService,
	},
	cli.Command{
		Name:   "start-service",
		Usage:  "在本地服务控制管理器中启动服务",
		Action: startService,
	},
	cli.Command{
		Name:   "stop-service",
		Usage:  "在本地服务控制管理器中停止服务",
		Action: stopService,
	},
}

// installEventLog 在 Windows 注册表中安装事件日志源。
// 参数:
//   - c: CLI 上下文
//
// 返回值:
//   - error: 安装失败时返回错误
func installEventLog(c *cli.Context) error {
	err := eventlog.InstallAsEventCreate(lib.ClientName, eventlog.Error|eventlog.Warning|eventlog.Info)
	if err != nil {
		return fmt.Errorf("安装事件日志注册表项失败: %s", err)
	}
	fmt.Println("事件日志注册表项安装成功")
	return nil
}

// removeEventLog 从 Windows 注册表中移除事件日志源。
// 参数:
//   - c: CLI 上下文
//
// 返回值:
//   - error: 移除失败时返回错误
func removeEventLog(c *cli.Context) error {
	err := eventlog.Remove(lib.ClientName)
	if err != nil {
		return fmt.Errorf("移除事件日志注册表项失败: %s\n", err)
	}
	fmt.Println("事件日志注册表项移除成功")
	return nil
}

// createService 在本地服务控制管理器中创建 Windows 服务。
// 参数:
//   - c: CLI 上下文
//
// 返回值:
//   - error: 创建失败时返回错误
func createService(c *cli.Context) error {
	// 获取客户端可执行文件的绝对路径
	exePath, err := filepath.Abs("print-client.exe")
	if err != nil {
		return fmt.Errorf("查找客户端可执行文件失败: %s\n", err)
	}

	// 连接到服务控制管理器
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("连接服务控制管理器失败: %s\n", err)
	}
	defer m.Disconnect()

	// 配置服务属性：显示名、描述、依赖和启动类型
	config := mgr.Config{
		DisplayName:  lib.ClientName,
		Description:  "通过 Privet 协议在本地共享打印机",
		Dependencies: []string{"Spooler"},
		StartType:    mgr.StartAutomatic,
	}
	service, err := m.CreateService(lib.ClientName, exePath, config)
	if err != nil {
		return fmt.Errorf("创建服务失败: %s\n", err)
	}
	defer service.Close()

	fmt.Println("服务创建成功")
	return nil
}

// deleteService 在本地服务控制管理器中删除现有 Windows 服务。
// 参数:
//   - c: CLI 上下文
//
// 返回值:
//   - error: 删除失败时返回错误
func deleteService(c *cli.Context) error {
	// 连接到服务控制管理器
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("连接服务控制管理器失败: %s\n", err)
	}
	defer m.Disconnect()

	// 打开目标服务
	service, err := m.OpenService(lib.ClientName)
	if err != nil {
		return fmt.Errorf("打开服务失败: %s\n", err)
	}
	defer service.Close()

	// 执行删除操作
	err = service.Delete()
	if err != nil {
		return fmt.Errorf("删除服务失败: %s\n", err)
	}

	fmt.Println("服务删除成功")
	return nil
}

// startService 在本地服务控制管理器中启动 Windows 服务。
// 参数:
//   - c: CLI 上下文
//
// 返回值:
//   - error: 启动失败时返回错误
func startService(c *cli.Context) error {
	// 连接到服务控制管理器
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("连接服务控制管理器失败: %s\n", err)
	}
	defer m.Disconnect()

	// 打开目标服务
	service, err := m.OpenService(lib.ClientName)
	if err != nil {
		return fmt.Errorf("打开服务失败: %s\n", err)
	}
	defer service.Close()

	// 执行启动操作
	err = service.Start()
	if err != nil {
		return fmt.Errorf("启动服务失败: %s\n", err)
	}

	fmt.Println("服务启动成功")
	return nil
}

// stopService 在本地服务控制管理器中停止 Windows 服务。
// 参数:
//   - c: CLI 上下文
//
// 返回值:
//   - error: 停止失败时返回错误
func stopService(c *cli.Context) error {
	// 连接到服务控制管理器
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("连接服务控制管理器失败: %s\n", err)
	}
	defer m.Disconnect()

	// 打开目标服务
	service, err := m.OpenService(lib.ClientName)
	if err != nil {
		return fmt.Errorf("打开服务失败: %s\n", err)
	}
	defer service.Close()

	// 发送停止控制码
	_, err = service.Control(svc.Stop)
	if err != nil {
		return fmt.Errorf("停止服务失败: %s\n", err)
	}

	fmt.Printf("服务停止成功")
	return nil
}

// main 是 Windows 平台的程序入口，创建 CLI 应用并注册命令。
func main() {
	app := cli.NewApp()
	app.Name = "client-util"
	app.Usage = lib.ClientName + " for Windows utility tools"
	app.Version = lib.BuildDate
	app.Flags = []cli.Flag{
		&lib.ConfigFilenameFlag,
	}
	app.Commands = append(windowsCommands, commonCommands...)

	app.Run(os.Args)
}

// createLocalConfig 根据命令行标志创建支持本地模式的配置对象。
// 参数:
//   - context: CLI 上下文，包含所有命令行标志值
//
// 返回值:
//   - *lib.Config: 填充了本地模式字段的配置对象
func createLocalConfig(context *cli.Context) *lib.Config {
	return &lib.Config{
		LocalPrintingEnable: true,

		NativeJobQueueSize:        uint(context.Int("native-job-queue-size")),
		NativePrinterPollInterval: context.String("native-printer-poll-interval"),
		CUPSJobFullUsername:       lib.PointerToBool(context.Bool("cups-job-full-username")),
		PrefixJobIDToJobTitle:     lib.PointerToBool(context.Bool("prefix-job-id-to-job-title")),
		DisplayNamePrefix:         context.String("display-name-prefix"),
		PrinterBlacklist:          lib.DefaultConfig.PrinterBlacklist,
		PrinterWhitelist:          lib.DefaultConfig.PrinterWhitelist,
		LogLevel:                  context.String("log-level"),

		LocalPortLow:  uint16(context.Int("local-port-low")),
		LocalPortHigh: uint16(context.Int("local-port-high")),
	}
}
