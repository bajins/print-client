// 文件名: cds.go
// 包名: cdd
// 描述: 本文件定义了设备状态（CDS）数据结构，核心逻辑包括设备连接状态、打印机状态段
// 及各组件（输入纸盒、输出纸盒、标记、盖板、介质路径、厂商）的状态描述。

package cdd

// ConnectionStateType 表示设备连接状态的类型。
type ConnectionStateType string

const (
	ConnectionStateUnknown       ConnectionStateType = "UNKNOWN"
	ConnectionStateNotConfigured ConnectionStateType = "NOT_CONFIGURED"
	ConnectionStateOnline        ConnectionStateType = "ONLINE"
	ConnectionStateOffline       ConnectionStateType = "OFFLINE"
)

// DeviceState 表示设备状态，包含版本号、连接状态和打印机状态段。
type DeviceState struct {
	Version         string               `json:"version"`
	ConnectionState *ConnectionStateType `json:"connection_state,omitempty"`
	Printer         *PrinterStateSection `json:"printer"`
}

// DeviceStateType 表示设备状态的类型。
type DeviceStateType string

const (
	DeviceStateIdle       DeviceStateType = "IDLE"
	DeviceStateProcessing DeviceStateType = "PROCESSING"
	DeviceStateStopped    DeviceStateType = "STOPPED"
)

// PrinterStateSection 表示打印机状态段，涵盖各组件的运行状态。
type PrinterStateSection struct {
	State          DeviceStateType `json:"state"`
	InputTrayState *InputTrayState `json:"input_tray_state,omitempty"`
	OutputBinState *OutputBinState `json:"output_bin_state,omitempty"`
	MarkerState    *MarkerState    `json:"marker_state,omitempty"`
	CoverState     *CoverState     `json:"cover_state,omitempty"`
	MediaPathState *MediaPathState `json:"media_path_state,omitempty"`
	VendorState    *VendorState    `json:"vendor_state,omitempty"`
}

// InputTrayState 表示输入纸盒状态，包含一组纸盒状态条目。
type InputTrayState struct {
	Item []InputTrayStateItem `json:"item"`
}

// InputTrayStateType 表示输入纸盒状态的类型。
type InputTrayStateType string

const (
	InputTrayStateOK      InputTrayStateType = "OK"
	InputTrayStateEmpty   InputTrayStateType = "EMPTY"
	InputTrayStateOpen    InputTrayStateType = "OPEN"
	InputTrayStateOff     InputTrayStateType = "OFF"
	InputTrayStateFailure InputTrayStateType = "FAILURE"
)

// InputTrayStateItem 表示单个输入纸盒的状态条目，含纸盒填充率和厂商消息。
type InputTrayStateItem struct {
	VendorID      string             `json:"vendor_id"`
	State         InputTrayStateType `json:"state"`
	LevelPercent  *int32             `json:"level_percent,omitempty"`
	VendorMessage string             `json:"vendor_message,omitempty"`
}

// OutputBinState 表示输出纸盒状态，包含一组出纸槽状态条目。
type OutputBinState struct {
	Item []OutputBinStateItem `json:"item"`
}

// OutputBinStateType 表示输出纸盒状态的类型。
type OutputBinStateType string

const (
	OutputBinStateOK      OutputBinStateType = "OK"
	OutputBinStateFull    OutputBinStateType = "FULL"
	OutputBinStateOpen    OutputBinStateType = "OPEN"
	OutputBinStateOff     OutputBinStateType = "OFF"
	OutputBinStateFailure OutputBinStateType = "FAILURE"
)

// OutputBinStateItem 表示单个输出纸盒的状态条目，含出纸槽容量和厂商消息。
type OutputBinStateItem struct {
	VendorID      string             `json:"vendor_id"`
	State         OutputBinStateType `json:"state"`
	LevelPercent  *int32             `json:"level_percent,omitempty"`
	VendorMessage string             `json:"vendor_message,omitempty"`
}

// MarkerState 表示标记（耗材）状态，包含一组耗材状态条目。
type MarkerState struct {
	Item []MarkerStateItem `json:"item"`
}

// MarkerStateType 表示标记（耗材）状态的类型。
type MarkerStateType string

const (
	MarkerStateOK        MarkerStateType = "OK"
	MarkerStateExhausted MarkerStateType = "EXHAUSTED"
	MarkerStateRemoved   MarkerStateType = "REMOVED"
	MarkerStateFailure   MarkerStateType = "FAILURE"
)

// MarkerStateItem 表示单个标记（耗材）的状态条目，含剩余百分比、剩余页数和厂商消息。
type MarkerStateItem struct {
	VendorID      string          `json:"vendor_id"`
	State         MarkerStateType `json:"state"`
	LevelPercent  *int32          `json:"level_percent,omitempty"`
	LevelPages    *int32          `json:"level_pages,omitempty"`
	VendorMessage string          `json:"vendor_message,omitempty"`
}

// CoverState 表示盖板状态，包含一组盖板状态条目。
type CoverState struct {
	Item []CoverStateItem `json:"item"`
}

// CoverStateType 表示盖板状态的类型。
type CoverStateType string

const (
	CoverStateOK      CoverStateType = "OK"
	CoverStateOpen    CoverStateType = "OPEN"
	CoverStateFailure CoverStateType = "FAILURE"
)

// CoverStateItem 表示单个盖板的状态条目，含厂商消息。
type CoverStateItem struct {
	VendorID      string         `json:"vendor_id"`
	State         CoverStateType `json:"state"`
	VendorMessage string         `json:"vendor_message,omitempty"`
}

// MediaPathState 表示介质路径状态，包含一组介质路径状态条目。
type MediaPathState struct {
	Item []MediaPathStateItem `json:"item"`
}

// MediaPathStateType 表示介质路径状态的类型。
type MediaPathStateType string

const (
	MediaPathStateOK       MediaPathStateType = "OK"
	MediaPathStateMediaJam MediaPathStateType = "MEDIA_JAM"
	MediaPathStateFailure  MediaPathStateType = "FAILURE"
)

// MediaPathStateItem 表示单个介质路径的状态条目，含厂商消息。
type MediaPathStateItem struct {
	VendorID      string             `json:"vendor_id"`
	State         MediaPathStateType `json:"state"`
	VendorMessage string             `json:"vendor_message,omitempty"`
}

// VendorState 表示厂商自定义状态，包含一组厂商状态条目。
type VendorState struct {
	Item []VendorStateItem `json:"item"`
}

// VendorStateType 表示厂商状态的类型。
type VendorStateType string

const (
	VendorStateError   VendorStateType = "ERROR"
	VendorStateWarning VendorStateType = "WARNING"
	VendorStateInfo    VendorStateType = "INFO"
)

// VendorStateItem 表示单个厂商状态条目，含状态描述及本地化描述。
type VendorStateItem struct {
	State                VendorStateType    `json:"state"`
	Description          string             `json:"description,omitempty"`
	DescriptionLocalized *[]LocalizedString `json:"description_localized,omitempty"`
}
