// 文件名: cups.h
// 描述: CUPS IPP 属性访问封装的头文件，声明 C 字符串数组操作和 IPP 属性值访问函数。
//       这些函数供 Go 通过 CGo 调用，绕过 cgo 无法直接访问的 IPP 结构体私有字段。
//       同时为 CUPS 1.6 之前的版本提供兼容性宏定义。

#ifndef CUPS_H
#define CUPS_H

// 自 CUPS 1.6 起，ipp 结构体的属性变为私有，仅提供访问器函数（STR #3928）。
// 此宏定义使属性重新变为公开，以便客户端可同时兼容 1.6 前后版本的库编译。
#define _IPP_PRIVATE_STRUCTURES 1

#include <cups/cups.h>
#include <cups/ppd.h>
#include <stddef.h>      // size_t
#include <stdlib.h>      // free, calloc, malloc
#include <sys/socket.h>  // AF_UNSPEC
#include <sys/utsname.h> // uname
#include <time.h>        // time_t

// IPP 作业属性名常量
extern const char
    *JOB_STATE,                  // 作业状态属性名
    *JOB_MEDIA_SHEETS_COMPLETED, // 已完成介质页数属性名
    *POST_RESOURCE,              // HTTP POST 资源路径
    *REQUESTED_ATTRIBUTES,       // 请求属性列表属性名
    *JOB_URI_ATTRIBUTE,          // 作业 URI 属性名
    *IPP;                        // IPP 协议标识

// newArrayOfStrings 分配并初始化一个 char** 数组，所有元素初始化为 NULL。
// 参数:
//   - size: 数组大小
// 返回值: 新分配的字符串数组指针
char **newArrayOfStrings(int size);

// setStringArrayValue 设置字符串数组中指定索引的值。
// 参数:
//   - stringArray: 字符串数组
//   - index: 目标索引
//   - value: 要设置的字符串值
void setStringArrayValue(char **stringArray, int index, char *value);

// freeStringArrayAndStrings 释放字符串数组及其所有非 NULL 元素。
// 参数:
//   - stringArray: 字符串数组
//   - size: 数组大小
void freeStringArrayAndStrings(char **stringArray, int size);

// getIPPRequestStatusCode 获取 IPP 请求的状态码。
// 此字段对 cgo 不可见（原因不明），需通过此 C 函数间接访问。
// 参数:
//   - ipp: IPP 请求/响应结构体
// 返回值: IPP 状态码
ipp_status_t getIPPRequestStatusCode(ipp_t *ipp);

// getAttributeDateValue 获取 IPP 属性的第 i 个日期值。
// 参数:
//   - attr: IPP 属性
//   - i: 值索引
// 返回值: 指向日期值的指针
const ipp_uchar_t *getAttributeDateValue(ipp_attribute_t *attr, int i);

// getAttributeIntegerValue 获取 IPP 属性的第 i 个整数值。
// 参数:
//   - attr: IPP 属性
//   - i: 值索引
// 返回值: 整数值
int getAttributeIntegerValue(ipp_attribute_t *attr, int i);

// getAttributeStringValue 获取 IPP 属性的第 i 个字符串值。
// 参数:
//   - attr: IPP 属性
//   - i: 值索引
// 返回值: 字符串值指针
const char *getAttributeStringValue(ipp_attribute_t *attr, int i);

// getAttributeValueRange 获取 IPP 属性的第 i 个范围值（下界和上界）。
// 参数:
//   - attr: IPP 属性
//   - i: 值索引
//   - lower: 输出参数，范围下界
//   - upper: 输出参数，范围上界
void getAttributeValueRange(ipp_attribute_t *attr, int i, int *lower, int *upper);

// getAttributeValueResolution 获取 IPP 属性的第 i 个分辨率值。
// 返回值始终以"每英寸"为单位，若原始单位为"每厘米"则自动转换。
// 参数:
//   - attr: IPP 属性
//   - i: 值索引
//   - xres: 输出参数，X 方向分辨率（每英寸）
//   - yres: 输出参数，Y 方向分辨率（每英寸）
void getAttributeValueResolution(ipp_attribute_t *attr, int i, int *xres, int *yres);

// CUPS 1.7 之前版本的兼容性定义
#ifndef _CUPS_API_1_7
// ippValidateAttributes 为旧版 CUPS 提供属性验证的桩函数（始终返回验证通过）。
int ippValidateAttributes(ipp_t *ipp);

// httpConnect2 为旧版 CUPS 提供 httpConnect2 的兼容实现。
// 忽略 addrlist 参数（客户端不使用），使用旧版 httpConnectEncrypt。
// 参数:
//   - host: 主机名
//   - port: 端口号
//   - addrlist: 地址列表（忽略）
//   - family: 地址族
//   - encryption: 加密模式
//   - blocking: 是否阻塞
//   - msec: 超时毫秒数（忽略，旧版使用 30000）
//   - cancel: 取消标志
// 返回值: HTTP 连接句柄
http_t *httpConnect2(const char *host, int port, http_addrlist_t *addrlist, int family,
                     http_encryption_t encryption, int blocking, int msec, int *cancel);

// 旧版 CUPS API 名称到新版名称的宏映射
# define HTTP_ENCRYPTION_IF_REQUESTED HTTP_ENCRYPT_IF_REQUESTED
# define HTTP_ENCRYPTION_NEVER        HTTP_ENCRYPT_NEVER
# define HTTP_ENCRYPTION_REQUIRED     HTTP_ENCRYPT_REQUIRED
# define HTTP_ENCRYPTION_ALWAYS       HTTP_ENCRYPT_ALWAYS
# define HTTP_STATUS_OK               HTTP_OK
# define HTTP_STATUS_NOT_MODIFIED     HTTP_NOT_MODIFIED
# define IPP_OP_CUPS_GET_PRINTERS     CUPS_GET_PRINTERS
# define IPP_OP_GET_JOB_ATTRIBUTES    IPP_GET_JOB_ATTRIBUTES
# define IPP_STATUS_OK                IPP_OK
# define IPP_STATUS_ERROR_NOT_FOUND   IPP_NOT_FOUND
#endif

#endif
