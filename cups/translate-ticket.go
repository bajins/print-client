//go:build linux || darwin || freebsd
// +build linux darwin freebsd

// 文件名: translate-ticket.go
// 包名: cups
// 描述: 本文件实现 CDD 作业票据到 CUPS 打印选项的转换，核心逻辑包括厂商票据项、
//
//	颜色、双面、方向、份数、边距、DPI、适应页面、纸张尺寸、排序和逆序的选项映射。
package cups

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"print-client/cdd"
	"print-client/lib"
)

// rVendorIDKeyValue 用于解析厂商 ID 中的键值对。
var rVendorIDKeyValue = regexp.MustCompile(
	`^([^\` + internalKeySeparator + `]+)(?:` + internalKeySeparator + `(.+))?$`)

// translateTicket 将 JobTicket 转换为适用于新 CUPS 打印作业的选项映射。
// 参数:
//   - printer: 目标打印机
//   - ticket: 作业票据
//
// 返回值:
//   - map[string]string: CUPS 选项键值映射
//   - error: 转换过程中的错误
func translateTicket(printer *lib.Printer, ticket *cdd.JobTicket) (map[string]string, error) {
	if printer == nil || ticket == nil {
		return map[string]string{}, nil
	}

	m := map[string]string{}
	for _, vti := range ticket.Print.VendorTicketItem {
		if vti.ID == ricohPasswordVendorID {
			if vti.Value == "" {
				// 当密码为空时，不添加 Ricoh 厂商特定的选项映射（如 ppdLockedPrintPassword 或 ppdJobType）
				continue
			}
			if !rRicohPasswordFormat.MatchString(vti.Value) {
				return map[string]string{}, errors.New("无效的密码格式")
			}
		}

		for _, option := range strings.Split(vti.ID, internalValueSeparator) {
			var key, value string
			parts := rVendorIDKeyValue.FindStringSubmatch(option)
			if parts == nil || parts[2] == "" {
				key, value = option, vti.Value
			} else {
				key, value = parts[1], parts[2]
			}
			m[key] = value
		}
	}
	if ticket.Print.Color != nil && printer.Description.Color != nil {
		var colorString string
		if ticket.Print.Color.VendorID != "" {
			colorString = ticket.Print.Color.VendorID
		} else {
			// 票据未提供 VendorID，按 Type 查找。
			for _, colorOption := range printer.Description.Color.Option {
				if ticket.Print.Color.Type == colorOption.Type {
					colorString = colorOption.VendorID
					break
				}
			}
		}
		parts := rVendorIDKeyValue.FindStringSubmatch(colorString)
		if parts != nil && parts[2] != "" {
			m[parts[1]] = parts[2]
		}
	}
	if ticket.Print.Duplex != nil && printer.Description.Duplex != nil {
		duplexString := printer.DuplexMap[ticket.Print.Duplex.Type]
		parts := rVendorIDKeyValue.FindStringSubmatch(duplexString)
		if parts != nil && parts[2] != "" {
			m[parts[1]] = parts[2]
		}
	}
	if ticket.Print.PageOrientation != nil && printer.Description.PageOrientation != nil {
		if orientation, exists := orientationValueByType[ticket.Print.PageOrientation.Type]; exists {
			m[attrOrientationRequested] = orientation
		}
	}
	if ticket.Print.Copies != nil && printer.Description.Copies != nil {
		m[attrCopies] = strconv.FormatInt(int64(ticket.Print.Copies.Copies), 10)
	}
	if ticket.Print.Margins != nil && printer.Description.Margins != nil {
		m[attrMediaLeftMargin] = micronsToPoints(ticket.Print.Margins.LeftMicrons)
		m[attrMediaRightMargin] = micronsToPoints(ticket.Print.Margins.RightMicrons)
		m[attrMediaTopMargin] = micronsToPoints(ticket.Print.Margins.TopMicrons)
		m[attrMediaBottomMargin] = micronsToPoints(ticket.Print.Margins.BottomMicrons)
	}
	if ticket.Print.DPI != nil && printer.Description.DPI != nil {
		if ticket.Print.DPI.VendorID != "" {
			m[ppdResolution] = ticket.Print.DPI.VendorID
		} else {
			for _, dpiOption := range printer.Description.DPI.Option {
				if ticket.Print.DPI.HorizontalDPI == dpiOption.HorizontalDPI &&
					ticket.Print.DPI.VerticalDPI == dpiOption.VerticalDPI {
					m[ppdResolution] = dpiOption.VendorID
				}
			}
		}
	}
	if ticket.Print.FitToPage != nil && printer.Description.FitToPage != nil {
		switch ticket.Print.FitToPage.Type {
		case cdd.FitToPageFitToPage:
			m[attrFitToPage] = attrTrue
		case cdd.FitToPageNoFitting:
			m[attrFitToPage] = attrFalse
		}
	}
	if ticket.Print.MediaSize != nil && printer.Description.MediaSize != nil {
		if ticket.Print.MediaSize.VendorID != "" {
			m[ppdPageSize] = ticket.Print.MediaSize.VendorID
		} else {
			widthPoints := micronsToPoints(ticket.Print.MediaSize.WidthMicrons)
			heightPoints := micronsToPoints(ticket.Print.MediaSize.HeightMicrons)
			m[ppdPageSize] = fmt.Sprintf("Custom.%sx%s", widthPoints, heightPoints)
		}
	}
	if ticket.Print.Collate != nil && printer.Description.Collate != nil {
		if ticket.Print.Collate.Collate {
			m[attrCollate] = attrTrue
		} else {
			m[attrCollate] = attrFalse
		}
	}
	if ticket.Print.ReverseOrder != nil && printer.Description.ReverseOrder != nil {
		if ticket.Print.ReverseOrder.ReverseOrder {
			m[attrOutputOrder] = "reverse"
		} else {
			m[attrOutputOrder] = "normal"
		}
	}

	return m, nil
}

// micronsToPoints 将微米转换为点数（1点 = 1/72英寸）。
// 参数:
//   - microns: 微米值
//
// 返回值:
//   - string: 点数字符串
func micronsToPoints(microns int32) string {
	return strconv.Itoa(int(float32(microns)*72/25400 + 0.5))
}
