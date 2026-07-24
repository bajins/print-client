//go:build linux || darwin || freebsd
// +build linux darwin freebsd

// 文件名: monitor.go
// 包名: main
// 描述: 本文件实现 Unix 平台的客户端监控功能，通过 Unix 套接字连接运行中的客户端，
//
//	读取其统计信息并输出，支持超时控制。
package main

import (
	"fmt"
	"io/ioutil"
	"net"
	"os"
	"time"

	"github.com/urfave/cli"
	"print-client/lib"
)

// monitorClient 通过 Unix 套接字连接运行中的客户端，读取并输出其统计信息。
// 参数:
//   - context: CLI 上下文，包含监控超时等配置
//
// 返回值:
//   - error: 连接或读取过程中发生的错误
func monitorClient(context *cli.Context) error {
	// 读取配置文件
	config, filename, err := lib.GetConfig(context)
	if err != nil {
		return fmt.Errorf("读取配置文件失败: %s", err)
	}
	if filename == "" {
		fmt.Println("未找到配置文件，使用默认值")
	}

	// 检查监控套接字文件是否存在
	if _, err := os.Stat(config.MonitorSocketFilename); err != nil {
		if !os.IsNotExist(err) {
			return err
		}
		return fmt.Errorf(
			"无客户端运行，或监控套接字 %s 配置错误",
			config.MonitorSocketFilename)
	}

	// 设置超时定时器，超时后强制退出
	timer := time.AfterFunc(context.Duration("monitor-timeout"), func() {
		fmt.Fprintf(os.Stderr, "监控检查在 %s 后超时", context.Duration("monitor-timeout").String())
		os.Exit(1)
	})

	// 通过 Unix 套接字连接客户端
	conn, err := net.DialTimeout("unix", config.MonitorSocketFilename, time.Second)
	if err != nil {
		return fmt.Errorf(
			"无客户端运行，或未监听套接字 %s",
			config.MonitorSocketFilename)
	}
	defer conn.Close()

	// 读取客户端返回的全部数据
	buf, err := ioutil.ReadAll(conn)
	if err != nil {
		return err
	}

	// 收到响应，停止超时定时器
	timer.Stop()

	fmt.Printf(string(buf))
	return nil
}
