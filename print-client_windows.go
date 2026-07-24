// 文件名: print-client_windows.go
// 包名: main
// 描述: 本文件实现 Windows 平台的客户端入口，支持 Windows 服务模式和交互式命令行模式。
// 核心逻辑包括：服务/交互模式检测、配置加载、日志初始化、WinSpool/Privet 组件编排、
// Windows 服务控制命令处理及设备变更通知响应。

//go:build windows
// +build windows

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/urfave/cli"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/debug"
	"print-client/lib"
	"print-client/log"
	"print-client/privet"
	"print-client/winspool"
)

// main 是 Windows 平台的程序入口，定义 CLI 应用并运行。
func main() {
	app := cli.NewApp()
	app.Name = "print-client"
	app.Usage = lib.ClientName + " for Windows"
	app.Version = lib.BuildDate
	app.Flags = []cli.Flag{
		&lib.ConfigFilenameFlag,
	}
	app.Action = runService
	err := app.Run(os.Args)
	if err != nil {
		return
	}
}

// runningStatus 是 Windows 服务"运行中"状态
var (
	runningStatus = svc.Status{
		State:   svc.Running,
		Accepts: svc.AcceptStop,
	}
	// stoppingStatus 是 Windows 服务"正在停止"状态
	stoppingStatus = svc.Status{
		State:   svc.StopPending,
		Accepts: svc.AcceptStop,
	}
)

// service 表示 Windows 服务实例，封装 CLI 上下文和运行模式信息。
type service struct {
	// context 是 CLI 上下文，用于获取配置参数
	context *cli.Context
	// interactive 标识是否以交互模式运行（非服务模式）
	interactive bool
}

// runService 检测运行模式（Windows 服务或交互式），并以对应方式启动服务。
// 参数:
//   - context: CLI 上下文
//
// 返回值:
//   - error: 启动失败时的错误
func runService(context *cli.Context) error {
	// 检测当前是否运行在 Windows 服务环境中
	interactive, err := svc.IsWindowsService()
	if err != nil {
		return cli.NewExitError(fmt.Sprintf("检测交互会话失败: %s", err), 1)
	}

	s := service{context, interactive}

	if interactive {
		// 交互模式：使用 debug.Run（输出到控制台）
		err = svc.Run(lib.ClientName, &s)
	} else {
		// 服务模式：使用 debug.Run（输出到事件日志）
		err = debug.Run(lib.ClientName, &s)
	}
	if err != nil {
		err = cli.NewExitError(err.Error(), 1)
	}
	return err
}

// Execute 是 Windows 服务接口的实现，处理服务的启动、停止和设备变更通知。
// 参数:
//   - args: 服务启动参数
//   - r: 服务控制命令接收通道
//   - s: 服务状态发送通道
//
// 返回值:
//   - bool: 是否需要重启
//   - uint32: 退出码
func (service *service) Execute(args []string, r <-chan svc.ChangeRequest, s chan<- svc.Status) (bool, uint32) {
	// 初始化事件日志：交互模式写控制台，服务模式写 Windows 事件日志
	if service.interactive {
		if err := log.Start(false); err != nil {
			fmt.Fprintf(os.Stderr, "启动事件日志失败: %s\n", err)
			return false, 1
		}
	} else {
		if err := log.Start(true); err != nil {
			fmt.Fprintf(os.Stderr, "启动事件日志失败: %s\n", err)
			return false, 1
		}
	}
	defer log.Stop()

	// 加载配置文件
	config, configFilename, err := lib.GetConfig(service.context)
	if err != nil {
		fmt.Fprintf(os.Stderr, "读取配置文件失败: %s\n", err)
		return false, 1
	}

	// 设置日志级别
	logLevel, ok := log.LevelFromString(config.LogLevel)
	if !ok {
		fmt.Fprintf(os.Stderr, "无法识别的日志级别 %s\n", config.LogLevel)
		return false, 1
	}
	log.SetLevel(logLevel)

	// 记录配置来源信息
	if configFilename == "" {
		log.Info("未找到配置文件，使用默认值")
	} else {
		log.Infof("使用配置文件 %s", configFilename)
	}
	completeConfig, _ := json.MarshalIndent(config, "", " ")
	log.Debugf("配置: %s", string(completeConfig))

	log.Info(lib.FullName)

	// 校验本地打印必须启用
	if !config.LocalPrintingEnable {
		log.Fatal("local_printing_enable 必须为 true")
		return false, 1
	}

	// 创建作业通道（缓冲大小 10）
	jobs := make(chan *lib.Job, 10)

	// 创建 WinSpool 实例
	ws, err := winspool.NewWinSpool(*config.PrefixJobIDToJobTitle, config.DisplayNamePrefix, config.PrinterBlacklist, config.PrinterWhitelist)
	if err != nil {
		log.Fatal(err)
		return false, 1
	}

	// 解析打印机轮询间隔
	nativePrinterPollInterval, err := time.ParseDuration(config.NativePrinterPollInterval)
	if err != nil {
		log.Fatalf("解析打印机轮询间隔失败: %s", err)
		return false, 1
	}

	// 创建 Privet 实例
	priv, err := privet.NewPrivet(jobs, config.LocalPortLow, config.LocalPortHigh)
	if err != nil {
		log.Fatal(err)
		return false, 1
	}

	// 创建打印机管理器
	pm, err := NewPrinterManager(ws, priv, nativePrinterPollInterval,
		config.NativeJobQueueSize, *config.CUPSJobFullUsername, jobs)
	if err != nil {
		log.Fatal(err)
		return false, 1
	}
	defer pm.Quit()

	// 注册 Windows 设备变更通知（打印机增删时触发）
	statusHandle := svc.StatusHandle()
	if statusHandle != 0 {
		err = ws.StartPrinterNotifications(statusHandle)
		if err != nil {
			log.Error(err)
		} else {
			log.Info("已成功注册设备通知。")
		}
	}

	// 所有组件就绪
	log.Info("本地模式已就绪")

	// 进入服务主循环，处理服务控制命令
	s <- runningStatus
	for {
		request := <-r
		switch request.Cmd {
		case svc.Interrogate:
			// 服务控制管理器查询当前状态，回复运行中
			s <- runningStatus

		case svc.Stop:
			// 收到停止命令
			s <- stoppingStatus
			log.Info("正在关闭")
			// 设置 30 秒超时，超时后强制退出
			time.AfterFunc(time.Second*30, func() {
				log.Fatal("无法快速停止；强制终止")
				os.Exit(1)
			})

			return false, 0

		case svc.DeviceEvent:
			// 收到设备变更通知（如打印机增删）
			log.Infof("收到打印机变更通知 %d。", request.EventType)
			// 延迟 5 秒执行同步，等待操作系统完成设备变更处理，
			// 避免读取到不完整的打印机列表。即使本次错过，定时的周期同步也会补上。
			time.AfterFunc(time.Second*5, func() {
				err := pm.SyncPrinters(false)
				if err != nil {
					return
				}
			})

		default:
			// 不支持的服务控制命令
			log.Errorf("收到服务控制管理器不支持的服务命令: %d", request.Cmd)
		}
	}
}
