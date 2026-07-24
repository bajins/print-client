// 文件名: cups.c
// 描述: CUPS IPP 属性访问封装的实现，提供 C 字符串数组操作和 IPP 属性值访问函数。
//       核心逻辑包括：字符串数组分配/设置/释放、IPP 结构体私有字段的间接访问（绕过 cgo 限制）、
//       分辨率单位自动转换（cm→inch）、旧版 CUPS API 兼容。
//       所有函数通过 CGo 被 Go 侧的 cups/core.go 和 cups/cups.go 调用。

#include "cups.h"

// IPP 作业属性名常量定义
const char
    *JOB_STATE                  = "job-state",
    *JOB_MEDIA_SHEETS_COMPLETED = "job-media-sheets-completed",
    *POST_RESOURCE              = "/",
    *REQUESTED_ATTRIBUTES       = "requested-attributes",
    *JOB_URI_ATTRIBUTE          = "job-uri",
    *IPP                        = "ipp";

// newArrayOfStrings 分配并初始化一个 char** 数组，所有元素初始化为 NULL。
// 使用 calloc 确保 NULL 初始化，Go 侧可安全检查未设置的元素。
// 参数:
//   - size: 数组大小
// 返回值: 新分配的字符串数组指针
char **newArrayOfStrings(int size) {
    return calloc(size, sizeof(char *));
}

// setStringArrayValue 设置字符串数组中指定索引的值。
// 参数:
//   - stringArray: 字符串数组
//   - index: 目标索引
//   - value: 要设置的字符串值
void setStringArrayValue(char **stringArray, int index, char *value) {
    stringArray[index] = value;
}

// freeStringArrayAndStrings 释放字符串数组及其所有非 NULL 元素。
// 先逐个释放非 NULL 的字符串，再释放数组本身。
// 参数:
//   - stringArray: 字符串数组
//   - size: 数组大小
void freeStringArrayAndStrings(char **stringArray, int size) {
    int i;
    for (i = 0; i < size; i++) {
        if (stringArray[i] != NULL)
            free(stringArray[i]);
    }
    free(stringArray);
}

// getIPPRequestStatusCode 获取 IPP 请求的状态码。
// 此字段对 cgo 不可见（原因不明），需通过此 C 函数间接访问。
// 参数:
//   - ipp: IPP 请求/响应结构体
// 返回值: IPP 状态码
ipp_status_t getIPPRequestStatusCode(ipp_t *ipp) {
    return ipp->request.status.status_code;
}

// getAttributeDateValue 获取 IPP 属性的第 i 个日期值。
// 参数:
//   - attr: IPP 属性
//   - i: 值索引
// 返回值: 指向日期值的指针
const ipp_uchar_t *getAttributeDateValue(ipp_attribute_t *attr, int i) {
    return attr->values[i].date;
}

// getAttributeIntegerValue 获取 IPP 属性的第 i 个整数值。
// 参数:
//   - attr: IPP 属性
//   - i: 值索引
// 返回值: 整数值
int getAttributeIntegerValue(ipp_attribute_t *attr, int i) {
    return attr->values[i].integer;
}

// getAttributeStringValue 获取 IPP 属性的第 i 个字符串值。
// 参数:
//   - attr: IPP 属性
//   - i: 值索引
// 返回值: 字符串值指针
const char *getAttributeStringValue(ipp_attribute_t *attr, int i) {
    return attr->values[i].string.text;
}

// getAttributeValueRange 获取 IPP 属性的第 i 个范围值（下界和上界）。
// 参数:
//   - attr: IPP 属性
//   - i: 值索引
//   - lower: 输出参数，范围下界
//   - upper: 输出参数，范围上界
void getAttributeValueRange(ipp_attribute_t *attr, int i, int *lower,
        int *upper) {
    *lower = attr->values[i].range.lower;
    *upper = attr->values[i].range.upper;
}

// getAttributeValueResolution 获取 IPP 属性的第 i 个分辨率值。
// 返回值始终以"每英寸"为单位，若原始单位为"每厘米"则乘以 2.54 自动转换。
// 参数:
//   - attr: IPP 属性
//   - i: 值索引
//   - xres: 输出参数，X 方向分辨率（每英寸）
//   - yres: 输出参数，Y 方向分辨率（每英寸）
void getAttributeValueResolution(ipp_attribute_t *attr, int i, int *xres,
        int *yres) {
    if (IPP_RES_PER_CM == attr->values[i].resolution.units) {
        // 单位为"每厘米"，转换为"每英寸"（1 英寸 = 2.54 厘米）
        *xres = attr->values[i].resolution.xres * 2.54;
        *yres = attr->values[i].resolution.yres * 2.54;
    } else {
        // 单位已经是"每英寸"，直接返回
        *xres = attr->values[i].resolution.xres;
        *yres = attr->values[i].resolution.yres;
    }
}

// CUPS 1.7 之前版本的兼容性实现
#ifndef _CUPS_API_1_7
// ippValidateAttributes 为旧版 CUPS 提供属性验证的桩函数。
// 旧版 CUPS 没有此函数，始终返回 1（验证通过）以跳过属性校验。
int ippValidateAttributes(ipp_t *ipp) {
    return 1;
}

// httpConnect2 为旧版 CUPS 提供 httpConnect2 的兼容实现。
// 忽略 addrlist 参数（客户端不使用），使用旧版 httpConnectEncrypt。
// 旧版 CUPS 使用固定超时 30000 毫秒。
// 参数:
//   - host: 主机名
//   - port: 端口号
//   - addrlist: 地址列表（忽略）
//   - family: 地址族
//   - encryption: 加密模式
//   - blocking: 是否阻塞
//   - msec: 超时毫秒数（忽略）
//   - cancel: 取消标志
// 返回值: HTTP 连接句柄
http_t *httpConnect2(const char *host, int port, http_addrlist_t *addrlist, int family,
                     http_encryption_t encryption, int blocking, int msec, int *cancel) {
    return httpConnectEncrypt(host, port, encryption);
}
#endif
