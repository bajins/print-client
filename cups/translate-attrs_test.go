//go:build linux || darwin || freebsd
// +build linux darwin freebsd

// 文件名: translate-attrs_test.go
// 包名: cups
// 描述: 本文件测试 CUPS 属性到 CDD 数据结构的转换，包括 UUID 提取、设备状态、
//
//	厂商状态、支持内容类型、标记（耗材）、每张页数、页面方向、份数和颜色属性的转换测试。
package cups

import (
	"encoding/json"
	"reflect"
	"testing"

	"print-client/cdd"
	"print-client/log"
)

// TestGetUUID 测试 UUID 提取逻辑。
func TestGetUUID(t *testing.T) {
	u := getUUID(nil)
	if u != "" {
		t.Logf("期望空字符串，实际 %s", u)
		t.Fail()
	}

	pt := map[string][]string{}
	u = getUUID(pt)
	if u != "" {
		t.Logf("期望空字符串，实际 %s", u)
		t.Fail()
	}

	pt = map[string][]string{attrPrinterUUID: []string{"123"}}
	expected := "123"
	u = getUUID(pt)
	if u != expected {
		t.Logf("期望 %s，实际 %s", expected, u)
		t.Fail()
	}

	pt = map[string][]string{attrPrinterUUID: []string{"abc:123"}}
	expected = "abc:123"
	u = getUUID(pt)
	if u != expected {
		t.Logf("期望 %s，实际 %s", expected, u)
		t.Fail()
	}

	pt = map[string][]string{attrPrinterUUID: []string{"urn:123"}}
	expected = "123"
	u = getUUID(pt)
	if u != expected {
		t.Logf("期望 %s，实际 %s", expected, u)
		t.Fail()
	}

	pt = map[string][]string{attrPrinterUUID: []string{"uuid:123"}}
	u = getUUID(pt)
	if u != expected {
		t.Logf("期望 %s，实际 %s", expected, u)
		t.Fail()
	}

	pt = map[string][]string{attrPrinterUUID: []string{"urn:uuid:123"}}
	u = getUUID(pt)
	if u != expected {
		t.Logf("期望 %s，实际 %s", expected, u)
		t.Fail()
	}

	pt = map[string][]string{
		attrPrinterUUID: []string{"urn:uuid:123"},
		attrPrinterName: []string{"my-name"},
	}
	u = getUUID(pt)
	if u != expected {
		t.Logf("期望 %s，实际 %s", expected, u)
		t.Fail()
	}

	pt = map[string][]string{
		attrPrinterName: []string{"my-name"},
	}
	expected = "my-name"
	u = getUUID(pt)
	if u != expected {
		t.Logf("期望 %s，实际 %s", expected, u)
		t.Fail()
	}
}

// TestGetState 测试设备状态提取逻辑。
func TestGetState(t *testing.T) {
	state := getState(nil)
	if cdd.DeviceStateIdle != state {
		t.Logf("期望 %+v，实际 %+v", cdd.DeviceStateIdle, state)
		t.Fail()
	}

	pt := map[string][]string{}
	state = getState(pt)
	if cdd.DeviceStateIdle != state {
		t.Logf("期望 %+v，实际 %+v", cdd.DeviceStateIdle, state)
		t.Fail()
	}

	pt = map[string][]string{attrPrinterState: []string{"1"}}
	state = getState(pt)
	if cdd.DeviceStateIdle != state {
		t.Logf("期望 %+v，实际 %+v", cdd.DeviceStateIdle, state)
		t.Fail()
	}

	pt = map[string][]string{attrPrinterState: []string{"4"}}
	state = getState(pt)
	if cdd.DeviceStateProcessing != state {
		t.Logf("期望 %+v，实际 %+v", cdd.DeviceStateProcessing, state)
		t.Fail()
	}
}

// TestGetVendorState 测试厂商状态提取逻辑。
func TestGetVendorState(t *testing.T) {
	vs := getVendorState(nil)
	if nil != vs {
		t.Logf("期望 nil")
		t.Fail()
	}

	pt := map[string][]string{}
	vs = getVendorState(pt)
	if nil != vs {
		t.Logf("期望 nil")
		t.Fail()
	}

	pt = map[string][]string{
		attrPrinterStateReasons: []string{"broken-arrow", "peanut-butter-jam-warning"},
	}
	expected := &cdd.VendorState{
		Item: []cdd.VendorStateItem{
			cdd.VendorStateItem{
				DescriptionLocalized: cdd.NewLocalizedString("broken-arrow"),
				State:                cdd.VendorStateError,
			},
			cdd.VendorStateItem{
				DescriptionLocalized: cdd.NewLocalizedString("peanut-butter-jam-warning"),
				State:                cdd.VendorStateWarning,
			},
		},
	}
	vs = getVendorState(pt)
	if !reflect.DeepEqual(expected, vs) {
		t.Logf("期望\n %+v\n实际\n %+v", expected, vs)
		t.Fail()
	}
}

// TestConvertSupportedContentType 测试支持内容类型转换逻辑。
func TestConvertSupportedContentType(t *testing.T) {
	sct := convertSupportedContentType(nil)
	if sct != nil {
		t.Logf("期望 nil，实际 %+v", sct)
		t.Fail()
	}

	pt := map[string][]string{}
	sct = convertSupportedContentType(pt)
	if sct != nil {
		t.Logf("期望 nil，实际 %+v", sct)
		t.Fail()
	}

	pt = map[string][]string{
		attrDocumentFormatSupported: []string{
			"image/png", "image/pwg-raster", "application/octet-stream",
			"application/pdf", "application/postscript"},
		"pdf-versions-supported": []string{"adobe-1.3", "adobe-1.4", "adobe-1.6", "dingbat"},
	}
	expected := &[]cdd.SupportedContentType{
		cdd.SupportedContentType{
			ContentType: "application/pdf",
			MinVersion:  "1.3",
			MaxVersion:  "1.6",
		},
		cdd.SupportedContentType{ContentType: "application/postscript"},
		cdd.SupportedContentType{ContentType: "image/png"},
	}
	sct = convertSupportedContentType(pt)
	if !reflect.DeepEqual(*expected, *sct) {
		t.Logf("期望\n %+v\n实际\n %+v", *expected, *sct)
		t.Fail()
	}

	pt = map[string][]string{
		attrDocumentFormatSupported: []string{"image/png"},
	}
	expected = &[]cdd.SupportedContentType{
		cdd.SupportedContentType{ContentType: "application/pdf"},
		cdd.SupportedContentType{ContentType: "application/postscript"},
		cdd.SupportedContentType{ContentType: "image/png"},
	}
	sct = convertSupportedContentType(pt)
	if !reflect.DeepEqual(*expected, *sct) {
		t.Logf("期望 %+v，实际 %+v", *expected, *sct)
		t.Fail()
	}
}

// TestConvertMarkers 测试标记（耗材）转换逻辑。
func TestConvertMarkers(t *testing.T) {
	log.SetLevel(log.ERROR)

	m, ms := convertMarkers(nil)
	if m != nil {
		t.Logf("期望 nil")
		t.Fail()
	}
	if ms != nil {
		t.Logf("期望 nil")
		t.Fail()
	}

	pt := map[string][]string{}
	m, ms = convertMarkers(pt)
	if m != nil {
		t.Logf("期望 nil")
		t.Fail()
	}
	if ms != nil {
		t.Logf("期望 nil")
		t.Fail()
	}

	// 重复名称应返回 nil
	pt = map[string][]string{
		attrMarkerNames:  []string{"black", "black", "black"},
		attrMarkerTypes:  []string{"toner", "toner", "ink"},
		attrMarkerLevels: []string{"10", "11", "12"},
	}
	m, ms = convertMarkers(pt)
	if m != nil {
		t.Logf("期望 nil")
		t.Fail()
	}
	if ms != nil {
		t.Logf("期望 nil")
		t.Fail()
	}

	// 名称和类型数量不匹配
	pt = map[string][]string{
		attrMarkerNames:  []string{"black", "color"},
		attrMarkerTypes:  []string{"toner", "toner", "ink"},
		attrMarkerLevels: []string{"10", "11", "12"},
	}
	m, ms = convertMarkers(pt)
	if m != nil {
		t.Logf("期望 nil")
		t.Fail()
	}
	if ms != nil {
		t.Logf("期望 nil")
		t.Fail()
	}

	// 名称和级别数量不匹配
	pt = map[string][]string{
		attrMarkerNames:  []string{"black", "color", "rainbow"},
		attrMarkerTypes:  []string{"toner", "toner"},
		attrMarkerLevels: []string{"10", "11", "12"},
	}
	m, ms = convertMarkers(pt)
	if m != nil {
		t.Logf("期望 nil")
		t.Fail()
	}
	if ms != nil {
		t.Logf("期望 nil")
		t.Fail()
	}

	// 包含逗号分隔的标记名称和未知类型
	pt = map[string][]string{
		attrMarkerNames:  []string{"black", " Reorder Part #12345", "color", "rainbow", "zebra", "pony"},
		attrMarkerTypes:  []string{"toner", "toner", "ink", "staples", "water", " Reorder H2O"},
		attrMarkerLevels: []string{"10", "11", "12", "208", "13"},
	}
	mExpected := &[]cdd.Marker{
		cdd.Marker{
			VendorID: "black, Reorder Part #12345",
			Type:     cdd.MarkerToner,
			Color:    &cdd.MarkerColor{Type: cdd.MarkerColorBlack},
		},
		cdd.Marker{
			VendorID: "color",
			Type:     cdd.MarkerToner,
			Color:    &cdd.MarkerColor{Type: cdd.MarkerColorColor},
		},
		cdd.Marker{
			VendorID: "rainbow",
			Type:     cdd.MarkerInk,
			Color: &cdd.MarkerColor{
				Type:                       cdd.MarkerColorCustom,
				CustomDisplayNameLocalized: cdd.NewLocalizedString("rainbow"),
			},
		},
		cdd.Marker{
			VendorID: "zebra",
			Type:     cdd.MarkerStaples,
		},
	}
	ten, eleven, twelve, eighty := int32(10), int32(11), int32(12), int32(80)
	msExpected := &cdd.MarkerState{
		Item: []cdd.MarkerStateItem{
			cdd.MarkerStateItem{
				VendorID:     "black, Reorder Part #12345",
				State:        cdd.MarkerStateExhausted,
				LevelPercent: &ten,
			},
			cdd.MarkerStateItem{
				VendorID:     "color",
				State:        cdd.MarkerStateOK,
				LevelPercent: &eleven,
			},
			cdd.MarkerStateItem{
				VendorID:     "rainbow",
				State:        cdd.MarkerStateOK,
				LevelPercent: &twelve,
			},
			cdd.MarkerStateItem{
				VendorID:     "zebra",
				State:        cdd.MarkerStateOK,
				LevelPercent: &eighty,
			},
		},
	}
	m, ms = convertMarkers(pt)
	if !reflect.DeepEqual(mExpected, m) {
		e, _ := json.Marshal(mExpected)
		f, _ := json.Marshal(m)
		t.Logf("期望\n %s\n实际\n %s", e, f)
		t.Fail()
	}
	if !reflect.DeepEqual(msExpected, ms) {
		e, _ := json.Marshal(msExpected)
		f, _ := json.Marshal(ms)
		t.Logf("期望\n %s\n实际\n %s", e, f)
		t.Fail()
	}

	// 正常标记数据
	pt = map[string][]string{
		attrMarkerNames:  []string{"black", "color", "rainbow", "zebra", "pony"},
		attrMarkerTypes:  []string{"toner", "toner", "ink", "staples", "water"},
		attrMarkerLevels: []string{"10", "11", "12", "208", "13"},
	}
	mExpected = &[]cdd.Marker{
		cdd.Marker{
			VendorID: "black",
			Type:     cdd.MarkerToner,
			Color:    &cdd.MarkerColor{Type: cdd.MarkerColorBlack},
		},
		cdd.Marker{
			VendorID: "color",
			Type:     cdd.MarkerToner,
			Color:    &cdd.MarkerColor{Type: cdd.MarkerColorColor},
		},
		cdd.Marker{
			VendorID: "rainbow",
			Type:     cdd.MarkerInk,
			Color: &cdd.MarkerColor{
				Type:                       cdd.MarkerColorCustom,
				CustomDisplayNameLocalized: cdd.NewLocalizedString("rainbow"),
			},
		},
		cdd.Marker{
			VendorID: "zebra",
			Type:     cdd.MarkerStaples,
		},
	}
	msExpected = &cdd.MarkerState{
		Item: []cdd.MarkerStateItem{
			cdd.MarkerStateItem{
				VendorID:     "black",
				State:        cdd.MarkerStateExhausted,
				LevelPercent: &ten,
			},
			cdd.MarkerStateItem{
				VendorID:     "color",
				State:        cdd.MarkerStateOK,
				LevelPercent: &eleven,
			},
			cdd.MarkerStateItem{
				VendorID:     "rainbow",
				State:        cdd.MarkerStateOK,
				LevelPercent: &twelve,
			},
			cdd.MarkerStateItem{
				VendorID:     "zebra",
				State:        cdd.MarkerStateOK,
				LevelPercent: &eighty,
			},
		},
	}
	m, ms = convertMarkers(pt)
	if !reflect.DeepEqual(mExpected, m) {
		e, _ := json.Marshal(mExpected)
		f, _ := json.Marshal(m)
		t.Logf("期望\n %s\n实际\n %s", e, f)
		t.Fail()
	}
	if !reflect.DeepEqual(msExpected, ms) {
		e, _ := json.Marshal(msExpected)
		f, _ := json.Marshal(ms)
		t.Logf("期望\n %s\n实际\n %s", e, f)
		t.Fail()
	}
}

// TestConvertPagesPerSheet 测试每张页数转换逻辑。
func TestConvertPagesPerSheet(t *testing.T) {
	vc := convertPagesPerSheet(nil)
	if vc != nil {
		t.Logf("期望 nil")
		t.Fail()
	}

	pt := map[string][]string{}
	vc = convertPagesPerSheet(pt)
	if vc != nil {
		t.Logf("期望 nil")
		t.Fail()
	}

	pt = map[string][]string{
		"number-up-default":   []string{"4"},
		"number-up-supported": []string{"1", "2", "4"},
	}
	expected := &cdd.VendorCapability{
		ID:   "number-up",
		Type: cdd.VendorCapabilitySelect,
		SelectCap: &cdd.SelectCapability{
			Option: []cdd.SelectCapabilityOption{
				cdd.SelectCapabilityOption{
					Value:                "1",
					IsDefault:            false,
					DisplayNameLocalized: cdd.NewLocalizedString("1"),
				},
				cdd.SelectCapabilityOption{
					Value:                "2",
					IsDefault:            false,
					DisplayNameLocalized: cdd.NewLocalizedString("2"),
				},
				cdd.SelectCapabilityOption{
					Value:                "4",
					IsDefault:            true,
					DisplayNameLocalized: cdd.NewLocalizedString("4"),
				},
			},
		},
		DisplayNameLocalized: cdd.NewLocalizedString("每张页数"),
	}
	vc = convertPagesPerSheet(pt)
	if !reflect.DeepEqual(expected, vc) {
		e, _ := json.Marshal(expected)
		f, _ := json.Marshal(vc)
		t.Logf("期望\n %s\n实际\n %s", e, f)
		t.Fail()
	}
}

// TestConvertPageOrientation 测试页面方向转换逻辑。
func TestConvertPageOrientation(t *testing.T) {
	po := convertPageOrientation(nil)
	if po != nil {
		t.Logf("期望 nil")
		t.Fail()
	}

	pt := map[string][]string{}
	po = convertPageOrientation(pt)
	if po != nil {
		t.Logf("期望 nil")
		t.Fail()
	}

	pt = map[string][]string{
		"orientation-requested-default":   []string{"4"},
		"orientation-requested-supported": []string{"3", "4"},
	}
	expected := &cdd.PageOrientation{
		Option: []cdd.PageOrientationOption{
			cdd.PageOrientationOption{
				Type:      cdd.PageOrientationAuto,
				IsDefault: false,
			},
			cdd.PageOrientationOption{
				Type:      cdd.PageOrientationPortrait,
				IsDefault: false,
			},
			cdd.PageOrientationOption{
				Type:      cdd.PageOrientationLandscape,
				IsDefault: true,
			},
		},
	}
	po = convertPageOrientation(pt)
	if !reflect.DeepEqual(expected, po) {
		t.Logf("期望 %+v，实际 %+v", expected, po)
		t.Fail()
	}

	pt = map[string][]string{
		"orientation-requested-supported": []string{"3", "4"},
	}
	expected = &cdd.PageOrientation{
		Option: []cdd.PageOrientationOption{
			cdd.PageOrientationOption{
				Type:      cdd.PageOrientationAuto,
				IsDefault: true,
			},
			cdd.PageOrientationOption{
				Type:      cdd.PageOrientationPortrait,
				IsDefault: false,
			},
			cdd.PageOrientationOption{
				Type:      cdd.PageOrientationLandscape,
				IsDefault: false,
			},
		},
	}
	po = convertPageOrientation(pt)
	if !reflect.DeepEqual(expected, po) {
		t.Logf("期望 %+v，实际 %+v", expected, po)
		t.Fail()
	}

	pt = map[string][]string{
		"orientation-requested-default":   []string{},
		"orientation-requested-supported": []string{"3", "4"},
	}
	po = convertPageOrientation(pt)
	if !reflect.DeepEqual(expected, po) {
		t.Logf("期望 %+v，实际 %+v", expected, po)
		t.Fail()
	}
}

// TestConvertCopies 测试份数转换逻辑。
func TestConvertCopies(t *testing.T) {
	c := convertCopies(nil)
	if c != nil {
		t.Logf("期望 nil")
		t.Fail()
	}

	pt := map[string][]string{}
	c = convertCopies(pt)
	if c != nil {
		t.Logf("期望 nil")
		t.Fail()
	}

	pt = map[string][]string{
		"copies-default":   []string{"2"},
		"copies-supported": []string{"1~101"},
	}
	expected := &cdd.Copies{
		Default: int32(2),
		Max:     int32(101),
	}
	c = convertCopies(pt)
	if !reflect.DeepEqual(expected, c) {
		t.Logf("期望 %+v，实际 %+v", expected, c)
		t.Fail()
	}
}

// TestConvertColorAttrs 测试颜色属性转换逻辑。
func TestConvertColorAttrs(t *testing.T) {
	c := convertColorAttrs(nil)
	if c != nil {
		t.Logf("期望 nil")
		t.Fail()
	}

	pt := map[string][]string{}
	c = convertColorAttrs(pt)
	if c != nil {
		t.Logf("期望 nil")
		t.Fail()
	}

	pt = map[string][]string{
		"print-color-mode-default":   []string{"auto"},
		"print-color-mode-supported": []string{"color", "monochrome", "auto", "zebra"},
	}
	expected := &cdd.Color{
		Option: []cdd.ColorOption{
			cdd.ColorOption{"print-color-mode:color", cdd.ColorTypeStandardColor, "", false, cdd.NewLocalizedString("彩色")},
			cdd.ColorOption{"print-color-mode:monochrome", cdd.ColorTypeStandardMonochrome, "", false, cdd.NewLocalizedString("黑白")},
			cdd.ColorOption{"print-color-mode:auto", cdd.ColorTypeAuto, "", true, cdd.NewLocalizedString("自动")},
			cdd.ColorOption{"print-color-mode:zebra", cdd.ColorTypeCustomColor, "", false, cdd.NewLocalizedString("zebra")},
		},
	}
	c = convertColorAttrs(pt)
	if !reflect.DeepEqual(expected, c) {
		t.Logf("期望 %+v，实际 %+v", expected, c)
		t.Fail()
	}
}
