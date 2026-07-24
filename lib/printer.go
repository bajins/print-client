// 文件名: printer.go
// 包名: lib
// 描述: 本文件实现打印机模型与差异比较逻辑，包括 Printer 结构体定义、
//
//	打印机差异（PrinterDiff）计算、原始打印机过滤等功能，
//	是本机打印系统与上层编排模块之间的核心数据结构。
package lib

import (
	"reflect"
	"regexp"

	"print-client/cdd"
)

// PrinterState 表示打印机状态。
type PrinterState uint8

// DuplexVendorMap 将双面类型映射为特定打印机的 CUPS key:value 选项字符串。
type DuplexVendorMap map[cdd.DuplexType]string

// Printer 表示从本机打印系统发现的打印机。
type Printer struct {
	Name               string                         // 本机打印机名称（主键）
	DefaultDisplayName string                         // Privet 广播用的显示名称
	UUID               string                         // 打印机 UUID
	Manufacturer       string                         // 来自 PPD/驱动程序的厂商
	Model              string                         // 来自 PPD/驱动程序的型号
	ClientVersion      string                         // 客户端版本字符串
	State              *cdd.PrinterStateSection       // 当前打印机状态
	Description        *cdd.PrinterDescriptionSection // 打印机能力（来自 PPD）
	CapsHash           string                         // PPD/能力的哈希值，用于变更检测
	Tags               map[string]string              // 所有本机打印机属性
	DuplexMap          DuplexVendorMap                // CUPS: PPD 双面映射
	NativeJobSemaphore *Semaphore                     // 限制每台打印机的并发作业数
}

// rDeviceURIHostname 用于从 device-uri 中提取网络主机名的正则表达式。
var rDeviceURIHostname *regexp.Regexp = regexp.MustCompile(
	"(?i)^(?:socket|http|https|ipp|ipps|lpd)://([a-z][a-z0-9.-]*)")

// GetHostname 从 Printer.Tags["device-uri"] 中解析网络主机名。
// 参数: 无（使用接收者的 Tags 字段）
// 返回值:
//   - string: 解析出的主机名
//   - bool: 是否成功解析
func (p *Printer) GetHostname() (string, bool) {
	deviceURI, ok := p.Tags["device-uri"]
	if !ok {
		return "", false
	}

	parts := rDeviceURIHostname.FindStringSubmatch(deviceURI)
	if len(parts) == 2 {
		return parts[1], true
	}

	return "", false
}

// PrinterDiffOperation 表示打印机差异操作的类型。
type PrinterDiffOperation int8

const (
	RegisterPrinter   PrinterDiffOperation = iota // 注册新打印机
	UpdatePrinter                                 // 更新已有打印机
	DeletePrinter                                 // 删除打印机
	NoChangeToPrinter                             // 打印机无变化
)

// PrinterDiff 描述已知打印机状态与当前打印机状态之间的差异。
type PrinterDiff struct {
	Operation PrinterDiffOperation
	Printer   Printer

	DefaultDisplayNameChanged bool // 默认显示名称是否变更
	ManufacturerChanged       bool // 厂商是否变更
	ModelChanged              bool // 型号是否变更
	ClientVersionChanged      bool // 客户端版本是否变更
	StateChanged              bool // 状态是否变更
	DescriptionChanged        bool // 描述是否变更
	CapsHashChanged           bool // 能力哈希是否变更
	TagsChanged               bool // 标签是否变更
	DuplexMapChanged          bool // 双面映射是否变更
}

// printerSliceToMapByName 将打印机切片转换为以 Name 为键的 map。
// 参数:
//   - s: 打印机切片
//
// 返回值:
//   - map[string]Printer: 以打印机名称为键的映射
func printerSliceToMapByName(s []Printer) map[string]Printer {
	m := make(map[string]Printer, len(s))
	for i := range s {
		m[s[i].Name] = s[i]
	}
	return m
}

// DiffPrinters 返回旧（已知）与新（本机）打印机之间的差异。
// 若打印机数量为零或所有差异均为 NoChangeToPrinter 操作，则返回 nil。
// 参数:
//   - nativePrinters: 当前本机打印机列表
//   - knownPrinters: 已知的打印机列表
//
// 返回值:
//   - []PrinterDiff: 差异列表，无差异时返回 nil
func DiffPrinters(nativePrinters, knownPrinters []Printer) []PrinterDiff {
	// 初始状态：无变更
	dirty := false

	diffs := make([]PrinterDiff, 0, 1)
	printersConsidered := make(map[string]struct{}, len(nativePrinters))
	nativePrintersByName := printerSliceToMapByName(nativePrinters)

	for i := range knownPrinters {
		if _, exists := printersConsidered[knownPrinters[i].Name]; exists {
			// 重复的打印机名称，移除重复项
			diffs = append(diffs, PrinterDiff{Operation: DeletePrinter, Printer: knownPrinters[i]})
			dirty = true

		} else {
			printersConsidered[knownPrinters[i].Name] = struct{}{}

			if nativePrinter, exists := nativePrintersByName[knownPrinters[i].Name]; exists {
				// 保留信号量引用，避免丢失
				nativePrinter.NativeJobSemaphore = knownPrinters[i].NativeJobSemaphore

				diff := diffPrinter(&nativePrinter, &knownPrinters[i])
				diffs = append(diffs, diff)

				if diff.Operation != NoChangeToPrinter {
					dirty = true
				}

			} else {
				// 已知但本机已不存在的打印机，标记为删除
				diffs = append(diffs, PrinterDiff{Operation: DeletePrinter, Printer: knownPrinters[i]})
				dirty = true
			}
		}
	}

	// 本机存在但已知列表中没有的打印机，标记为注册
	for i := range nativePrinters {
		if _, exists := printersConsidered[nativePrinters[i].Name]; !exists {
			diffs = append(diffs, PrinterDiff{Operation: RegisterPrinter, Printer: nativePrinters[i]})
			dirty = true
		}
	}

	if dirty {
		return diffs
	} else {
		return nil
	}
}

// diffPrinter 计算本机打印机与已知打印机之间的差异。
// 参数:
//   - pn: 本机打印机（当前正确的状态）
//   - pk: 已知打印机（将被更新的状态）
//
// 返回值:
//   - PrinterDiff: 差异描述
func diffPrinter(pn, pk *Printer) PrinterDiff {
	d := PrinterDiff{
		Operation: UpdatePrinter,
		Printer:   *pn,
	}

	if pk.DefaultDisplayName != pn.DefaultDisplayName {
		d.DefaultDisplayNameChanged = true
	}
	if pk.Manufacturer != pn.Manufacturer {
		d.ManufacturerChanged = true
	}
	if pk.Model != pn.Model {
		d.ModelChanged = true
	}
	if pk.ClientVersion != pn.ClientVersion {
		d.ClientVersionChanged = true
	}
	if !reflect.DeepEqual(pk.State, pn.State) {
		d.StateChanged = true
	}
	if !reflect.DeepEqual(pk.Description, pn.Description) {
		d.DescriptionChanged = true
	}
	if pk.CapsHash != pn.CapsHash {
		d.CapsHashChanged = true
	}

	// 通过 tagshash 快速判断标签是否变更
	knownTagshash, knownHasTagshash := pk.Tags["tagshash"]
	nativeTagshash, nativeHasTagshash := pn.Tags["tagshash"]
	if !knownHasTagshash || !nativeHasTagshash || knownTagshash != nativeTagshash {
		d.TagsChanged = true
	}

	if !reflect.DeepEqual(pk.DuplexMap, pn.DuplexMap) {
		d.DuplexMapChanged = true
	}

	// 任一字段变更则返回更新差异
	if d.DefaultDisplayNameChanged || d.ManufacturerChanged || d.ModelChanged ||
		d.ClientVersionChanged || d.StateChanged ||
		d.DescriptionChanged || d.CapsHashChanged || d.TagsChanged ||
		d.DuplexMapChanged {
		return d
	}

	// 所有字段均未变更，返回无变化差异
	return PrinterDiff{
		Operation: NoChangeToPrinter,
		Printer:   *pk,
	}
}

// FilterRawPrinters 将打印机切片分为非原始打印机和原始打印机两组。
// 参数:
//   - printers: 待过滤的打印机切片
//
// 返回值:
//   - []Printer: 非原始打印机
//   - []Printer: 原始打印机
func FilterRawPrinters(printers []Printer) ([]Printer, []Printer) {
	notRaw, raw := make([]Printer, 0, len(printers)), make([]Printer, 0, 0)
	for i := range printers {
		if PrinterIsRaw(printers[i]) {
			raw = append(raw, printers[i])
		} else {
			notRaw = append(notRaw, printers[i])
		}
	}
	return notRaw, raw
}

// PrinterIsRaw 判断打印机是否为原始打印机（make/model 为 "Local Raw Printer"）。
// 参数:
//   - printer: 待判断的打印机
//
// 返回值:
//   - bool: 是否为原始打印机
func PrinterIsRaw(printer Printer) bool {
	if printer.Tags["printer-make-and-model"] == "Local Raw Printer" {
		return true
	}
	return false
}

// PrinterIsClass 判断打印机是否为打印机类（make/model 为 "Local Printer Class"）。
// 参数:
//   - printer: 待判断的打印机
//
// 返回值:
//   - bool: 是否为打印机类
func PrinterIsClass(printer Printer) bool {
	if printer.Tags["printer-make-and-model"] == "Local Printer Class" {
		return true
	}
	return false
}
