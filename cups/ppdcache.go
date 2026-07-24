//go:build linux || darwin || freebsd
// +build linux darwin freebsd

// 文件名: ppdcache.go
// 包名: cups
// 描述: 本文件实现 PPD 缓存管理，核心逻辑包括 PPD 缓存条目的创建、刷新、移除，
//
//	以及 PPD 文件的临时文件管理和解析。
package cups

/*
#include "cups.h"
*/
import "C"
import (
	"bytes"
	"errors"
	"os"
	"sync"
	"unsafe"

	"print-client/cdd"
	"print-client/lib"
)

// ppdCache 并非真正的缓存，而是 CUPS 奇特 PPD 接口的封装。
// 客户端需要知道 PPD 何时更改，但 CUPS API 只能：
// (1) 将 PPD 获取到文件
// (2) 指示 PPD 文件是否为最新。
// 因此，此"缓存"：
// (1) 为每台打印机维护 PPD 的临时文件副本
// (2) 按需更新这些 PPD 文件
type ppdCache struct {
	cc               *cupsCore
	vendorPPDOptions []string
	cache            map[string]*ppdCacheEntry
	cacheMutex       sync.RWMutex
}

// newPPDCache 创建一个新的 PPD 缓存实例。
// 参数:
//   - cc: CUPS 核心连接
//   - vendorPPDOptions: 厂商 PPD 选项列表
//
// 返回值:
//   - *ppdCache: 新创建的 PPD 缓存实例
func newPPDCache(cc *cupsCore, vendorPPDOptions []string) *ppdCache {
	cache := make(map[string]*ppdCacheEntry)
	pc := ppdCache{
		cc:               cc,
		vendorPPDOptions: vendorPPDOptions,
		cache:            cache,
	}
	return &pc
}

// quit 释放缓存中所有条目占用的资源。
func (pc *ppdCache) quit() {
	pc.cacheMutex.Lock()
	defer pc.cacheMutex.Unlock()

	for printername, pce := range pc.cache {
		pce.free()
		delete(pc.cache, printername)
	}
}

// removePPD 从缓存中移除指定打印机的缓存条目。
// 参数:
//   - printername: 打印机名称
func (pc *ppdCache) removePPD(printername string) {
	pc.cacheMutex.Lock()
	defer pc.cacheMutex.Unlock()

	if pce, exists := pc.cache[printername]; exists {
		pce.free()
		delete(pc.cache, printername)
	}
}

// getPPDCacheEntry 获取指定打印机的 PPD 缓存条目。
// 参数:
//   - printername: 打印机名称
//
// 返回值:
//   - *cdd.PrinterDescriptionSection: 打印机描述
//   - string: 制造商
//   - string: 型号
//   - lib.DuplexVendorMap: 双面打印厂商映射
//   - error: 获取过程中的错误
func (pc *ppdCache) getPPDCacheEntry(printername string) (*cdd.PrinterDescriptionSection, string, string, lib.DuplexVendorMap, error) {
	pc.cacheMutex.RLock()
	pce, exists := pc.cache[printername]
	pc.cacheMutex.RUnlock()

	if !exists {
		pce, err := createPPDCacheEntry(printername)
		if err != nil {
			return nil, "", "", nil, err
		}
		if err = pce.refresh(pc.cc, pc.vendorPPDOptions); err != nil {
			pce.free()
			return nil, "", "", nil, err
		}

		pc.cacheMutex.Lock()
		defer pc.cacheMutex.Unlock()

		if firstPCE, exists := pc.cache[printername]; exists {
			// 两个条目同时创建。移除较旧的那个。
			delete(pc.cache, printername)
			go firstPCE.free()
		}
		pc.cache[printername] = pce
		description, manufacturer, model, duplexMap := pce.getFields()
		return &description, manufacturer, model, duplexMap, nil

	} else {
		if err := pce.refresh(pc.cc, pc.vendorPPDOptions); err != nil {
			delete(pc.cache, printername)
			pce.free()
			return nil, "", "", nil, err
		}
		description, manufacturer, model, duplexMap := pce.getFields()
		return &description, manufacturer, model, duplexMap, nil
	}
}

// ppdCacheEntry 保存调用 C.cupsGetPPD3 所需的持久数据。
type ppdCacheEntry struct {
	printername  *C.char
	modtime      C.time_t
	description  cdd.PrinterDescriptionSection
	manufacturer string
	model        string
	duplexMap    lib.DuplexVendorMap
	mutex        sync.Mutex
}

// createPPDCacheEntry 创建一个仅设置了名称字段的 ppdCacheEntry 实例，其余为空。
// 调用者必须使用 ppdCacheEntry.free() 释放名称和缓冲区字段。
// 参数:
//   - name: 打印机名称
//
// 返回值:
//   - *ppdCacheEntry: 新创建的缓存条目
//   - error: 创建过程中的错误
func createPPDCacheEntry(name string) (*ppdCacheEntry, error) {
	pce := &ppdCacheEntry{
		printername: C.CString(name),
		modtime:     C.time_t(0),
	}

	return pce, nil
}

// getFields 在锁保护下获取 ppdCacheEntry 中外部关注的字段。
// description 以值（副本）方式传递，以保护缓存的副本。
// 返回值:
//   - cdd.PrinterDescriptionSection: 打印机描述（副本）
//   - string: 制造商
//   - string: 型号
//   - lib.DuplexVendorMap: 双面打印厂商映射
func (pce *ppdCacheEntry) getFields() (cdd.PrinterDescriptionSection, string, string, lib.DuplexVendorMap) {
	pce.mutex.Lock()
	defer pce.mutex.Unlock()
	return pce.description, pce.manufacturer, pce.model, pce.duplexMap
}

// free 释放存储名称和缓冲区字段的内存，并删除缓冲区字段命名的文件。
// 如果文件不存在，不返回错误。
func (pce *ppdCacheEntry) free() {
	pce.mutex.Lock()
	defer pce.mutex.Unlock()

	C.free(unsafe.Pointer(pce.printername))
}

// refresh 调用 cupsGetPPD3() 刷新此 PPD 信息，以防 CUPS 有新的打印机 PPD。
// 参数:
//   - cc: CUPS 核心连接
//   - vendorPPDOptions: 厂商 PPD 选项列表
//
// 返回值:
//   - error: 刷新过程中的错误
func (pce *ppdCacheEntry) refresh(cc *cupsCore, vendorPPDOptions []string) error {
	pce.mutex.Lock()
	defer pce.mutex.Unlock()

	ppdFilename, err := cc.getPPD(pce.printername, &pce.modtime)
	if err != nil {
		return err
	}

	if ppdFilename == nil {
		// 缓存命中。
		return nil
	}

	// （否则）缓存未命中。
	defer C.free(unsafe.Pointer(ppdFilename))
	defer os.Remove(C.GoString(ppdFilename))

	// 从 CUPS 临时文件读取。
	r, err := os.Open(C.GoString(ppdFilename))
	if err != nil {
		return err
	}
	defer r.Close()

	// 写入缓冲区字符串用于翻译。
	var w bytes.Buffer
	if _, err := w.ReadFrom(r); err != nil {
		return err
	}

	description, manufacturer, model, duplexMap := translatePPD(w.String(), vendorPPDOptions)
	if description == nil || manufacturer == "" || model == "" {
		return errors.New("解析 PPD 失败")
	}

	pce.description = *description
	pce.manufacturer = manufacturer
	pce.model = model
	pce.duplexMap = duplexMap

	return nil
}
