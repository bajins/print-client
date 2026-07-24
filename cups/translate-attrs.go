//go:build linux || darwin || freebsd
// +build linux darwin freebsd

// 文件名: translate-attrs.go
// 包名: cups
// 描述: 本文件实现 CUPS 属性到 CDD 数据结构的转换，核心逻辑包括打印机描述、状态、
//
//	标记（耗材）、页面方向、份数、颜色、每张页数和支持内容类型的属性转换。
package cups

import (
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"print-client/cdd"
	"print-client/log"
)

// translateAttrs 从 CUPS 属性映射中提取 PrinterDescriptionSection、PrinterStateSection、
// 打印机名称、默认显示名称、UUID 和标签。
// 参数:
//   - printerTags: CUPS 属性键值映射
//
// 返回值:
//   - *cdd.PrinterDescriptionSection: 打印机描述
//   - *cdd.PrinterStateSection: 打印机状态
//   - string: 打印机名称
//   - string: 默认显示名称
//   - string: UUID
//   - map[string]string: 标签映射
func translateAttrs(printerTags map[string][]string) (*cdd.PrinterDescriptionSection, *cdd.PrinterStateSection, string, string, string, map[string]string) {
	var name, info string
	if n, ok := printerTags[attrPrinterName]; ok && len(n) > 0 {
		name = n[0]
	}
	if i, ok := printerTags[attrPrinterInfo]; ok && len(i) > 0 {
		info = i[0]
	}
	uuid := getUUID(printerTags)

	var desc = cdd.PrinterDescriptionSection{VendorCapability: &[]cdd.VendorCapability{}}
	var state cdd.PrinterStateSection

	desc.SupportedContentType = convertSupportedContentType(printerTags)
	desc.Marker, state.MarkerState = convertMarkers(printerTags)
	desc.PageOrientation = convertPageOrientation(printerTags)
	desc.Copies = convertCopies(printerTags)
	desc.Color = convertColorAttrs(printerTags)
	if vc := convertPagesPerSheet(printerTags); vc != nil {
		*desc.VendorCapability = append(*desc.VendorCapability, *vc)
	}

	state.State = getState(printerTags)
	state.VendorState = getVendorState(printerTags)

	tags := make(map[string]string, len(printerTags))
	for k, v := range printerTags {
		tags[k] = strings.Join(v, ",")
	}

	return &desc, &state, name, info, uuid, tags
}

// getUUID 从打印机属性中提取 UUID。
// 参数:
//   - printerTags: CUPS 属性键值映射
//
// 返回值:
//   - string: UUID 字符串
func getUUID(printerTags map[string][]string) string {
	var uuid string
	if u, ok := printerTags[attrPrinterUUID]; ok {
		uuid = u[0]
		uuid = strings.TrimPrefix(uuid, "urn:")
		uuid = strings.TrimPrefix(uuid, "uuid:")
	} else if u, ok := printerTags[attrPrinterName]; ok {
		// CUPS < 1.5 不发送 printer-uuid 属性。
		uuid = u[0]
	}
	return uuid
}

// getState 从打印机属性中提取设备状态。
// 参数:
//   - printerTags: CUPS 属性键值映射
//
// 返回值:
//   - cdd.DeviceStateType: 设备状态类型
func getState(printerTags map[string][]string) cdd.DeviceStateType {
	// 某些 CUPS 后端（如 usb-darwin）在打印机离线/断开时
	// 向 printer-state-reasons 添加 offline-report
	reasons, exists := printerTags[attrPrinterStateReasons]
	if exists && len(reasons) > 0 {
		for _, reason := range reasons {
			if reason == "offline-report" {
				return cdd.DeviceStateStopped
			}
		}
	}

	if s, ok := printerTags[attrPrinterState]; ok {
		switch s[0] {
		case "3":
			return cdd.DeviceStateIdle
		case "4":
			return cdd.DeviceStateProcessing
		case "5":
			return cdd.DeviceStateStopped
		default:
			return cdd.DeviceStateIdle
		}
	}
	return cdd.DeviceStateIdle
}

// getVendorState 从打印机属性中提取厂商状态。
// 参数:
//   - printerTags: CUPS 属性键值映射
//
// 返回值:
//   - *cdd.VendorState: 厂商状态
func getVendorState(printerTags map[string][]string) *cdd.VendorState {
	reasons, exists := printerTags[attrPrinterStateReasons]
	if !exists || len(reasons) < 1 {
		return nil
	}

	sort.Strings(reasons)
	vendorState := &cdd.VendorState{Item: make([]cdd.VendorStateItem, len(reasons))}
	for i, reason := range reasons {
		vs := cdd.VendorStateItem{DescriptionLocalized: cdd.NewLocalizedString(reason)}
		if strings.HasSuffix(reason, "-error") {
			vs.State = cdd.VendorStateError
		} else if strings.HasSuffix(reason, "-warning") {
			vs.State = cdd.VendorStateWarning
		} else if strings.HasSuffix(reason, "-report") {
			vs.State = cdd.VendorStateInfo
		} else {
			vs.State = cdd.VendorStateError
		}
		vendorState.Item[i] = vs
	}

	return vendorState
}

// getAdobeVersionRange 从支持的 PDF 版本列表中提取 Adobe 版本范围。
// 参数:
//   - pdfVersionsSupported: 支持的 PDF 版本列表
//
// 返回值:
//   - string: 最小版本
//   - string: 最大版本
func getAdobeVersionRange(pdfVersionsSupported []string) (string, string) {
	var min, max string
	for _, pdfVersion := range pdfVersionsSupported {
		var v string
		if _, err := fmt.Sscanf(pdfVersion, "adobe-%s", &v); err != nil || len(v) < 1 {
			continue
		}
		if min == "" || v < min {
			min = v
		}
		if max == "" || v > max {
			max = v
		}
	}
	return min, max
}

// CUPS 可以接受一些不安全的类型（如 application/x-perl），因此限制为以下类型。
var mimeTypesAllowed = map[string]struct{}{
	"application/pdf":        struct{}{},
	"application/postscript": struct{}{},
	"image/pwg-raster":       struct{}{},
	"image/gif":              struct{}{},
	"image/jp2":              struct{}{},
	"image/jpeg":             struct{}{},
	"image/png":              struct{}{},
	"image/tiff":             struct{}{},
	"text/plain":             struct{}{},
	"text/rtf":               struct{}{},
}

// convertSupportedContentType 将 CUPS 文档格式属性转换为 CDD 支持的内容类型。
// 参数:
//   - printerTags: CUPS 属性键值映射
//
// 返回值:
//   - *[]cdd.SupportedContentType: 支持的内容类型列表
func convertSupportedContentType(printerTags map[string][]string) *[]cdd.SupportedContentType {
	mimeTypes, exists := printerTags[attrDocumentFormatSupported]
	if !exists || len(mimeTypes) < 1 {
		return nil
	}

	pdfMin, pdfMax := getAdobeVersionRange(printerTags[attrPDFVersionsSupported])
	pdf := cdd.SupportedContentType{ContentType: "application/pdf"}
	if pdfMin != "" && pdfMax != "" {
		pdf.MinVersion = pdfMin
		pdf.MaxVersion = pdfMax
	}
	sct := []cdd.SupportedContentType{pdf, cdd.SupportedContentType{ContentType: "application/postscript"}}

	// 优先顺序：
	//  1) PDF（矢量且体积小）。
	//  2) Postscript（矢量）。
	//  3) 任何 CUPS 支持的格式（客户端无需转换）。
	//  4) PWG-Raster（所有客户端支持但体积大）。

	for _, mimeType := range mimeTypes {
		if mimeType == "application/pdf" || // 已添加。
			mimeType == "application/postscript" || // 已添加。
			mimeType == "image/pwg-raster" { // 最后添加（如果需要）。
			continue
		}
		if _, exists = mimeTypesAllowed[mimeType]; !exists {
			continue
		}
		sct = append(sct, cdd.SupportedContentType{ContentType: mimeType})
	}
	/*
	   TODO: 考虑通过配置选项启用/禁用 pwg-raster。
	   - cups-filters 仅在近期版本支持 pwg-raster 输入。
	     https://www.cups.org/pipermail/cups/2015-July/026927.html
	*/
	return &sct
}

// cupsMarkerNameToColor 将 CUPS 标记名称映射到 CDD 标记颜色类型。
var cupsMarkerNameToColor map[string]cdd.MarkerColorType = map[string]cdd.MarkerColorType{
	"black":        cdd.MarkerColorBlack,
	"color":        cdd.MarkerColorColor,
	"cyan":         cdd.MarkerColorCyan,
	"magenta":      cdd.MarkerColorMagenta,
	"yellow":       cdd.MarkerColorYellow,
	"lightcyan":    cdd.MarkerColorLightCyan,
	"lightmagenta": cdd.MarkerColorLightMagenta,
	"gray":         cdd.MarkerColorGray,
	"lightgray":    cdd.MarkerColorLightGray,
	"pigmentblack": cdd.MarkerColorPigmentBlack,
	"matteblack":   cdd.MarkerColorMatteBlack,
	"photocyan":    cdd.MarkerColorPhotoCyan,
	"photomagenta": cdd.MarkerColorPhotoMagenta,
	"photoyellow":  cdd.MarkerColorPhotoYellow,
	"photogray":    cdd.MarkerColorPhotoGray,
	"red":          cdd.MarkerColorRed,
	"green":        cdd.MarkerColorGreen,
	"blue":         cdd.MarkerColorBlue,
}

// convertMarkers 将 CUPS marker-(names|types|levels) 转换为 *[]cdd.Marker 和 *cdd.MarkerState。
// 标准化标记类型：toner(Cartridge|-cartridge) => toner，
// ink(Cartridge|-cartridge|Ribbon|-ribbon) => ink
// 参数:
//   - printerTags: CUPS 属性键值映射
//
// 返回值:
//   - *[]cdd.Marker: 标记列表
//   - *cdd.MarkerState: 标记状态
func convertMarkers(printerTags map[string][]string) (*[]cdd.Marker, *cdd.MarkerState) {
	names, types, levels := printerTags[attrMarkerNames], printerTags[attrMarkerTypes], printerTags[attrMarkerLevels]
	if len(names) == 0 || len(types) == 0 || len(levels) == 0 {
		return nil, nil
	}

	if len(names) != len(levels) {
		newNames := fixMarkers(names)
		if len(newNames) != len(levels) {
			log.Warningf("收到 CUPS 格式错误的 marker-names: %s, %s, %s",
				strings.Join(names, ";"), strings.Join(types, ";"), strings.Join(levels, ";"))
			return nil, nil
		}
		names = newNames
	}

	// 检查标记名称是否重复
	{
		nameSet := make(map[string]struct{}, len(names))
		for _, name := range names {
			if _, exists := nameSet[name]; exists {
				return nil, nil
			}
			nameSet[name] = struct{}{}
		}
	}

	if len(types) != len(levels) {
		newTypes := fixMarkers(types)
		if len(newTypes) != len(levels) {
			log.Warningf("收到 CUPS 格式错误的 marker-types: %s, %s, %s",
				strings.Join(names, ";"), strings.Join(types, ";"), strings.Join(levels, ";"))
			return nil, nil
		}
		types = newTypes
	}

	markers := make([]cdd.Marker, 0, len(names))
	states := cdd.MarkerState{make([]cdd.MarkerStateItem, 0, len(names))}
	for i := 0; i < len(names); i++ {
		if len(names[i]) == 0 {
			return nil, nil
		}
		var markerType cdd.MarkerType
		switch strings.ToLower(types[i]) {
		case "toner", "tonercartridge", "toner-cartridge":
			markerType = cdd.MarkerToner
		case "ink", "inkcartridge", "ink-cartridge", "ink-ribbon", "inkribbon":
			markerType = cdd.MarkerInk
		case "staples":
			markerType = cdd.MarkerStaples
		default:
			continue
		}

		var color *cdd.MarkerColor
		if markerType == cdd.MarkerToner || markerType == cdd.MarkerInk {
			nameStripped := strings.Replace(strings.Replace(strings.ToLower(names[i]), " ", "", -1), "-", "", -1)
			colorType := cdd.MarkerColorCustom
			for k, v := range cupsMarkerNameToColor {
				if strings.HasPrefix(nameStripped, k) {
					colorType = v
					break
				}
			}
			color = &cdd.MarkerColor{Type: colorType}
			if colorType == cdd.MarkerColorCustom {
				name := names[i]
				// 移除耗材后缀以获取纯颜色名称
				name = strings.TrimSuffix(name, " Cartridge")
				name = strings.TrimSuffix(name, " cartridge")
				name = strings.TrimSuffix(name, " Ribbon")
				name = strings.TrimSuffix(name, " ribbon")
				name = strings.TrimSuffix(name, " Toner")
				name = strings.TrimSuffix(name, " toner")
				name = strings.TrimSuffix(name, " Ink")
				name = strings.TrimSuffix(name, " ink")
				name = strings.Replace(name, "-", " ", -1)
				color.CustomDisplayNameLocalized = cdd.NewLocalizedString(name)
			}
		}

		marker := cdd.Marker{
			VendorID: names[i],
			Type:     markerType,
			Color:    color,
		}

		level, err := strconv.ParseInt(levels[i], 10, 32)
		if err != nil {
			log.Warningf("解析 CUPS 标记状态 %s=%s 失败: %s", names[i], levels[i], err)
			return nil, nil
		}
		if level > 100 {
			// 截断额外的（专有？）位。
			level = level & 0x7f
		}
		if level < 0 || level > 100 {
			return nil, nil
		}

		var state cdd.MarkerStateType
		if level > 10 {
			state = cdd.MarkerStateOK
		} else {
			state = cdd.MarkerStateExhausted
		}
		level32 := int32(level)
		markerState := cdd.MarkerStateItem{
			VendorID:     names[i],
			State:        state,
			LevelPercent: &level32,
		}

		markers = append(markers, marker)
		states.Item = append(states.Item, markerState)
	}

	return &markers, &states
}

// fixMarkers 修正某些驱动程序的标记名称/类型，CUPS 将包含逗号的名称/类型
// 检测为两个独立值。这些值对的第二个值包含空格，因此容易检测。
// 参数:
//   - values: 原始标记值列表
//
// 返回值:
//   - []string: 修正后的标记值列表
func fixMarkers(values []string) []string {
	var newValues []string

	for i := range values {
		if i > 0 && len(values[i]) > 1 && values[i][0] == ' ' {
			newValues[len(newValues)-1] = strings.Join([]string{newValues[len(newValues)-1], values[i]}, ",")
		} else {
			newValues = append(newValues, values[i])
		}
	}
	return newValues
}

// convertPagesPerSheet 将 CUPS number-up 属性转换为 CDD 厂商能力。
// 参数:
//   - printerTags: CUPS 属性键值映射
//
// 返回值:
//   - *cdd.VendorCapability: 每张页数厂商能力
func convertPagesPerSheet(printerTags map[string][]string) *cdd.VendorCapability {
	numberUpSupported, exists := printerTags[attrNumberUpSupported]
	if !exists {
		return nil
	}

	c := cdd.VendorCapability{
		ID:                   attrNumberUp,
		Type:                 cdd.VendorCapabilitySelect,
		SelectCap:            &cdd.SelectCapability{},
		DisplayNameLocalized: cdd.NewLocalizedString("每张页数"),
	}

	def, exists := printerTags[attrNumberUpDefault]
	if !exists {
		def = []string{"1"}
	}

	for _, number := range numberUpSupported {
		option := cdd.SelectCapabilityOption{
			Value:                number,
			IsDefault:            reflect.DeepEqual(number, def[0]),
			DisplayNameLocalized: cdd.NewLocalizedString(number),
		}
		c.SelectCap.Option = append(c.SelectCap.Option, option)
	}

	return &c
}

var (
	// pageOrientationByValue 将 CUPS 方向值映射到 CDD 页面方向类型。
	pageOrientationByValue map[string]cdd.PageOrientationType = map[string]cdd.PageOrientationType{
		"3":    cdd.PageOrientationPortrait,
		"4":    cdd.PageOrientationLandscape,
		"auto": cdd.PageOrientationAuto, // 自定义值，非 CUPS 标准
	}
	// orientationValueByType 将 CDD 页面方向类型映射到 CUPS 方向值。
	orientationValueByType map[cdd.PageOrientationType]string = map[cdd.PageOrientationType]string{
		cdd.PageOrientationPortrait:  "3",
		cdd.PageOrientationLandscape: "4",
	}
)

// convertPageOrientation 将 CUPS 方向属性转换为 CDD 页面方向。
// 参数:
//   - printerTags: CUPS 属性键值映射
//
// 返回值:
//   - *cdd.PageOrientation: 页面方向
func convertPageOrientation(printerTags map[string][]string) *cdd.PageOrientation {
	orientationDefault, exists := printerTags[attrOrientationRequestedDefault]
	if !exists || len(orientationDefault) != 1 {
		orientationDefault = []string{"auto"}
	}

	orientationSupported, exists := printerTags[attrOrientationRequestedSupported]
	if !exists {
		return nil
	}

	pageOrientation := cdd.PageOrientation{}
	for _, orientation := range append([]string{"auto"}, orientationSupported...) {
		if po, exists := pageOrientationByValue[orientation]; exists {
			option := cdd.PageOrientationOption{
				Type:      po,
				IsDefault: orientation == orientationDefault[0],
			}
			pageOrientation.Option = append(pageOrientation.Option, option)
		}
	}
	return &pageOrientation
}

// convertCopies 将 CUPS 份数属性转换为 CDD 份数。
// 参数:
//   - printerTags: CUPS 属性键值映射
//
// 返回值:
//   - *cdd.Copies: 份数信息
func convertCopies(printerTags map[string][]string) *cdd.Copies {
	var err error
	var def int64
	if copiesDefault, exists := printerTags[attrCopiesDefault]; !exists || len(copiesDefault) != 1 {
		def = 1
	} else {
		def, err = strconv.ParseInt(copiesDefault[0], 10, 32)
		if err != nil {
			def = 1
		}
	}

	var max int64
	if copiesSupported, exists := printerTags[attrCopiesSupported]; !exists || len(copiesSupported) != 1 {
		return nil
	} else {
		c := strings.SplitN(copiesSupported[0], "~", 2)
		max, err = strconv.ParseInt(c[1], 10, 32)
		if err != nil {
			return nil
		}
	}

	return &cdd.Copies{
		Default: int32(def),
		Max:     int32(max),
	}
}

// colorByKeyword 将 CUPS 颜色关键字映射到 CDD 颜色选项。
var colorByKeyword = map[string]cdd.ColorOption{
	"auto": cdd.ColorOption{
		VendorID:                   attrPrintColorMode + internalKeySeparator + "auto",
		Type:                       cdd.ColorTypeAuto,
		CustomDisplayNameLocalized: cdd.NewLocalizedString("自动"),
	},
	"color": cdd.ColorOption{
		VendorID:                   attrPrintColorMode + internalKeySeparator + "color",
		Type:                       cdd.ColorTypeStandardColor,
		CustomDisplayNameLocalized: cdd.NewLocalizedString("彩色"),
	},
	"monochrome": cdd.ColorOption{
		VendorID:                   attrPrintColorMode + internalKeySeparator + "monochrome",
		Type:                       cdd.ColorTypeStandardMonochrome,
		CustomDisplayNameLocalized: cdd.NewLocalizedString("黑白"),
	},
}

// convertColorAttrs 将 CUPS 颜色属性转换为 CDD 颜色。
// 参数:
//   - printerTags: CUPS 属性键值映射
//
// 返回值:
//   - *cdd.Color: 颜色信息
func convertColorAttrs(printerTags map[string][]string) *cdd.Color {
	colorSupported, exists := printerTags[attrPrintColorModeSupported]
	if !exists {
		return nil
	}

	c := cdd.Color{}

	colorDefault, exists := printerTags[attrPrintColorModeDefault]
	if !exists || len(colorDefault) != 1 {
		colorDefault = colorSupported[:1]
	}

	for _, color := range colorSupported {
		var co cdd.ColorOption
		var exists bool
		if co, exists = colorByKeyword[color]; !exists {
			co = cdd.ColorOption{
				VendorID:                   attrPrintColorMode + internalKeySeparator + color,
				Type:                       cdd.ColorTypeCustomColor,
				CustomDisplayNameLocalized: cdd.NewLocalizedString(color),
			}
		}
		if color == colorDefault[0] {
			co.IsDefault = true
		}
		c.Option = append(c.Option, co)
	}

	return &c
}
