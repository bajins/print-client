//go:build linux || darwin || freebsd
// +build linux darwin freebsd

// 文件名: core.go
// 包名: cups
// 描述: 本文件实现 CUPS API 交互和连接管理的核心层，核心逻辑包括 CUPS 连接池管理、
//
//	HTTP 连接复用、IPP 请求发送、PPD 获取以及作业属性查询。
package cups

/*
#cgo freebsd CFLAGS: -I/usr/local/include
#cgo freebsd LDFLAGS: -L/usr/local/lib
#cgo darwin CFLAGS: -Wno-deprecated-declarations
#include "cups.h"
*/
import "C"
import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"print-client/lib"
	"print-client/log"
)

const (
	// jobURIFormat 是 CUPS API 查询作业状态等操作所需的 URI 格式。
	jobURIFormat = "/jobs/%d"

	// filePathMaxLength 因操作系统和文件系统而异。
	// 此值应足够大以实用，同时足够小以在任何平台上工作。
	filePathMaxLength = 1024
)

// cupsCore 处理 CUPS API 交互和连接管理。
type cupsCore struct {
	host           *C.char
	port           C.int
	encryption     C.http_encryption_t
	connectTimeout C.int
	// connectionSemaphore 限制打开的 CUPS 连接数量。
	connectionSemaphore *lib.Semaphore
	// connectionPool 允许连接被复用而非关闭。
	connectionPool chan *C.http_t
	hostIsLocal    bool
}

// newCUPSCore 创建一个新的 cupsCore 实例并测试连接。
// 参数:
//   - maxConnections: 最大连接数
//   - connectTimeout: 连接超时时间
//
// 返回值:
//   - *cupsCore: 新创建的核心实例
//   - error: 初始化过程中的错误
func newCUPSCore(maxConnections uint, connectTimeout time.Duration) (*cupsCore, error) {
	host := C.cupsServer()
	port := C.ippPort()
	encryption := C.cupsEncryption()
	timeout := C.int(connectTimeout / time.Millisecond)

	var e string
	switch encryption {
	case C.HTTP_ENCRYPTION_ALWAYS:
		e = "encrypting ALWAYS"
	case C.HTTP_ENCRYPTION_IF_REQUESTED:
		e = "encrypting IF REQUESTED"
	case C.HTTP_ENCRYPTION_NEVER:
		e = "encrypting NEVER"
	case C.HTTP_ENCRYPTION_REQUIRED:
		e = "encryption REQUIRED"
	default:
		encryption = C.HTTP_ENCRYPTION_REQUIRED
		e = "encrypting REQUIRED"
	}

	var hostIsLocal bool
	if h := C.GoString(host); strings.HasPrefix(h, "/") || h == "localhost" {
		hostIsLocal = true
	}

	cs := lib.NewSemaphore(maxConnections)
	cp := make(chan *C.http_t)

	cc := &cupsCore{host, port, encryption, timeout, cs, cp, hostIsLocal}

	log.Infof("正在连接 CUPS 服务器 %s:%d %s", C.GoString(host), int(port), e)

	// 此连接未被使用，仅在构造函数返回前检查连接是否可行。
	http, err := cc.connect()
	if err != nil {
		return nil, err
	}
	cc.disconnect(http)

	log.Info("已成功连接 CUPS 服务器")

	return cc, nil
}

// printFile 通过调用 C.cupsPrintFile2() 执行打印。
// 返回 CUPS 作业 ID，当 err 不为 nil 时返回值为 0（无意义）。
// 参数:
//   - user: 用户名
//   - printername: 打印机名称
//   - filename: 文件名
//   - title: 作业标题
//   - numOptions: 选项数量
//   - options: CUPS 选项
//
// 返回值:
//   - C.int: CUPS 作业 ID
//   - error: 打印过程中的错误
func (cc *cupsCore) printFile(user, printername, filename, title *C.char, numOptions C.int, options *C.cups_option_t) (C.int, error) {
	http, err := cc.connect()
	if err != nil {
		return 0, err
	}
	defer cc.disconnect(http)

	C.cupsSetUser(user)
	jobID := C.cupsPrintFile2(http, printername, filename, title, numOptions, options)
	if jobID == 0 {
		return 0, fmt.Errorf("调用 cupsPrintFile2() 处理文件 %s 失败: %d %s",
			C.GoString(filename), int(C.cupsLastError()), C.GoString(C.cupsLastErrorString()))
	}

	return jobID, nil
}

// getPrinters 通过调用 C.doRequest (IPP_OP_CUPS_GET_PRINTERS) 获取当前打印机列表和状态。
// 调用者负责对返回的 *C.ipp_t 响应调用 C.ippDelete。
// 参数:
//   - attributes: 请求的属性字符串数组
//   - attrSize: 属性数组大小
//
// 返回值:
//   - *C.ipp_t: IPP 响应
//   - error: 请求过程中的错误
func (cc *cupsCore) getPrinters(attributes **C.char, attrSize C.int) (*C.ipp_t, error) {
	// ippNewRequest() 返回的 ipp_t 指针不需要显式释放。
	request := C.ippNewRequest(C.IPP_OP_CUPS_GET_PRINTERS)
	C.ippAddStrings(request, C.IPP_TAG_OPERATION, C.IPP_TAG_KEYWORD, C.REQUESTED_ATTRIBUTES,
		attrSize, nil, attributes)

	response, err := cc.doRequest(request,
		[]C.ipp_status_t{C.IPP_STATUS_OK, C.IPP_STATUS_ERROR_NOT_FOUND})
	if err != nil {
		err = fmt.Errorf("调用 cupsDoRequest() [IPP_OP_CUPS_GET_PRINTERS] 失败: %s", err)
		return nil, err
	}

	return response, nil
}

// getPPD 通过调用 C.cupsGetPPD3 获取打印机的 PPD 文件名。
// 如果 PPD 自 modtime 以来未更改，则返回的文件名为 nil 指针。
// 注意 modtime 是指针，其值会被本函数修改。
// 调用者负责在返回的文件名非 nil 时对 *C.char 文件名调用 C.free。
// 参数:
//   - printername: 打印机名称
//   - modtime: 修改时间指针
//
// 返回值:
//   - *C.char: PPD 文件名缓冲区
//   - error: 获取过程中的错误
func (cc *cupsCore) getPPD(printername *C.char, modtime *C.time_t) (*C.char, error) {
	bufsize := C.size_t(filePathMaxLength)
	buffer := (*C.char)(C.malloc(bufsize))
	if buffer == nil {
		return nil, errors.New("malloc 失败；内存不足？")
	}
	C.memset(unsafe.Pointer(buffer), 0, bufsize)

	var http *C.http_t
	if !cc.hostIsLocal {
		// 如果 PPD 在本地文件系统上，不需要连接及对应的信号量。
		// 仍需 OS 线程锁；见 else 分支。
		var err error
		http, err = cc.connect()
		if err != nil {
			return nil, err
		}
		defer cc.disconnect(http)

	} else {
		// 锁定 OS 线程，使线程本地存储可用于 cupsLastError() 和 cupsLastErrorString()。
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
	}

	httpStatus := C.cupsGetPPD3(http, printername, modtime, buffer, bufsize)

	switch httpStatus {
	case C.HTTP_STATUS_NOT_MODIFIED:
		// 缓存命中。
		if len(C.GoString(buffer)) > 0 {
			os.Remove(C.GoString(buffer))
		}
		C.free(unsafe.Pointer(buffer))
		return nil, nil

	case C.HTTP_STATUS_OK:
		// 缓存未命中。
		return buffer, nil

	default:
		if len(C.GoString(buffer)) > 0 {
			os.Remove(C.GoString(buffer))
		}
		C.free(unsafe.Pointer(buffer))
		cupsLastError := C.cupsLastError()
		if cupsLastError != C.IPP_STATUS_OK {
			return nil, fmt.Errorf("调用 cupsGetPPD3() 失败: %d %s",
				int(cupsLastError), C.GoString(C.cupsLastErrorString()))
		}

		return nil, fmt.Errorf("调用 cupsGetPPD3() 失败；HTTP 状态: %d", int(httpStatus))
	}
}

// getJobAttributes 通过调用 C.doRequest (IPP_OP_GET_JOB_ATTRIBUTES) 获取作业的请求属性。
// 调用者负责对返回的 *C.ipp_t 响应调用 C.ippDelete。
// 参数:
//   - jobID: 作业 ID
//   - attributes: 请求的属性字符串数组
//
// 返回值:
//   - *C.ipp_t: IPP 响应
//   - error: 请求过程中的错误
func (cc *cupsCore) getJobAttributes(jobID C.int, attributes **C.char) (*C.ipp_t, error) {
	uri, err := createJobURI(jobID)
	if err != nil {
		return nil, err
	}
	defer C.free(unsafe.Pointer(uri))

	// ippNewRequest() 返回的 ipp_t 指针不需要显式释放。
	request := C.ippNewRequest(C.IPP_OP_GET_JOB_ATTRIBUTES)

	C.ippAddString(request, C.IPP_TAG_OPERATION, C.IPP_TAG_URI, C.JOB_URI_ATTRIBUTE, nil, uri)
	C.ippAddStrings(request, C.IPP_TAG_OPERATION, C.IPP_TAG_KEYWORD, C.REQUESTED_ATTRIBUTES,
		C.int(0), nil, attributes)

	response, err := cc.doRequest(request, []C.ipp_status_t{C.IPP_STATUS_OK})
	if err != nil {
		err = fmt.Errorf("调用 cupsDoRequest() [IPP_OP_GET_JOB_ATTRIBUTES] 失败: %s", err)
		return nil, err
	}

	return response, nil
}

// createJobURI 创建用于获取 CUPS 作业状态的 job-uri 属性字符串。
// 参数:
//   - jobID: 作业 ID
//
// 返回值:
//   - *C.char: URI 字符串
//   - error: 创建过程中的错误
func createJobURI(jobID C.int) (*C.char, error) {
	length := C.size_t(urlMaxLength)
	uri := (*C.char)(C.malloc(length))
	if uri == nil {
		return nil, errors.New("malloc 失败；内存不足？")
	}

	resource := C.CString(fmt.Sprintf(jobURIFormat, uint32(jobID)))
	defer C.free(unsafe.Pointer(resource))
	C.httpAssembleURI(C.HTTP_URI_CODING_ALL,
		uri, C.int(length), C.IPP, nil, C.cupsServer(), C.ippPort(), resource)

	return uri, nil
}

// doRequest 调用 cupsDoRequest() 发送 IPP 请求。
// 参数:
//   - request: IPP 请求
//   - acceptableStatusCodes: 可接受的状态码列表
//
// 返回值:
//   - *C.ipp_t: IPP 响应
//   - error: 请求过程中的错误
func (cc *cupsCore) doRequest(request *C.ipp_t, acceptableStatusCodes []C.ipp_status_t) (*C.ipp_t, error) {
	http, err := cc.connect()
	if err != nil {
		return nil, err
	}
	defer cc.disconnect(http)

	if C.ippValidateAttributes(request) != 1 {
		return nil, fmt.Errorf("无效的 IPP 请求: %s", C.GoString(C.cupsLastErrorString()))
	}

	response := C.cupsDoRequest(http, request, C.POST_RESOURCE)
	if response == nil {
		return nil, fmt.Errorf("cupsDoRequest 失败: %d %s", int(C.cupsLastError()), C.GoString(C.cupsLastErrorString()))
	}
	statusCode := C.getIPPRequestStatusCode(response)
	for _, sc := range acceptableStatusCodes {
		if statusCode == sc {
			return response, nil
		}
	}

	return nil, fmt.Errorf("IPP 状态码 %d", int(statusCode))
}

// connect 调用 C.httpConnect2 创建一个新的到 CUPS 服务器的打开连接。
// 服务器由环境变量、client.conf 等指定。
// connect 还获取连接信号量并锁定 OS 线程，以使 CUPS API 能干净地使用线程本地存储。
// 调用者负责在使用完毕后通过 cupsCore.disconnect 关闭连接。
// 返回值:
//   - *C.http_t: HTTP 连接
//   - error: 连接过程中的错误
func (cc *cupsCore) connect() (*C.http_t, error) {
	cc.connectionSemaphore.Acquire()

	// 锁定 OS 线程，使线程本地存储可用于 cupsLastError() 和 cupsLastErrorString()。
	runtime.LockOSThread()

	var http *C.http_t

	select {
	case h := <-cc.connectionPool:
		// 复用已有连接。
		http = h
	default:
		// 没有可复用的连接；创建新连接。
		http = C.httpConnect2(cc.host, cc.port, nil, C.AF_UNSPEC, cc.encryption, 1, cc.connectTimeout, nil)
		if http == nil {
			defer cc.disconnect(http)
			return nil, fmt.Errorf("连接 CUPS 服务器 %s:%d 失败，原因: %d %s",
				C.GoString(cc.host), int(cc.port), int(C.cupsLastError()), C.GoString(C.cupsLastErrorString()))
		}
	}

	return http, nil
}

// disconnect 调用 C.httpClose 关闭打开的 CUPS 连接，然后解锁 OS 线程和连接信号量。
// http 参数可以为 nil；OS 线程和信号量的处理方式与上述描述相同。
// 参数:
//   - http: 要断开的 HTTP 连接
func (cc *cupsCore) disconnect(http *C.http_t) {
	go func() {
		select {
		case cc.connectionPool <- http:
			// 将此连接交给下一个需要它的人。
		case <-time.After(time.Second):
			// 不等待太久；过期连接毫无用处。
			C.httpClose(http)
		}
	}()
	runtime.UnlockOSThread()
	cc.connectionSemaphore.Release()
}

// connQtyOpen 获取当前打开的连接数量。
func (cc *cupsCore) connQtyOpen() uint {
	return cc.connectionSemaphore.Count()
}

// connQtyMax 获取最大连接数量。
func (cc *cupsCore) connQtyMax() uint {
	return cc.connectionSemaphore.Size()
}
