// 文件名: cjt.go
// 包名: cdd
// 描述: 本文件定义了打印作业票据（CJT）数据结构，核心逻辑包括作业票据的打印段
// 及各项打印参数（颜色、双面、方向、份数、边距、分辨率、适应页面、页面范围、介质尺寸、逐份、逆序）。

package cdd

// JobTicket 表示打印作业票据，包含版本号和打印票据段。
type JobTicket struct {
	Version string             `json:"version"`
	Print   PrintTicketSection `json:"print"`
}

// PrintTicketSection 表示打印票据段，涵盖所有打印参数项。
type PrintTicketSection struct {
	VendorTicketItem []VendorTicketItem         `json:"vendor_ticket_item,omitempty"`
	Color            *ColorTicketItem           `json:"color,omitempty"`
	Duplex           *DuplexTicketItem          `json:"duplex,omitempty"`
	PageOrientation  *PageOrientationTicketItem `json:"page_orientation,omitempty"`
	Copies           *CopiesTicketItem          `json:"copies,omitempty"`
	Margins          *MarginsTicketItem         `json:"margins,omitempty"`
	DPI              *DPITicketItem             `json:"dpi,omitempty"`
	FitToPage        *FitToPageTicketItem       `json:"fit_to_page,omitempty"`
	PageRange        *PageRangeTicketItem       `json:"page_range,omitempty"`
	MediaSize        *MediaSizeTicketItem       `json:"media_size,omitempty"`
	Collate          *CollateTicketItem         `json:"collate,omitempty"`
	ReverseOrder     *ReverseOrderTicketItem    `json:"reverse_order,omitempty"`
}

// VendorTicketItem 表示厂商自定义票据项，含 ID 和值。
type VendorTicketItem struct {
	ID    string `json:"id"`
	Value string `json:"value"`
}

// ColorTicketItem 表示颜色票据项，含厂商 ID 和颜色类型。
type ColorTicketItem struct {
	VendorID string    `json:"vendor_id"`
	Type     ColorType `json:"type"`
}

// DuplexTicketItem 表示双面打印票据项，含双面类型。
type DuplexTicketItem struct {
	Type DuplexType `json:"type"`
}

// PageOrientationTicketItem 表示页面方向票据项，含方向类型。
type PageOrientationTicketItem struct {
	Type PageOrientationType `json:"type"`
}

// CopiesTicketItem 表示份数票据项，含打印份数。
type CopiesTicketItem struct {
	Copies int32 `json:"copies"`
}

// MarginsTicketItem 表示页边距票据项，含四边边距（微米单位）。
type MarginsTicketItem struct {
	TopMicrons    int32 `json:"top_microns"`
	RightMicrons  int32 `json:"right_microns"`
	BottomMicrons int32 `json:"bottom_microns"`
	LeftMicrons   int32 `json:"left_microns"`
}

// DPITicketItem 表示分辨率票据项，含水平/垂直 DPI 和厂商 ID。
type DPITicketItem struct {
	HorizontalDPI int32  `json:"horizontal_dpi"`
	VerticalDPI   int32  `json:"vertical_dpi"`
	VendorID      string `json:"vendor_id"`
}

// FitToPageTicketItem 表示适应页面票据项，含适应类型。
type FitToPageTicketItem struct {
	Type FitToPageType `json:"type"`
}

// PageRangeTicketItem 表示页面范围票据项，含一组页面区间。
type PageRangeTicketItem struct {
	Interval []PageRangeInterval `json:"interval"`
}

// MediaSizeTicketItem 表示介质尺寸票据项，含宽高（微米单位）、是否连续进纸及厂商 ID。
type MediaSizeTicketItem struct {
	WidthMicrons     int32  `json:"width_microns"`
	HeightMicrons    int32  `json:"height_microns"`
	IsContinuousFeed bool   `json:"is_continuous_feed"` // 默认 = false
	VendorID         string `json:"vendor_id"`
}

// CollateTicketItem 表示逐份打印票据项，含是否逐份打印。
type CollateTicketItem struct {
	Collate bool `json:"collate"`
}

// ReverseOrderTicketItem 表示逆序打印票据项，含是否逆序打印。
type ReverseOrderTicketItem struct {
	ReverseOrder bool `json:"reverse_order"`
}
