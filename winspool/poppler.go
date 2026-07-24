//go:build windows
// +build windows

// 文件名: poppler.go
// 包名: winspool
// 描述: 本文件封装 Poppler/GLib CGo 调用，实现 PDF 文档加载、页面获取与渲染功能。
// 核心逻辑包括：GError 转 Go error、PopplerDocument/PopplerPage 的生命周期管理。

package winspool

/*
#cgo pkg-config: poppler-glib

#include <glib/poppler.h>
#include <glib.h>

#include <stdlib.h> // free
*/
import "C"

import (
	"errors"
	"fmt"
	"path/filepath"
	"unsafe"
)

// gErrorToGoError 将 C GError 转换为 Go error，处理特殊错误域和消息。
// 参数:
//   - gerr: 指向 C GError 的指针，可为 nil
//
// 返回值:
//   - 转换后的 Go error
func gErrorToGoError(gerr *C.GError) error {
	if gerr == nil {
		return errors.New("Poppler/GLib: 未知错误")
	}

	defer C.g_error_free(gerr)

	message := C.GoString((*C.char)(gerr.message))
	if message == "No error" {
		// 处理命名文件不存在时返回的不一致错误消息
		quarkString := C.GoString((*C.char)(C.g_quark_to_string(gerr.domain)))
		if "g-file-error-quark" == quarkString {
			return fmt.Errorf("Poppler/GLib: 文件错误，代码 %d", gerr.code)
		}
		return fmt.Errorf("Poppler/GLib: 未知错误，域 %d，代码 %d", gerr.domain, gerr.code)
	}

	return fmt.Errorf("Poppler/GLib: %s", C.GoString((*C.char)(gerr.message)))
}

// PopplerDocument 表示一个 Poppler PDF 文档的句柄。
type PopplerDocument uintptr

// nativePointer 返回 PopplerDocument 的 C 指针。
func (d PopplerDocument) nativePointer() *C.struct__PopplerDocument {
	return (*C.struct__PopplerDocument)(unsafe.Pointer(d))
}

// PopplerDocumentNewFromFile 从文件创建 Poppler 文档对象。
// 参数:
//   - filename: PDF 文件路径
//
// 返回值:
//   - PopplerDocument: 文档句柄
//   - error: 加载失败时的错误
func PopplerDocumentNewFromFile(filename string) (PopplerDocument, error) {
	filename, err := filepath.Abs(filename)
	if err != nil {
		return 0, err
	}

	cFilename := (*C.gchar)(C.CString(filename))
	defer C.free(unsafe.Pointer(cFilename))

	var gerr *C.GError
	uri := C.g_filename_to_uri(cFilename, nil, &gerr)
	if uri == nil || gerr != nil {
		return 0, gErrorToGoError(gerr)
	}
	defer C.g_free(C.gpointer(uri))

	doc := C.poppler_document_new_from_file((*C.char)(uri), nil, &gerr)
	if gerr != nil {
		return 0, gErrorToGoError(gerr)
	}

	return PopplerDocument(unsafe.Pointer(doc)), nil
}

// GetNPages 返回文档的总页数。
// 返回值:
//   - 文档页数
func (d PopplerDocument) GetNPages() int {
	n := C.poppler_document_get_n_pages(d.nativePointer())
	return int(n)
}

// GetPage 返回指定索引的页面对象。
// 参数:
//   - index: 页面索引（从 0 开始）
//
// 返回值:
//   - PopplerPage: 页面句柄
func (d PopplerDocument) GetPage(index int) PopplerPage {
	p := C.poppler_document_get_page(d.nativePointer(), C.int(index))
	return PopplerPage(uintptr(unsafe.Pointer(p)))
}

// Unref 释放 PopplerDocument 引用，将句柄置零。
func (d *PopplerDocument) Unref() {
	C.g_object_unref(C.gpointer(*d))
	*d = 0
}

// PopplerPage 表示 Poppler PDF 文档中的一页。
type PopplerPage uintptr

// nativePointer 返回 PopplerPage 的 C 指针。
func (p PopplerPage) nativePointer() *C.struct__PopplerPage {
	return (*C.struct__PopplerPage)(unsafe.Pointer(p))
}

// GetSize 返回页面的宽度和高度，单位为点（1/72 英寸）。
// 返回值:
//   - width: 页面宽度（点）
//   - height: 页面高度（点）
//   - error: 获取失败时的错误
func (p PopplerPage) GetSize() (float64, float64, error) {
	var width, height C.double
	C.poppler_page_get_size(p.nativePointer(), &width, &height)
	return float64(width), float64(height), nil
}

// RenderForPrinting 将页面渲染到指定的 Cairo 上下文，用于打印输出。
// 参数:
//   - context: Cairo 渲染上下文
func (p PopplerPage) RenderForPrinting(context CairoContext) {
	C.poppler_page_render_for_printing(p.nativePointer(), context.nativePointer())
}

// Unref 释放 PopplerPage 引用，将句柄置零。
func (p *PopplerPage) Unref() {
	C.g_object_unref(C.gpointer(*p))
	*p = 0
}
