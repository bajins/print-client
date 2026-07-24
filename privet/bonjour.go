// 文件名: bonjour.go
// 包名: privet
// 描述: 本文件实现基于 Bonjour（macOS CoreServices）的 mDNS 发现，通过 CGo 调用
// CoreServices 框架注册打印机服务、更新 TXT 记录和移除服务。
//go:build darwin
// +build darwin

package privet

// #cgo LDFLAGS: -framework CoreServices
// #include "bonjour.h"
import "C"
import (
	"errors"
	"fmt"
	"sync"
	"unsafe"

	"print-client/log"
)

// TODO: 如何添加 _printer 子类型？
const serviceType = "_privet._tcp"

// zeroconf 管理基于 Bonjour 的 mDNS 发现服务。
type zeroconf struct {
	printers map[string]C.CFNetServiceRef
	pMutex   sync.RWMutex // 保护 printers 映射
	q        chan struct{}
}

// newZeroconf 创建新的 Bonjour mDNS 发现实例。
// 返回值:
//   - *zeroconf: 新创建的 zeroconf 实例
//   - error: 始终返回 nil
func newZeroconf() (*zeroconf, error) {
	z := zeroconf{
		printers: make(map[string]C.CFNetServiceRef),
		q:        make(chan struct{}),
	}
	return &z, nil
}

// addPrinter 通过 Bonjour 注册打印机 mDNS 服务。
// 参数:
//   - name: 打印机名称
//   - port: 服务端口
//   - ty: 设备类型描述
//   - note: 备注信息
//   - url: 设备 URL
//   - id: 设备标识
//   - online: 是否在线
//
// 返回值:
//   - error: 打印机已存在或 Bonjour 注册失败时返回的错误
func (z *zeroconf) addPrinter(name string, port uint16, ty, note, url, id string, online bool) error {
	z.pMutex.RLock()
	if _, exists := z.printers[name]; exists {
		z.pMutex.RUnlock()
		return fmt.Errorf("Bonjour 已有打印机 %s", name)
	}
	z.pMutex.RUnlock()

	nameC := C.CString(name)
	defer C.free(unsafe.Pointer(nameC))
	serviceTypeC := C.CString(serviceType)
	defer C.free(unsafe.Pointer(serviceTypeC))
	tyC := C.CString(ty)
	defer C.free(unsafe.Pointer(tyC))
	noteC := C.CString(note)
	defer C.free(unsafe.Pointer(noteC))
	urlC := C.CString(url)
	defer C.free(unsafe.Pointer(urlC))
	idC := C.CString(id)
	defer C.free(unsafe.Pointer(idC))
	var onlineC *C.char
	if online {
		onlineC = C.CString("online")
	} else {
		onlineC = C.CString("offline")
	}
	defer C.free(unsafe.Pointer(onlineC))

	var errstr *C.char = nil
	service := C.startBonjour(nameC, serviceTypeC, C.ushort(port), tyC, noteC, urlC, idC, onlineC, &errstr)
	if errstr != nil {
		defer C.free(unsafe.Pointer(errstr))
		return errors.New(C.GoString(errstr))
	}

	z.pMutex.Lock()
	defer z.pMutex.Unlock()

	z.printers[name] = service
	return nil
}

// updatePrinterTXT 更新已注册打印机的 Bonjour TXT 记录。
// 参数:
//   - name: 打印机名称
//   - ty: 设备类型描述
//   - note: 备注信息
//   - url: 设备 URL
//   - id: 设备标识
//   - online: 是否在线
//
// 返回值:
//   - error: 打印机不存在时返回的错误
func (z *zeroconf) updatePrinterTXT(name, ty, note, url, id string, online bool) error {
	tyC := C.CString(ty)
	defer C.free(unsafe.Pointer(tyC))
	noteC := C.CString(note)
	defer C.free(unsafe.Pointer(noteC))
	urlC := C.CString(url)
	defer C.free(unsafe.Pointer(urlC))
	idC := C.CString(id)
	defer C.free(unsafe.Pointer(idC))
	var onlineC *C.char
	if online {
		onlineC = C.CString("online")
	} else {
		onlineC = C.CString("offline")
	}
	defer C.free(unsafe.Pointer(onlineC))

	z.pMutex.RLock()
	defer z.pMutex.RUnlock()

	if service, exists := z.printers[name]; exists {
		C.updateBonjour(service, tyC, noteC, urlC, idC, onlineC)
	} else {
		return fmt.Errorf("Bonjour 无法更新未添加的打印机 %s", name)
	}
	return nil
}

// removePrinter 从 Bonjour 中移除打印机的 mDNS 服务。
// 参数:
//   - name: 打印机名称
//
// 返回值:
//   - error: 打印机不存在时返回的错误
func (z *zeroconf) removePrinter(name string) error {
	z.pMutex.Lock()
	defer z.pMutex.Unlock()

	if service, exists := z.printers[name]; exists {
		C.stopBonjour(service)
		delete(z.printers, name)
	} else {
		return fmt.Errorf("Bonjour 无法移除未添加的打印机 %s", name)
	}
	return nil
}

// quit 停止所有 Bonjour 服务并清理资源。
func (z *zeroconf) quit() {
	z.pMutex.Lock()
	defer z.pMutex.Unlock()

	for name, service := range z.printers {
		C.stopBonjour(service)
		delete(z.printers, name)
	}
}

// logBonjourError 记录 Bonjour 错误日志，由 C 代码回调。
//
//export logBonjourError
func logBonjourError(err *C.char) {
	log.Warningf("Bonjour: %s", C.GoString(err))
}
