//go:build windows
// +build windows

// 文件名: win32.go
// 包名: winspool
// 描述: 本文件封装 Windows 打印相关 Win32 API 的 syscall 调用，包括 DLL/过程加载、
// 打印机枚举、DevMode 操作、作业管理、DC 操作、设备能力查询、图元文件处理、
// 设备通知注册等。所有 Windows API 常量、结构体和底层调用均定义于此。

package winspool

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows DLL 和过程加载
var (
	gdi32    = syscall.MustLoadDLL("gdi32.dll")
	kernel32 = syscall.MustLoadDLL("kernel32.dll")
	ntoskrnl = syscall.MustLoadDLL("ntoskrnl.exe")
	winspool = syscall.MustLoadDLL("winspool.drv")
	user32   = syscall.MustLoadDLL("user32.dll")

	abortDocProc                   = gdi32.MustFindProc("AbortDoc")
	closePrinterProc               = winspool.MustFindProc("ClosePrinter")
	createDCProc                   = gdi32.MustFindProc("CreateDCW")
	deleteDCProc                   = gdi32.MustFindProc("DeleteDC")
	deviceCapabilitiesProc         = winspool.MustFindProc("DeviceCapabilitiesW")
	documentPropertiesProc         = winspool.MustFindProc("DocumentPropertiesW")
	endDocProc                     = gdi32.MustFindProc("EndDoc")
	endPageProc                    = gdi32.MustFindProc("EndPage")
	enumPrintersProc               = winspool.MustFindProc("EnumPrintersW")
	getDeviceCapsProc              = gdi32.MustFindProc("GetDeviceCaps")
	getEnhMetaFileProc             = gdi32.MustFindProc("GetEnhMetaFileW")
	getJobProc                     = winspool.MustFindProc("GetJobW")
	openPrinterProc                = winspool.MustFindProc("OpenPrinterW")
	playEnhMetaFileProc            = gdi32.MustFindProc("PlayEnhMetaFile")
	resetDCProc                    = gdi32.MustFindProc("ResetDCW")
	rtlGetVersionProc              = ntoskrnl.MustFindProc("RtlGetVersion")
	setGraphicsModeProc            = gdi32.MustFindProc("SetGraphicsMode")
	setJobProc                     = winspool.MustFindProc("SetJobW")
	setWorldTransformProc          = gdi32.MustFindProc("SetWorldTransform")
	startDocProc                   = gdi32.MustFindProc("StartDocW")
	startDocPrinterProc            = winspool.MustFindProc("StartDocPrinterW")
	startPageProc                  = gdi32.MustFindProc("StartPage")
	writePrinterProc               = winspool.MustFindProc("WritePrinter")
	endDocPrinterProc              = winspool.MustFindProc("EndDocPrinter")
	deleteEnhMetaFileProc          = gdi32.MustFindProc("DeleteEnhMetaFile")
	registerDeviceNotificationProc = user32.MustFindProc("RegisterDeviceNotificationW")
)

// 系统错误码
const (
	ERROR_SUCCESS   = 0
	ERROR_MORE_DATA = 234
)

// GetLastError 返回的错误码
const (
	NO_ERROR                  = syscall.Errno(0)
	ERROR_INVALID_PARAMETER   = syscall.Errno(87)
	ERROR_INSUFFICIENT_BUFFER = syscall.Errno(122)
)

// EnumPrinters 的第一参数标志
const (
	PRINTER_ENUM_DEFAULT     = 0x00000001
	PRINTER_ENUM_LOCAL       = 0x00000002
	PRINTER_ENUM_CONNECTIONS = 0x00000004
	PRINTER_ENUM_FAVORITE    = 0x00000004
	PRINTER_ENUM_NAME        = 0x00000008
	PRINTER_ENUM_REMOTE      = 0x00000010
	PRINTER_ENUM_SHARED      = 0x00000020
	PRINTER_ENUM_NETWORK     = 0x00000040
	PRINTER_ENUM_EXPAND      = 0x00004000
	PRINTER_ENUM_CONTAINER   = 0x00008000
	PRINTER_ENUM_ICONMASK    = 0x00ff0000
	PRINTER_ENUM_ICON1       = 0x00010000
	PRINTER_ENUM_ICON2       = 0x00020000
	PRINTER_ENUM_ICON3       = 0x00040000
	PRINTER_ENUM_ICON4       = 0x00080000
	PRINTER_ENUM_ICON5       = 0x00100000
	PRINTER_ENUM_ICON6       = 0x00200000
	PRINTER_ENUM_ICON7       = 0x00400000
	PRINTER_ENUM_ICON8       = 0x00800000
	PRINTER_ENUM_HIDE        = 0x01000000
)

// 注册表值类型
const (
	REG_NONE                       = 0
	REG_SZ                         = 1
	REG_EXPAND_SZ                  = 2
	REG_BINARY                     = 3
	REG_DWORD                      = 4
	REG_DWORD_LITTLE_ENDIAN        = 4
	REG_DWORD_BIG_ENDIAN           = 5
	REG_LINK                       = 6
	REG_MULTI_SZ                   = 7
	REG_RESOURCE_LIST              = 8
	REG_FULL_RESOURCE_DESCRIPTOR   = 9
	REG_RESOURCE_REQUIREMENTS_LIST = 10
	REG_QWORD                      = 11
	REG_QWORD_LITTLE_ENDIAN        = 11
)

// PRINTER_INFO_2 属性值
const (
	PRINTER_ATTRIBUTE_QUEUED            uint32 = 0x00000001
	PRINTER_ATTRIBUTE_DIRECT            uint32 = 0x00000002
	PRINTER_ATTRIBUTE_DEFAULT           uint32 = 0x00000004
	PRINTER_ATTRIBUTE_SHARED            uint32 = 0x00000008
	PRINTER_ATTRIBUTE_NETWORK           uint32 = 0x00000010
	PRINTER_ATTRIBUTE_HIDDEN            uint32 = 0x00000020
	PRINTER_ATTRIBUTE_LOCAL             uint32 = 0x00000040
	PRINTER_ATTRIBUTE_ENABLE_DEVQ       uint32 = 0x00000080
	PRINTER_ATTRIBUTE_KEEPPRINTEDJOBS   uint32 = 0x00000100
	PRINTER_ATTRIBUTE_DO_COMPLETE_FIRST uint32 = 0x00000200
	PRINTER_ATTRIBUTE_WORK_OFFLINE      uint32 = 0x00000400
	PRINTER_ATTRIBUTE_ENABLE_BIDI       uint32 = 0x00000800
	PRINTER_ATTRIBUTE_RAW_ONLY          uint32 = 0x00001000
	PRINTER_ATTRIBUTE_PUBLISHED         uint32 = 0x00002000
)

// PRINTER_INFO_2 状态值
const (
	PRINTER_STATUS_PAUSED               uint32 = 0x00000001
	PRINTER_STATUS_ERROR                uint32 = 0x00000002
	PRINTER_STATUS_PENDING_DELETION     uint32 = 0x00000004
	PRINTER_STATUS_PAPER_JAM            uint32 = 0x00000008
	PRINTER_STATUS_PAPER_OUT            uint32 = 0x00000010
	PRINTER_STATUS_MANUAL_FEED          uint32 = 0x00000020
	PRINTER_STATUS_PAPER_PROBLEM        uint32 = 0x00000040
	PRINTER_STATUS_OFFLINE              uint32 = 0x00000080
	PRINTER_STATUS_IO_ACTIVE            uint32 = 0x00000100
	PRINTER_STATUS_BUSY                 uint32 = 0x00000200
	PRINTER_STATUS_PRINTING             uint32 = 0x00000400
	PRINTER_STATUS_OUTPUT_BIN_FULL      uint32 = 0x00000800
	PRINTER_STATUS_NOT_AVAILABLE        uint32 = 0x00001000
	PRINTER_STATUS_WAITING              uint32 = 0x00002000
	PRINTER_STATUS_PROCESSING           uint32 = 0x00004000
	PRINTER_STATUS_INITIALIZING         uint32 = 0x00008000
	PRINTER_STATUS_WARMING_UP           uint32 = 0x00010000
	PRINTER_STATUS_TONER_LOW            uint32 = 0x00020000
	PRINTER_STATUS_NO_TONER             uint32 = 0x00040000
	PRINTER_STATUS_PAGE_PUNT            uint32 = 0x00080000
	PRINTER_STATUS_USER_INTERVENTION    uint32 = 0x00100000
	PRINTER_STATUS_OUT_OF_MEMORY        uint32 = 0x00200000
	PRINTER_STATUS_DOOR_OPEN            uint32 = 0x00400000
	PRINTER_STATUS_SERVER_UNKNOWN       uint32 = 0x00800000
	PRINTER_STATUS_POWER_SAVE           uint32 = 0x01000000
	PRINTER_STATUS_SERVER_OFFLINE       uint32 = 0x02000000
	PRINTER_STATUS_DRIVER_UPDATE_NEEDED uint32 = 0x04000000
)

// PrinterInfo2 是 PRINTER_INFO_2 结构体，包含打印机的详细信息。
type PrinterInfo2 struct {
	pServerName         *uint16
	pPrinterName        *uint16
	pShareName          *uint16
	pPortName           *uint16
	pDriverName         *uint16
	pComment            *uint16
	pLocation           *uint16
	pDevMode            *DevMode
	pSepFile            *uint16
	pPrintProcessor     *uint16
	pDatatype           *uint16
	pParameters         *uint16
	pSecurityDescriptor uintptr
	attributes          uint32
	priority            uint32
	defaultPriority     uint32
	startTime           uint32
	untilTime           uint32
	status              uint32
	cJobs               uint32
	averagePPM          uint32
}

// GetPrinterName 返回打印机名称。
func (pi *PrinterInfo2) GetPrinterName() string {
	return utf16PtrToString(pi.pPrinterName)
}

// GetPortName 返回打印机端口名称。
func (pi *PrinterInfo2) GetPortName() string {
	return utf16PtrToString(pi.pPortName)
}

// GetDriverName 返回打印机驱动名称。
func (pi *PrinterInfo2) GetDriverName() string {
	return utf16PtrToString(pi.pDriverName)
}

// GetLocation 返回打印机位置。
func (pi *PrinterInfo2) GetLocation() string {
	return utf16PtrToString(pi.pLocation)
}

// GetDevMode 返回 DevMode 指针。
func (pi *PrinterInfo2) GetDevMode() *DevMode {
	return pi.pDevMode
}

// GetAttributes 返回打印机属性标志。
func (pi *PrinterInfo2) GetAttributes() uint32 {
	return pi.attributes
}

// GetStatus 返回打印机状态标志。
func (pi *PrinterInfo2) GetStatus() uint32 {
	return pi.status
}

// PrinterEnumValues 是 PRINTER_ENUM_VALUES 结构体，表示注册表枚举值。
type PrinterEnumValues struct {
	pValueName  *uint16
	cbValueName uint32
	dwType      uint32
	pData       uintptr
	cbData      uint32
}

// DEVMODE 常量
const (
	CCHDEVICENAME = 32
	CCHFORMNAME   = 32

	DM_SPECVERSION uint16 = 0x0401
	DM_COPY        uint32 = 2
	DM_MODIFY      uint32 = 8

	DM_ORIENTATION        = 0x00000001
	DM_PAPERSIZE          = 0x00000002
	DM_PAPERLENGTH        = 0x00000004
	DM_PAPERWIDTH         = 0x00000008
	DM_SCALE              = 0x00000010
	DM_POSITION           = 0x00000020
	DM_NUP                = 0x00000040
	DM_DISPLAYORIENTATION = 0x00000080
	DM_COPIES             = 0x00000100
	DM_DEFAULTSOURCE      = 0x00000200
	DM_PRINTQUALITY       = 0x00000400
	DM_COLOR              = 0x00000800
	DM_DUPLEX             = 0x00001000
	DM_YRESOLUTION        = 0x00002000
	DM_TTOPTION           = 0x00004000
	DM_COLLATE            = 0x00008000
	DM_FORMNAME           = 0x00010000
	DM_LOGPIXELS          = 0x00020000
	DM_BITSPERPEL         = 0x00040000
	DM_PELSWIDTH          = 0x00080000
	DM_PELSHEIGHT         = 0x00100000
	DM_DISPLAYFLAGS       = 0x00200000
	DM_DISPLAYFREQUENCY   = 0x00400000
	DM_ICMMETHOD          = 0x00800000
	DM_ICMINTENT          = 0x01000000
	DM_MEDIATYPE          = 0x02000000
	DM_DITHERTYPE         = 0x04000000
	DM_PANNINGWIDTH       = 0x08000000
	DM_PANNINGHEIGHT      = 0x10000000
	DM_DISPLAYFIXEDOUTPUT = 0x20000000

	DMORIENT_PORTRAIT  int16 = 1
	DMORIENT_LANDSCAPE int16 = 2

	DMCOLOR_MONOCHROME int16 = 1
	DMCOLOR_COLOR      int16 = 2

	DMDUP_SIMPLEX    int16 = 1
	DMDUP_VERTICAL   int16 = 2
	DMDUP_HORIZONTAL int16 = 3

	DMCOLLATE_FALSE int16 = 0
	DMCOLLATE_TRUE  int16 = 1

	DMNUP_SYSTEM uint32 = 1
	DMNUP_ONEUP  uint32 = 2
)

// DevMode 是 DEVMODE 结构体，包含设备初始化和环境信息。
type DevMode struct {
	// WCHAR dmDeviceName[CCHDEVICENAME]
	dmDeviceName, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _ uint16

	dmSpecVersion   uint16
	dmDriverVersion uint16
	dmSize          uint16
	dmDriverExtra   uint16
	dmFields        uint32

	dmOrientation   int16
	dmPaperSize     int16
	dmPaperLength   int16
	dmPaperWidth    int16
	dmScale         int16
	dmCopies        int16
	dmDefaultSource int16
	dmPrintQuality  int16
	dmColor         int16
	dmDuplex        int16
	dmYResolution   int16
	dmTTOption      int16
	dmCollate       int16
	// WCHAR dmFormName[CCHFORMNAME]
	dmFormName, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _ uint16

	dmLogPixels        int16
	dmBitsPerPel       uint16
	dmPelsWidth        uint16
	dmPelsHeight       uint16
	dmNup              uint32
	dmDisplayFrequency uint32
	dmICMMethod        uint32
	dmICMIntent        uint32
	dmMediaType        uint32
	dmDitherType       uint32
	dmReserved1        uint32
	dmReserved2        uint32
	dmPanningWidth     uint32
	dmPanningHeight    uint32
}

// String 返回 DevMode 的可读字符串表示，仅输出 dmFields 中已设置的字段。
func (dm *DevMode) String() string {
	s := []string{
		fmt.Sprintf("device name: %s", dm.GetDeviceName()),
		fmt.Sprintf("spec version: %d", dm.dmSpecVersion),
	}
	if dm.dmFields&DM_ORIENTATION != 0 {
		s = append(s, fmt.Sprintf("orientation: %d", dm.dmOrientation))
	}
	if dm.dmFields&DM_PAPERSIZE != 0 {
		s = append(s, fmt.Sprintf("paper size: %d", dm.dmPaperSize))
	}
	if dm.dmFields&DM_PAPERLENGTH != 0 {
		s = append(s, fmt.Sprintf("paper length: %d", dm.dmPaperLength))
	}
	if dm.dmFields&DM_PAPERWIDTH != 0 {
		s = append(s, fmt.Sprintf("paper width: %d", dm.dmPaperWidth))
	}
	if dm.dmFields&DM_SCALE != 0 {
		s = append(s, fmt.Sprintf("scale: %d", dm.dmScale))
	}
	if dm.dmFields&DM_COPIES != 0 {
		s = append(s, fmt.Sprintf("copies: %d", dm.dmCopies))
	}
	if dm.dmFields&DM_DEFAULTSOURCE != 0 {
		s = append(s, fmt.Sprintf("default source: %d", dm.dmDefaultSource))
	}
	if dm.dmFields&DM_PRINTQUALITY != 0 {
		s = append(s, fmt.Sprintf("print quality: %d", dm.dmPrintQuality))
	}
	if dm.dmFields&DM_COLOR != 0 {
		s = append(s, fmt.Sprintf("color: %d", dm.dmColor))
	}
	if dm.dmFields&DM_DUPLEX != 0 {
		s = append(s, fmt.Sprintf("duplex: %d", dm.dmDuplex))
	}
	if dm.dmFields&DM_YRESOLUTION != 0 {
		s = append(s, fmt.Sprintf("y-resolution: %d", dm.dmYResolution))
	}
	if dm.dmFields&DM_TTOPTION != 0 {
		s = append(s, fmt.Sprintf("TT option: %d", dm.dmTTOption))
	}
	if dm.dmFields&DM_COLLATE != 0 {
		s = append(s, fmt.Sprintf("collate: %d", dm.dmCollate))
	}
	if dm.dmFields&DM_FORMNAME != 0 {
		s = append(s, fmt.Sprintf("formname: %s", utf16PtrToString(&dm.dmFormName)))
	}
	if dm.dmFields&DM_LOGPIXELS != 0 {
		s = append(s, fmt.Sprintf("log pixels: %d", dm.dmLogPixels))
	}
	if dm.dmFields&DM_BITSPERPEL != 0 {
		s = append(s, fmt.Sprintf("bits per pel: %d", dm.dmBitsPerPel))
	}
	if dm.dmFields&DM_PELSWIDTH != 0 {
		s = append(s, fmt.Sprintf("pels width: %d", dm.dmPelsWidth))
	}
	if dm.dmFields&DM_PELSHEIGHT != 0 {
		s = append(s, fmt.Sprintf("pels height: %d", dm.dmPelsHeight))
	}
	if dm.dmFields&DM_NUP != 0 {
		s = append(s, fmt.Sprintf("display flags: %d", dm.dmNup))
	}
	if dm.dmFields&DM_DISPLAYFREQUENCY != 0 {
		s = append(s, fmt.Sprintf("display frequency: %d", dm.dmDisplayFrequency))
	}
	if dm.dmFields&DM_ICMMETHOD != 0 {
		s = append(s, fmt.Sprintf("ICM method: %d", dm.dmICMMethod))
	}
	if dm.dmFields&DM_ICMINTENT != 0 {
		s = append(s, fmt.Sprintf("ICM intent: %d", dm.dmICMIntent))
	}
	if dm.dmFields&DM_DITHERTYPE != 0 {
		s = append(s, fmt.Sprintf("dither type: %d", dm.dmDitherType))
	}
	if dm.dmFields&DM_PANNINGWIDTH != 0 {
		s = append(s, fmt.Sprintf("panning width: %d", dm.dmPanningWidth))
	}
	if dm.dmFields&DM_PANNINGHEIGHT != 0 {
		s = append(s, fmt.Sprintf("panning height: %d", dm.dmPanningHeight))
	}
	return strings.Join(s, ", ")
}

// GetDeviceName 返回 DevMode 中的设备名称。
func (dm *DevMode) GetDeviceName() string {
	return utf16PtrToStringSize(&dm.dmDeviceName, CCHDEVICENAME*2)
}

// GetOrientation 返回页面方向及其是否在 dmFields 中设置。
// 返回值:
//   - int16: 方向值
//   - bool: 是否已设置
func (dm *DevMode) GetOrientation() (int16, bool) {
	return dm.dmOrientation, dm.dmFields&DM_ORIENTATION != 0
}

// SetOrientation 设置页面方向并标记 dmFields。
// 参数:
//   - orientation: 方向值（DMORIENT_PORTRAIT 或 DMORIENT_LANDSCAPE）
func (dm *DevMode) SetOrientation(orientation int16) {
	dm.dmOrientation = orientation
	dm.dmFields |= DM_ORIENTATION
}

// GetPaperSize 返回纸张尺寸及其是否在 dmFields 中设置。
// 返回值:
//   - int16: 纸张尺寸值
//   - bool: 是否已设置
func (dm *DevMode) GetPaperSize() (int16, bool) {
	return dm.dmPaperSize, dm.dmFields&DM_PAPERSIZE != 0
}

// SetPaperSize 设置纸张尺寸并标记 dmFields。
// 参数:
//   - paperSize: 纸张尺寸值（DMPAPER_* 常量）
func (dm *DevMode) SetPaperSize(paperSize int16) {
	dm.dmPaperSize = paperSize
	dm.dmFields |= DM_PAPERSIZE
}

// ClearPaperSize 清除 dmFields 中的纸张尺寸标志。
func (dm *DevMode) ClearPaperSize() {
	dm.dmFields &^= DM_PAPERSIZE
}

// GetPaperLength 返回纸张长度及其是否在 dmFields 中设置。
// 返回值:
//   - int16: 纸张长度（十分之一毫米）
//   - bool: 是否已设置
func (dm *DevMode) GetPaperLength() (int16, bool) {
	return dm.dmPaperLength, dm.dmFields&DM_PAPERLENGTH != 0
}

// SetPaperLength 设置纸张长度并标记 dmFields。
// 参数:
//   - length: 纸张长度（十分之一毫米）
func (dm *DevMode) SetPaperLength(length int16) {
	dm.dmPaperLength = length
	dm.dmFields |= DM_PAPERLENGTH
}

// ClearPaperLength 清除 dmFields 中的纸张长度标志。
func (dm *DevMode) ClearPaperLength() {
	dm.dmFields &^= DM_PAPERLENGTH
}

// GetPaperWidth 返回纸张宽度及其是否在 dmFields 中设置。
// 返回值:
//   - int16: 纸张宽度（十分之一毫米）
//   - bool: 是否已设置
func (dm *DevMode) GetPaperWidth() (int16, bool) {
	return dm.dmPaperWidth, dm.dmFields&DM_PAPERWIDTH != 0
}

// SetPaperWidth 设置纸张宽度并标记 dmFields。
// 参数:
//   - width: 纸张宽度（十分之一毫米）
func (dm *DevMode) SetPaperWidth(width int16) {
	dm.dmPaperWidth = width
	dm.dmFields |= DM_PAPERWIDTH
}

// ClearPaperWidth 清除 dmFields 中的纸张宽度标志。
func (dm *DevMode) ClearPaperWidth() {
	dm.dmFields &^= DM_PAPERWIDTH
}

// GetCopies 返回打印份数及其是否在 dmFields 中设置。
// 返回值:
//   - int16: 份数
//   - bool: 是否已设置
func (dm *DevMode) GetCopies() (int16, bool) {
	return dm.dmCopies, dm.dmFields&DM_COPIES != 0
}

// SetCopies 设置打印份数并标记 dmFields。
// 参数:
//   - copies: 份数
func (dm *DevMode) SetCopies(copies int16) {
	dm.dmCopies = copies
	dm.dmFields |= DM_COPIES
}

// GetColor 返回颜色模式及其是否在 dmFields 中设置。
// 返回值:
//   - int16: 颜色值（DMCOLOR_MONOCHROME 或 DMCOLOR_COLOR）
//   - bool: 是否已设置
func (dm *DevMode) GetColor() (int16, bool) {
	return dm.dmColor, dm.dmFields&DM_COLOR != 0
}

// SetColor 设置颜色模式并标记 dmFields。
// 参数:
//   - color: 颜色值（DMCOLOR_MONOCHROME 或 DMCOLOR_COLOR）
func (dm *DevMode) SetColor(color int16) {
	dm.dmColor = color
	dm.dmFields |= DM_COLOR
}

// GetDuplex 返回双面模式及其是否在 dmFields 中设置。
// 返回值:
//   - int16: 双面值（DMDUP_SIMPLEX/DMDUP_VERTICAL/DMDUP_HORIZONTAL）
//   - bool: 是否已设置
func (dm *DevMode) GetDuplex() (int16, bool) {
	return dm.dmDuplex, dm.dmFields&DM_DUPLEX != 0
}

// SetDuplex 设置双面模式并标记 dmFields。
// 参数:
//   - duplex: 双面值
func (dm *DevMode) SetDuplex(duplex int16) {
	dm.dmDuplex = duplex
	dm.dmFields |= DM_DUPLEX
}

// GetCollate 返回逐份打印标志及其是否在 dmFields 中设置。
// 返回值:
//   - int16: 逐份值（DMCOLLATE_FALSE 或 DMCOLLATE_TRUE）
//   - bool: 是否已设置
func (dm *DevMode) GetCollate() (int16, bool) {
	return dm.dmCollate, dm.dmFields&DM_COLLATE != 0
}

// SetCollate 设置逐份打印标志并标记 dmFields。
// 参数:
//   - collate: 逐份值（DMCOLLATE_FALSE 或 DMCOLLATE_TRUE）
func (dm *DevMode) SetCollate(collate int16) {
	dm.dmCollate = collate
	dm.dmFields |= DM_COLLATE
}

// DocInfo 是 DOCINFO 结构体，包含文档打印信息。
type DocInfo struct {
	cbSize       int32
	lpszDocName  *uint16
	lpszOutput   *uint16
	lpszDatatype *uint16
	fwType       uint32
}

// GetDeviceCaps 的设备参数常量
const (
	DRIVERVERSION   = 0
	TECHNOLOGY      = 2
	HORZSIZE        = 4
	VERTSIZE        = 6
	HORZRES         = 8 // 可打印区域宽度（像素）
	VERTRES         = 10
	BITSPIXEL       = 12
	PLANES          = 14
	NUMBRUSHES      = 16
	NUMPENS         = 18
	NUMMARKERS      = 20
	NUMFONTS        = 22
	NUMCOLORS       = 24
	PDEVICESIZE     = 26
	CURVECAPS       = 28
	LINECAPS        = 30
	POLYGONALCAPS   = 32
	TEXTCAPS        = 34
	CLIPCAPS        = 36
	RASTERCAPS      = 38
	ASPECTX         = 40
	ASPECTY         = 42
	ASPECTXY        = 44
	LOGPIXELSX      = 88 // 每英寸像素数
	LOGPIXELSY      = 90
	SIZEPALETTE     = 104
	NUMRESERVED     = 106
	COLORRES        = 108
	PHYSICALWIDTH   = 110 // 纸张宽度（像素）
	PHYSICALHEIGHT  = 111
	PHYSICALOFFSETX = 112 // 纸张边距（像素）
	PHYSICALOFFSETY = 113
	SCALINGFACTORX  = 114
	SCALINGFACTORY  = 115
	VREFRESH        = 116
	DESKTOPVERTRES  = 117
	DESKTOPHORZRES  = 118
	BTLALIGNMENT    = 119
	SHADEBLENDCAPS  = 120
	COLORMGMTCAPS   = 121
)

// DeviceCapabilities 的设备能力常量
const (
	DC_FIELDS            = 1
	DC_PAPERS            = 2
	DC_PAPERSIZE         = 3
	DC_MINEXTENT         = 4
	DC_MAXEXTENT         = 5
	DC_BINS              = 6
	DC_DUPLEX            = 7
	DC_SIZE              = 8
	DC_EXTRA             = 9
	DC_VERSION           = 10
	DC_DRIVER            = 11
	DC_BINNAMES          = 12
	DC_ENUMRESOLUTIONS   = 13
	DC_FILEDEPENDENCIES  = 14
	DC_TRUETYPE          = 15
	DC_PAPERNAMES        = 16
	DC_ORIENTATION       = 17
	DC_COPIES            = 18
	DC_BINADJUST         = 19
	DC_EMF_COMPLAINT     = 20
	DC_DATATYPE_PRODUCED = 21
	DC_COLLATE           = 22
	DC_MANUFACTURER      = 23
	DC_MODEL             = 24
	DC_PERSONALITY       = 25
	DC_PRINTRATE         = 26
	DC_PRINTRATEUNIT     = 27
	DC_PRINTERMEM        = 28
	DC_MEDIAREADY        = 29
	DC_STAPLE            = 30
	DC_PRINTRATEPPM      = 31
	DC_COLORDEVICE       = 32
	DC_NUP               = 33
	DC_MEDIATYPENAMES    = 34
	DC_MEDIATYPES        = 35

	PRINTRATEUNIT_PPM = 1
	PRINTRATEUNIT_CPS = 2
	PRINTRATEUNIT_LPM = 3
	PRINTRATEUNIT_IPM = 4
)

// binaryRegValueToBytes 将注册表二进制值数据转换为字节切片。
// 参数:
//   - data: 数据指针
//   - size: 数据大小
//
// 返回值:
//   - []byte: 字节切片
func binaryRegValueToBytes(data uintptr, size uint32) []byte {
	hdr := reflect.SliceHeader{
		Data: data,
		Len:  int(size),
		Cap:  int(size),
	}
	return *(*[]byte)(unsafe.Pointer(&hdr))
}

// enumPrinters 调用 EnumPrinters API 枚举本地打印机。
// 参数:
//   - level: 信息级别（如 2 表示 PRINTER_INFO_2）
//
// 返回值:
//   - []byte: 返回的打印机信息缓冲区
//   - uint32: 返回的打印机数量
//   - error: 调用失败时的错误
func enumPrinters(level uint32) ([]byte, uint32, error) {
	var cbBuf, pcReturned uint32
	_, _, err := enumPrintersProc.Call(PRINTER_ENUM_LOCAL, 0, uintptr(level), 0, 0, uintptr(unsafe.Pointer(&cbBuf)), uintptr(unsafe.Pointer(&pcReturned)))
	if err != ERROR_INSUFFICIENT_BUFFER {
		return nil, 0, err
	}

	var pPrinterEnum []byte = make([]byte, cbBuf)
	r1, _, err := enumPrintersProc.Call(PRINTER_ENUM_LOCAL, 0, uintptr(level), uintptr(unsafe.Pointer(&pPrinterEnum[0])), uintptr(cbBuf), uintptr(unsafe.Pointer(&cbBuf)), uintptr(unsafe.Pointer(&pcReturned)))
	if r1 == 0 {
		return nil, 0, err
	}

	return pPrinterEnum, pcReturned, nil
}

// EnumPrinters2 枚举本地打印机，返回 PRINTER_INFO_2 结构体切片。
// 返回值:
//   - []PrinterInfo2: 打印机信息列表
//   - error: 枚举失败时的错误
func EnumPrinters2() ([]PrinterInfo2, error) {
	pPrinterEnum, pcReturned, err := enumPrinters(2)
	if err != nil {
		return nil, err
	}

	hdr := reflect.SliceHeader{
		Data: uintptr(unsafe.Pointer(&pPrinterEnum[0])),
		Len:  int(pcReturned),
		Cap:  int(pcReturned),
	}
	printers := *(*[]PrinterInfo2)(unsafe.Pointer(&hdr))
	return printers, nil
}

// HANDLE 表示 Windows 句柄类型。
type HANDLE uintptr

// OpenPrinter 打开指定打印机，返回打印机句柄。
// 参数:
//   - printerName: 打印机名称
//
// 返回值:
//   - HANDLE: 打印机句柄
//   - error: 打开失败时的错误
func OpenPrinter(printerName string) (HANDLE, error) {
	var pPrinterName *uint16
	pPrinterName, err := syscall.UTF16PtrFromString(printerName)
	if err != nil {
		return 0, err
	}

	var hPrinter HANDLE
	r1, _, err := openPrinterProc.Call(uintptr(unsafe.Pointer(pPrinterName)), uintptr(unsafe.Pointer(&hPrinter)), 0)
	if r1 == 0 {
		return 0, err
	}
	return hPrinter, nil
}

// ClosePrinter 关闭打印机句柄并释放资源。
// 返回值:
//   - error: 关闭失败时的错误
func (hPrinter *HANDLE) ClosePrinter() error {
	r1, _, err := closePrinterProc.Call(uintptr(*hPrinter))
	if r1 == 0 {
		return err
	}
	*hPrinter = 0
	return nil
}

// DocumentPropertiesGet 获取打印机的 DevMode 配置。
// 参数:
//   - deviceName: 设备名称
//
// 返回值:
//   - *DevMode: 获取的 DevMode
//   - error: 获取失败时的错误
func (hPrinter HANDLE) DocumentPropertiesGet(deviceName string) (*DevMode, error) {
	pDeviceName, err := syscall.UTF16PtrFromString(deviceName)
	if err != nil {
		return nil, err
	}

	r1, _, err := documentPropertiesProc.Call(0, uintptr(hPrinter), uintptr(unsafe.Pointer(pDeviceName)), 0, 0, 0)
	cbBuf := int32(r1)
	if cbBuf < 0 {
		return nil, err
	}

	var pDevMode []byte = make([]byte, cbBuf)
	devMode := (*DevMode)(unsafe.Pointer(&pDevMode[0]))
	devMode.dmSize = uint16(cbBuf)
	devMode.dmSpecVersion = DM_SPECVERSION

	r1, _, err = documentPropertiesProc.Call(0, uintptr(hPrinter), uintptr(unsafe.Pointer(pDeviceName)), uintptr(unsafe.Pointer(devMode)), uintptr(unsafe.Pointer(devMode)), uintptr(DM_COPY))
	if int32(r1) < 0 {
		return nil, err
	}

	return devMode, nil
}

// DocumentPropertiesSet 将 DevMode 配置应用到打印机。
// 参数:
//   - deviceName: 设备名称
//   - devMode: 要设置的 DevMode
//
// 返回值:
//   - error: 设置失败时的错误
func (hPrinter HANDLE) DocumentPropertiesSet(deviceName string, devMode *DevMode) error {
	pDeviceName, err := syscall.UTF16PtrFromString(deviceName)
	if err != nil {
		return err
	}

	r1, _, err := documentPropertiesProc.Call(0, uintptr(hPrinter), uintptr(unsafe.Pointer(pDeviceName)), uintptr(unsafe.Pointer(devMode)), uintptr(unsafe.Pointer(devMode)), uintptr(DM_COPY|DM_MODIFY))
	if int32(r1) < 0 {
		return err
	}

	return nil
}

// JOB_INFO_1 状态值
const (
	JOB_STATUS_PAUSED            uint32 = 0x00000001
	JOB_STATUS_ERROR             uint32 = 0x00000002
	JOB_STATUS_DELETING          uint32 = 0x00000004
	JOB_STATUS_SPOOLING          uint32 = 0x00000008
	JOB_STATUS_PRINTING          uint32 = 0x00000010
	JOB_STATUS_OFFLINE           uint32 = 0x00000020
	JOB_STATUS_PAPEROUT          uint32 = 0x00000040
	JOB_STATUS_PRINTED           uint32 = 0x00000080
	JOB_STATUS_DELETED           uint32 = 0x00000100
	JOB_STATUS_BLOCKED_DEVQ      uint32 = 0x00000200
	JOB_STATUS_USER_INTERVENTION uint32 = 0x00000400
	JOB_STATUS_RESTART           uint32 = 0x00000800
	JOB_STATUS_COMPLETE          uint32 = 0x00001000
	JOB_STATUS_RETAINED          uint32 = 0x00002000
	JOB_STATUS_RENDERING_LOCALLY uint32 = 0x00004000
)

// JobInfo1 是 JOB_INFO_1 结构体，包含打印作业的基本信息。
type JobInfo1 struct {
	jobID        uint32
	pPrinterName *uint16
	pMachineName *uint16
	pUserName    *uint16
	pDocument    *uint16
	pDatatype    *uint16
	pStatus      *uint16
	status       uint32
	priority     uint32
	position     uint32
	totalPages   uint32
	pagesPrinted uint32

	// SYSTEMTIME 结构体，内联
	wSubmittedYear         uint16
	wSubmittedMonth        uint16
	wSubmittedDayOfWeek    uint16
	wSubmittedDay          uint16
	wSubmittedHour         uint16
	wSubmittedMinute       uint16
	wSubmittedSecond       uint16
	wSubmittedMilliseconds uint16
}

// GetStatus 返回作业状态标志。
func (ji1 *JobInfo1) GetStatus() uint32 {
	return ji1.status
}

// GetTotalPages 返回作业总页数。
func (ji1 *JobInfo1) GetTotalPages() uint32 {
	return ji1.totalPages
}

// GetPagesPrinted 返回已打印页数。
func (ji1 *JobInfo1) GetPagesPrinted() uint32 {
	return ji1.pagesPrinted
}

// GetJob 获取指定作业的信息。
// 参数:
//   - jobID: 作业 ID
//
// 返回值:
//   - *JobInfo1: 作业信息
//   - error: 获取失败时的错误
func (hPrinter HANDLE) GetJob(jobID int32) (*JobInfo1, error) {
	var cbBuf uint32
	_, _, err := getJobProc.Call(uintptr(hPrinter), uintptr(jobID), 1, 0, 0, uintptr(unsafe.Pointer(&cbBuf)))
	if err != ERROR_INSUFFICIENT_BUFFER {
		return nil, err
	}

	var pJob []byte = make([]byte, cbBuf)
	r1, _, err := getJobProc.Call(uintptr(hPrinter), uintptr(jobID), 1, uintptr(unsafe.Pointer(&pJob[0])), uintptr(cbBuf), uintptr(unsafe.Pointer(&cbBuf)))
	if r1 == 0 {
		return nil, err
	}

	var ji1 JobInfo1 = *(*JobInfo1)(unsafe.Pointer(&pJob[0]))

	return &ji1, nil
}

// SetJob 命令值
const (
	JOB_CONTROL_PAUSE             uint32 = 1
	JOB_CONTROL_RESUME            uint32 = 2
	JOB_CONTROL_CANCEL            uint32 = 3
	JOB_CONTROL_RESTART           uint32 = 4
	JOB_CONTROL_DELETE            uint32 = 5
	JOB_CONTROL_SENT_TO_PRINTER   uint32 = 6
	JOB_CONTROL_LAST_PAGE_EJECTED uint32 = 7
	JOB_CONTROL_RETAIN            uint32 = 8
	JOB_CONTROL_RELEASE           uint32 = 9
)

// SetJobCommand 向指定作业发送控制命令。
// 参数:
//   - jobID: 作业 ID
//   - command: 控制命令（JOB_CONTROL_* 常量）
//
// 返回值:
//   - error: 命令执行失败时的错误
func (hPrinter HANDLE) SetJobCommand(jobID int32, command uint32) error {
	r1, _, err := setJobProc.Call(uintptr(hPrinter), uintptr(jobID), 0, 0, uintptr(command))
	if r1 == 0 {
		return err
	}
	return nil
}

// SetJobInfo1 使用 JOB_INFO_1 结构体更新作业信息。
// 参数:
//   - jobID: 作业 ID
//   - ji1: 作业信息结构体
//
// 返回值:
//   - error: 更新失败时的错误
func (hPrinter HANDLE) SetJobInfo1(jobID int32, ji1 *JobInfo1) error {
	r1, _, err := setJobProc.Call(uintptr(hPrinter), uintptr(jobID), 1, uintptr(unsafe.Pointer(ji1)), 0)
	if r1 == 0 {
		return err
	}
	return nil
}

// SetJobUserName 设置作业的提交用户名。
// 参数:
//   - jobID: 作业 ID
//   - userName: 用户名
//
// 返回值:
//   - error: 设置失败时的错误
func (hPrinter HANDLE) SetJobUserName(jobID int32, userName string) error {
	ji1, err := hPrinter.GetJob(jobID)
	if err != nil {
		return err
	}

	pUserName, err := syscall.UTF16PtrFromString(userName)
	if err != nil {
		return err
	}

	ji1.pUserName = pUserName
	ji1.position = 0 // 防止可能的访问拒绝错误（0 即 JOB_POSITION_UNSPECIFIED）
	err = hPrinter.SetJobInfo1(jobID, ji1)
	if err != nil {
		return err
	}
	return nil
}

// HDC 表示 Windows 设备上下文句柄。
type HDC uintptr

// CreateDC 创建设备上下文。
// 参数:
//   - deviceName: 设备名称
//   - devMode: DevMode 配置
//
// 返回值:
//   - HDC: 设备上下文句柄
//   - error: 创建失败时的错误
func CreateDC(deviceName string, devMode *DevMode) (HDC, error) {
	lpszDevice, err := syscall.UTF16PtrFromString(deviceName)
	if err != nil {
		return 0, err
	}
	r1, _, err := createDCProc.Call(0, uintptr(unsafe.Pointer(lpszDevice)), 0, uintptr(unsafe.Pointer(devMode)))
	if r1 == 0 {
		return 0, err
	}
	return HDC(r1), nil
}

// ResetDC 使用新的 DevMode 重置设备上下文。
// 参数:
//   - devMode: 新的 DevMode 配置
//
// 返回值:
//   - error: 重置失败时的错误
func (hDC HDC) ResetDC(devMode *DevMode) error {
	r1, _, err := resetDCProc.Call(uintptr(hDC), uintptr(unsafe.Pointer(devMode)))
	if r1 == 0 {
		return err
	}
	return nil
}

// DeleteDC 删除设备上下文并释放资源。
// 返回值:
//   - error: 删除失败时的错误
func (hDC *HDC) DeleteDC() error {
	r1, _, err := deleteDCProc.Call(uintptr(*hDC))
	if r1 == 0 {
		return err
	}
	*hDC = 0
	return nil
}

// GetDeviceCaps 获取设备能力信息。
// 参数:
//   - nIndex: 能力索引（如 LOGPIXELSX、PHYSICALWIDTH 等）
//
// 返回值:
//   - int32: 能力值（nIndex == -1 时返回 0）
func (hDC HDC) GetDeviceCaps(nIndex int32) int32 {
	r1, _, _ := getDeviceCapsProc.Call(uintptr(hDC), uintptr(nIndex))
	return int32(r1)
}

// StartDoc 开始一个文档打印作业。
// 参数:
//   - docName: 文档名称
//
// 返回值:
//   - int32: 作业 ID
//   - error: 开始失败时的错误
func (hDC HDC) StartDoc(docName string) (int32, error) {
	var docInfo DocInfo
	var err error
	docInfo.cbSize = int32(unsafe.Sizeof(docInfo))
	docInfo.lpszDocName, err = syscall.UTF16PtrFromString(docName)
	if err != nil {
		return 0, err
	}

	r1, _, err := startDocProc.Call(uintptr(hDC), uintptr(unsafe.Pointer(&docInfo)))
	if r1 <= 0 {
		return 0, err
	}
	return int32(r1), nil
}

// EndDoc 结束文档打印作业。
// 返回值:
//   - error: 结束失败时的错误
func (hDC HDC) EndDoc() error {
	r1, _, err := endDocProc.Call(uintptr(hDC))
	if r1 <= 0 {
		return err
	}
	return nil
}

// AbortDoc 中止当前文档打印作业。
// 返回值:
//   - error: 中止失败时的错误
func (hDC HDC) AbortDoc() error {
	r1, _, err := abortDocProc.Call(uintptr(hDC))
	fmt.Println(r1, err, "使用未经测试的 AbortDoc")
	return err
}

// StartPage 开始新页面。
// 返回值:
//   - error: 开始失败时的错误
func (hDC HDC) StartPage() error {
	r1, _, err := startPageProc.Call(uintptr(hDC))
	if r1 <= 0 {
		return err
	}
	return nil
}

// EndPage 结束当前页面。
// 返回值:
//   - error: 结束失败时的错误
func (hDC HDC) EndPage() error {
	r1, _, err := endPageProc.Call(uintptr(hDC))
	if r1 <= 0 {
		return err
	}
	return nil
}

// 图形模式常量
const (
	GM_COMPATIBLE int32 = 1
	GM_ADVANCED   int32 = 2
)

// SetGraphicsMode 设置设备上下文的图形模式。
// 参数:
//   - iMode: 图形模式（GM_COMPATIBLE 或 GM_ADVANCED）
//
// 返回值:
//   - error: 设置失败时的错误
func (hDC HDC) SetGraphicsMode(iMode int32) error {
	r1, _, err := setGraphicsModeProc.Call(uintptr(hDC), uintptr(iMode))
	if r1 == 0 {
		return err
	}
	return nil
}

// XFORM 是 Windows XFORM 结构体，表示仿射变换矩阵。
type XFORM struct {
	eM11 float32 // X 缩放
	eM12 float32 // 始终为零
	eM21 float32 // 始终为零
	eM22 float32 // Y 缩放
	eDx  float32 // X 偏移
	eDy  float32 // Y 偏移
}

// NewXFORM 创建缩放加偏移的 XFORM 变换矩阵。
// 参数:
//   - xScale: X 方向缩放
//   - yScale: Y 方向缩放
//   - xOffset: X 方向偏移
//   - yOffset: Y 方向偏移
//
// 返回值:
//   - *XFORM: 创建的变换矩阵
func NewXFORM(xScale, yScale, xOffset, yOffset float32) *XFORM {
	return &XFORM{xScale, 0, 0, yScale, xOffset, yOffset}
}

// SetWorldTransform 设置设备上下文的世界变换矩阵。
// 参数:
//   - xform: 变换矩阵
//
// 返回值:
//   - error: 设置失败时的错误
func (hDC HDC) SetWorldTransform(xform *XFORM) error {
	r1, _, err := setWorldTransformProc.Call(uintptr(hDC), uintptr(unsafe.Pointer(xform)))
	if r1 == 0 {
		if err == NO_ERROR {
			return fmt.Errorf("SetWorldTransform 调用失败；返回值 %d", int32(r1))
		}
		return err
	}
	return nil
}

// DeviceCapabilitiesInt32 查询设备能力的 int32 返回值。
// 参数:
//   - device: 设备名称
//   - port: 端口名称
//   - fwCapability: 能力常量（DC_* 值）
//
// 返回值:
//   - int32: 能力值
//   - error: 查询失败时的错误
func DeviceCapabilitiesInt32(device, port string, fwCapability uint16) (int32, error) {
	pDevice, err := syscall.UTF16PtrFromString(device)
	if err != nil {
		return 0, err
	}
	pPort, err := syscall.UTF16PtrFromString(port)
	if err != nil {
		return 0, err
	}

	r1, _, _ := deviceCapabilitiesProc.Call(uintptr(unsafe.Pointer(pDevice)), uintptr(unsafe.Pointer(pPort)), uintptr(fwCapability), 0, 0)
	return int32(r1), nil
}

// deviceCapabilities 是 DeviceCapabilities API 的底层调用，支持输出缓冲区。
// 参数:
//   - device: 设备名称
//   - port: 端口名称
//   - fwCapability: 能力常量
//   - pOutput: 输出缓冲区（可为 nil）
//
// 返回值:
//   - int32: 返回值（-1 表示不支持或出错）
//   - error: 调用失败时的错误
func deviceCapabilities(device, port string, fwCapability uint16, pOutput []byte) (int32, error) {
	pDevice, err := syscall.UTF16PtrFromString(device)
	if err != nil {
		return 0, err
	}
	pPort, err := syscall.UTF16PtrFromString(port)
	if err != nil {
		return 0, err
	}

	var r1 uintptr
	if pOutput == nil {
		r1, _, _ = deviceCapabilitiesProc.Call(uintptr(unsafe.Pointer(pDevice)), uintptr(unsafe.Pointer(pPort)), uintptr(fwCapability), 0, 0)
	} else {
		r1, _, _ = deviceCapabilitiesProc.Call(uintptr(unsafe.Pointer(pDevice)), uintptr(unsafe.Pointer(pPort)), uintptr(fwCapability), uintptr(unsafe.Pointer(&pOutput[0])), 0)
	}

	if int32(r1) == -1 {
		return 0, errors.New("DeviceCapabilities 调用了不支持的 capability，或发生错误")
	}
	return int32(r1), nil
}

// DeviceCapabilitiesStrings 查询设备能力返回的字符串列表。
// 参数:
//   - device: 设备名称
//   - port: 端口名称
//   - fwCapability: 能力常量（如 DC_PAPERNAMES）
//   - stringLength: 每个字符串的长度（字节数）
//
// 返回值:
//   - []string: 字符串列表
//   - error: 查询失败时的错误
func DeviceCapabilitiesStrings(device, port string, fwCapability uint16, stringLength int32) ([]string, error) {
	nString, err := deviceCapabilities(device, port, fwCapability, nil)
	if err != nil {
		return nil, err
	}

	if nString <= 0 {
		return []string{}, nil
	}

	pOutput := make([]byte, stringLength*uint16Size*nString)
	_, err = deviceCapabilities(device, port, fwCapability, pOutput)
	if err != nil {
		return nil, err
	}

	values := make([]string, 0, nString)
	for i := int32(0); i < nString; i++ {
		value := utf16PtrToString((*uint16)(unsafe.Pointer(&pOutput[i*stringLength])))
		values = append(values, value)
	}

	return values, nil
}

// 字节大小常量
const (
	uint16Size = 2
	int32Size  = 4
)

// DeviceCapabilitiesUint16Array 查询设备能力返回的 uint16 数组。
// 参数:
//   - device: 设备名称
//   - port: 端口名称
//   - fwCapability: 能力常量（如 DC_PAPERS）
//
// 返回值:
//   - []uint16: uint16 值数组
//   - error: 查询失败时的错误
func DeviceCapabilitiesUint16Array(device, port string, fwCapability uint16) ([]uint16, error) {
	nValue, err := deviceCapabilities(device, port, fwCapability, nil)
	if err != nil {
		return nil, err
	}

	if nValue <= 0 {
		return []uint16{}, nil
	}

	pOutput := make([]byte, uint16Size*nValue)
	_, err = deviceCapabilities(device, port, fwCapability, pOutput)
	if err != nil {
		return nil, err
	}

	values := make([]uint16, 0, nValue)
	for i := int32(0); i < nValue; i++ {
		value := *(*uint16)(unsafe.Pointer(&pOutput[i*uint16Size]))
		values = append(values, value)
	}

	return values, nil
}

// DeviceCapabilitiesInt32Pairs 查询设备能力返回的 int32 对数组（偶数个 int32）。
// 参数:
//   - device: 设备名称
//   - port: 端口名称
//   - fwCapability: 能力常量（如 DC_PAPERSIZE）
//
// 返回值:
//   - []int32: int32 值数组（每两个为一对）
//   - error: 查询失败时的错误
func DeviceCapabilitiesInt32Pairs(device, port string, fwCapability uint16) ([]int32, error) {
	nValue, err := deviceCapabilities(device, port, fwCapability, nil)
	if err != nil {
		return nil, err
	}

	if nValue <= 0 {
		return []int32{}, nil
	}

	pOutput := make([]byte, int32Size*2*nValue)
	_, err = deviceCapabilities(device, port, fwCapability, pOutput)
	if err != nil {
		return nil, err
	}

	values := make([]int32, 0, nValue*2)
	for i := int32(0); i < nValue*2; i++ {
		value := *(*int32)(unsafe.Pointer(&pOutput[i*int32Size]))
		values = append(values, value)
	}

	return values, nil
}

// DevMode.dmPaperSize 值（纸张尺寸常量）
const (
	DMPAPER_LETTER                        = 1
	DMPAPER_LETTERSMALL                   = 2
	DMPAPER_TABLOID                       = 3
	DMPAPER_LEDGER                        = 4
	DMPAPER_LEGAL                         = 5
	DMPAPER_STATEMENT                     = 6
	DMPAPER_EXECUTIVE                     = 7
	DMPAPER_A3                            = 8
	DMPAPER_A4                            = 9
	DMPAPER_A4SMALL                       = 10
	DMPAPER_A5                            = 11
	DMPAPER_B4                            = 12
	DMPAPER_B5                            = 13
	DMPAPER_FOLIO                         = 14
	DMPAPER_QUARTO                        = 15
	DMPAPER_10X14                         = 16
	DMPAPER_11X17                         = 17
	DMPAPER_NOTE                          = 18
	DMPAPER_ENV_9                         = 19
	DMPAPER_ENV_10                        = 20
	DMPAPER_ENV_11                        = 21
	DMPAPER_ENV_12                        = 22
	DMPAPER_ENV_14                        = 23
	DMPAPER_CSHEET                        = 24
	DMPAPER_DSHEET                        = 25
	DMPAPER_ESHEET                        = 26
	DMPAPER_ENV_DL                        = 27
	DMPAPER_ENV_C5                        = 28
	DMPAPER_ENV_C3                        = 29
	DMPAPER_ENV_C4                        = 30
	DMPAPER_ENV_C6                        = 31
	DMPAPER_ENV_C65                       = 32
	DMPAPER_ENV_B4                        = 33
	DMPAPER_ENV_B5                        = 34
	DMPAPER_ENV_B6                        = 35
	DMPAPER_ENV_ITALY                     = 36
	DMPAPER_ENV_MONARCH                   = 37
	DMPAPER_ENV_PERSONAL                  = 38
	DMPAPER_FANFOLD_US                    = 39
	DMPAPER_FANFOLD_STD_GERMAN            = 40
	DMPAPER_FANFOLD_LGL_GERMAN            = 41
	DMPAPER_ISO_B4                        = 42
	DMPAPER_JAPANESE_POSTCARD             = 43
	DMPAPER_9X11                          = 44
	DMPAPER_10X11                         = 45
	DMPAPER_15X11                         = 46
	DMPAPER_ENV_INVITE                    = 47
	DMPAPER_RESERVED_48                   = 48
	DMPAPER_RESERVED_49                   = 49
	DMPAPER_LETTER_EXTRA                  = 50
	DMPAPER_LEGAL_EXTRA                   = 51
	DMPAPER_TABLOID_EXTRA                 = 52
	DMPAPER_A4_EXTRA                      = 53
	DMPAPER_LETTER_TRANSVERSE             = 54
	DMPAPER_A4_TRANSVERSE                 = 55
	DMPAPER_LETTER_EXTRA_TRANSVERSE       = 56
	DMPAPER_A_PLUS                        = 57
	DMPAPER_B_PLUS                        = 58
	DMPAPER_LETTER_PLUS                   = 59
	DMPAPER_A4_PLUS                       = 60
	DMPAPER_A5_TRANSVERSE                 = 61
	DMPAPER_B5_TRANSVERSE                 = 62
	DMPAPER_A3_EXTRA                      = 63
	DMPAPER_A5_EXTRA                      = 64
	DMPAPER_B5_EXTRA                      = 65
	DMPAPER_A2                            = 66
	DMPAPER_A3_TRANSVERSE                 = 67
	DMPAPER_A3_EXTRA_TRANSVERSE           = 68
	DMPAPER_DBL_JAPANESE_POSTCARD         = 69
	DMPAPER_A6                            = 70
	DMPAPER_JENV_KAKU2                    = 71
	DMPAPER_JENV_KAKU3                    = 72
	DMPAPER_JENV_CHOU3                    = 73
	DMPAPER_JENV_CHOU4                    = 74
	DMPAPER_LETTER_ROTATED                = 75
	DMPAPER_A3_ROTATED                    = 76
	DMPAPER_A4_ROTATED                    = 77
	DMPAPER_A5_ROTATED                    = 78
	DMPAPER_B4_JIS_ROTATED                = 79
	DMPAPER_B5_JIS_ROTATED                = 80
	DMPAPER_JAPANESE_POSTCARD_ROTATED     = 81
	DMPAPER_DBL_JAPANESE_POSTCARD_ROTATED = 82
	DMPAPER_A6_ROTATED                    = 83
	DMPAPER_JENV_KAKU2_ROTATED            = 84
	DMPAPER_JENV_KAKU3_ROTATED            = 85
	DMPAPER_JENV_CHOU3_ROTATED            = 86
	DMPAPER_JENV_CHOU4_ROTATED            = 87
	DMPAPER_B6_JIS                        = 88
	DMPAPER_B6_JIS_ROTATED                = 89
	DMPAPER_12X11                         = 90
	DMPAPER_JENV_YOU4                     = 91
	DMPAPER_JENV_YOU4_ROTATED             = 92
	DMPAPER_P16K                          = 93
	DMPAPER_P32K                          = 94
	DMPAPER_P32KBIG                       = 95
	DMPAPER_PENV_1                        = 96
	DMPAPER_PENV_2                        = 97
	DMPAPER_PENV_3                        = 98
	DMPAPER_PENV_4                        = 99
	DMPAPER_PENV_5                        = 100
	DMPAPER_PENV_6                        = 101
	DMPAPER_PENV_7                        = 102
	DMPAPER_PENV_8                        = 103
	DMPAPER_PENV_9                        = 104
	DMPAPER_PENV_10                       = 105
	DMPAPER_P16K_ROTATED                  = 106
	DMPAPER_P32K_ROTATED                  = 107
	DMPAPER_P32KBIG_ROTATED               = 108
	DMPAPER_PENV_1_ROTATED                = 109
	DMPAPER_PENV_2_ROTATED                = 110
	DMPAPER_PENV_3_ROTATED                = 111
	DMPAPER_PENV_4_ROTATED                = 112
	DMPAPER_PENV_5_ROTATED                = 113
	DMPAPER_PENV_6_ROTATED                = 114
	DMPAPER_PENV_7_ROTATED                = 115
	DMPAPER_PENV_8_ROTATED                = 116
	DMPAPER_PENV_9_ROTATED                = 117
	DMPAPER_PENV_10_ROTATED               = 118
)

// RTLOSVersionInfo 是 RTL_OSVERSIONINFOEXW 结构体，用于获取 Windows 版本信息。
type RTLOSVersionInfo struct {
	dwOSVersionInfoSize uint32
	dwMajorVersion      uint32
	dwMinorVersion      uint32
	dwBuildNumber       uint32
	dwPlatformId        uint32

	// WCHAR szCSDVersion[128]
	szCSDVersion, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _ uint16
}

// GetWindowsVersion 通过 RtlGetVersion 获取 Windows 版本字符串。
// 返回值:
//   - 版本字符串（如 "10.0.19041" 或 "10.0.19041 Service Pack 1"）
func GetWindowsVersion() string {
	var osVersionInfo RTLOSVersionInfo
	osVersionInfo.dwOSVersionInfoSize = uint32(unsafe.Sizeof(osVersionInfo))
	r1, _, _ := rtlGetVersionProc.Call(uintptr(unsafe.Pointer(&osVersionInfo)))
	if r1 != 0 {
		// 此信息不重要，返回"未知"即可
		return "未知（错误）"
	}

	version := fmt.Sprintf("%d.%d.%d", osVersionInfo.dwMajorVersion, osVersionInfo.dwMinorVersion, osVersionInfo.dwBuildNumber)

	servicePackVersion := utf16PtrToString((*uint16)(&osVersionInfo.szCSDVersion))
	if servicePackVersion != "" {
		version = fmt.Sprintf("%s %s", version, servicePackVersion)
	}

	return version
}

// GUID 表示 Windows GUID 结构体。
type GUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

// PRINTERS_DEVICE_CLASS 是打印机设备接口类的 GUID。
var PRINTERS_DEVICE_CLASS = GUID{
	0x4d36e979,
	0xe325,
	0x11ce,
	[8]byte{0xbf, 0xc1, 0x08, 0x00, 0x2b, 0xe1, 0x03, 0x18},
}

// DevBroadcastDevinterface 是 DEV_BROADCAST_DEVICEINTERFACE 结构体，用于设备通知。
type DevBroadcastDevinterface struct {
	dwSize       uint32
	dwDeviceType uint32
	dwReserved   uint32
	classGuid    GUID
	szName       uint16
}

// 设备通知常量
const (
	DEVICE_NOTIFY_SERVICE_HANDLE        = 1
	DEVICE_NOTIFY_ALL_INTERFACE_CLASSES = 4

	DBT_DEVTYP_DEVICEINTERFACE = 5
)

// RegisterDeviceNotification 注册设备通知以监控打印机变化。
// 参数:
//   - handle: Windows 服务句柄
//
// 返回值:
//   - error: 注册失败时的错误
func RegisterDeviceNotification(handle windows.Handle) error {

	var notificationFilter DevBroadcastDevinterface
	notificationFilter.dwSize = uint32(unsafe.Sizeof(notificationFilter))
	notificationFilter.dwDeviceType = DBT_DEVTYP_DEVICEINTERFACE
	notificationFilter.dwReserved = 0
	// BUG(pastarmovj): 此类 GUID 暂被忽略。需确定正确的 GUID。
	notificationFilter.classGuid = PRINTERS_DEVICE_CLASS
	notificationFilter.szName = 0

	r1, _, err := registerDeviceNotificationProc.Call(uintptr(handle), uintptr(unsafe.Pointer(&notificationFilter)), DEVICE_NOTIFY_SERVICE_HANDLE|DEVICE_NOTIFY_ALL_INTERFACE_CLASSES)
	if r1 == 0 {
		return err
	}
	return nil
}

// RECT 是 Windows RECT 结构体，坐标为逻辑单位。
type RECT struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

// HENHMETAFILE 是增强图元文件句柄。
type HENHMETAFILE uintptr

// GetEnhMetaFile 从文件加载增强图元文件并返回句柄。
// 参数:
//   - fileName: 图元文件路径
//
// 返回值:
//   - HENHMETAFILE: 图元文件句柄
//   - error: 加载失败时的错误
func GetEnhMetaFile(fileName string) (HENHMETAFILE, error) {
	pFileName, err := syscall.UTF16PtrFromString(fileName)
	if err != nil {
		return 0, err
	}
	r1, _, err := getEnhMetaFileProc.Call(uintptr(unsafe.Pointer(pFileName)))
	if r1 == 0 {
		return 0, err
	}
	return HENHMETAFILE(r1), nil
}

// DeleteEnhMetaFile 删除增强图元文件句柄。
// 返回值:
//   - error: 删除失败时的错误
func (hemf *HENHMETAFILE) DeleteEnhMetaFile() error {
	r1, _, err := deleteEnhMetaFileProc.Call(uintptr(*hemf))
	if r1 == 0 {
		return err
	}
	*hemf = 0
	return nil
}

// PlayEnhMetaFile 将增强图元文件播放到 DC，缩放以适应 rect
// （rect 使用 DC 当前的逻辑坐标系）。
// 参数:
//   - hemf: 图元文件句柄
//   - rect: 目标矩形
//
// 返回值:
//   - error: 播放失败时的错误
func (hDC HDC) PlayEnhMetaFile(hemf HENHMETAFILE, rect *RECT) error {
	r1, _, err := playEnhMetaFileProc.Call(uintptr(hDC), uintptr(hemf), uintptr(unsafe.Pointer(rect)))
	if r1 == 0 {
		return err
	}
	return nil
}

// DocInfo1 是 DOC_INFO_1 结构体，用于 StartDocPrinter 描述后台作业。
// pDatatype 通常为 "RAW" 用于直通（如 PostScript）。
type DocInfo1 struct {
	pDocName    *uint16
	pOutputFile *uint16
	pDatatype   *uint16
}

// StartDocPrinter 在后台打印处理上启动打印作业并返回作业 ID。
// 参数:
//   - level: 信息级别
//   - docInfo: 文档信息
//
// 返回值:
//   - uint32: 作业 ID
//   - error: 启动失败时的错误
func (hPrinter HANDLE) StartDocPrinter(level uint32, docInfo *DocInfo1) (uint32, error) {
	r1, _, err := startDocPrinterProc.Call(uintptr(hPrinter), uintptr(level), uintptr(unsafe.Pointer(docInfo)))
	if r1 == 0 {
		return 0, err
	}
	return uint32(r1), nil
}

// WritePrinter 向打印机写入数据字节。
// 参数:
//   - data: 要写入的数据
//
// 返回值:
//   - uint32: 实际写入的字节数
//   - error: 写入失败时的错误
func (hPrinter HANDLE) WritePrinter(data []byte) (uint32, error) {
	var written uint32
	r1, _, err := writePrinterProc.Call(uintptr(hPrinter), uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), uintptr(unsafe.Pointer(&written)))
	if r1 == 0 {
		return 0, err
	}
	return written, nil
}

// EndDocPrinter 结束通过 StartDocPrinter 启动的打印作业。
// 返回值:
//   - error: 结束失败时的错误
func (hPrinter HANDLE) EndDocPrinter() error {
	r1, _, err := endDocPrinterProc.Call(uintptr(hPrinter))
	if r1 == 0 {
		return err
	}
	return nil
}
