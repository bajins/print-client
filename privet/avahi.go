// 文件名: avahi.go
// 包名: privet
// 描述: 本文件实现基于 Avahi（Linux/FreeBSD）的 mDNS 发现，通过 CGo 调用 avahi-client 库
// 注册打印机服务、处理客户端状态变化和组状态变化（名称冲突、注册失败等），
// 并在 Avahi 守护进程不可用时自动重启客户端。
//go:build linux || freebsd
// +build linux freebsd

package privet

// #cgo linux LDFLAGS: -lavahi-client -lavahi-common
// #cgo freebsd CFLAGS: -I/usr/local/include
// #cgo freebsd LDFLAGS: -L/usr/local/lib -lavahi-client -lavahi-common
// #include "avahi.h"
import "C"
import (
	"errors"
	"fmt"
	"sync"
	"unsafe"

	"print-client/log"
)

var (
	txtversKey     = C.CString("txtvers")
	txtversValue   = C.CString("1")
	tyKey          = C.CString("ty")
	noteKey        = C.CString("note")
	urlKey         = C.CString("url")
	typeKey        = C.CString("type")
	typeValue      = C.CString("printer")
	idKey          = C.CString("id")
	csKey          = C.CString("cs")
	csValueOnline  = C.CString("online")
	csValueOffline = C.CString("offline")
)

// record 表示单台打印机的 mDNS 发布记录。
type record struct {
	// printerName 是打印机名称，必须分配在堆上以便 C 事件处理器访问
	// serviceName 是服务名称，与 printerName 相同，除非发生名称冲突
	printerName *C.char
	serviceName *C.char
	port        uint16
	ty          string
	note        string
	url         string
	id          string
	online      bool
	group       *C.AvahiEntryGroup
}

// zeroconf 管理基于 Avahi 的 mDNS 发现服务。
type zeroconf struct {
	threadedPoll *C.AvahiThreadedPoll
	client       *C.AvahiClient

	state    C.AvahiClientState
	printers map[string]record
	spMutex  sync.Mutex // 保护 state 和 printers

	restart chan struct{}
	q       chan struct{}
}

// instance 保存唯一的 zeroconf 实例，供 C 事件处理器回调使用。
var instance *zeroconf

// newZeroconf 创建新的 Avahi mDNS 发现实例。
// 返回值:
//   - *zeroconf: 新创建的 zeroconf 实例
//   - error: Avahi 客户端启动失败时返回的错误
func newZeroconf() (*zeroconf, error) {
	z := zeroconf{
		state:    C.AVAHI_CLIENT_CONNECTING,
		printers: make(map[string]record),
		restart:  make(chan struct{}),
		q:        make(chan struct{}),
	}
	instance = &z

	if errstr := C.startAvahiClient(&z.threadedPoll, &z.client); errstr != nil {
		err := fmt.Errorf("启动 Avahi 客户端失败: %s", C.GoString(errstr))
		return nil, err
	}

	go z.restartAndQuit()

	return &z, nil
}

// prepareTXT 构建 Avahi TXT 记录列表。
// 参数:
//   - ty: 设备类型描述
//   - note: 备注信息
//   - url: 设备 URL
//   - id: 设备标识
//   - online: 是否在线
//
// 返回值:
//   - *C.AvahiStringList: 构建的 TXT 记录链表
func prepareTXT(ty, note, url, id string, online bool) *C.AvahiStringList {
	var txt *C.AvahiStringList
	txt = C.avahi_string_list_add_pair(txt, txtversKey, txtversValue)
	txt = C.avahi_string_list_add_pair(txt, typeKey, typeValue)

	tyValue := C.CString(ty)
	defer C.free(unsafe.Pointer(tyValue))
	txt = C.avahi_string_list_add_pair(txt, tyKey, tyValue)

	if note != "" {
		noteValue := C.CString(note)
		defer C.free(unsafe.Pointer(noteValue))
		txt = C.avahi_string_list_add_pair(txt, noteKey, noteValue)
	}

	urlValue := C.CString(url)
	defer C.free(unsafe.Pointer(urlValue))
	txt = C.avahi_string_list_add_pair(txt, urlKey, urlValue)

	idValue := C.CString(id)
	defer C.free(unsafe.Pointer(idValue))
	txt = C.avahi_string_list_add_pair(txt, idKey, idValue)

	if online {
		txt = C.avahi_string_list_add_pair(txt, csKey, csValueOnline)
	} else {
		txt = C.avahi_string_list_add_pair(txt, csKey, csValueOffline)
	}

	return txt
}

// addPrinter 通过 Avahi 注册打印机 mDNS 服务。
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
//   - error: 打印机已存在或 Avahi 组添加失败时返回的错误
func (z *zeroconf) addPrinter(name string, port uint16, ty, note, url, id string, online bool) error {
	nameValue := C.CString(name)
	r := record{
		printerName: nameValue,
		serviceName: C.avahi_strdup(nameValue),
		port:        port,
		ty:          ty,
		note:        note,
		url:         url,
		id:          id,
		online:      online,
	}

	z.spMutex.Lock()
	defer z.spMutex.Unlock()

	if _, exists := z.printers[name]; exists {
		C.free(unsafe.Pointer(r.printerName))
		C.avahi_free(unsafe.Pointer(r.serviceName))
		return fmt.Errorf("打印机 %s 已添加到 Avahi 发布", name)
	}
	// Avahi 客户端正在运行时立即注册服务组
	if z.state == C.AVAHI_CLIENT_S_RUNNING {
		txt := prepareTXT(ty, note, url, id, online)
		defer C.avahi_string_list_free(txt)

		C.avahi_threaded_poll_lock(z.threadedPoll)
		defer C.avahi_threaded_poll_unlock(z.threadedPoll)

		if errstr := C.addAvahiGroup(z.client, &r.group, r.printerName, r.serviceName, C.ushort(r.port), txt); errstr != nil {
			C.free(unsafe.Pointer(r.printerName))
			C.avahi_free(unsafe.Pointer(r.serviceName))
			err := fmt.Errorf("添加 Avahi 组失败: %s", C.GoString(errstr))
			return err
		}
	}

	z.printers[name] = r
	return nil
}

// updatePrinterTXT 更新打印机的 mDNS TXT 记录。
// 参数:
//   - name: 打印机名称
//   - ty: 设备类型描述
//   - note: 备注信息
//   - url: 设备 URL
//   - id: 设备标识
//   - online: 是否在线
//
// 返回值:
//   - error: 打印机不存在或 Avahi 组更新失败时返回的错误
func (z *zeroconf) updatePrinterTXT(name, ty, note, url, id string, online bool) error {
	z.spMutex.Lock()
	defer z.spMutex.Unlock()

	r, exists := z.printers[name]
	if !exists {
		return fmt.Errorf("打印机 %s 无法更新 Avahi 发布；从未添加", name)
	}

	r.ty = ty
	r.url = url
	r.id = id
	r.online = online

	if z.state == C.AVAHI_CLIENT_S_RUNNING && r.group != nil {
		txt := prepareTXT(ty, note, url, id, online)
		defer C.avahi_string_list_free(txt)

		C.avahi_threaded_poll_lock(z.threadedPoll)
		defer C.avahi_threaded_poll_unlock(z.threadedPoll)

		if errstr := C.updateAvahiGroup(r.group, r.serviceName, txt); errstr != nil {
			err := fmt.Errorf("更新 Avahi 组失败: %s", C.GoString(errstr))
			return err
		}
	}

	z.printers[name] = r
	return nil
}

// removePrinter 从 Avahi 中移除打印机的 mDNS 服务。
// 参数:
//   - name: 打印机名称
//
// 返回值:
//   - error: 打印机不存在或 Avahi 组移除失败时返回的错误
func (z *zeroconf) removePrinter(name string) error {
	z.spMutex.Lock()
	defer z.spMutex.Unlock()

	r, exists := z.printers[name]
	if !exists {
		return fmt.Errorf("打印机 %s 无法更新 Avahi 发布；从未添加", name)
	}

	if z.state == C.AVAHI_CLIENT_S_RUNNING && r.group != nil {
		C.avahi_threaded_poll_lock(z.threadedPoll)
		defer C.avahi_threaded_poll_unlock(z.threadedPoll)

		if errstr := C.removeAvahiGroup(r.group); errstr != nil {
			err := fmt.Errorf("移除 Avahi 组失败: %s", C.GoString(errstr))
			return err
		}
	}

	C.free(unsafe.Pointer(r.printerName))
	C.avahi_free(unsafe.Pointer(r.serviceName))

	delete(z.printers, name)
	return nil
}

// quit 停止 Avahi 发现服务，移除所有打印机并关闭客户端。
func (z *zeroconf) quit() {
	z.q <- struct{}{}
	<-z.q
}

// restartAndQuit 监听重启和退出信号，处理 Avahi 客户端故障恢复和优雅关闭。
func (z *zeroconf) restartAndQuit() {
	for {
		select {
		case <-z.restart:
			log.Warning("Avahi 客户端失败。请确保 avahi-daemon 正在运行，正在重启客户端。")

			C.stopAvahiClient(z.threadedPoll, z.client)

			if errstr := C.startAvahiClient(&z.threadedPoll, &z.client); errstr != nil {
				err := errors.New(C.GoString(errstr))
				log.Errorf("重启 Avahi 客户端失败: %s", err)
			}

		case <-z.q:
			for name := range z.printers {
				z.removePrinter(name)
			}
			C.stopAvahiClient(z.threadedPoll, z.client)
			close(z.q)
			return
		}
	}
}

// handleClientStateChange 处理 Avahi 客户端状态变化，在守护进程连接状态改变时
// 执行清理或重建操作。
//
//export handleClientStateChange
func handleClientStateChange(client *C.AvahiClient, newState C.AvahiClientState, userdata unsafe.Pointer) {
	z := instance
	z.spMutex.Lock()
	defer z.spMutex.Unlock()

	// 主机名冲突
	if newState == C.AVAHI_CLIENT_S_COLLISION {
		log.Warning("Avahi 报告主机名冲突。")
	}

	// 从非连接状态转为连接中，记录警告
	if newState == C.AVAHI_CLIENT_CONNECTING {
		log.Warning("无法找到 Avahi 守护进程。是否正在运行？")
	}

	// 从运行状态转为非运行状态，释放所有服务组
	if newState != C.AVAHI_CLIENT_S_RUNNING {
		log.Info("本地打印已禁用（Avahi 客户端未运行）。")
		for name, r := range z.printers {
			if r.group != nil {
				if errstr := C.removeAvahiGroup(r.group); errstr != nil {
					err := errors.New(C.GoString(errstr))
					log.Errorf("移除 Avahi 组失败: %s", err)
				}
				r.group = nil
				z.printers[name] = r
			}
		}
	}

	// 从非运行状态转为运行状态，重建所有服务组
	if newState == C.AVAHI_CLIENT_S_RUNNING {
		log.Info("本地打印已启用（Avahi 客户端正在运行）。")
		for name, r := range z.printers {
			txt := prepareTXT(r.ty, r.note, r.url, r.id, r.online)
			defer C.avahi_string_list_free(txt)

			if errstr := C.addAvahiGroup(z.client, &r.group, r.printerName, r.serviceName, C.ushort(r.port), txt); errstr != nil {
				err := errors.New(C.GoString(errstr))
				log.Errorf("添加 Avahi 组失败: %s", err)
			}

			z.printers[name] = r
		}
	}

	// 客户端故障，触发重启
	if newState == C.AVAHI_CLIENT_FAILURE {
		z.restart <- struct{}{}
	}

	z.state = newState
}

// handleGroupStateChange 处理 Avahi 组状态变化，包括名称冲突和注册失败。
//
//export handleGroupStateChange
func handleGroupStateChange(group *C.AvahiEntryGroup, state C.AvahiEntryGroupState, name unsafe.Pointer) {
	switch state {
	case C.AVAHI_ENTRY_GROUP_COLLISION:
		z := instance
		z.spMutex.Lock()
		defer z.spMutex.Unlock()

		// 选择替代名称解决冲突
		printerName := C.GoString((*C.char)(name))
		r := z.printers[printerName]
		txt := prepareTXT(r.ty, r.note, r.url, r.id, r.online)
		defer C.avahi_string_list_free(txt)
		altName := C.avahi_alternative_service_name(r.serviceName)
		C.avahi_free(unsafe.Pointer(r.serviceName))
		r.serviceName = altName
		log.Warningf("Avahi 因名称冲突无法注册 '%s'，尝试使用 '%s'", printerName, C.GoString((*C.char)(altName)))
		if errstr := C.resetAvahiGroup(z.client, r.group, r.serviceName, C.ushort(r.port), txt); errstr != nil {
			r.group = nil
			err := errors.New(C.GoString(errstr))
			log.Errorf("重置 Avahi 组失败: %s", err)
		}
		z.printers[printerName] = r

	case C.AVAHI_ENTRY_GROUP_FAILURE:
		log.Warningf("Avahi 无法注册 '%s'，原因未知", C.GoString((*C.char)(name)))
	}
}
