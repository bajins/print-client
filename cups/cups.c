// 文件名: cups.c
// 描述: CUPS IPP 属性访问封装的实现，提供 C 字符串数组操作和 IPP 属性值访问函数。
//       核心逻辑包括：字符串数组分配/设置/释放、IPP 结构体字段的间接访问（通过 CUPS 公开 API）、
//       分辨率单位自动转换（cm→inch）。
//       所有函数通过 CGo 被 Go 侧的 cups/core.go 和 cups/cups.go 调用。
//       最低支持 CUPS 1.6（ippGet* 访问器引入版本），不再兼容 CUPS < 1.6。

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

// ============================================================================
// IPP 响应/属性访问函数
// 统一使用 CUPS 公开访问器 API（ippGet* 系列，CUPS >= 1.6），
// 不再使用直接字段访问（ipp_t/ipp_attribute_t 在 CUPS 2.x+ 为不透明类型）。
// ============================================================================

// getIPPRequestStatusCode 获取 IPP 请求的状态码。
// 参数:
//   - ipp: IPP 请求/响应结构体
// 返回值: IPP 状态码
ipp_status_t getIPPRequestStatusCode(ipp_t *ipp) {
    return ippGetStatusCode(ipp);
}

// getFirstAttribute 获取 IPP 响应的第一个属性。
// 参数:
//   - ipp: IPP 请求/响应结构体
// 返回值: 第一个属性指针，无属性时返回 NULL
ipp_attribute_t *getFirstAttribute(ipp_t *ipp) {
    return ippFirstAttribute(ipp);
}

// getNextAttribute 获取 IPP 响应中当前属性的后继属性。
// ippNextAttribute 基于 ipp_t 内部迭代器状态推进，需先调用 getFirstAttribute 初始化。
// 参数:
//   - ipp: IPP 请求/响应结构体（用于迭代器状态）
//   - attr: 当前 IPP 属性（未使用，保留接口兼容）
// 返回值: 下一个属性指针，无后继时返回 NULL
ipp_attribute_t *getNextAttribute(ipp_t *ipp, ipp_attribute_t *attr) {
    (void)attr; // 消除未使用参数警告
    return ippNextAttribute(ipp);
}

// getAttributeGroupTag 获取属性的组标签。
// 参数:
//   - attr: IPP 属性
// 返回值: 属性组标签
ipp_tag_t getAttributeGroupTag(ipp_attribute_t *attr) {
    return ippGetGroupTag(attr);
}

// getAttributeName 获取属性的名称。
// 参数:
//   - attr: IPP 属性
// 返回值: 属性名称字符串，无名称时返回 NULL
const char *getAttributeName(ipp_attribute_t *attr) {
    return ippGetName(attr);
}

// getAttributeCount 获取属性的值数量。
// 参数:
//   - attr: IPP 属性
// 返回值: 值数量
int getAttributeCount(ipp_attribute_t *attr) {
    return ippGetCount(attr);
}

// getAttributeValueTag 获取属性的值类型标签。
// 参数:
//   - attr: IPP 属性
// 返回值: 值类型标签
ipp_tag_t getAttributeValueTag(ipp_attribute_t *attr) {
    return ippGetValueTag(attr);
}

// --- IPP 属性值访问函数 ---

// getAttributeDateValue 获取 IPP 属性的第 i 个日期值。
// 参数:
//   - attr: IPP 属性
//   - i: 值索引
// 返回值: 指向日期值的指针
const ipp_uchar_t *getAttributeDateValue(ipp_attribute_t *attr, int i) {
    return ippGetDate(attr, i);
}

// getAttributeIntegerValue 获取 IPP 属性的第 i 个整数值。
// 参数:
//   - attr: IPP 属性
//   - i: 值索引
// 返回值: 整数值
int getAttributeIntegerValue(ipp_attribute_t *attr, int i) {
    return ippGetInteger(attr, i);
}

// getAttributeStringValue 获取 IPP 属性的第 i 个字符串值。
// 参数:
//   - attr: IPP 属性
//   - i: 值索引
// 返回值: 字符串值指针
const char *getAttributeStringValue(ipp_attribute_t *attr, int i) {
    return ippGetString(attr, i, NULL);
}

// getAttributeValueRange 获取 IPP 属性的第 i 个范围值（下界和上界）。
// ippGetRange 返回下界，上界通过输出参数 upper 返回。
// 参数:
//   - attr: IPP 属性
//   - i: 值索引
//   - lower: 输出参数，范围下界
//   - upper: 输出参数，范围上界
void getAttributeValueRange(ipp_attribute_t *attr, int i, int *lower,
        int *upper) {
    *lower = ippGetRange(attr, i, upper);
}

// getAttributeValueResolution 获取 IPP 属性的第 i 个分辨率值。
// 返回值始终以"每英寸"为单位，若原始单位为"每厘米"则乘以 2.54 自动转换。
// ippGetResolution 返回 X 分辨率，Y 分辨率和单位通过输出参数返回。
// 参数:
//   - attr: IPP 属性
//   - i: 值索引
//   - xres: 输出参数，X 方向分辨率（每英寸）
//   - yres: 输出参数，Y 方向分辨率（每英寸）
void getAttributeValueResolution(ipp_attribute_t *attr, int i, int *xres,
        int *yres) {
    ipp_res_t units;
    *xres = ippGetResolution(attr, i, yres, &units);
    if (IPP_RES_PER_CM == units) {
        // 单位为"每厘米"，转换为"每英寸"（1 英寸 = 2.54 厘米）
        *xres = *xres * 2.54;
        *yres = *yres * 2.54;
    }
}
