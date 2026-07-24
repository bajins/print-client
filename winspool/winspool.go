//go:build windows
// +build windows

// 文件名: winspool.go
// 包名: winspool
// 描述: 本文件实现 WinSpool 打印系统与上层 NativePrintSystem 接口的对接，
// 核心逻辑包括：打印机枚举与状态转换、作业状态查询、多格式（PDF/图片/文本/EMF/PS）打印渲染、
// DevMode 票据选项应用、页面几何计算与缩放偏移。

package winspool

import (
	"bufio"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"print-client/cdd"
	"print-client/lib"
	"print-client/log"

	"golang.org/x/sys/windows"
)

// 支持的内容类型。空值/未知值在 Print 中归一化处理。
const (
	contentTypePDF        = "application/pdf"
	contentTypeJPEG       = "image/jpeg"
	contentTypePNG        = "image/png"
	contentTypeGIF        = "image/gif"
	contentTypeText       = "text/plain"
	contentTypePostScript = "application/postscript"
	contentTypeEMF        = "image/emf"
)

// isSupportedRenderContentType 判断 contentType 是否为通过 jobContext 渲染的类型（PDF/图片/文本/EMF）。
// PostScript 通过原始后台处理单独处理，不包含在此。
// 参数:
//   - contentType: 内容类型字符串
//
// 返回值:
//   - 是否为支持的渲染类型
func isSupportedRenderContentType(contentType string) bool {
	switch contentType {
	case contentTypePDF, contentTypeJPEG, contentTypePNG, contentTypeGIF, contentTypeText, contentTypeEMF:
		return true
	}
	return false
}

// winspoolPDS 表示 WinSpool 始终提供的打印机能力描述。
var winspoolPDS = cdd.PrinterDescriptionSection{
	SupportedContentType: &[]cdd.SupportedContentType{
		cdd.SupportedContentType{ContentType: "application/pdf"},
		cdd.SupportedContentType{ContentType: "image/jpeg"},
		cdd.SupportedContentType{ContentType: "image/png"},
		cdd.SupportedContentType{ContentType: "image/gif"},
		cdd.SupportedContentType{ContentType: "text/plain"},
		cdd.SupportedContentType{ContentType: "application/postscript"},
		cdd.SupportedContentType{ContentType: "image/emf"},
	},
	FitToPage: &cdd.FitToPage{
		Option: []cdd.FitToPageOption{
			cdd.FitToPageOption{
				Type:      cdd.FitToPageNoFitting,
				IsDefault: true,
			},
			cdd.FitToPageOption{
				Type:      cdd.FitToPageFitToPage,
				IsDefault: false,
			},
		},
	},
}

// WinSpool 表示 Go 与 Windows 打印 API 之间的接口。
type WinSpool struct {
	prefixJobIDToJobTitle bool
	displayNamePrefix     string
	systemTags            map[string]string
	printerBlacklist      map[string]interface{}
	printerWhitelist      map[string]interface{}
}

// NewWinSpool 创建 WinSpool 实例，收集系统标签并初始化黑白名单。
// 参数:
//   - prefixJobIDToJobTitle: 是否在作业标题前添加作业 ID 前缀
//   - displayNamePrefix: 打印机显示名称前缀
//   - printerBlacklist: 打印机黑名单列表
//   - printerWhitelist: 打印机白名单列表
//
// 返回值:
//   - *WinSpool: 创建的 WinSpool 实例
//   - error: 创建失败时的错误
func NewWinSpool(prefixJobIDToJobTitle bool, displayNamePrefix string, printerBlacklist []string, printerWhitelist []string) (*WinSpool, error) {
	systemTags, err := getSystemTags()
	if err != nil {
		return nil, err
	}

	pb := map[string]interface{}{}
	for _, p := range printerBlacklist {
		pb[p] = struct{}{}
	}

	pw := map[string]interface{}{}
	for _, p := range printerWhitelist {
		pw[p] = struct{}{}
	}

	ws := WinSpool{
		prefixJobIDToJobTitle: prefixJobIDToJobTitle,
		displayNamePrefix:     displayNamePrefix,
		systemTags:            systemTags,
		printerBlacklist:      pb,
		printerWhitelist:      pw,
	}
	return &ws, nil
}

// getSystemTags 收集系统信息标签，包括版本、主机名、架构等。
// 返回值:
//   - 系统标签映射
//   - error: 收集失败时的错误
func getSystemTags() (map[string]string, error) {
	tags := make(map[string]string)

	tags["client-version"] = lib.BuildDate
	hostname, err := os.Hostname()
	if err == nil {
		tags["system-hostname"] = hostname
	}
	tags["system-arch"] = runtime.GOARCH
	tags["system-golang-version"] = runtime.Version()
	tags["system-windows-version"] = GetWindowsVersion()

	return tags, nil
}

// convertPrinterState 将 Windows 打印机状态标志转换为 CDD 打印机状态。
// 参数:
//   - wsStatus: Windows PRINTER_STATUS_* 标志组合
//   - wsAttributes: Windows PRINTER_ATTRIBUTE_* 标志组合
//
// 返回值:
//   - *cdd.PrinterStateSection: 转换后的打印机状态
func convertPrinterState(wsStatus uint32, wsAttributes uint32) *cdd.PrinterStateSection {
	state := cdd.PrinterStateSection{
		State:       cdd.DeviceStateIdle,
		VendorState: &cdd.VendorState{},
	}

	// 打印/处理中状态
	if wsStatus&(PRINTER_STATUS_PRINTING|PRINTER_STATUS_PROCESSING) != 0 {
		state.State = cdd.DeviceStateProcessing
	}

	if wsStatus&PRINTER_STATUS_PAUSED != 0 {
		state.State = cdd.DeviceStateStopped
		vs := cdd.VendorStateItem{
			State:                cdd.VendorStateWarning,
			DescriptionLocalized: cdd.NewLocalizedString("打印机已暂停"),
		}
		state.VendorState.Item = append(state.VendorState.Item, vs)
	}
	if wsStatus&PRINTER_STATUS_ERROR != 0 {
		state.State = cdd.DeviceStateStopped
		vs := cdd.VendorStateItem{
			State:                cdd.VendorStateError,
			DescriptionLocalized: cdd.NewLocalizedString("打印机错误"),
		}
		state.VendorState.Item = append(state.VendorState.Item, vs)
	}
	if wsStatus&PRINTER_STATUS_PENDING_DELETION != 0 {
		state.State = cdd.DeviceStateStopped
		vs := cdd.VendorStateItem{
			State:                cdd.VendorStateError,
			DescriptionLocalized: cdd.NewLocalizedString("打印机正在被删除"),
		}
		state.VendorState.Item = append(state.VendorState.Item, vs)
	}
	if wsStatus&PRINTER_STATUS_PAPER_JAM != 0 {
		state.State = cdd.DeviceStateStopped
		vs := cdd.VendorStateItem{
			State:                cdd.VendorStateError,
			DescriptionLocalized: cdd.NewLocalizedString("卡纸"),
		}
		state.VendorState.Item = append(state.VendorState.Item, vs)
	}
	if wsStatus&PRINTER_STATUS_PAPER_OUT != 0 {
		state.State = cdd.DeviceStateStopped
		vs := cdd.VendorStateItem{
			State:                cdd.VendorStateError,
			DescriptionLocalized: cdd.NewLocalizedString("缺纸"),
		}
		state.VendorState.Item = append(state.VendorState.Item, vs)
	}
	if wsStatus&PRINTER_STATUS_MANUAL_FEED != 0 {
		vs := cdd.VendorStateItem{
			State:                cdd.VendorStateInfo,
			DescriptionLocalized: cdd.NewLocalizedString("手动送纸模式"),
		}
		state.VendorState.Item = append(state.VendorState.Item, vs)
	}
	if wsStatus&PRINTER_STATUS_PAPER_PROBLEM != 0 {
		state.State = cdd.DeviceStateStopped
		vs := cdd.VendorStateItem{
			State:                cdd.VendorStateError,
			DescriptionLocalized: cdd.NewLocalizedString("纸张问题"),
		}
		state.VendorState.Item = append(state.VendorState.Item, vs)
	}

	// 若设置了 PRINTER_ATTRIBUTE_WORK_OFFLINE，后台打印处理不会向打印机发送任何作业。
	// 至少对于某些 USB 打印机，此标志由系统根据物理连接状态自动控制。
	if wsStatus&PRINTER_STATUS_OFFLINE != 0 || wsAttributes&PRINTER_ATTRIBUTE_WORK_OFFLINE != 0 {
		state.State = cdd.DeviceStateStopped
		vs := cdd.VendorStateItem{
			State:                cdd.VendorStateError,
			DescriptionLocalized: cdd.NewLocalizedString("打印机离线"),
		}
		state.VendorState.Item = append(state.VendorState.Item, vs)
	}
	if wsStatus&PRINTER_STATUS_IO_ACTIVE != 0 {
		vs := cdd.VendorStateItem{
			State:                cdd.VendorStateInfo,
			DescriptionLocalized: cdd.NewLocalizedString("活跃 I/O 状态"),
		}
		state.VendorState.Item = append(state.VendorState.Item, vs)
	}
	if wsStatus&PRINTER_STATUS_BUSY != 0 {
		vs := cdd.VendorStateItem{
			State:                cdd.VendorStateInfo,
			DescriptionLocalized: cdd.NewLocalizedString("忙碌"),
		}
		state.VendorState.Item = append(state.VendorState.Item, vs)
	}
	if wsStatus&PRINTER_STATUS_OUTPUT_BIN_FULL != 0 {
		state.State = cdd.DeviceStateStopped
		vs := cdd.VendorStateItem{
			State:                cdd.VendorStateError,
			DescriptionLocalized: cdd.NewLocalizedString("出纸槽已满"),
		}
		state.VendorState.Item = append(state.VendorState.Item, vs)
	}
	if wsStatus&PRINTER_STATUS_NOT_AVAILABLE != 0 {
		state.State = cdd.DeviceStateStopped
		vs := cdd.VendorStateItem{
			State:                cdd.VendorStateError,
			DescriptionLocalized: cdd.NewLocalizedString("打印机不可用"),
		}
		state.VendorState.Item = append(state.VendorState.Item, vs)
	}
	if wsStatus&PRINTER_STATUS_WAITING != 0 {
		vs := cdd.VendorStateItem{
			State:                cdd.VendorStateError,
			DescriptionLocalized: cdd.NewLocalizedString("等待中"),
		}
		state.VendorState.Item = append(state.VendorState.Item, vs)
	}
	if wsStatus&PRINTER_STATUS_INITIALIZING != 0 {
		vs := cdd.VendorStateItem{
			State:                cdd.VendorStateInfo,
			DescriptionLocalized: cdd.NewLocalizedString("初始化中"),
		}
		state.VendorState.Item = append(state.VendorState.Item, vs)
	}
	if wsStatus&PRINTER_STATUS_WARMING_UP != 0 {
		vs := cdd.VendorStateItem{
			State:                cdd.VendorStateInfo,
			DescriptionLocalized: cdd.NewLocalizedString("预热中"),
		}
		state.VendorState.Item = append(state.VendorState.Item, vs)
	}
	if wsStatus&PRINTER_STATUS_TONER_LOW != 0 {
		vs := cdd.VendorStateItem{
			State:                cdd.VendorStateWarning,
			DescriptionLocalized: cdd.NewLocalizedString("碳粉不足"),
		}
		state.VendorState.Item = append(state.VendorState.Item, vs)
	}
	if wsStatus&PRINTER_STATUS_NO_TONER != 0 {
		state.State = cdd.DeviceStateStopped
		vs := cdd.VendorStateItem{
			State:                cdd.VendorStateError,
			DescriptionLocalized: cdd.NewLocalizedString("无碳粉"),
		}
		state.VendorState.Item = append(state.VendorState.Item, vs)
	}
	if wsStatus&PRINTER_STATUS_PAGE_PUNT != 0 {
		state.State = cdd.DeviceStateStopped
		vs := cdd.VendorStateItem{
			State:                cdd.VendorStateError,
			DescriptionLocalized: cdd.NewLocalizedString("无法打印当前页"),
		}
		state.VendorState.Item = append(state.VendorState.Item, vs)
	}
	if wsStatus&PRINTER_STATUS_USER_INTERVENTION != 0 {
		state.State = cdd.DeviceStateStopped
		vs := cdd.VendorStateItem{
			State:                cdd.VendorStateError,
			DescriptionLocalized: cdd.NewLocalizedString("需要用户干预"),
		}
		state.VendorState.Item = append(state.VendorState.Item, vs)
	}
	if wsStatus&PRINTER_STATUS_OUT_OF_MEMORY != 0 {
		state.State = cdd.DeviceStateStopped
		vs := cdd.VendorStateItem{
			State:                cdd.VendorStateError,
			DescriptionLocalized: cdd.NewLocalizedString("内存不足"),
		}
		state.VendorState.Item = append(state.VendorState.Item, vs)
	}
	if wsStatus&PRINTER_STATUS_DOOR_OPEN != 0 {
		state.State = cdd.DeviceStateStopped
		vs := cdd.VendorStateItem{
			State:                cdd.VendorStateError,
			DescriptionLocalized: cdd.NewLocalizedString("舱门打开"),
		}
		state.VendorState.Item = append(state.VendorState.Item, vs)
	}
	if wsStatus&PRINTER_STATUS_SERVER_UNKNOWN != 0 {
		vs := cdd.VendorStateItem{
			State:                cdd.VendorStateError,
			DescriptionLocalized: cdd.NewLocalizedString("打印机状态未知"),
		}
		state.VendorState.Item = append(state.VendorState.Item, vs)
	}
	if wsStatus&PRINTER_STATUS_POWER_SAVE != 0 {
		vs := cdd.VendorStateItem{
			State:                cdd.VendorStateInfo,
			DescriptionLocalized: cdd.NewLocalizedString("节能模式"),
		}
		state.VendorState.Item = append(state.VendorState.Item, vs)
	}

	if len(state.VendorState.Item) == 0 {
		state.VendorState = nil
	}

	return &state
}

// getManModel 从驱动名称中提取厂商和型号。
// 参数:
//   - driverName: Windows 打印机驱动名称
//
// 返回值:
//   - man: 厂商名称
//   - model: 型号名称
func getManModel(driverName string) (man string, model string) {
	man = "未知"
	model = "打印机"

	parts := strings.SplitN(driverName, " ", 2)
	if len(parts) > 0 && len(parts[0]) > 0 {
		man = parts[0]
	}
	if len(parts) > 1 && len(parts[1]) > 0 {
		model = parts[1]
	}

	return
}

// GetPrinters 获取本机所有 Windows 打印机。
// 返回值:
//   - []lib.Printer: 打印机列表
//   - error: 获取失败时的错误
func (ws *WinSpool) GetPrinters() ([]lib.Printer, error) {
	pi2s, err := EnumPrinters2()
	if err != nil {
		return nil, err
	}

	printers := make([]lib.Printer, 0, len(pi2s))
	for _, pi2 := range pi2s {
		printerName := pi2.GetPrinterName()

		// 获取到 printerName 后检查白名单/黑名单，避免对排除的打印机做不必要的处理
		if _, exists := ws.printerBlacklist[printerName]; exists {
			log.Debugf("忽略黑名单打印机 %s", printerName)
			continue
		}
		if len(ws.printerWhitelist) != 0 {
			if _, exists := ws.printerWhitelist[printerName]; !exists {
				log.Debugf("忽略非白名单打印机 %s", printerName)
				continue
			}
		}
		portName := pi2.GetPortName()
		devMode := pi2.GetDevMode()

		manufacturer, model := getManModel(pi2.GetDriverName())
		printer := lib.Printer{
			Name:               printerName,
			DefaultDisplayName: ws.displayNamePrefix + printerName,
			UUID:               printerName, // TODO: 添加来自主机的唯一标识
			Manufacturer:       manufacturer,
			Model:              model,
			State:              convertPrinterState(pi2.GetStatus(), pi2.GetAttributes()),
			Description:        &cdd.PrinterDescriptionSection{},
			Tags: map[string]string{
				"printer-location": pi2.GetLocation(),
			},
		}

		// 根据默认值声明彩色能力，因为此 devMode 对象来源于 EnumPrinters，默认值是可靠的彩色指示
		if def, ok := devMode.GetColor(); ok {
			if def == DMCOLOR_COLOR {
				printer.Description.Color = &cdd.Color{
					Option: []cdd.ColorOption{
						cdd.ColorOption{
							VendorID:                   strconv.FormatInt(int64(DMCOLOR_COLOR), 10),
							Type:                       cdd.ColorTypeStandardColor,
							IsDefault:                  true,
							CustomDisplayNameLocalized: cdd.NewLocalizedString("彩色"),
						},
						cdd.ColorOption{
							VendorID:                   strconv.FormatInt(int64(DMCOLOR_MONOCHROME), 10),
							Type:                       cdd.ColorTypeStandardMonochrome,
							IsDefault:                  false,
							CustomDisplayNameLocalized: cdd.NewLocalizedString("黑白"),
						},
					},
				}
			} else if def == DMCOLOR_MONOCHROME {
				printer.Description.Color = &cdd.Color{
					Option: []cdd.ColorOption{
						cdd.ColorOption{
							VendorID:                   strconv.FormatInt(int64(DMCOLOR_MONOCHROME), 10),
							Type:                       cdd.ColorTypeStandardMonochrome,
							IsDefault:                  true,
							CustomDisplayNameLocalized: cdd.NewLocalizedString("黑白"),
						},
					},
				}
			}
		}

		if def, ok := devMode.GetDuplex(); ok {
			duplex, err := DeviceCapabilitiesInt32(printerName, portName, DC_DUPLEX)
			if err != nil {
				return nil, err
			}
			if duplex == 1 {
				printer.Description.Duplex = &cdd.Duplex{
					Option: []cdd.DuplexOption{
						cdd.DuplexOption{
							Type:      cdd.DuplexNoDuplex,
							IsDefault: def == DMDUP_SIMPLEX,
						},
						cdd.DuplexOption{
							Type:      cdd.DuplexLongEdge,
							IsDefault: def == DMDUP_VERTICAL,
						},
						cdd.DuplexOption{
							Type:      cdd.DuplexShortEdge,
							IsDefault: def == DMDUP_HORIZONTAL,
						},
					},
				}
			}
		}

		if def, ok := devMode.GetOrientation(); ok {
			orientation, err := DeviceCapabilitiesInt32(printerName, portName, DC_ORIENTATION)
			if err != nil {
				return nil, err
			}
			if orientation == 90 || orientation == 270 {
				printer.Description.PageOrientation = &cdd.PageOrientation{
					Option: []cdd.PageOrientationOption{
						cdd.PageOrientationOption{
							Type:      cdd.PageOrientationPortrait,
							IsDefault: def == DMORIENT_PORTRAIT,
						},
						cdd.PageOrientationOption{
							Type:      cdd.PageOrientationLandscape,
							IsDefault: def == DMORIENT_LANDSCAPE,
						},
					},
				}
			}
		}

		if def, ok := devMode.GetCopies(); ok {
			copies, err := DeviceCapabilitiesInt32(printerName, portName, DC_COPIES)
			if err != nil {
				return nil, err
			}
			if copies > 1 {
				printer.Description.Copies = &cdd.Copies{
					Default: int32(def),
					Max:     copies,
				}
			}
		}

		printer.Description.MediaSize, err = convertMediaSize(printerName, portName, devMode)
		if err != nil {
			return nil, err
		}

		if def, ok := devMode.GetCollate(); ok {
			collate, err := DeviceCapabilitiesInt32(printerName, portName, DC_COLLATE)
			if err != nil {
				return nil, err
			}
			if collate == 1 {
				printer.Description.Collate = &cdd.Collate{
					Default: def == DMCOLLATE_TRUE,
				}
			}
		}

		printers = append(printers, printer)
	}

	printers = addStaticDescriptionToPrinters(printers)
	printers = ws.addSystemTagsToPrinters(printers)

	return printers, nil
}

// addStaticDescriptionToPrinters 为所有打印机添加通用静态描述信息。
// 参数:
//   - printers: 打印机列表
//
// 返回值:
//   - 添加描述后的打印机列表
func addStaticDescriptionToPrinters(printers []lib.Printer) []lib.Printer {
	for i := range printers {
		printers[i].ClientVersion = lib.ShortName
		printers[i].Description.Absorb(&winspoolPDS)
	}
	return printers
}

// addSystemTagsToPrinters 为所有打印机添加系统标签。
// 参数:
//   - printers: 打印机列表
//
// 返回值:
//   - 添加标签后的打印机列表
func (ws *WinSpool) addSystemTagsToPrinters(printers []lib.Printer) []lib.Printer {
	for i := range printers {
		for k, v := range ws.systemTags {
			printers[i].Tags[k] = v
		}
	}
	return printers
}

// convertMediaSize 将 Windows 纸张能力转换为 CDD MediaSize 描述。
// 参数:
//   - printerName: 打印机名称
//   - portName: 端口名称
//   - devMode: DevMode 结构体指针
//
// 返回值:
//   - *cdd.MediaSize: 转换后的纸张尺寸描述
//   - error: 转换失败时的错误
func convertMediaSize(printerName, portName string, devMode *DevMode) (*cdd.MediaSize, error) {
	defSize, defSizeOK := devMode.GetPaperSize()
	defLength, defLengthOK := devMode.GetPaperLength()
	defWidth, defWidthOK := devMode.GetPaperWidth()

	names, err := DeviceCapabilitiesStrings(printerName, portName, DC_PAPERNAMES, 64*2)
	if err != nil {
		return nil, err
	}
	papers, err := DeviceCapabilitiesUint16Array(printerName, portName, DC_PAPERS)
	if err != nil {
		return nil, err
	}
	sizes, err := DeviceCapabilitiesInt32Pairs(printerName, portName, DC_PAPERSIZE)
	if err != nil {
		return nil, err
	}
	if len(names) != len(papers) || len(names) != len(sizes)/2 {
		return nil, nil
	}

	ms := cdd.MediaSize{
		Option: make([]cdd.MediaSizeOption, 0, len(names)),
	}

	var foundDef bool
	for i := range names {
		if names[i] == "" {
			continue
		}
		// 从十分之一毫米转换为微米
		width, length := sizes[2*i]*100, sizes[2*i+1]*100

		var def bool
		if !foundDef {
			if defSizeOK {
				if uint16(defSize) == papers[i] {
					def = true
					foundDef = true
				}
			} else if defLengthOK && int32(defLength) == length && defWidthOK && int32(defWidth) == width {
				def = true
				foundDef = true
			}
		}

		o := cdd.MediaSizeOption{
			Name:                       cdd.MediaSizeCustom,
			WidthMicrons:               width,
			HeightMicrons:              length,
			IsDefault:                  def,
			VendorID:                   strconv.FormatUint(uint64(papers[i]), 10),
			CustomDisplayNameLocalized: cdd.NewLocalizedString(names[i]),
		}
		ms.Option = append(ms.Option, o)
	}

	if !foundDef && len(ms.Option) > 0 {
		ms.Option[0].IsDefault = true
	}

	return &ms, nil
}

// convertJobState 将 Windows 作业状态标志转换为 CDD 作业状态。
// 参数:
//   - wsStatus: Windows JOB_STATUS_* 标志组合
//
// 返回值:
//   - *cdd.JobState: 转换后的作业状态
func convertJobState(wsStatus uint32) *cdd.JobState {
	var state cdd.JobState

	if wsStatus&(JOB_STATUS_SPOOLING|JOB_STATUS_PRINTING) != 0 {
		state.Type = cdd.JobStateInProgress

	} else if wsStatus&(JOB_STATUS_PRINTED|JOB_STATUS_COMPLETE) != 0 {
		state.Type = cdd.JobStateDone

	} else if wsStatus&JOB_STATUS_PAUSED != 0 || wsStatus == 0 {
		state.Type = cdd.JobStateDone

	} else if wsStatus&JOB_STATUS_ERROR != 0 {
		state.Type = cdd.JobStateAborted
		state.DeviceActionCause = &cdd.DeviceActionCause{cdd.DeviceActionCausePrintFailure}

	} else if wsStatus&(JOB_STATUS_DELETING|JOB_STATUS_DELETED) != 0 {
		state.Type = cdd.JobStateAborted
		state.UserActionCause = &cdd.UserActionCause{cdd.UserActionCauseCanceled}

	} else if wsStatus&(JOB_STATUS_OFFLINE|JOB_STATUS_PAPEROUT|JOB_STATUS_BLOCKED_DEVQ|JOB_STATUS_USER_INTERVENTION) != 0 {
		state.Type = cdd.JobStateStopped
		state.DeviceStateCause = &cdd.DeviceStateCause{cdd.DeviceStateCauseOther}

	} else {
		// 未知状态，将作业移出队列
		state.Type = cdd.JobStateAborted
		state.DeviceActionCause = &cdd.DeviceActionCause{cdd.DeviceActionCauseOther}
	}

	return &state
}

// GetJobState 获取指定作业的当前状态。
// 参数:
//   - printerName: 打印机名称
//   - jobID: 作业 ID
//
// 返回值:
//   - *cdd.PrintJobStateDiff: 作业状态差异
//   - error: 获取失败时的错误
func (ws *WinSpool) GetJobState(printerName string, jobID uint32) (*cdd.PrintJobStateDiff, error) {
	hPrinter, err := OpenPrinter(printerName)
	if err != nil {
		return nil, err
	}

	ji1, err := hPrinter.GetJob(int32(jobID))
	if err != nil {
		if err == ERROR_INVALID_PARAMETER {
			// 作业不存在，视为已中止
			jobState := cdd.PrintJobStateDiff{
				State: &cdd.JobState{
					Type:              cdd.JobStateAborted,
					DeviceActionCause: &cdd.DeviceActionCause{cdd.DeviceActionCauseOther},
				},
			}
			return &jobState, nil
		}
		return nil, err
	}

	jobState := cdd.PrintJobStateDiff{
		State: convertJobState(ji1.GetStatus()),
	}
	return &jobState, nil
}

// jobContext 表示一个打印作业的上下文，持有渲染所需的所有资源和句柄。
type jobContext struct {
	jobID       int32
	contentType string
	// pDoc 仅在 PDF 输入时加载；图片/文本/EMF 作业通过 cairo surface/context 渲染，不使用 poppler
	pDoc     PopplerDocument
	hPrinter HANDLE
	devMode  *DevMode
	hDC      HDC
	cSurface CairoSurface
	cContext CairoContext
}

// newJobContext 创建打印作业上下文，初始化打印机句柄、DevMode、DC、Cairo 表面和上下文。
// 参数:
//   - printerName: 打印机名称
//   - fileName: 输入文件名
//   - title: 作业标题
//   - user: 提交用户
//   - contentType: 内容类型
//
// 返回值:
//   - *jobContext: 创建的作业上下文
//   - error: 创建失败时的错误
func newJobContext(printerName, fileName, title, user, contentType string) (*jobContext, error) {
	var pDoc PopplerDocument
	// 仅 PDF 作业需要 poppler 文档；图片/文本/EMF 直接渲染
	if contentType == contentTypePDF {
		var err error
		pDoc, err = PopplerDocumentNewFromFile(fileName)
		if err != nil {
			return nil, err
		}
	}
	hPrinter, err := OpenPrinter(printerName)
	if err != nil {
		if pDoc != 0 {
			pDoc.Unref()
		}
		return nil, err
	}
	devMode, err := hPrinter.DocumentPropertiesGet(printerName)
	if err != nil {
		hPrinter.ClosePrinter()
		if pDoc != 0 {
			pDoc.Unref()
		}
		return nil, err
	}
	err = hPrinter.DocumentPropertiesSet(printerName, devMode)
	if err != nil {
		hPrinter.ClosePrinter()
		if pDoc != 0 {
			pDoc.Unref()
		}
		return nil, err
	}
	hDC, err := CreateDC(printerName, devMode)
	if err != nil {
		hPrinter.ClosePrinter()
		if pDoc != 0 {
			pDoc.Unref()
		}
		return nil, err
	}
	jobID, err := hDC.StartDoc(title)
	if err != nil {
		hDC.DeleteDC()
		hPrinter.ClosePrinter()
		if pDoc != 0 {
			pDoc.Unref()
		}
		return nil, err
	}
	hPrinter.SetJobUserName(jobID, user)
	cSurface, err := CairoWin32PrintingSurfaceCreate(hDC)
	if err != nil {
		hDC.EndDoc()
		hDC.DeleteDC()
		hPrinter.ClosePrinter()
		if pDoc != 0 {
			pDoc.Unref()
		}
		return nil, err
	}
	cContext, err := CairoCreateContext(cSurface)
	if err != nil {
		cSurface.Destroy()
		hDC.EndDoc()
		hDC.DeleteDC()
		hPrinter.ClosePrinter()
		if pDoc != 0 {
			pDoc.Unref()
		}
		return nil, err
	}
	c := jobContext{jobID, contentType, pDoc, hPrinter, devMode, hDC, cSurface, cContext}
	return &c, nil
}

// free 释放作业上下文持有的所有资源，按逆序销毁 Cairo 上下文、表面、DC、打印机句柄和 Poppler 文档。
// 返回值:
//   - error: 释放过程中遇到的第一个错误
func (c *jobContext) free() error {
	var err error
	err = c.cContext.Destroy()
	if err != nil {
		return err
	}
	err = c.cSurface.Destroy()
	if err != nil {
		return err
	}
	err = c.hDC.EndDoc()
	if err != nil {
		return err
	}
	err = c.hDC.DeleteDC()
	if err != nil {
		return err
	}
	err = c.hPrinter.ClosePrinter()
	if err != nil {
		return err
	}
	if c.pDoc != 0 {
		c.pDoc.Unref()
	}
	return nil
}

// getScaleAndOffset 计算文档内容到纸张的缩放比例和偏移量，使内容居中。
// 参数:
//   - wDocPoints: 文档宽度（点）
//   - hDocPoints: 文档高度（点）
//   - wPaperPixels: 纸张宽度（像素）
//   - hPaperPixels: 纸张高度（像素）
//   - xMarginPixels: X 方向硬件边距（像素）
//   - yMarginPixels: Y 方向硬件边距（像素）
//   - wPrintablePixels: 可打印区域宽度（像素）
//   - hPrintablePixels: 可打印区域高度（像素）
//   - xDPI: X 方向 DPI
//   - yDPI: Y 方向 DPI
//   - fitToPage: 是否缩放以适应页面
//
// 返回值:
//   - scale: 缩放比例
//   - xOffsetPoints: X 方向偏移（点）
//   - yOffsetPoints: Y 方向偏移（点）
func getScaleAndOffset(wDocPoints, hDocPoints float64, wPaperPixels, hPaperPixels, xMarginPixels, yMarginPixels, wPrintablePixels, hPrintablePixels, xDPI, yDPI int32, fitToPage bool) (scale, xOffsetPoints, yOffsetPoints float64) {

	wPaperPoints, hPaperPoints := float64(wPaperPixels*72)/float64(xDPI), float64(hPaperPixels*72)/float64(yDPI)

	var wPrintablePoints, hPrintablePoints float64
	if fitToPage {
		wPrintablePoints, hPrintablePoints = float64(wPrintablePixels*72)/float64(xDPI), float64(hPrintablePixels*72)/float64(yDPI)
	} else {
		// 不适应页面时，可打印区域等于整张纸
		wPrintablePoints, hPrintablePoints = wPaperPoints, hPaperPoints
	}

	// 取较小缩放比以保持纵横比
	xScale, yScale := wPrintablePoints/wDocPoints, hPrintablePoints/hDocPoints
	if xScale < yScale {
		scale = xScale
	} else {
		scale = yScale
	}

	// 居中偏移
	xOffsetPoints = (wPaperPoints - wDocPoints*scale) / 2
	yOffsetPoints = (hPaperPoints - hDocPoints*scale) / 2

	return
}

// pageMetrics 保存当前页面的设备度量信息，包括像素和点（1/72 英寸）单位，
// 在页面设置时采集。
type pageMetrics struct {
	xDPI, yDPI       int32
	xMarginPixels    int32
	yMarginPixels    int32
	wPaperPixels     int32
	hPaperPixels     int32
	wPrintablePixels int32
	hPrintablePixels int32
	wPaperPoints     float64
	hPaperPoints     float64
}

// pageSetup 为渲染一页准备 DC 和 Cairo 上下文。重写 DevMode，将 DC 切换到基于点的世界变换
// （含硬件边距偏移），开始页面并保存 Cairo 状态。调用者必须在渲染后调用 pageTeardown。
// 参数:
//   - printerName: 打印机名称
//
// 返回值:
//   - *pageMetrics: 页面度量信息
//   - error: 设置失败时的错误
func (c *jobContext) pageSetup(printerName string) (*pageMetrics, error) {
	if err := c.hPrinter.DocumentPropertiesSet(printerName, c.devMode); err != nil {
		return nil, err
	}
	if err := c.hDC.ResetDC(c.devMode); err != nil {
		return nil, err
	}

	// 设置设备为零偏移、点比例
	xDPI := c.hDC.GetDeviceCaps(LOGPIXELSX)
	yDPI := c.hDC.GetDeviceCaps(LOGPIXELSY)
	xMarginPixels := c.hDC.GetDeviceCaps(PHYSICALOFFSETX)
	yMarginPixels := c.hDC.GetDeviceCaps(PHYSICALOFFSETY)
	xform := NewXFORM(float32(xDPI)/72, float32(yDPI)/72, float32(-xMarginPixels), float32(-yMarginPixels))
	if err := c.hDC.SetGraphicsMode(GM_ADVANCED); err != nil {
		return nil, err
	}
	if err := c.hDC.SetWorldTransform(xform); err != nil {
		return nil, err
	}

	if err := c.hDC.StartPage(); err != nil {
		return nil, err
	}
	if err := c.cContext.Save(); err != nil {
		return nil, err
	}

	m := &pageMetrics{
		xDPI:             xDPI,
		yDPI:             yDPI,
		xMarginPixels:    xMarginPixels,
		yMarginPixels:    yMarginPixels,
		wPaperPixels:     c.hDC.GetDeviceCaps(PHYSICALWIDTH),
		hPaperPixels:     c.hDC.GetDeviceCaps(PHYSICALHEIGHT),
		wPrintablePixels: c.hDC.GetDeviceCaps(HORZRES),
		hPrintablePixels: c.hDC.GetDeviceCaps(VERTRES),
	}
	m.wPaperPoints = float64(m.wPaperPixels*72) / float64(xDPI)
	m.hPaperPoints = float64(m.hPaperPixels*72) / float64(yDPI)
	return m, nil
}

// pageTeardown 在渲染完成后结束当前页面，平衡 pageSetup 中的 Cairo Save 并弹出页面。
// 返回值:
//   - error: 操作失败时的错误
func (c *jobContext) pageTeardown() error {
	if err := c.cContext.Restore(); err != nil {
		return err
	}
	if err := c.cSurface.ShowPage(); err != nil {
		return err
	}
	if err := c.hDC.EndPage(); err != nil {
		return err
	}
	return nil
}

// renderPage 在页面设置/拆卸之间运行渲染回调，回调在 pageSetup 建立的点坐标系中绘制页面内容。
// 即使渲染失败，拆卸也总是在设置之后运行，以确保 Cairo Save/Restore 保持平衡且页面被弹出。
// 参数:
//   - printerName: 打印机名称
//   - render: 渲染回调函数
//
// 返回值:
//   - error: 渲染或拆卸过程中的错误
func (c *jobContext) renderPage(printerName string, render func(m *pageMetrics) error) error {
	m, err := c.pageSetup(printerName)
	if err != nil {
		return err
	}
	renderErr := render(m)
	teardownErr := c.pageTeardown()
	if renderErr != nil {
		return renderErr
	}
	return teardownErr
}

// printPage 渲染 PDF 的单页到打印上下文。
// 参数:
//   - printerName: 打印机名称
//   - i: 页面索引
//   - c: 作业上下文
//   - fitToPage: 是否缩放以适应页面
//
// 返回值:
//   - error: 渲染失败时的错误
func printPage(printerName string, i int, c *jobContext, fitToPage bool) error {
	pPage := c.pDoc.GetPage(i)
	defer pPage.Unref()

	return c.renderPage(printerName, func(m *pageMetrics) error {
		wDocPoints, hDocPoints, err := pPage.GetSize()
		if err != nil {
			return err
		}

		scale, xOffsetPoints, yOffsetPoints := getScaleAndOffset(wDocPoints, hDocPoints, m.wPaperPixels, m.hPaperPixels, m.xMarginPixels, m.yMarginPixels, m.wPrintablePixels, m.hPrintablePixels, m.xDPI, m.yDPI, fitToPage)

		if err := c.cContext.IdentityMatrix(); err != nil {
			return err
		}
		if err := c.cContext.Translate(xOffsetPoints, yOffsetPoints); err != nil {
			return err
		}
		if err := c.cContext.Scale(scale, scale); err != nil {
			return err
		}

		pPage.RenderForPrinting(c.cContext)
		return nil
	})
}

// printImagePage 解码单张图片并渲染为一页，使用与 PDF 相同的几何逻辑缩放以适应页面。
// 参数:
//   - printerName: 打印机名称
//   - fileName: 图片文件名
//   - contentType: 内容类型
//   - c: 作业上下文
//   - fitToPage: 是否缩放以适应页面
//
// 返回值:
//   - error: 渲染失败时的错误
func printImagePage(printerName, fileName, contentType string, c *jobContext, fitToPage bool) error {
	img, err := decodeImage(contentType, fileName)
	if err != nil {
		return err
	}
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	pixels := imageToARGB32Premultiplied(img)
	stride := w * 4

	return c.renderPage(printerName, func(m *pageMetrics) error {
		// cairo_image_surface_create_for_data 不复制缓冲区；pixels 在此表面的生命周期内必须保持有效
		imgSurface, err := CairoImageSurfaceCreateForData(unsafe.Pointer(&pixels[0]), CAIRO_FORMAT_ARGB32, w, h, stride)
		if err != nil {
			return err
		}
		defer imgSurface.Destroy()

		scale, xOffsetPoints, yOffsetPoints := getScaleAndOffset(float64(w), float64(h), m.wPaperPixels, m.hPaperPixels, m.xMarginPixels, m.yMarginPixels, m.wPrintablePixels, m.hPrintablePixels, m.xDPI, m.yDPI, fitToPage)

		if err := c.cContext.IdentityMatrix(); err != nil {
			return err
		}
		if err := c.cContext.Translate(xOffsetPoints, yOffsetPoints); err != nil {
			return err
		}
		if err := c.cContext.Scale(scale, scale); err != nil {
			return err
		}
		if err := CairoSetSourceSurface(c.cContext, imgSurface, 0, 0); err != nil {
			return err
		}
		return CairoPaint(c.cContext)
	})
}

// decodeImage 使用 Go 标准库解码图片文件，根据 contentType 选择解码器。
// 参数:
//   - contentType: 内容类型
//   - fileName: 图片文件名
//
// 返回值:
//   - image.Image: 解码后的图片
//   - error: 解码失败时的错误
func decodeImage(contentType, fileName string) (image.Image, error) {
	f, err := os.Open(fileName)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	switch contentType {
	case contentTypeJPEG:
		return jpeg.Decode(f)
	case contentTypePNG:
		return png.Decode(f)
	case contentTypeGIF:
		return gif.Decode(f)
	default:
		// 回退到格式自动检测（解码器在 import 时注册）
		img, _, err := image.Decode(f)
		return img, err
	}
}

// imageToARGB32Premultiplied 将图片转换为预乘 ARGB32 像素缓冲区，
// 使用 Cairo 的原生字节序（小端主机上为 B, G, R, A）。
// 参数:
//   - img: 输入图片
//
// 返回值:
//   - []byte: 预乘 ARGB32 像素数据
func imageToARGB32Premultiplied(img image.Image) []byte {
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	stride := w * 4
	pixels := make([]byte, h*stride)

	switch src := img.(type) {
	case *image.NRGBA:
		// 非预乘 Alpha：将每个通道预乘到 ARGB32
		for y := 0; y < h; y++ {
			srcOff := (y+bounds.Min.Y-src.Rect.Min.Y)*src.Stride + (bounds.Min.X-src.Rect.Min.X)*4
			dstOff := y * stride
			for x := 0; x < w; x++ {
				r, g, b, a := src.Pix[srcOff], src.Pix[srcOff+1], src.Pix[srcOff+2], src.Pix[srcOff+3]
				pixels[dstOff+0] = b * a / 255
				pixels[dstOff+1] = g * a / 255
				pixels[dstOff+2] = r * a / 255
				pixels[dstOff+3] = a
				srcOff += 4
				dstOff += 4
			}
		}
	case *image.RGBA:
		// 已预乘：将 RGBA 源字节重排为 BGRA
		for y := 0; y < h; y++ {
			srcOff := (y+bounds.Min.Y-src.Rect.Min.Y)*src.Stride + (bounds.Min.X-src.Rect.Min.X)*4
			dstOff := y * stride
			for x := 0; x < w; x++ {
				pixels[dstOff+0] = src.Pix[srcOff+2] // B
				pixels[dstOff+1] = src.Pix[srcOff+1] // G
				pixels[dstOff+2] = src.Pix[srcOff+0] // R
				pixels[dstOff+3] = src.Pix[srcOff+3] // A
				srcOff += 4
				dstOff += 4
			}
		}
	case *image.YCbCr:
		// JPEG：不透明（alpha = 255），预乘为空操作
		for y := 0; y < h; y++ {
			dstOff := y * stride
			for x := 0; x < w; x++ {
				// YCbCrAt 处理色度子采样；将 YCbCr 转换为 RGB
				cc := src.YCbCrAt(bounds.Min.X+x, bounds.Min.Y+y)
				r, g, b := color.YCbCrToRGB(cc.Y, cc.Cb, cc.Cr)
				pixels[dstOff+0] = b
				pixels[dstOff+1] = g
				pixels[dstOff+2] = r
				pixels[dstOff+3] = 255
				dstOff += 4
			}
		}
	default:
		// 回退：将每个像素转换为 NRGBA 后预乘
		for y := 0; y < h; y++ {
			dstOff := y * stride
			for x := 0; x < w; x++ {
				cc := color.NRGBAModel.Convert(img.At(bounds.Min.X+x, bounds.Min.Y+y)).(color.NRGBA)
				pixels[dstOff+0] = cc.B * cc.A / 255
				pixels[dstOff+1] = cc.G * cc.A / 255
				pixels[dstOff+2] = cc.R * cc.A / 255
				pixels[dstOff+3] = cc.A
				dstOff += 4
			}
		}
	}
	return pixels
}

// printTextPage 渲染 UTF-8 文本文件，使用 Cairo 字体度量按行分页。
// 行高在第一页测量后复用于后续分页，确保分页一致性。
// 参数:
//   - printerName: 打印机名称
//   - fileName: 文本文件名
//   - c: 作业上下文
//
// 返回值:
//   - error: 渲染失败时的错误
func printTextPage(printerName, fileName string, c *jobContext) error {
	lines, err := readTextLines(fileName)
	if err != nil {
		return err
	}
	if len(lines) == 0 {
		return nil
	}

	const (
		fontSize     = 12.0
		leftMarginPt = 36.0 // 0.5 英寸
		topMarginPt  = 36.0 // 0.5 英寸
	)

	// lineHeight 和 pageHeight 在第一页测量后复用，确保分页跨页一致
	lineHeight := 0.0
	pageHeightPt := 0.0
	ascent := 0.0
	measured := false

	idx := 0
	for idx < len(lines) {
		startIdx := idx
		err := c.renderPage(printerName, func(m *pageMetrics) error {
			if err := c.cContext.IdentityMatrix(); err != nil {
				return err
			}
			if err := CairoSelectFontFace(c.cContext, "Arial", 0, 0); err != nil {
				return err
			}
			if err := CairoSetFontSize(c.cContext, fontSize); err != nil {
				return err
			}
			a, _, height, ferr := CairoFontExtents(c.cContext)
			if ferr != nil {
				return ferr
			}
			if !measured {
				lineHeight = height
				pageHeightPt = m.hPaperPoints
				ascent = a
				measured = true
			}

			// 在顶部边距以下的可打印垂直范围内能容纳的行数
			usableHeight := pageHeightPt - topMarginPt
			if usableHeight <= 0 {
				usableHeight = m.hPaperPoints - topMarginPt
			}
			linesPerPage := int(usableHeight / lineHeight)
			if linesPerPage < 1 {
				linesPerPage = 1
			}

			endIdx := startIdx + linesPerPage
			if endIdx > len(lines) {
				endIdx = len(lines)
			}
			for li, line := range lines[startIdx:endIdx] {
				// 基线 = 顶部边距 + 上升量 + li 个行高
				y := topMarginPt + ascent + float64(li)*lineHeight
				if err := CairoMoveTo(c.cContext, leftMarginPt, y); err != nil {
					return err
				}
				if err := CairoShowText(c.cContext, line); err != nil {
					return err
				}
			}
			idx = endIdx
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// readTextLines 将 UTF-8 文本文件读取为行切片（不含尾部换行符），容忍长行。
// 参数:
//   - fileName: 文本文件名
//
// 返回值:
//   - []string: 文本行切片
//   - error: 读取失败时的错误
func readTextLines(fileName string) ([]string, error) {
	f, err := os.Open(fileName)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var lines []string
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if lines == nil {
		lines = []string{}
	}
	return lines, nil
}

// printEMFPage 加载增强图元文件并播放到一页上，缩放以填充物理页面（点单位）。
// 参数:
//   - printerName: 打印机名称
//   - fileName: EMF 文件名
//   - c: 作业上下文
//
// 返回值:
//   - error: 渲染失败时的错误
func printEMFPage(printerName, fileName string, c *jobContext) error {
	hemf, err := GetEnhMetaFile(fileName)
	if err != nil {
		return err
	}
	defer hemf.DeleteEnhMetaFile()

	return c.renderPage(printerName, func(m *pageMetrics) error {
		// PlayEnhMetaFile 将图元文件缩放以适应矩形，矩形使用 DC 当前的逻辑（点）坐标系
		rect := RECT{
			Left:   0,
			Top:    0,
			Right:  int32(m.wPaperPoints),
			Bottom: int32(m.hPaperPoints),
		}
		return c.hDC.PlayEnhMetaFile(hemf, &rect)
	})
}

// printRAWPS 将 PostScript 文件作为 RAW 数据原样发送到打印机。
// 完全绕过 jobContext/Cairo/GDI：由打印机的 PS 解释器渲染作业，不应用票据选项。
// 参数:
//   - printerName: 打印机名称
//   - fileName: PS 文件名
//   - title: 作业标题
//   - user: 提交用户
//
// 返回值:
//   - uint32: 作业 ID
//   - error: 发送失败时的错误
func printRAWPS(printerName, fileName, title, user string) (uint32, error) {
	data, err := os.ReadFile(fileName)
	if err != nil {
		return 0, err
	}

	hPrinter, err := OpenPrinter(printerName)
	if err != nil {
		return 0, err
	}
	defer hPrinter.ClosePrinter()

	pDocName, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return 0, err
	}
	pDatatype, err := syscall.UTF16PtrFromString("RAW")
	if err != nil {
		return 0, err
	}
	docInfo := DocInfo1{
		pDocName:  pDocName,
		pDatatype: pDatatype,
	}

	jobID, err := hPrinter.StartDocPrinter(1, &docInfo)
	if err != nil {
		return 0, err
	}

	// 尽力而为：在后台打印作业上记录提交用户
	if err := hPrinter.SetJobUserName(int32(jobID), user); err != nil {
		log.Debugf("winspool: 设置 RAW PS 作业 %d 的用户失败: %v", jobID, err)
	}

	if len(data) > 0 {
		if _, err := hPrinter.WritePrinter(data); err != nil {
			hPrinter.EndDocPrinter()
			return 0, err
		}
	}

	if err := hPrinter.EndDocPrinter(); err != nil {
		return 0, err
	}

	return jobID, nil
}

// CDD 颜色类型到 DevMode 颜色值的映射
var (
	colorValueByType = map[cdd.ColorType]int16{
		cdd.ColorTypeStandardColor:      DMCOLOR_COLOR,
		cdd.ColorTypeStandardMonochrome: DMCOLOR_MONOCHROME,
		// 其余类型忽略，因为未声明支持
	}

	// CDD 双面类型到 DevMode 双面值的映射
	duplexValueByType = map[cdd.DuplexType]int16{
		cdd.DuplexNoDuplex:  DMDUP_SIMPLEX,
		cdd.DuplexLongEdge:  DMDUP_VERTICAL,
		cdd.DuplexShortEdge: DMDUP_HORIZONTAL,
	}

	// CDD 页面方向类型到 DevMode 方向值的映射
	pageOrientationByType = map[cdd.PageOrientationType]int16{
		cdd.PageOrientationPortrait:  DMORIENT_PORTRAIT,
		cdd.PageOrientationLandscape: DMORIENT_LANDSCAPE,
		// 忽略 cdd.PageOrientationAuto，以解释"自动"选项
	}
)

// Print 向指定打印机发送新的打印作业，返回作业 ID。
// 参数:
//   - printer: 打印机对象
//   - fileName: 输入文件名
//   - title: 作业标题
//   - user: 提交用户
//   - jobID: 作业 ID（用于标题前缀）
//   - contentType: 内容类型
//   - ticket: 作业票据（打印选项）
//
// 返回值:
//   - uint32: 作业 ID
//   - error: 打印失败时的错误
func (ws *WinSpool) Print(printer *lib.Printer, fileName, title, user, jobID, contentType string, ticket *cdd.JobTicket) (uint32, error) {
	printer.NativeJobSemaphore.Acquire()
	defer printer.NativeJobSemaphore.Release()

	if ws.prefixJobIDToJobTitle {
		title = fmt.Sprintf("作业:%s %s", jobID, title)
	}

	if printer == nil {
		return 0, errors.New("Print() 调用时 printer 为 nil")
	}
	if ticket == nil {
		return 0, errors.New("Print() 调用时 ticket 为 nil")
	}

	// PostScript 以 RAW 方式后台处理；绕过 jobContext/Cairo/GDI 渲染，不应用票据选项
	// （由打印机直接解释 PS）
	if contentType == contentTypePostScript {
		return printRAWPS(printer.Name, fileName, title, user)
	}

	// 空内容类型默认为 PDF；不支持的类型被拒绝
	effContentType := contentType
	if effContentType == "" {
		effContentType = contentTypePDF
	}
	if !isSupportedRenderContentType(effContentType) {
		return 0, fmt.Errorf("不支持的内容类型: %q", contentType)
	}

	jobContext, err := newJobContext(printer.Name, fileName, title, user, effContentType)
	if err != nil {
		return 0, err
	}
	defer jobContext.free()

	// 应用颜色选项到 DevMode
	if ticket.Print.Color != nil && printer.Description.Color != nil {
		if color, ok := colorValueByType[ticket.Print.Color.Type]; ok {
			jobContext.devMode.SetColor(color)
		} else if ticket.Print.Color.VendorID != "" {
			v, err := strconv.ParseInt(ticket.Print.Color.VendorID, 10, 16)
			if err != nil {
				return 0, err
			}
			jobContext.devMode.SetColor(int16(v))
		}
	}

	// 应用双面选项到 DevMode
	if ticket.Print.Duplex != nil && printer.Description.Duplex != nil {
		if duplex, ok := duplexValueByType[ticket.Print.Duplex.Type]; ok {
			jobContext.devMode.SetDuplex(duplex)
		}
	}

	// 应用页面方向选项到 DevMode
	if ticket.Print.PageOrientation != nil && printer.Description.PageOrientation != nil {
		if pageOrientation, ok := pageOrientationByType[ticket.Print.PageOrientation.Type]; ok {
			jobContext.devMode.SetOrientation(pageOrientation)
		}
	}

	// 应用份数选项到 DevMode
	if ticket.Print.Copies != nil && printer.Description.Copies != nil {
		if ticket.Print.Copies.Copies > 0 {
			jobContext.devMode.SetCopies(int16(ticket.Print.Copies.Copies))
		}
	}

	// 应用适应页面选项
	var fitToPage bool
	if ticket.Print.FitToPage != nil && printer.Description.FitToPage != nil {
		if ticket.Print.FitToPage.Type == cdd.FitToPageFitToPage {
			fitToPage = true
		}
	}

	// 应用纸张尺寸选项到 DevMode
	if ticket.Print.MediaSize != nil && printer.Description.MediaSize != nil {
		if ticket.Print.MediaSize.VendorID != "" {
			v, err := strconv.ParseInt(ticket.Print.MediaSize.VendorID, 10, 16)
			if err != nil {
				return 0, err
			}
			jobContext.devMode.SetPaperSize(int16(v))
			jobContext.devMode.ClearPaperLength()
			jobContext.devMode.ClearPaperWidth()
		} else {
			// 无 VendorID 时使用自定义尺寸（微米转十分之一毫米）
			jobContext.devMode.ClearPaperSize()
			jobContext.devMode.SetPaperLength(int16(ticket.Print.MediaSize.HeightMicrons / 10))
			jobContext.devMode.SetPaperWidth(int16(ticket.Print.MediaSize.WidthMicrons / 10))
		}
	}

	// 应用逐份打印选项到 DevMode
	if ticket.Print.Collate != nil && printer.Description.Collate != nil {
		if ticket.Print.Collate.Collate {
			jobContext.devMode.SetCollate(DMCOLLATE_TRUE)
		} else {
			jobContext.devMode.SetCollate(DMCOLLATE_FALSE)
		}
	}

	// 按内容类型分发渲染
	switch effContentType {
	case contentTypePDF:
		for i := 0; i < jobContext.pDoc.GetNPages(); i++ {
			if err := printPage(printer.Name, i, jobContext, fitToPage); err != nil {
				return 0, err
			}
		}
	case contentTypeJPEG, contentTypePNG, contentTypeGIF:
		if err := printImagePage(printer.Name, fileName, effContentType, jobContext, fitToPage); err != nil {
			return 0, err
		}
	case contentTypeText:
		if err := printTextPage(printer.Name, fileName, jobContext); err != nil {
			return 0, err
		}
	case contentTypeEMF:
		if err := printEMFPage(printer.Name, fileName, jobContext); err != nil {
			return 0, err
		}
	}

	// 保留未暂停的作业以便后续检查状态。不保留暂停的作业，因为释放会删除
	// 仍然暂停且尚未打印的作业
	ji1, err := jobContext.hPrinter.GetJob(jobContext.jobID)
	if err != nil {
		return 0, err
	}
	if ji1.status&JOB_STATUS_PAUSED == 0 {
		err = jobContext.hPrinter.SetJobCommand(jobContext.jobID, JOB_CONTROL_RETAIN)
		if err != nil {
			return 0, err
		}
	}

	return uint32(jobContext.jobID), nil
}

// ReleaseJob 释放指定打印机的已保留作业。
// 参数:
//   - printerName: 打印机名称
//   - jobID: 作业 ID
//
// 返回值:
//   - error: 释放失败时的错误
func (ws *WinSpool) ReleaseJob(printerName string, jobID uint32) error {
	hPrinter, err := OpenPrinter(printerName)
	if err != nil {
		return err
	}

	// 仅在作业被保留时释放（否则会报错）
	ji1, err := hPrinter.GetJob(int32(jobID))
	if err != nil {
		return err
	}
	if ji1.status&JOB_STATUS_RETAINED != 0 {
		err = hPrinter.SetJobCommand(int32(jobID), JOB_CONTROL_RELEASE)
		if err != nil {
			return err
		}
	}

	return nil
}

// StartPrinterNotifications 注册设备通知以监控打印机变化。
// 参数:
//   - handle: Windows 服务句柄
//
// 返回值:
//   - error: 注册失败时的错误
func (ws *WinSpool) StartPrinterNotifications(handle windows.Handle) error {
	err := RegisterDeviceNotification(handle)
	return err
}

// 以下函数与 Windows 打印无关，但为 NativePrintSystem 接口所必需。

// RemoveCachedPPD 是 NativePrintSystem 接口的空实现，Windows 不使用 PPD 缓存。
func (ws *WinSpool) RemoveCachedPPD(printerName string) {}
