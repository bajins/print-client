//go:build linux || darwin || freebsd
// +build linux darwin freebsd

// 文件名: logroller.go
// 包名: log
// 描述: 本文件实现日志滚动器，当日志文件超过指定大小时自动滚动（重命名旧文件并创建新文件），
//       核心逻辑包括文件写入、滚动重命名和旧文件删除。

package log

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"sync"
)

// rollPattern 用于匹配滚动日志文件的数字后缀，如 ".0"、".1"。
var rollPattern = regexp.MustCompile(`^\.([0-9]+)$`)

// rollFormatFormat 是滚动文件名的格式模板，用于生成如 "logfile.0001" 的文件名。
const rollFormatFormat = "%s.%%0%dd"

// LogRoller 表示日志滚动器，当日志文件超过指定大小时自动滚动。
type LogRoller struct {
	fileName     string // 当前日志文件名
	fileMaxBytes uint   // 单个日志文件的最大字节数
	maxFiles     uint   // 保留的滚动日志文件最大数量

	rollFormat string // 滚动文件名的格式字符串

	m        sync.Mutex // 互斥锁，保护并发写入
	file     *os.File   // 当前日志文件句柄
	fileSize uint       // 当前日志文件已写入的字节数
}

// NewLogRoller 创建一个新的日志滚动器。
// 参数:
//   - fileName: 日志文件名
//   - fileMaxBytes: 单个日志文件的最大字节数，超过此大小触发滚动
//   - maxFiles: 保留的滚动日志文件最大数量
func NewLogRoller(fileName string, fileMaxBytes, maxFiles uint) (*LogRoller, error) {
	// 计算滚动文件名后缀所需的数字位数
	// 0 => 0 ; 1 => 1 ; 9 => 1 ; 99 => 2 ; 100 => 3
	var digits int
	if maxFiles > 0 {
		digits = int(math.Log10(float64(maxFiles))) + 1
	}
	rollFormat := fmt.Sprintf(rollFormatFormat, fileName, digits)

	lr := LogRoller{
		fileName:     fileName,
		fileMaxBytes: fileMaxBytes,
		maxFiles:     maxFiles,
		rollFormat:   rollFormat,
	}
	return &lr, nil
}

// Write 向日志滚动器写入数据，若当前文件超过大小限制则触发滚动。
// 参数:
//   - p: 要写入的字节切片
func (lr *LogRoller) Write(p []byte) (int, error) {
	lr.m.Lock()
	defer lr.m.Unlock()

	if lr.file == nil {
		lr.fileSize = 0
		if err := lr.openFile(); err != nil {
			return 0, err
		}
	}

	written, err := lr.file.Write(p)
	if err != nil {
		return 0, err
	}

	lr.fileSize += uint(written)
	// 文件超过大小限制，关闭当前文件，下次写入时触发滚动
	if lr.fileSize > lr.fileMaxBytes {
		lr.file.Close()
		lr.file = nil
	}

	return written, nil
}

// openFile 打开新的日志文件，必要时先滚动旧文件。
func (lr *LogRoller) openFile() error {
	if err := lr.roll(); err != nil {
		return err
	}

	if f, err := os.Create(lr.fileName); err != nil {
		return err
	} else {
		lr.file = f
	}

	return nil
}

// sortableNumberStrings 实现按数值大小排序的字符串切片，用于对滚动日志文件的后缀数字排序。
type sortableNumberStrings []string

// Len 返回切片长度。
func (s sortableNumberStrings) Len() int {
	return len(s)
}

// Less 比较两个元素的数值大小。
func (s sortableNumberStrings) Less(i, j int) bool {
	ip, _ := strconv.ParseUint(s[i], 10, 16)
	jp, _ := strconv.ParseUint(s[j], 10, 16)
	return ip < jp
}

// Swap 交换两个元素的位置。
func (s sortableNumberStrings) Swap(i, j int) {
	s[i], s[j] = s[j], s[i]
}

// roll 执行日志滚动：删除超出数量限制的旧文件，将剩余文件重命名递增编号，
// 并将当前日志文件重命名为 ".0"。若当前日志文件不存在则为空操作。
func (lr *LogRoller) roll() error {
	if _, err := os.Stat(lr.fileName); os.IsNotExist(err) {
		// 目标日志文件不存在，无需滚动
		return nil
	}

	// 获取所有滚动日志文件（含其他后缀文件）
	allFiles, err := filepath.Glob(lr.fileName + ".*")
	if err != nil {
		return err
	}

	// 从滚动日志文件中提取数字后缀，忽略不匹配的文件
	numbers := make(sortableNumberStrings, 0, len(allFiles))
	for _, file := range allFiles {
		match := rollPattern.FindStringSubmatch(file[len(lr.fileName):])
		if len(match) < 2 {
			continue
		}
		if _, err := strconv.ParseUint(match[1], 10, 16); err == nil {
			// 保留数字的字符串形式
			numbers = append(numbers, match[1])
		}
	}

	// 删除旧文件并重命名剩余文件
	sort.Sort(numbers)
	for i := len(numbers) - 1; i >= 0; i-- {
		oldpath := fmt.Sprintf("%s.%s", lr.fileName, numbers[i])
		if uint(i+1) >= lr.maxFiles {
			// 超出数量限制，删除旧文件
			err := os.Remove(oldpath)
			if err != nil {
				return err
			}

		} else {
			// 编号递增重命名
			n, _ := strconv.ParseUint(numbers[i], 10, 16)
			newpath := fmt.Sprintf(lr.rollFormat, n+1)
			err := os.Rename(oldpath, newpath)
			if err != nil {
				return err
			}
		}
	}

	if lr.maxFiles > 0 {
		// 将当前日志文件重命名为 ".0"
		newpath := fmt.Sprintf(lr.rollFormat, 0)
		err = os.Rename(lr.fileName, newpath)
		if err != nil {
			return err
		}
	} // 否则现有文件将被截断

	return nil
}
