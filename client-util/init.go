// 文件名: init.go
// 包名: main
// 描述: 本文件实现配置文件初始化的交互式创建功能，核心逻辑包括通用初始化标志定义、
//
//	用户输入扫描（字符串/布尔值）以及配置文件生成与写入。
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/urfave/cli"
	"print-client/lib"
)

// commonInitFlags 定义所有平台共用的初始化命令行标志。
var commonInitFlags = []cli.Flag{
	&cli.IntFlag{
		Name:  "native-job-queue-size",
		Usage: "本机作业队列大小",
		Value: int(lib.DefaultConfig.NativeJobQueueSize),
	},
	&cli.StringFlag{
		Name:  "native-printer-poll-interval",
		Usage: "本机打印机状态轮询间隔（秒）",
		Value: lib.DefaultConfig.NativePrinterPollInterval,
	},
	&cli.BoolFlag{
		Name:  "prefix-job-id-to-job-title",
		Usage: "是否将作业 ID 添加到作业标题开头",
	},
	&cli.StringFlag{
		Name:  "display-name-prefix",
		Usage: "添加到打印机显示名的前缀",
		Value: lib.DefaultConfig.DisplayNamePrefix,
	},
	&cli.BoolFlag{
		Name:  "local-printing-enable",
		Usage: "启用本地发现和打印 (Privet)",
	},
	&cli.StringFlag{
		Name:  "log-level",
		Usage: "最低日志事件严重级别: FATAL, ERROR, WARNING, INFO, DEBUG",
		Value: lib.DefaultConfig.LogLevel,
	},
	&cli.IntFlag{
		Name:  "local-port-low",
		Usage: "本地 HTTP API 服务器端口范围，低",
		Value: int(lib.DefaultConfig.LocalPortLow),
	},
	&cli.IntFlag{
		Name:  "local-port-high",
		Usage: "本地 HTTP API 服务器端口范围，高",
		Value: int(lib.DefaultConfig.LocalPortHigh),
	},
}

// scanString 从标准输入读取一行字符串。
// 参数:
//   - prompt: 显示给用户的提示信息
//
// 返回值:
//   - string: 用户输入的字符串（已去除首尾空白）
//   - error: 读取过程中发生的错误
func scanString(prompt string) (string, error) {
	fmt.Println(prompt)
	reader := bufio.NewReader(os.Stdin)
	if answer, err := reader.ReadString('\n'); err != nil {
		return "", err
	} else {
		answer = strings.TrimSpace(answer) // 去除换行符
		fmt.Println("")
		return answer, nil
	}
}

// scanYesOrNo 反复提示用户直到输入可识别的布尔值（y/t/1 或 n/f/0）。
// 参数:
//   - question: 显示给用户的确认问题
//
// 返回值:
//   - bool: 用户输入对应的布尔值
//   - error: 读取过程中发生的错误
func scanYesOrNo(question string) (bool, error) {
	for {
		var answer string
		fmt.Println(question)
		if _, err := fmt.Scan(&answer); err != nil {
			return false, err
		} else if parsed, value := stringToBool(answer); parsed {
			fmt.Println("")
			return value, nil
		}
	}
}

// stringToBool 将字符串首字符解析为布尔值。
// 参数:
//   - val: 待解析的字符串
//
// 返回值:
//   - bool: 第一个返回值表示是否成功解析为布尔值
//   - bool: 第二个返回值为解析后的布尔值（仅当第一个返回值为 true 时有效）
func stringToBool(val string) (bool, bool) {
	if len(val) > 0 {
		switch strings.ToLower(val[0:1]) {
		case "y", "t", "1":
			return true, true
		case "n", "f", "0":
			return true, false
		default:
			return false, true
		}
	}
	return false, false
}

// initConfigFile 执行配置文件初始化流程：确认本地打印启用、创建配置并写入文件。
// 参数:
//   - context: CLI 上下文，包含命令行标志值
//
// 返回值:
//   - error: 初始化过程中发生的错误
func initConfigFile(context *cli.Context) error {
	var err error

	var localEnable bool
	if context.IsSet("local-printing-enable") {
		// 命令行已显式设置本地打印标志
		localEnable = context.Bool("local-printing-enable")
	} else {
		// 未设置则交互式询问
		fmt.Println("\"本地打印\"是指客户端通过")
		fmt.Println("本地子网直接打印到客户端，不需要也不使用互联网连接。")
		localEnable, err = scanYesOrNo("启用本地打印？")
		if err != nil {
			return err
		}
	}

	// 远程打印已不再支持，本地打印是唯一模式
	if !localEnable {
		return fmt.Errorf("必须启用本地打印；远程打印已不再支持。")
	}

	config := createLocalConfig(context)

	configFilename, err := config.Sparse(context).ToFile(context)
	if err != nil {
		return err
	}
	fmt.Printf("配置文件 %s 已就绪。\n", configFilename)

	// 检查套接字目录是否存在
	socketDirectory := filepath.Dir(context.String("monitor-socket-filename"))
	if _, err := os.Stat(socketDirectory); os.IsNotExist(err) {
		fmt.Println("")
		fmt.Printf("客户端运行时，请确保套接字目录 %s 存在。\n", socketDirectory)
	} else if err != nil {
		return err
	}
	return nil
}
