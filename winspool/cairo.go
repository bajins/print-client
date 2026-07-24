//go:build windows
// +build windows

// 文件名: cairo.go
// 包名: winspool
// 描述: 本文件封装 Cairo CGo 调用，实现 Win32 打印表面创建、图像表面管理、
// 绘图上下文操作（变换、裁剪、字体、文本绘制）等功能。
// 核心逻辑包括：CairoSurface/CairoContext 生命周期管理、Cairo 状态码转 Go error。

package winspool

/*
#cgo pkg-config: cairo-win32
#include <cairo.h>
#include <cairo-win32.h>
#include <stdlib.h> // free
*/
import "C"

import (
	"fmt"
	"unsafe"
)

// CAIRO_FORMAT_ARGB32 是 Cairo 预乘 ARGB32 像素格式常量：每个像素为 32 位值，
// 在小端主机上字节排列为 B, G, R, A（原生值 0xAARRGGBB）。Alpha 已预乘到 R、G、B 通道。
const CAIRO_FORMAT_ARGB32 = 0

// cairoStatusToError 将 Cairo 状态码转换为 Go error。
// 参数:
//   - status: Cairo 状态码
//
// 返回值:
//   - error: 对应的 Go 错误
func cairoStatusToError(status C.cairo_status_t) error {
	s := C.cairo_status_to_string(status)
	return fmt.Errorf("Cairo 错误: %s", C.GoString(s))
}

// CairoSurface 表示一个 Cairo 表面对象的句柄。
type CairoSurface uintptr

// nativePointer 返回 CairoSurface 的 C 指针。
func (s CairoSurface) nativePointer() *C.struct__cairo_surface {
	return (*C.struct__cairo_surface)(unsafe.Pointer(s))
}

// CairoWin32PrintingSurfaceCreate 基于 Win32 DC 创建 Cairo 打印表面。
// 参数:
//   - hDC: Windows 设备上下文句柄
//
// 返回值:
//   - CairoSurface: 创建的表面句柄
//   - error: 创建失败时的错误
func CairoWin32PrintingSurfaceCreate(hDC HDC) (CairoSurface, error) {
	cHDC := (*C.struct_HDC__)(unsafe.Pointer(hDC))
	surface := C.cairo_win32_printing_surface_create(cHDC)
	s := CairoSurface(unsafe.Pointer(surface))
	if err := s.status(); err != nil {
		return 0, err
	}
	return s, nil
}

// status 检查表面的当前状态，非零则返回错误。
// 返回值:
//   - error: 表面状态异常时的错误
func (s CairoSurface) status() error {
	status := C.cairo_surface_status(s.nativePointer())
	if status != 0 {
		return cairoStatusToError(status)
	}
	return nil
}

// ShowPage 完成当前页面的绘制并推进到下一页。
// 返回值:
//   - error: 操作失败时的错误
func (s CairoSurface) ShowPage() error {
	C.cairo_surface_show_page(s.nativePointer())
	return s.status()
}

// Finish 完成表面的所有操作，释放后端资源。
// 返回值:
//   - error: 操作失败时的错误
func (s CairoSurface) Finish() error {
	C.cairo_surface_finish(s.nativePointer())
	return s.status()
}

// Destroy 销毁 Cairo 表面，释放资源并将句柄置零。
// 返回值:
//   - error: 销毁失败时的错误
func (s *CairoSurface) Destroy() error {
	C.cairo_surface_destroy(s.nativePointer())
	if err := s.status(); err != nil {
		return err
	}

	*s = 0
	return nil
}

// GetDeviceOffset 返回表面的设备偏移量。
// 返回值:
//   - xOffset: X 方向偏移
//   - yOffset: Y 方向偏移
//   - error: 获取失败时的错误
func (s *CairoSurface) GetDeviceOffset() (float64, float64, error) {
	var xOffset, yOffset float64
	C.cairo_surface_get_device_offset(s.nativePointer(), (*C.double)(&xOffset), (*C.double)(&yOffset))
	return xOffset, yOffset, s.status()
}

// GetDeviceScale 返回表面的设备缩放比例。
// 返回值:
//   - xScale: X 方向缩放
//   - yScale: Y 方向缩放
//   - error: 获取失败时的错误
func (s *CairoSurface) GetDeviceScale() (float64, float64, error) {
	var xScale, yScale float64
	C.cairo_surface_get_device_scale(s.nativePointer(), (*C.double)(&xScale), (*C.double)(&yScale))
	return xScale, yScale, s.status()
}

// SetFallbackResolution 设置表面的回退分辨率（PPI）。
// 参数:
//   - xPPI: X 方向分辨率
//   - yPPI: Y 方向分辨率
//
// 返回值:
//   - error: 设置失败时的错误
func (s *CairoSurface) SetFallbackResolution(xPPI, yPPI float64) error {
	C.cairo_surface_set_fallback_resolution(s.nativePointer(), C.double(xPPI), C.double(yPPI))
	return s.status()
}

// CairoContext 表示一个 Cairo 绘图上下文的句柄。
type CairoContext uintptr

// nativePointer 返回 CairoContext 的 C 指针。
func (c CairoContext) nativePointer() *C.struct__cairo {
	return (*C.struct__cairo)(unsafe.Pointer(c))
}

// CairoCreateContext 基于指定表面创建 Cairo 绘图上下文。
// 参数:
//   - surface: 目标 Cairo 表面
//
// 返回值:
//   - CairoContext: 创建的上下文句柄
//   - error: 创建失败时的错误
func CairoCreateContext(surface CairoSurface) (CairoContext, error) {
	context := C.cairo_create(surface.nativePointer())
	c := CairoContext(unsafe.Pointer(context))
	if err := c.status(); err != nil {
		return 0, err
	}
	return c, nil
}

// status 检查上下文的当前状态，非零则返回错误。
// 返回值:
//   - error: 上下文状态异常时的错误
func (c CairoContext) status() error {
	status := C.cairo_status(c.nativePointer())
	if status != 0 {
		return cairoStatusToError(status)
	}
	return nil
}

// Destroy 销毁 Cairo 上下文，释放资源并将句柄置零。
// 返回值:
//   - error: 销毁失败时的错误
func (c *CairoContext) Destroy() error {
	C.cairo_destroy(c.nativePointer())

	*c = 0
	return nil
}

// Save 保存上下文的当前状态到状态栈。
// 返回值:
//   - error: 保存失败时的错误
func (c CairoContext) Save() error {
	C.cairo_save(c.nativePointer())
	return c.status()
}

// Restore 从状态栈恢复上下文状态，与 Save 配对使用。
// 返回值:
//   - error: 恢复失败时的错误
func (c CairoContext) Restore() error {
	C.cairo_restore(c.nativePointer())
	return c.status()
}

// IdentityMatrix 将上下文的变换矩阵重置为单位矩阵。
// 返回值:
//   - error: 操作失败时的错误
func (c CairoContext) IdentityMatrix() error {
	C.cairo_identity_matrix(c.nativePointer())
	return c.status()
}

// CairoMatrix 表示 Cairo 的仿射变换矩阵。
type CairoMatrix struct {
	xx float64
	yx float64
	xy float64
	yy float64
	x0 float64
	y0 float64
}

// GetMatrix 获取上下文的当前变换矩阵。
// 返回值:
//   - *CairoMatrix: 当前变换矩阵
//   - error: 获取失败时的错误
func (c CairoContext) GetMatrix() (*CairoMatrix, error) {
	var m CairoMatrix
	C.cairo_get_matrix(c.nativePointer(), (*C.struct__cairo_matrix)(unsafe.Pointer(&m)))
	return &m, c.status()
}

// Translate 对上下文应用平移变换。
// 参数:
//   - x: X 方向平移量
//   - y: Y 方向平移量
//
// 返回值:
//   - error: 操作失败时的错误
func (c CairoContext) Translate(x, y float64) error {
	C.cairo_translate(c.nativePointer(), C.double(x), C.double(y))
	return c.status()
}

// Scale 对上下文应用缩放变换。
// 参数:
//   - x: X 方向缩放比例
//   - y: Y 方向缩放比例
//
// 返回值:
//   - error: 操作失败时的错误
func (c CairoContext) Scale(x, y float64) error {
	C.cairo_scale(c.nativePointer(), C.double(x), C.double(y))
	return c.status()
}

// Clip 将当前路径裁剪到上下文中。
// 返回值:
//   - error: 操作失败时的错误
func (c CairoContext) Clip() error {
	C.cairo_clip(c.nativePointer())
	return c.status()
}

// Rectangle 在上下文中添加一个矩形路径。
// 参数:
//   - x: 矩形左上角 X 坐标
//   - y: 矩形左上角 Y 坐标
//   - width: 矩形宽度
//   - height: 矩形高度
//
// 返回值:
//   - error: 操作失败时的错误
func (c CairoContext) Rectangle(x, y, width, height float64) error {
	C.cairo_rectangle(c.nativePointer(), C.double(x), C.double(y), C.double(width), C.double(height))
	return c.status()
}

// CairoImageSurfaceCreateForData 封装 cairo_image_surface_create_for_data。
// 返回的表面引用（不复制）提供的像素缓冲区，因此 data 在表面生命周期内必须保持有效且不变。
// stride 是每行的字节数。
// 参数:
//   - data: 像素数据指针
//   - format: 像素格式（如 CAIRO_FORMAT_ARGB32）
//   - width: 图像宽度
//   - height: 图像高度
//   - stride: 每行字节数
//
// 返回值:
//   - CairoSurface: 创建的图像表面
//   - error: 创建失败时的错误
func CairoImageSurfaceCreateForData(data unsafe.Pointer, format, width, height, stride int) (CairoSurface, error) {
	surface := C.cairo_image_surface_create_for_data(
		(*C.uchar)(data),
		C.cairo_format_t(format),
		C.int(width),
		C.int(height),
		C.int(stride),
	)
	s := CairoSurface(unsafe.Pointer(surface))
	if err := s.status(); err != nil {
		return 0, err
	}
	return s, nil
}

// CairoSetSourceSurface 封装 cairo_set_source_surface，将表面设置为上下文的源图案，
// 并指定在用户坐标系中的 (x, y) 偏移。
// 参数:
//   - c: Cairo 绘图上下文
//   - surface: 源表面
//   - x: X 偏移（用户单位）
//   - y: Y 偏移（用户单位）
//
// 返回值:
//   - error: 操作失败时的错误
func CairoSetSourceSurface(c CairoContext, surface CairoSurface, x, y float64) error {
	C.cairo_set_source_surface(c.nativePointer(), surface.nativePointer(), C.double(x), C.double(y))
	return c.status()
}

// CairoPaint 封装 cairo_paint，将当前源图案合成到整个表面。
// 参数:
//   - c: Cairo 绘图上下文
//
// 返回值:
//   - error: 操作失败时的错误
func CairoPaint(c CairoContext) error {
	C.cairo_paint(c.nativePointer())
	return c.status()
}

// CairoSelectFontFace 封装 cairo_select_font_face，设置字体族、倾斜和粗细。
// family 是字体族名称；slant 是 CAIRO_FONT_SLANT_* 常量；weight 是 CAIRO_FONT_WEIGHT_* 常量。
// 参数:
//   - c: Cairo 绘图上下文
//   - family: 字体族名称
//   - slant: 字体倾斜常量
//   - weight: 字体粗细常量
//
// 返回值:
//   - error: 操作失败时的错误
func CairoSelectFontFace(c CairoContext, family string, slant, weight int) error {
	cFamily := C.CString(family)
	defer C.free(unsafe.Pointer(cFamily))
	C.cairo_select_font_face(c.nativePointer(), cFamily, C.cairo_font_slant_t(slant), C.cairo_font_weight_t(weight))
	return c.status()
}

// CairoSetFontSize 封装 cairo_set_font_size，设置当前字体大小（用户单位，上下文按比例缩放时为点）。
// 参数:
//   - c: Cairo 绘图上下文
//   - size: 字体大小
//
// 返回值:
//   - error: 操作失败时的错误
func CairoSetFontSize(c CairoContext, size float64) error {
	C.cairo_set_font_size(c.nativePointer(), C.double(size))
	return c.status()
}

// CairoMoveTo 封装 cairo_move_to，在用户坐标 (x, y) 处开始新的子路径。
// 对于文本操作，定位基线原点。
// 参数:
//   - c: Cairo 绘图上下文
//   - x: X 坐标
//   - y: Y 坐标
//
// 返回值:
//   - error: 操作失败时的错误
func CairoMoveTo(c CairoContext, x, y float64) error {
	C.cairo_move_to(c.nativePointer(), C.double(x), C.double(y))
	return c.status()
}

// CairoShowText 封装 cairo_show_text，使用当前字体在当前点绘制 UTF-8 字符串。
// 参数:
//   - c: Cairo 绘图上下文
//   - text: 要绘制的 UTF-8 文本
//
// 返回值:
//   - error: 操作失败时的错误
func CairoShowText(c CairoContext, text string) error {
	cText := C.CString(text)
	defer C.free(unsafe.Pointer(cText))
	C.cairo_show_text(c.nativePointer(), cText)
	return c.status()
}

// CairoFontExtents 封装 cairo_font_extents，返回当前字体的上升量、下降量和推荐行高（均为用户单位）。
// 参数:
//   - c: Cairo 绘图上下文
//
// 返回值:
//   - ascent: 字体上升量
//   - descent: 字体下降量
//   - height: 推荐行高
//   - err: 获取失败时的错误
func CairoFontExtents(c CairoContext) (ascent, descent, height float64, err error) {
	var ext C.cairo_font_extents_t
	C.cairo_font_extents(c.nativePointer(), &ext)
	return float64(ext.ascent), float64(ext.descent), float64(ext.height), c.status()
}
