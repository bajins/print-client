// 文件名: print-client_unix.go
// 包名: main
// 描述: 本文件实现 Unix 平台（Linux/macOS/FreeBSD）的客户端入口，
// 核心逻辑包括：CLI 参数解析、配置加载、日志初始化、CUPS/Privet/Monitor 组件编排与信号处理。

//go:build linux || darwin || freebsd
// +build linux darwin freebsd

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/ioutil"
	"os"
	"os/signal"
	"syscall"
	"time"

	"print-client/cups"
	"print-client/lib"
	"print-client/log"
	"print-client/privet"

	"github.com/coreos/go-systemd/journal"
	"github.com/urfave/cli"
)

// main 是 Unix 平台的程序入口，定义 CLI 应用并运行。
func main() {
	app := cli.NewApp()
	app.Name = "print-client"
	app.Usage = lib.ClientName + " for CUPS"
	app.Version = lib.BuildDate
	app.Flags = []cli.Flag{
		&lib.ConfigFilenameFlag,
		&cli.BoolFlag{
			Name:  "log-to-console",
			Usage: "同时输出日志到 STDERR（除已配置的日志目标外）",
		},
	}
	app.Action = clientAction
	app.Run(os.Args)
}

// clientAction 是 CLI 应用的主动作，负责初始化配置、日志、各组件并启动客户端。
// 参数:
//   - context: CLI 上下文
//
// 返回值:
//   - error: 执行失败时的错误
func clientAction(context *cli.Context) error {
	// 加载配置文件
	config, configFilename, err := lib.GetConfig(context)
	if err != nil {
		return cli.NewExitError(fmt.Sprintf("读取配置文件失败: %s", err), 1)
	}

	// 判断日志输出目标：systemd journal 或文件
	logToJournal := *config.LogToJournal && journal.Enabled()
	logToConsole := context.Bool("log-to-console")

	if logToJournal {
		// 启用 journal 日志
		log.SetJournalEnabled(true)
		if logToConsole {
			log.SetWriter(os.Stderr)
		} else {
			log.SetWriter(ioutil.Discard)
		}
	} else {
		// 使用文件滚动日志
		logFileMaxBytes := config.LogFileMaxMegabytes * 1024 * 1024
		var logWriter io.Writer
		logWriter, err = log.NewLogRoller(config.LogFileName, logFileMaxBytes, config.LogMaxFiles)
		if err != nil {
			return cli.NewExitError(fmt.Sprintf("启动日志滚动器失败: %s", err), 1)
		}

		// 同时输出到控制台
		if logToConsole {
			logWriter = io.MultiWriter(logWriter, os.Stderr)
		}
		log.SetWriter(logWriter)
	}

	// 设置日志级别
	logLevel, ok := log.LevelFromString(config.LogLevel)
	if !ok {
		return cli.NewExitError(fmt.Sprintf("无法识别的日志级别 %s", config.LogLevel), 1)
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
	fmt.Println(lib.FullName)

	// 校验本地打印必须启用
	if !config.LocalPrintingEnable {
		errStr := "local_printing_enable 必须为 true"
		log.Fatal(errStr)
		return cli.NewExitError(errStr, 1)
	}

	// 检查监控套接字是否已被占用（防止重复启动）
	if _, err := os.Stat(config.MonitorSocketFilename); !os.IsNotExist(err) {
		var errStr string
		if err != nil {
			errStr = fmt.Sprintf("检查监控套接字状态失败: %s", err)
		} else {
			errStr = fmt.Sprintf(
				"客户端已在运行，或监控套接字 %s 未正确清理",
				config.MonitorSocketFilename)
		}
		log.Fatal(errStr)
		return cli.NewExitError(errStr, 1)
	}

	// 创建作业通道（缓冲大小 10）
	jobs := make(chan *lib.Job, 10)

	// 解析 CUPS 连接超时并创建 CUPS 实例
	cupsConnectTimeout, err := time.ParseDuration(config.CUPSConnectTimeout)
	if err != nil {
		errStr := fmt.Sprintf("解析 CUPS 连接超时失败: %s", err)
		log.Fatalf(errStr)
		return cli.NewExitError(errStr, 1)
	}
	c, err := cups.NewCUPS(*config.CUPSCopyPrinterInfoToDisplayName, *config.PrefixJobIDToJobTitle,
		config.DisplayNamePrefix, config.CUPSPrinterAttributes, config.CUPSVendorPPDOptions, config.CUPSMaxConnections,
		cupsConnectTimeout, config.PrinterBlacklist, config.PrinterWhitelist, *config.CUPSIgnoreRawPrinters,
		*config.CUPSIgnoreClassPrinters)
	if err != nil {
		log.Fatal(err)
		return cli.NewExitError(err.Error(), 1)
	}
	defer c.Quit()

	// 创建 Privet 实例
	priv, err := privet.NewPrivet(jobs, config.LocalPortLow, config.LocalPortHigh)
	if err != nil {
		log.Fatal(err)
		return cli.NewExitError(err.Error(), 1)
	}
	defer priv.Quit()

	// 解析打印机轮询间隔并创建打印机管理器
	nativePrinterPollInterval, err := time.ParseDuration(config.NativePrinterPollInterval)
	if err != nil {
		errStr := fmt.Sprintf("解析 CUPS 打印机轮询间隔失败: %s", err)
		log.Fatal(errStr)
		return cli.NewExitError(errStr, 1)
	}
	pm, err := NewPrinterManager(c, priv, nativePrinterPollInterval,
		config.NativeJobQueueSize, *config.CUPSJobFullUsername, jobs)
	if err != nil {
		log.Fatal(err)
		return cli.NewExitError(err.Error(), 1)
	}
	defer pm.Quit()

	// 创建监控服务
	m, err := NewMonitor(c, priv, pm, config.MonitorSocketFilename)
	if err != nil {
		log.Fatal(err)
		return cli.NewExitError(err.Error(), 1)
	}
	defer m.Quit()

	// 所有组件就绪
	log.Info("本地模式已就绪")
	fmt.Println("本地模式已就绪")

	// 阻塞等待终止信号
	waitIndefinitely()

	log.Info("正在关闭")
	fmt.Println("")
	fmt.Println("正在关闭")

	return nil
}

// waitIndefinitely 阻塞等待 Ctrl-C 或 SIGTERM 信号。
// 收到第二次终止信号时强制退出进程。
func waitIndefinitely() {
	ch := make(chan os.Signal)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	<-ch

	go func() {
		// 如果进程未能及时退出，等待第二次终止请求后强制退出
		<-ch
		fmt.Println("收到第二次终止请求")
		os.Exit(1)
	}()
}
