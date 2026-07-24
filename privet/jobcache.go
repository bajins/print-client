// 文件名: jobcache.go
// 包名: privet
// 描述: 本文件实现 Privet 作业缓存，管理打印作业的生命周期，包括创建、提交、
// 过期删除和状态更新，为 API 服务器提供作业状态查询能力。
package privet

import (
	"encoding/json"
	"strconv"
	"sync"
	"time"

	"print-client/cdd"
	"print-client/log"
)

// jobLifetime 作业过期时间，超过此时间后作业自动删除。
const jobLifetime = time.Hour

// entry 表示作业缓存中的单个条目，记录作业的元数据、状态和过期信息。
type entry struct {
	jobID     string
	ticket    *cdd.JobTicket
	expiresAt time.Time

	state        cdd.JobState
	pagesPrinted *int32

	jobName string
	jobType string
	jobSize int64

	timer *time.Timer
}

// newEntry 创建新的作业缓存条目。
// 参数:
//   - jobID: 作业标识
//   - ticket: 作业票据，为 nil 时状态为 Draft，否则为 Queued
//
// 返回值:
//   - *entry: 新创建的缓存条目
func newEntry(jobID string, ticket *cdd.JobTicket) *entry {
	var state cdd.JobState
	if ticket == nil {
		state.Type = cdd.JobStateDraft
	} else {
		state.Type = cdd.JobStateQueued
	}
	entry := entry{
		jobID:     jobID,
		ticket:    ticket,
		expiresAt: time.Now().Add(jobLifetime),
		state:     state,
	}

	return &entry
}

// expiresIn 返回作业距过期的剩余秒数，已过期则返回 0。
// 返回值:
//   - int32: 剩余秒数
func (e *entry) expiresIn() int32 {
	i := int32(e.expiresAt.Sub(time.Now()).Seconds())
	if i < 0 {
		return 0
	}
	return i
}

// jobCache 管理所有打印作业的缓存，提供线程安全的作业增删改查操作。
type jobCache struct {
	nextJobID    int64
	nextJobMutex sync.Mutex
	entries      map[string]entry
	entriesMutex sync.RWMutex
}

// newJobCache 创建新的作业缓存实例。
// 返回值:
//   - *jobCache: 新创建的作业缓存
func newJobCache() *jobCache {
	return &jobCache{
		nextJobID: time.Now().UnixNano(),
		entries:   make(map[string]entry),
	}
}

// getNextJobID 生成下一个作业标识，使用 36 进制编码确保唯一性。
// 返回值:
//   - string: 新生成的作业标识
func (jc *jobCache) getNextJobID() string {
	jc.nextJobMutex.Lock()
	defer jc.nextJobMutex.Unlock()

	jc.nextJobID += 1
	return strconv.FormatInt(jc.nextJobID, 36)
}

// createJob 创建新的作业，返回作业标识和过期时间。
// 参数:
//   - ticket: 作业票据，可为 nil
//
// 返回值:
//   - string: 新作业的标识
//   - int32: 作业过期时间（秒）
func (jc *jobCache) createJob(ticket *cdd.JobTicket) (string, int32) {
	jobID := jc.getNextJobID()
	entry := newEntry(jobID, ticket)

	jc.entriesMutex.Lock()
	defer jc.entriesMutex.Unlock()

	// 设置过期自动删除的定时器
	entry.timer = time.AfterFunc(jobLifetime, func() {
		jc.deleteJob(jobID)
	})
	jc.entries[jobID] = *entry

	return entry.jobID, int32(jobLifetime.Seconds())
}

// getJobExpiresIn 获取指定作业的剩余过期时间和关联票据。
// 参数:
//   - jobID: 作业标识
//
// 返回值:
//   - int32: 剩余过期秒数
//   - *cdd.JobTicket: 作业票据
//   - bool: 作业是否存在
func (jc *jobCache) getJobExpiresIn(jobID string) (int32, *cdd.JobTicket, bool) {
	jc.entriesMutex.RLock()
	defer jc.entriesMutex.RUnlock()

	if entry, ok := jc.entries[jobID]; !ok {
		return 0, nil, false
	} else {
		return entry.expiresIn(), entry.ticket, true
	}
}

// submitJob 更新已提交作业的元数据（名称、类型、大小）。
// 参数:
//   - jobID: 作业标识
//   - jobName: 作业名称
//   - jobType: 作业类型
//   - jobSize: 作业大小（字节）
//
// 返回值:
//   - int32: 剩余过期秒数，作业不存在时返回 0
func (jc *jobCache) submitJob(jobID, jobName, jobType string, jobSize int64) int32 {
	jc.entriesMutex.Lock()
	defer jc.entriesMutex.Unlock()

	if entry, ok := jc.entries[jobID]; ok {
		entry.jobName = jobName
		entry.jobType = jobType
		entry.jobSize = jobSize
		jc.entries[jobID] = entry
		return entry.expiresIn()
	}

	return 0
}

// deleteJob 从缓存中删除指定作业，并取消其过期定时器。
// 参数:
//   - jobID: 作业标识
func (jc *jobCache) deleteJob(jobID string) {
	jc.entriesMutex.Lock()
	defer jc.entriesMutex.Unlock()

	if entry, exists := jc.entries[jobID]; exists {
		// 作业可能提前删除，需取消定时器
		entry.timer.Stop()
	}

	delete(jc.entries, jobID)
}

// updateJob 更新作业状态，由 PrinterManager 调用以反映本机打印系统的状态变化。
// 参数:
//   - jobID: 作业标识
//   - stateDiff: 状态差异，包含需要更新的状态和已打印页数
//
// 返回值:
//   - error: 始终返回 nil
func (jc *jobCache) updateJob(jobID string, stateDiff *cdd.PrintJobStateDiff) error {
	jc.entriesMutex.Lock()
	defer jc.entriesMutex.Unlock()

	if entry, ok := jc.entries[jobID]; ok {
		if stateDiff.State != nil {
			entry.state = *stateDiff.State
		}
		if stateDiff.PagesPrinted != nil {
			entry.pagesPrinted = stateDiff.PagesPrinted
		}
		jc.entries[jobID] = entry
	}

	return nil
}

// jobState 获取指定作业的状态，返回 JSON 编码的响应。
// 参数:
//   - jobID: 作业标识
//
// 返回值:
//   - []byte: JSON 编码的作业状态，作业不存在（已过期）时返回空字节切片
//   - bool: 作业是否存在
func (jc *jobCache) jobState(jobID string) ([]byte, bool) {
	jc.entriesMutex.Lock()
	defer jc.entriesMutex.Unlock()

	entry, exists := jc.entries[jobID]
	if !exists {
		return []byte{}, false
	}

	var response struct {
		JobID         string            `json:"job_id"`
		State         cdd.JobStateType  `json:"state"`
		ExpiresIn     int32             `json:"expires_in"`
		JobType       string            `json:"job_type,omitempty"`
		JobSize       int64             `json:"job_size,omitempty"`
		JobName       string            `json:"job_name,omitempty"`
		SemanticState cdd.PrintJobState `json:"semantic_state"`
	}

	response.JobID = jobID
	response.State = entry.state.Type
	response.ExpiresIn = entry.expiresIn()
	response.JobType = entry.jobType
	response.JobSize = entry.jobSize
	response.JobName = entry.jobName
	response.SemanticState.Version = "1.0"
	response.SemanticState.State = entry.state
	response.SemanticState.PagesPrinted = entry.pagesPrinted

	j, err := json.MarshalIndent(response, "", "  ")
	if err != nil {
		log.Errorf("序列化 Privet 作业状态失败: %s", err)
		return []byte{}, false
	}

	return j, true
}
