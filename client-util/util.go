// 文件名: util.go
// 包名: main
// 描述: 本文件实现所有平台共用的 CLI 子命令（backfill-config-file、sparse-config-file），
//
//	核心逻辑包括配置文件回填（补全缺失键）和精简（移除默认值键）。
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/ioutil"

	"github.com/urfave/cli"
	"print-client/lib"
)

// commonCommands 定义所有平台共用的 CLI 子命令。
var commonCommands = []cli.Command{
	cli.Command{
		Name:   "backfill-config-file",
		Usage:  "将所有键及其默认值添加到配置文件",
		Action: backfillConfigFile,
	},
	cli.Command{
		Name:   "sparse-config-file",
		Usage:  "从配置文件中移除所有具有默认值的键",
		Action: sparseConfigFile,
	},
}

// getConfig 读取并返回配置对象。
// 参数:
//   - context: CLI 上下文，包含配置文件路径等信息
//
// 返回值:
//   - *lib.Config: 读取到的配置对象
//   - error: 读取过程中发生的错误
func getConfig(context *cli.Context) (*lib.Config, error) {
	config, _, err := lib.GetConfig(context)
	if err != nil {
		return nil, err
	}
	return config, nil
}

// backfillConfigFile 打开配置文件，补全所有缺失的键及其默认值，然后写回配置文件。
// 参数:
//   - context: CLI 上下文，包含配置文件路径等信息
//
// 返回值:
//   - error: 操作过程中发生的错误
func backfillConfigFile(context *cli.Context) error {
	config, cfBefore, err := lib.GetConfig(context)
	if err != nil {
		return err
	}
	if cfBefore == "" {
		return fmt.Errorf("找不到可回填的配置文件")
	}

	// 读取原始配置文件的字节内容
	configRaw, err := ioutil.ReadFile(cfBefore)
	if err != nil {
		return err
	}

	// 解析为 map 格式以便检测缺失的键
	var configMap map[string]interface{}
	if err = json.Unmarshal(configRaw, &configMap); err != nil {
		return err
	}

	// 回填缺失键并写入文件
	if cfWritten, err := config.Backfill(configMap).ToFile(context); err != nil {
		return fmt.Errorf("写入配置文件失败: %s", err)
	} else {
		fmt.Printf("已写入 %s\n", cfWritten)
	}
	return nil
}

// sparseConfigFile 打开配置文件，移除大部分具有默认值的键，然后写回配置文件。
// 参数:
//   - context: CLI 上下文，包含配置文件路径等信息
//
// 返回值:
//   - error: 操作过程中发生的错误
func sparseConfigFile(context *cli.Context) error {
	config, cfBefore, err := lib.GetConfig(context)
	if err != nil {
		return err
	}
	if cfBefore == "" {
		return errors.New("找不到可精简的配置文件")
	}

	// 精简默认值键并写入文件
	if cfWritten, err := config.Sparse(context).ToFile(context); err != nil {
		return fmt.Errorf("写入配置文件失败: %s\n", err)
	} else {
		fmt.Printf("已写入 %s\n", cfWritten)
	}
	return nil
}
