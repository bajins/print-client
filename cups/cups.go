//go:build linux || darwin || freebsd
// +build linux darwin freebsd

// 文件名: cups.go
// 包名: cups
// 描述: 本文件实现 CUPS 打印系统与 Go 之间的接口层，核心逻辑包括打印机查询、作业状态获取、
//
//	打印作业提交、IPP 属性转换以及系统标签管理。
package cups

/*
#cgo LDFLAGS: -lcups
#include "cups.h"
*/
import "C"
import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"print-client/cdd"
	"print-client/lib"
	"print-client/log"
)

const (
	// CUPS "URL" 长度始终小于 40。例如: /job/1234567
	urlMaxLength = 100

	// CUPS 用于描述打印机的属性。
	attrCUPSVersion                   = "cups-version"
	attrCopiesDefault                 = "copies-default"
	attrCopiesSupported               = "copies-supported"
	attrDeviceURI                     = "device-uri"
	attrDocumentFormatSupported       = "document-format-supported"
	attrMarkerLevels                  = "marker-levels"
	attrMarkerNames                   = "marker-names"
	attrMarkerTypes                   = "marker-types"
	attrNumberUpDefault               = "number-up-default"
	attrNumberUpSupported             = "number-up-supported"
	attrOrientationRequestedDefault   = "orientation-requested-default"
	attrOrientationRequestedSupported = "orientation-requested-supported"
	attrPDFVersionsSupported          = "pdf-versions-supported"
	attrPrintColorModeDefault         = "print-color-mode-default"
	attrPrintColorModeSupported       = "print-color-mode-supported"
	attrPrinterInfo                   = "printer-info"
	attrPrinterName                   = "printer-name"
	attrPrinterState                  = "printer-state"
	attrPrinterStateReasons           = "printer-state-reasons"
	attrPrinterUUID                   = "printer-uuid"

	// 客户端用于向 CUPS 描述打印作业的属性。
	attrCopies               = "copies"
	attrCollate              = "collate"
	attrFalse                = "false"
	attrFitToPage            = "fit-to-page"
	attrMediaBottomMargin    = "media-bottom-margin"
	attrMediaLeftMargin      = "media-left-margin"
	attrMediaRightMargin     = "media-right-margin"
	attrMediaTopMargin       = "media-top-margin"
	attrNormal               = "normal"
	attrNumberUp             = "number-up"
	attrOrientationRequested = "orientation-requested"
	attrOutputOrder          = "outputorder"
	attrPrintColorMode       = "print-color-mode"
	attrReverse              = "reverse"
	attrTrue                 = "true"

	// CUPS 用于描述作业状态的属性。
	attrJobMediaSheetsCompleted = "job-media-sheets-completed"
	attrJobState                = "job-state"
)

var (
	// 必需的打印机属性列表。
	requiredPrinterAttributes []string = []string{
		attrCopiesDefault,
		attrCopiesSupported,
		attrDeviceURI,
		attrDocumentFormatSupported,
		attrMarkerLevels,
		attrMarkerNames,
		attrMarkerTypes,
		attrNumberUpDefault,
		attrNumberUpSupported,
		attrOrientationRequestedDefault,
		attrOrientationRequestedSupported,
		attrPDFVersionsSupported,
		attrPrintColorModeDefault,
		attrPrintColorModeSupported,
		attrPrinterInfo,
		attrPrinterName,
		attrPrinterState,
		attrPrinterStateReasons,
		attrPrinterUUID,
	}

	// 作业属性列表。
	jobAttributes []string = []string{
		attrJobState,
		attrJobMediaSheetsCompleted,
	}

	// cupsPDS 表示 CUPS 始终提供的打印机描述能力。
	cupsPDS = cdd.PrinterDescriptionSection{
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
		ReverseOrder: &cdd.ReverseOrder{Default: false},
		Collate:      &cdd.Collate{Default: true},
	}
)

// CUPS 表示 Go 与 CUPS API 之间的接口。
type CUPS struct {
	cc                    *cupsCore
	pc                    *ppdCache
	infoToDisplayName     bool
	prefixJobIDToJobTitle bool
	displayNamePrefix     string
	printerAttributes     []string
	systemTags            map[string]string
	printerBlacklist      map[string]interface{}
	printerWhitelist      map[string]interface{}
	ignoreRawPrinters     bool
	ignoreClassPrinters   bool
}

// NewCUPS 创建一个新的 CUPS 实例。
// 参数:
//   - infoToDisplayName: 是否使用 printer-info 作为显示名称
//   - prefixJobIDToJobTitle: 是否在作业标题前添加作业 ID 前缀
//   - displayNamePrefix: 显示名称前缀
//   - printerAttributes: 要查询的打印机属性列表
//   - vendorPPDOptions: 厂商 PPD 选项列表
//   - maxConnections: 最大连接数
//   - connectTimeout: 连接超时时间
//   - printerBlacklist: 打印机黑名单
//   - printerWhitelist: 打印机白名单
//   - ignoreRawPrinters: 是否忽略原始打印机
//   - ignoreClassPrinters: 是否忽略类打印机
//
// 返回值:
//   - *CUPS: 新创建的 CUPS 实例
//   - error: 初始化过程中的错误
func NewCUPS(infoToDisplayName, prefixJobIDToJobTitle bool, displayNamePrefix string,
	printerAttributes, vendorPPDOptions []string, maxConnections uint, connectTimeout time.Duration,
	printerBlacklist, printerWhitelist []string, ignoreRawPrinters bool, ignoreClassPrinters bool) (*CUPS, error) {
	if err := checkPrinterAttributes(printerAttributes); err != nil {
		return nil, err
	}

	cc, err := newCUPSCore(maxConnections, connectTimeout)
	if err != nil {
		return nil, err
	}
	pc := newPPDCache(cc, vendorPPDOptions)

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

	c := &CUPS{
		cc:                  cc,
		pc:                  pc,
		infoToDisplayName:   infoToDisplayName,
		displayNamePrefix:   displayNamePrefix,
		printerAttributes:   printerAttributes,
		systemTags:          systemTags,
		printerBlacklist:    pb,
		printerWhitelist:    pw,
		ignoreRawPrinters:   ignoreRawPrinters,
		ignoreClassPrinters: ignoreClassPrinters,
	}

	return c, nil
}

// Quit 释放 CUPS 实例占用的资源。
func (c *CUPS) Quit() {
	c.pc.quit()
}

// ConnQtyOpen 获取当前打开的 CUPS 连接数量。
func (c *CUPS) ConnQtyOpen() uint {
	return c.cc.connQtyOpen()
}

// ConnQtyMax 获取最大 CUPS 连接数量。
func (c *CUPS) ConnQtyMax() uint {
	return c.cc.connQtyMax()
}

// GetPrinters 获取 CUPS 服务器上发现的所有打印机。
func (c *CUPS) GetPrinters() ([]lib.Printer, error) {
	pa := C.newArrayOfStrings(C.int(len(c.printerAttributes)))
	defer C.freeStringArrayAndStrings(pa, C.int(len(c.printerAttributes)))
	for i, a := range c.printerAttributes {
		C.setStringArrayValue(pa, C.int(i), C.CString(a))
	}

	response, err := c.cc.getPrinters(pa, C.int(len(c.printerAttributes)))
	if err != nil {
		return nil, err
	}

	// cupsDoRequest() 返回的 ipp_t 指针需要显式释放。
	defer C.ippDelete(response)

	if C.getIPPRequestStatusCode(response) == C.IPP_STATUS_ERROR_NOT_FOUND {
		// 没有打印机时的正常错误。
		return make([]lib.Printer, 0), nil
	}

	printers := c.responseToPrinters(response)

	if c.ignoreRawPrinters {
		printers = filterRawPrinters(printers)
	}
	if c.ignoreClassPrinters {
		printers = filterClassPrinters(printers)
	}
	printers = c.addPPDDescriptionToPrinters(printers)
	printers = addStaticDescriptionToPrinters(printers)
	printers = c.addSystemTagsToPrinters(printers)

	return printers, nil
}

// responseToPrinters 将 C.ipp_t 响应转换为 lib.Printer 切片。
// 参数:
//   - response: CUPS IPP 响应指针
//
// 返回值:
//   - []lib.Printer: 解析后的打印机列表
func (c *CUPS) responseToPrinters(response *C.ipp_t) []lib.Printer {
	printers := make([]lib.Printer, 0, 1)

	for a := C.getFirstAttribute(response); a != nil; a = C.getNextAttribute(response, a) {
		if C.getAttributeGroupTag(a) != C.IPP_TAG_PRINTER {
			continue
		}

		attributes := make([]*C.ipp_attribute_t, 0, C.int(len(c.printerAttributes)))
		for ; a != nil && C.getAttributeGroupTag(a) == C.IPP_TAG_PRINTER; a = C.getNextAttribute(response, a) {
			attributes = append(attributes, a)
		}
		mAttributes := attributesToMap(attributes)
		pds, pss, name, defaultDisplayName, uuid, tags := translateAttrs(mAttributes)

		// 获取到打印机名称后检查黑白名单，避免对排除的打印机进行不必要的处理。
		if _, exists := c.printerBlacklist[name]; exists {
			log.Debugf("忽略黑名单打印机 %s", name)
			if a == nil {
				break
			}
			continue
		}
		if len(c.printerWhitelist) != 0 {
			if _, exists := c.printerWhitelist[name]; !exists {
				log.Debugf("忽略非白名单打印机 %s", name)
				if a == nil {
					break
				}
				continue
			}
		}

		if !c.infoToDisplayName || defaultDisplayName == "" {
			defaultDisplayName = name
		}
		defaultDisplayName = c.displayNamePrefix + defaultDisplayName
		p := lib.Printer{
			Name:               name,
			DefaultDisplayName: defaultDisplayName,
			UUID:               uuid,
			State:              pss,
			Description:        pds,
			Tags:               tags,
		}

		printers = append(printers, p)
		if a == nil {
			break
		}
	}

	return printers
}

// filterClassPrinters 从切片中移除类打印机。
func filterClassPrinters(printers []lib.Printer) []lib.Printer {
	result := make([]lib.Printer, 0, len(printers))
	for i := range printers {
		if !lib.PrinterIsClass(printers[i]) {
			result = append(result, printers[i])
		}
	}
	return result
}

// filterRawPrinters 从切片中移除原始打印机。
func filterRawPrinters(printers []lib.Printer) []lib.Printer {
	result := make([]lib.Printer, 0, len(printers))
	for i := range printers {
		if !lib.PrinterIsRaw(printers[i]) {
			result = append(result, printers[i])
		}
	}
	return result
}

// addPPDDescriptionToPrinters 并发获取打印机的描述、PPD 哈希、制造商和型号信息。
// 这些字段均来源于 PPD。
func (c *CUPS) addPPDDescriptionToPrinters(printers []lib.Printer) []lib.Printer {
	var wg sync.WaitGroup
	ch := make(chan *lib.Printer, len(printers))

	for i := range printers {
		wg.Add(1)
		go func(p *lib.Printer) {
			if description, manufacturer, model, duplexMap, err := c.pc.getPPDCacheEntry(p.Name); err == nil {
				p.Description.Absorb(description)
				p.Manufacturer = manufacturer
				p.Model = model
				if duplexMap != nil {
					p.DuplexMap = duplexMap
				}
				ch <- p
			} else {
				log.ErrorPrinter(p.Name, err)
			}
			wg.Done()
		}(&printers[i])
	}

	wg.Wait()
	close(ch)

	result := make([]lib.Printer, 0, len(ch))
	for printer := range ch {
		result = append(result, *printer)
	}

	return result
}

// addStaticDescriptionToPrinters 为所有打印机添加通用的静态描述信息。
func addStaticDescriptionToPrinters(printers []lib.Printer) []lib.Printer {
	for i := range printers {
		printers[i].ClientVersion = lib.ShortName
		printers[i].Description.Absorb(&cupsPDS)
	}
	return printers
}

// addSystemTagsToPrinters 为打印机添加系统标签。
func (c *CUPS) addSystemTagsToPrinters(printers []lib.Printer) []lib.Printer {
	for i := range printers {
		for k, v := range c.systemTags {
			printers[i].Tags[k] = v
		}
	}
	return printers
}

// uname 返回类似 Unix uname 命令的字符串：
// 系统名、节点名、版本号、发行版本、硬件架构
// 返回值:
//   - sysname: 系统名
//   - nodename: 节点名
//   - release: 发行版本
//   - version: 版本号
//   - machine: 硬件架构
//   - error: 调用错误
func uname() (string, string, string, string, string, error) {
	var name C.struct_utsname
	_, err := C.uname(&name)
	if err != nil {
		var errno syscall.Errno = err.(syscall.Errno)
		return "", "", "", "", "", fmt.Errorf("调用 uname 失败: %s", errno)
	}

	return C.GoString(&name.sysname[0]), C.GoString(&name.nodename[0]),
		C.GoString(&name.release[0]), C.GoString(&name.version[0]),
		C.GoString(&name.machine[0]), nil
}

// getSystemTags 获取系统标签信息。
// 返回值:
//   - map[string]string: 系统标签键值对
//   - error: 获取过程中的错误
func getSystemTags() (map[string]string, error) {
	tags := make(map[string]string)

	tags["client-version"] = lib.BuildDate
	hostname, err := os.Hostname()
	if err == nil {
		tags["system-hostname"] = hostname
	}
	tags["system-arch"] = runtime.GOARCH
	tags["system-golang-version"] = runtime.Version()
	sysname, nodename, release, version, machine, err := uname()
	if err != nil {
		return nil, fmt.Errorf("CUPS 初始化时调用 uname 失败: %s", err)
	}

	tags["system-uname-sysname"] = sysname
	tags["system-uname-nodename"] = nodename
	tags["system-uname-release"] = release
	tags["system-uname-version"] = version
	tags["system-uname-machine"] = machine

	tags["client-cups-lib-version"] = fmt.Sprintf("%d.%d.%d",
		C.CUPS_VERSION_MAJOR, C.CUPS_VERSION_MINOR, C.CUPS_VERSION_PATCH)

	return tags, nil
}

// RemoveCachedPPD 从缓存中移除指定打印机的 PPD。
// 参数:
//   - printername: 打印机名称
func (c *CUPS) RemoveCachedPPD(printername string) {
	c.pc.removePPD(printername)
}

// GetJobState 获取指定作业 ID 的当前状态。
// 参数:
//   - _: 打印机名称（CUPS 不使用此参数）
//   - jobID: 作业 ID
//
// 返回值:
//   - *cdd.PrintJobStateDiff: 作业状态差异
//   - error: 查询过程中的错误
func (c *CUPS) GetJobState(_ string, jobID uint32) (*cdd.PrintJobStateDiff, error) {
	ja := C.newArrayOfStrings(C.int(len(jobAttributes)))
	defer C.freeStringArrayAndStrings(ja, C.int(len(jobAttributes)))
	for i, attribute := range jobAttributes {
		C.setStringArrayValue(ja, C.int(i), C.CString(attribute))
	}

	response, err := c.cc.getJobAttributes(C.int(jobID), ja)
	if err != nil {
		return nil, err
	}

	// cupsDoRequest() 返回的 ipp_t 指针需要显式释放。
	defer C.ippDelete(response)

	s := C.ippFindAttribute(response, C.JOB_STATE, C.IPP_TAG_ENUM)
	state := int32(C.getAttributeIntegerValue(s, C.int(0)))

	return convertJobState(state), nil
}

// convertJobState 将 CUPS 作业状态转换为 cdd.PrintJobStateDiff。
// 参数:
//   - cupsState: CUPS 作业状态码
//
// 返回值:
//   - *cdd.PrintJobStateDiff: 转换后的作业状态差异
func convertJobState(cupsState int32) *cdd.PrintJobStateDiff {
	var state cdd.PrintJobStateDiff

	switch cupsState {
	case 3, 4, 5: // PENDING, HELD, PROCESSING
		state.State = &cdd.JobState{Type: cdd.JobStateInProgress}
	case 6: // STOPPED
		state.State = &cdd.JobState{
			Type:              cdd.JobStateStopped,
			DeviceActionCause: &cdd.DeviceActionCause{ErrorCode: cdd.DeviceActionCauseOther},
		}
	case 7: // CANCELED
		state.State = &cdd.JobState{
			Type:            cdd.JobStateAborted,
			UserActionCause: &cdd.UserActionCause{ActionCode: cdd.UserActionCauseCanceled},
		}
	case 8: // ABORTED
		state.State = &cdd.JobState{
			Type:              cdd.JobStateAborted,
			DeviceActionCause: &cdd.DeviceActionCause{ErrorCode: cdd.DeviceActionCausePrintFailure},
		}
	case 9: // COMPLETED
		state.State = &cdd.JobState{Type: cdd.JobStateDone}
	}

	return &state
}

// Print 向指定打印机发送新的打印作业，返回作业 ID。
// 参数:
//   - printer: 目标打印机
//   - filename: 要打印的文件名
//   - title: 作业标题
//   - user: 用户名
//   - jobID: 作业 ID
//   - contentType: 内容类型
//   - ticket: 作业票据
//
// 返回值:
//   - uint32: CUPS 作业 ID
//   - error: 打印过程中的错误
func (c *CUPS) Print(printer *lib.Printer, filename, title, user, jobID, contentType string, ticket *cdd.JobTicket) (uint32, error) {
	printer.NativeJobSemaphore.Acquire()
	defer printer.NativeJobSemaphore.Release()

	pn := C.CString(printer.Name)
	defer C.free(unsafe.Pointer(pn))
	fn := C.CString(filename)
	defer C.free(unsafe.Pointer(fn))
	var t *C.char

	if c.prefixJobIDToJobTitle {
		title = fmt.Sprintf("job:%s %s", jobID, title)
	}
	// CUPS 作业标题最长 255 个字符
	if len(title) > 255 {
		t = C.CString(title[:255])
	} else {
		t = C.CString(title)
	}
	defer C.free(unsafe.Pointer(t))

	options, err := translateTicket(printer, ticket)
	if err != nil {
		return 0, err
	}
	numOptions := C.int(0)
	var o *C.cups_option_t = nil
	for key, value := range options {
		k, v := C.CString(key), C.CString(value)
		numOptions = C.cupsAddOption(k, v, numOptions, &o)
		C.free(unsafe.Pointer(k))
		C.free(unsafe.Pointer(v))
	}
	defer C.cupsFreeOptions(numOptions, o)

	u := C.CString(user)
	defer C.free(unsafe.Pointer(u))

	cupsJobID, err := c.cc.printFile(u, pn, fn, t, numOptions, o)
	if err != nil {
		return 0, err
	}

	return uint32(cupsJobID), nil
}

// convertIPPDateToTime 将 RFC 2579 日期格式转换为 time.Time 对象。
// 参数:
//   - date: IPP 日期字节数组指针
//
// 返回值:
//   - time.Time: 转换后的时间
func convertIPPDateToTime(date *C.ipp_uchar_t) time.Time {
	r := bytes.NewReader(C.GoBytes(unsafe.Pointer(date), 11))
	var year uint16
	var month, day, hour, min, sec, dsec uint8
	binary.Read(r, binary.BigEndian, &year)
	binary.Read(r, binary.BigEndian, &month)
	binary.Read(r, binary.BigEndian, &day)
	binary.Read(r, binary.BigEndian, &hour)
	binary.Read(r, binary.BigEndian, &min)
	binary.Read(r, binary.BigEndian, &sec)
	binary.Read(r, binary.BigEndian, &dsec)

	var utcDirection, utcHour, utcMin uint8
	binary.Read(r, binary.BigEndian, &utcDirection)
	binary.Read(r, binary.BigEndian, &utcHour)
	binary.Read(r, binary.BigEndian, &utcMin)

	var utcOffset time.Duration
	utcOffset += time.Duration(utcHour) * time.Hour
	utcOffset += time.Duration(utcMin) * time.Minute
	var loc *time.Location
	if utcDirection == '-' {
		loc = time.FixedZone("", -int(utcOffset.Seconds()))
	} else {
		loc = time.FixedZone("", int(utcOffset.Seconds()))
	}

	nsec := int(dsec) * 100 * int(time.Millisecond)

	return time.Date(int(year), time.Month(month), int(day), int(hour), int(min), int(sec), nsec, loc)
}

// attributesToMap 将 C.ipp_attribute_t 切片转换为字符串映射。
// 参数:
//   - attributes: IPP 属性切片
//
// 返回值:
//   - map[string][]string: 属性名到值列表的映射
func attributesToMap(attributes []*C.ipp_attribute_t) map[string][]string {
	m := make(map[string][]string)

	for _, a := range attributes {
		key := C.GoString(C.getAttributeName(a))
		count := int(C.getAttributeCount(a))
		values := make([]string, count)

		switch C.getAttributeValueTag(a) {
		case C.IPP_TAG_NOVALUE, C.IPP_TAG_NOTSETTABLE:
			// 无值即无内容。

		case C.IPP_TAG_INTEGER, C.IPP_TAG_ENUM:
			for i := 0; i < count; i++ {
				values[i] = strconv.FormatInt(int64(C.getAttributeIntegerValue(a, C.int(i))), 10)
			}

		case C.IPP_TAG_BOOLEAN:
			for i := 0; i < count; i++ {
				if int(C.getAttributeIntegerValue(a, C.int(i))) == 0 {
					values[i] = "false"
				} else {
					values[i] = "true"
				}
			}

		case C.IPP_TAG_TEXTLANG, C.IPP_TAG_NAMELANG, C.IPP_TAG_TEXT, C.IPP_TAG_NAME, C.IPP_TAG_KEYWORD, C.IPP_TAG_URI, C.IPP_TAG_URISCHEME, C.IPP_TAG_CHARSET, C.IPP_TAG_LANGUAGE, C.IPP_TAG_MIMETYPE:
			for i := 0; i < count; i++ {
				values[i] = C.GoString(C.getAttributeStringValue(a, C.int(i)))
			}

		case C.IPP_TAG_DATE:
			for i := 0; i < count; i++ {
				date := C.getAttributeDateValue(a, C.int(i))
				t := convertIPPDateToTime(date)
				values[i] = strconv.FormatInt(t.Unix(), 10)
			}

		case C.IPP_TAG_RESOLUTION:
			for i := 0; i < count; i++ {
				xres, yres := C.int(0), C.int(0)
				C.getAttributeValueResolution(a, C.int(i), &xres, &yres)
				values[i] = fmt.Sprintf("%dx%dppi", int(xres), int(yres))
			}

		case C.IPP_TAG_RANGE:
			for i := 0; i < count; i++ {
				upper, lower := C.int(0), C.int(0)
				C.getAttributeValueRange(a, C.int(i), &lower, &upper)
				values[i] = fmt.Sprintf("%d~%d", int(lower), int(upper))
			}

		default:
			if count > 0 {
				values = []string{"unknown or unsupported type"}
			}
		}

		if len(values) == 1 && (values[0] == "none" || len(values[0]) == 0) {
			values = []string{}
		}
		m[key] = values
	}

	return m
}

// contains 检查字符串切片中是否包含指定字符串。
func contains(haystack []string, needle string) bool {
	for _, h := range haystack {
		if needle == h {
			return true
		}
	}
	return false
}

// findMissing 查找 needles 中不存在于 haystack 的字符串。
func findMissing(haystack, needles []string) []string {
	missing := make([]string, 0)
	for _, n := range needles {
		if !contains(haystack, n) {
			missing = append(missing, n)
		}
	}
	return missing
}

// checkPrinterAttributes 检查打印机属性列表是否包含所有必需属性。
// 参数:
//   - printerAttributes: 配置的打印机属性列表
//
// 返回值:
//   - error: 缺少必需属性时返回错误
func checkPrinterAttributes(printerAttributes []string) error {
	if !contains(printerAttributes, "all") {
		missing := findMissing(printerAttributes, requiredPrinterAttributes)
		if len(missing) > 0 {
			return fmt.Errorf("配置文件中缺少打印机属性: %s",
				strings.Join(missing, ","))
		}
	}

	return nil
}

// 以下函数与 CUPS 打印无关，但为满足 NativePrintSystem 接口而必须实现。

// ReleaseJob 释放作业（CUPS 不需要此操作）。
func (c *CUPS) ReleaseJob(printerName string, jobID uint32) error {
	return nil
}
