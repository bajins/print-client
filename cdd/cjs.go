// 文件名: cjs.go
// 包名: cdd
// 描述: 本文件定义了打印作业状态（CJS）数据结构，核心逻辑包括作业状态类型、
// 作业状态差量及各类作业状态原因（用户操作、设备状态、设备动作、服务动作）。

package cdd

// PrintJobState 表示打印作业状态，包含版本号、作业状态和已打印页数。
type PrintJobState struct {
	Version      string   `json:"version"`
	State        JobState `json:"state"`
	PagesPrinted *int32   `json:"pages_printed,omitempty"`
}

// PrintJobStateDiff 表示打印作业状态差量，仅包含变化的字段。
type PrintJobStateDiff struct {
	State        *JobState `json:"state,omitempty"`
	PagesPrinted *int32    `json:"pages_printed,omitempty"`
}

// JobStateType 表示作业状态类型的枚举。
type JobStateType string

const (
	JobStateDraft      JobStateType = "DRAFT"
	JobStateHeld       JobStateType = "HELD"
	JobStateQueued     JobStateType = "QUEUED"
	JobStateInProgress JobStateType = "IN_PROGRESS"
	JobStateStopped    JobStateType = "STOPPED"
	JobStateDone       JobStateType = "DONE"
	JobStateAborted    JobStateType = "ABORTED"
)

// JobState 表示作业状态，含状态类型及四种可选的原因说明。
type JobState struct {
	Type               JobStateType        `json:"type"`
	UserActionCause    *UserActionCause    `json:"user_action_cause,omitempty"`
	DeviceStateCause   *DeviceStateCause   `json:"device_state_cause,omitempty"`
	DeviceActionCause  *DeviceActionCause  `json:"device_action_cause,omitempty"`
	ServiceActionCause *ServiceActionCause `json:"service_action_cause,omitempty"`
}

// UserActionCauseCode 表示用户操作原因的代码。
type UserActionCauseCode string

const (
	UserActionCauseCanceled UserActionCauseCode = "CANCELLED" // 双 L 拼写
	UserActionCausePaused   UserActionCauseCode = "PAUSED"
	UserActionCauseOther    UserActionCauseCode = "OTHER"
)

// UserActionCause 表示用户操作导致的原因，含操作代码。
type UserActionCause struct {
	ActionCode UserActionCauseCode `json:"action_code"`
}

// DeviceStateCauseCode 表示设备状态原因的代码。
type DeviceStateCauseCode string

const (
	DeviceStateCauseInputTray DeviceStateCauseCode = "INPUT_TRAY"
	DeviceStateCauseMarker    DeviceStateCauseCode = "MARKER"
	DeviceStateCauseMediaPath DeviceStateCauseCode = "MEDIA_PATH"
	DeviceStateCauseMediaSize DeviceStateCauseCode = "MEDIA_SIZE"
	DeviceStateCauseMediaType DeviceStateCauseCode = "MEDIA_TYPE"
	DeviceStateCauseOther     DeviceStateCauseCode = "OTHER"
)

// DeviceStateCause 表示设备状态导致的原因，含错误代码。
type DeviceStateCause struct {
	ErrorCode DeviceStateCauseCode `json:"error_code"`
}

// DeviceActionCauseCode 表示设备动作原因的代码。
type DeviceActionCauseCode string

const (
	DeviceActionCauseDownloadFailure DeviceActionCauseCode = "DOWNLOAD_FAILURE"
	DeviceActionCauseInvalidTicket   DeviceActionCauseCode = "INVALID_TICKET"
	DeviceActionCausePrintFailure    DeviceActionCauseCode = "PRINT_FAILURE"
	DeviceActionCauseOther           DeviceActionCauseCode = "OTHER"
)

// DeviceActionCause 表示设备动作导致的原因，含错误代码。
type DeviceActionCause struct {
	ErrorCode DeviceActionCauseCode `json:"error_code"`
}

// ServiceActionCauseCode 表示服务动作原因的代码。
type ServiceActionCauseCode string

const (
	ServiceActionCauseCommunication        ServiceActionCauseCode = "COMMUNICATION_WITH_DEVICE_ERROR"
	ServiceActionCauseConversionError      ServiceActionCauseCode = "CONVERSION_ERROR"
	ServiceActionCauseConversionFileTooBig ServiceActionCauseCode = "CONVERSION_FILE_TOO_BIG"
	ServiceActionCauseConversionType       ServiceActionCauseCode = "CONVERSION_UNSUPPORTED_CONTENT_TYPE"
	ServiceActionCauseDeliveryFailure      ServiceActionCauseCode = "DELIVERY_FAILURE"
	ServiceActionCauseExpiration           ServiceActionCauseCode = "EXPIRATION"
	ServiceActionCauseInconsistentJob      ServiceActionCauseCode = "INCONSISTENT_JOB"
	ServiceActionCauseInconsistentPrinter  ServiceActionCauseCode = "INCONSISTENT_PRINTER"
	ServiceActionCausePrinterDeleted       ServiceActionCauseCode = "PRINTER_DELETED"
	ServiceActionCauseOther                ServiceActionCauseCode = "OTHER"
)

// ServiceActionCause 表示服务动作导致的原因，含错误代码。
type ServiceActionCause struct {
	ErrorCode ServiceActionCauseCode `json:"error_code"`
}
