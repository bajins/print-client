// Package privet 文件名: api-server.go
// 包名: privet
// 描述: 本文件实现 Privet 本地 HTTP API 服务器，处理 /info、/capabilities、/createjob、
// /submitdoc、/jobstate 五个端点，完成打印机信息查询、作业创建、文档提交和状态查询。
package privet

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"print-client/cdd"
	"print-client/lib"
	"print-client/log"
)

var (
	closed = errors.New("closed")
	// supportedAPIs 列出本地 HTTP 服务器暴露的 Privet API 路径。
	supportedAPIs = []string{
		"/privet/capabilities",
		"/privet/printer/createjob",
		"/privet/printer/submitdoc",
		"/privet/printer/jobstate",
	}
)

// privetError 表示 Privet 协议错误响应。
type privetError struct {
	Error          string `json:"error"`
	Description    string `json:"description,omitempty"`
	ServerAPI      string `json:"server_api,omitempty"`
	ServerCode     int    `json:"server_code,omitempty"`
	ServerHTTPCode int    `json:"server_http_code,omitempty"`
	Timeout        int    `json:"timeout,omitempty"`
}

// writeError 向 HTTP 响应写入 Privet 错误。
// 参数:
//   - w: HTTP 响应写入器
//   - e: Privet 错误码
//   - description: 错误描述
func writeError(w http.ResponseWriter, e, description string) {
	pe := privetError{
		Error:       e,
		Description: description,
	}.json()
	_, err := w.Write(pe)
	if err != nil {
		return
	}
}

// json 将 Privet 错误序列化为 JSON 字节切片。
// 返回值:
//   - []byte: JSON 编码的错误响应
func (e privetError) json() []byte {
	marshalled, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		log.Errorf("序列化 Privet 错误失败: %s", err)
	}
	return marshalled
}

// privetAPI 表示单台打印机的 Privet HTTP API 实例。
type privetAPI struct {
	name string

	xsrf xsrfSecret
	jc   *jobCache
	jobs chan<- *lib.Job

	getPrinter func(string) (lib.Printer, bool)

	listener  *quittableListener
	startTime time.Time
}

// newPrivetAPI 创建新的 Privet API 实例并启动 HTTP 服务。
// 参数:
//   - name: 打印机名称
//   - xsrf: XSRF 令牌密钥
//   - jc: 作业缓存指针
//   - jobs: 打印作业通道
//   - getPrinter: 按名称获取打印机快照的函数
//   - listener: 可退出的 TCP 监听器
//
// 返回值:
//   - *privetAPI: 新创建的 API 实例
//   - error: 创建失败时返回的错误
func newPrivetAPI(name string, xsrf xsrfSecret, jc *jobCache, jobs chan<- *lib.Job, getPrinter func(string) (lib.Printer, bool), listener *quittableListener) (*privetAPI, error) {
	api := &privetAPI{
		name: name,

		xsrf: xsrf,
		jc:   jc,
		jobs: jobs,

		getPrinter: getPrinter,

		listener:  listener,
		startTime: time.Now(),
	}
	go api.serve()

	return api, nil
}

// port 返回 API 监听的 TCP 端口号。
// 返回值:
//   - uint16: 端口号
func (api *privetAPI) port() uint16 {
	return uint16(api.listener.Addr().(*net.TCPAddr).Port)
}

// quit 关闭 API 的 HTTP 监听器。
func (api *privetAPI) quit() {
	api.listener.quit()
}

// serve 启动 HTTP 服务器，注册所有 Privet API 路由。
func (api *privetAPI) serve() {
	sm := http.NewServeMux()
	sm.HandleFunc("/privet/info", api.info)
	sm.HandleFunc("/privet/capabilities", api.capabilities)
	sm.HandleFunc("/privet/printer/createjob", api.createjob)
	sm.HandleFunc("/privet/printer/submitdoc", api.submitdoc)
	sm.HandleFunc("/privet/printer/jobstate", api.jobstate)

	err := http.Serve(api.listener, sm)
	if err != nil && !errors.Is(err, closed) {
		log.Errorf("Privet API HTTP 服务器失败: %s", err)
	}
}

// infoResponse 表示 /privet/info 端点的响应结构。
type infoResponse struct {
	Version         string          `json:"version"`
	Name            string          `json:"name"`
	Description     string          `json:"description,omitempty"`
	URL             string          `json:"url"`
	Type            []string        `json:"type"`
	ID              string          `json:"id"`
	DeviceState     string          `json:"device_state"`
	ConnectionState string          `json:"connection_state"`
	Manufacturer    string          `json:"manufacturer"`
	Model           string          `json:"model"`
	SerialNumber    string          `json:"serial_number,omitempty"`
	Firmware        string          `json:"firmware"`
	Uptime          uint            `json:"uptime"`
	SetupURL        string          `json:"setup_url,omitempty"`
	SupportURL      string          `json:"support_url,omitempty"`
	UpdateURL       string          `json:"update_url,omitempty"`
	XPrivetToken    string          `json:"x-privet-token"`
	API             []string        `json:"api"`
	SemanticState   cdd.DeviceState `json:"semantic_state"`
}

// info 处理 /privet/info 请求，返回打印机信息和新的 XSRF 令牌。
func (api *privetAPI) info(w http.ResponseWriter, r *http.Request) {
	log.Debugf("收到 /info 请求: %+v", r)
	if r.Method != "GET" {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if _, exists := r.Header["X-Privet-Token"]; !exists {
		w.WriteHeader(http.StatusBadRequest)
		writeError(w, "invalid_x_privet_token",
			"X-Privet-Token request header is missing or invalid")
		return
	}

	printer, exists := api.getPrinter(api.name)
	if !exists {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	// 仅本地设备：始终报告离线状态，无外部 URL/id
	s := cdd.ConnectionStateOffline
	state := cdd.DeviceState{
		Version:         "1.0",
		ConnectionState: &s,
		Printer:         printer.State,
	}

	response := infoResponse{
		Version:         "1.0",
		Name:            printer.DefaultDisplayName,
		URL:             "",
		Type:            []string{"printer"},
		ID:              "",
		DeviceState:     strings.ToLower(string(printer.State.State)),
		ConnectionState: "offline",
		Manufacturer:    printer.Manufacturer,
		Model:           printer.Model,
		SerialNumber:    printer.UUID,
		Firmware:        printer.ClientVersion,
		Uptime:          uint(time.Since(api.startTime).Seconds()),
		SetupURL:        lib.ClientHomeURL,
		SupportURL:      lib.ClientHomeURL,
		UpdateURL:       lib.ClientHomeURL,
		XPrivetToken:    api.xsrf.newToken(),
		API:             supportedAPIs,
		SemanticState:   state,
	}

	j, err := json.MarshalIndent(response, "", "  ")
	if err != nil {
		log.Errorf("序列化 Privet 信息失败: %s", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	_, err = w.Write(j)
	if err != nil {
		return
	}
}

// checkRequest 验证 HTTP 请求的方法和 XSRF 令牌。
// 参数:
//   - w: HTTP 响应写入器
//   - r: HTTP 请求
//   - method: 期望的 HTTP 方法
//
// 返回值:
//   - bool: 请求是否合法
func (api *privetAPI) checkRequest(w http.ResponseWriter, r *http.Request, method string) bool {
	if r.Method != method {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return false
	}
	if token, exists := r.Header["X-Privet-Token"]; !exists || len(token) != 1 || !api.xsrf.isTokenValid(token[0]) {
		w.WriteHeader(http.StatusBadRequest)
		writeError(w, "invalid_x_privet_token",
			"X-Privet-Token request header is missing or invalid")
		return false
	}
	if err := r.ParseForm(); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return false
	}
	return true
}

// capabilities 处理 /privet/capabilities 请求，返回打印机能力描述。
func (api *privetAPI) capabilities(w http.ResponseWriter, r *http.Request) {
	log.Debugf("收到 /capabilities 请求: %+v", r)
	if ok := api.checkRequest(w, r, "GET"); !ok {
		return
	}

	printer, exists := api.getPrinter(api.name)
	if !exists {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	capabilities := cdd.DeviceDescription{
		Version: "1.0",
		Printer: printer.Description,
	}
	j, err := json.MarshalIndent(capabilities, "", "  ")
	if err != nil {
		log.Errorf("序列化能力响应失败: %s", err)
		w.WriteHeader(http.StatusInternalServerError)
	} else {
		_, err := w.Write(j)
		if err != nil {
			return
		}
	}
}

// createjob 处理 /privet/printer/createjob 请求，创建新的打印作业。
func (api *privetAPI) createjob(w http.ResponseWriter, r *http.Request) {
	log.Debugf("收到 /createjob 请求: %+v", r)
	if ok := api.checkRequest(w, r, "POST"); !ok {
		return
	}

	requestBody, err := io.ReadAll(r.Body)
	if err != nil {
		log.Warningf("读取请求体失败: %s", err)
		writeError(w, "invalid_ticket", "Check client logs")
		return
	}

	var ticket cdd.JobTicket
	if err = json.Unmarshal(requestBody, &ticket); err != nil {
		log.Warningf("读取请求体失败: %s", err)
		writeError(w, "invalid_ticket", "Check client logs")
		return
	}

	printer, exists := api.getPrinter(api.name)
	if !exists {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	// 打印机已停止，拒绝创建作业
	if printer.State.State == cdd.DeviceStateStopped {
		writeError(w, "printer_error", "Printer is stopped")
		return
	}

	jobID, expiresIn := api.jc.createJob(&ticket)
	var response struct {
		JobID     string `json:"job_id"`
		ExpiresIn int32  `json:"expires_in"`
	}
	response.JobID = jobID
	response.ExpiresIn = expiresIn
	j, err := json.MarshalIndent(response, "", "  ")
	if err != nil {
		api.jc.deleteJob(jobID)
		log.Errorf("序列化 createJob 响应失败: %s", err)
		w.WriteHeader(http.StatusInternalServerError)
	} else {
		_, err := w.Write(j)
		if err != nil {
			return
		}
	}
}

// submitdoc 处理 /privet/printer/submitdoc 请求，接收打印文档并提交作业。
func (api *privetAPI) submitdoc(w http.ResponseWriter, r *http.Request) {
	log.Debugf("收到 /submitdoc 请求: %+v", r)
	if ok := api.checkRequest(w, r, "POST"); !ok {
		return
	}

	// 创建临时文件存储提交的文档
	file, err := os.CreateTemp("", "print-client-privet-")
	if err != nil {
		log.Errorf("为新 Privet 作业创建文件失败: %s", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	defer func(file *os.File) {
		err := file.Close()
		if err != nil {

		}
	}(file)

	// 将请求体复制到临时文件
	jobSize, err := io.Copy(file, r.Body)
	if err != nil {
		log.Errorf("复制新打印作业文件失败: %s", err)
		w.WriteHeader(http.StatusInternalServerError)
		err := os.Remove(file.Name())
		if err != nil {
			return
		}
		return
	}
	// 校验 Content-Length 与实际接收字节数是否一致
	if length, err := strconv.ParseInt(r.Header.Get("Content-Length"), 10, 64); err != nil || length != jobSize {
		writeError(w, "invalid_params", "Content-Length header doesn't match length of content")
		err := os.Remove(file.Name())
		if err != nil {
			return
		}
		return
	}

	// 校验 Content-Type 是否存在
	jobType := r.Header.Get("Content-Type")
	if jobType == "" {
		writeError(w, "invalid_document_type", "Content-Type header is missing")
		err := os.Remove(file.Name())
		if err != nil {
			return
		}
		return
	}

	printer, exists := api.getPrinter(api.name)
	if !exists {
		w.WriteHeader(http.StatusInternalServerError)
		err := os.Remove(file.Name())
		if err != nil {
			return
		}
		return
	}
	// 打印机已停止，拒绝提交文档
	if printer.State.State == cdd.DeviceStateStopped {
		writeError(w, "printer_error", "Printer is stopped")
		err := os.Remove(file.Name())
		if err != nil {
			return
		}
		return
	}

	jobName := r.Form.Get("job_name")
	userName := r.Form.Get("user_name")
	jobID := r.Form.Get("job_id")
	var expiresIn int32
	var ticket *cdd.JobTicket
	if jobID == "" {
		// 未提供 job_id 时自动创建作业
		jobID, expiresIn = api.jc.createJob(nil)
	} else {
		// 使用已有 job_id，获取关联的 ticket
		var ok bool
		if expiresIn, ticket, ok = api.jc.getJobExpiresIn(jobID); !ok {
			pe := privetError{
				Error:   "invalid_print_job",
				Timeout: 5,
			}.json()
			_, err := w.Write(pe)
			if err != nil {
				return
			}
			err = os.Remove(file.Name())
			if err != nil {
				return
			}
			return
		}
	}

	// 将作业发送到打印通道
	api.jobs <- &lib.Job{
		NativePrinterName: api.name,
		Filename:          file.Name(),
		Title:             jobName,
		User:              userName,
		JobID:             jobID,
		JobType:           jobType,
		Ticket:            ticket,
		UpdateJob:         api.jc.updateJob,
	}

	var response struct {
		JobID     string `json:"job_id"`
		ExpiresIn int32  `json:"expires_in"`
		JobType   string `json:"job_type"`
		JobSize   int64  `json:"job_size"`
		JobName   string `json:"job_name,omitempty"`
	}

	response.JobID = jobID
	response.ExpiresIn = expiresIn
	response.JobType = jobType
	response.JobSize = jobSize
	response.JobName = jobName
	j, err := json.MarshalIndent(response, "", "  ")
	if err != nil {
		log.ErrorJobf(jobID, "序列化 submitdoc 响应失败: %s", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	_, err = w.Write(j)
	if err != nil {
		return
	}
}

// jobstate 处理 /privet/printer/jobstate 请求，返回作业状态。
func (api *privetAPI) jobstate(w http.ResponseWriter, r *http.Request) {
	log.Debugf("收到 /jobstate 请求: %+v", r)
	if ok := api.checkRequest(w, r, "GET"); !ok {
		return
	}

	jobID := r.Form.Get("job_id")
	jobState, exists := api.jc.jobState(jobID)
	if !exists {
		writeError(w, "invalid_print_job", "")
		return
	}

	_, err := w.Write(jobState)
	if err != nil {
		return
	}
}
