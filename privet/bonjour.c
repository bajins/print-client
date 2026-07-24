// +build darwin

// 文件名: bonjour.c
// 描述: Bonjour (macOS) mDNS 服务封装的实现，提供 macOS 上 Privet 服务的 mDNS 发布能力。
//       核心逻辑包括：CFStreamError 转换、注册回调、Bonjour 服务创建/更新/停止。
//       所有函数通过 CGo 被 Go 侧的 privet/bonjour.go 调用。

#include "bonjour.h"
#include "_cgo_export.h"

// streamErrorToString 将 CFStreamError 转换为人类可读的字符串描述。
// 参数:
//   - error: 指向 CFStreamError 结构体的指针
// 返回值: 动态分配的错误描述字符串，调用者需负责释放
char *streamErrorToString(CFStreamError *error) {
    const char *errorDomain;
    switch (error->domain) {
    case kCFStreamErrorDomainCustom:
        errorDomain = "custom";
        break;
    case kCFStreamErrorDomainPOSIX:
        errorDomain = "POSIX";
        break;
    case kCFStreamErrorDomainMacOSStatus:
        errorDomain = "MacOS status";
        break;
    default:
        errorDomain = "unknown";
        break;
    }

    char *err = NULL;
    asprintf(&err, "domain %s code %d", errorDomain, error->error);
    return err;
}

// registerCallback 是 CFNetService 注册回调函数。
// 当 Bonjour 服务注册过程中发生错误时被调用，将错误信息通过 logBonjourError 传回 Go 侧。
// 参数:
//   - service: 触发回调的 CFNetService 引用
//   - streamError: 流错误信息
//   - info: 用户数据，此处为打印机名的 CFStringRef
void registerCallback(CFNetServiceRef service, CFStreamError *streamError, void *info) {
    CFStringRef printerName = (CFStringRef)info;

    // 将 CFStringRef 转换为 C 字符串
    char *printerNameC = malloc(sizeof(char) * (CFStringGetLength(printerName) + 1));
    char *streamErrorC = streamErrorToString(streamError);
    char *error = NULL;
    asprintf(&error, "Error while announcing Bonjour service for printer %s: %s",
            printerNameC, streamErrorC);

    // 调用 Go 侧的错误日志函数
    logBonjourError(error);

    // 释放所有动态分配的内存
    CFRelease(printerName);
    free(printerNameC);
    free(streamErrorC);
    free(error);
}

// startBonjour 创建并注册 Bonjour 服务。
// 将 C 字符串参数转换为 CoreFoundation 类型，构造 TXT 记录字典后注册服务。
// 参数:
//   - name: 服务名称（打印机名）
//   - type: 服务类型（如 "_privet._tcp"）
//   - port: 服务监听端口
//   - ty: TXT 记录中的 ty 字段（打印机型号描述）
//   - note: TXT 记录中的 note 字段（打印机备注，可为空）
//   - url: TXT 记录中的 url 字段
//   - id: TXT 记录中的 id 字段（设备标识）
//   - cs: TXT 记录中的 cs 字段（连接状态，online/offline）
//   - err: 输出参数，失败时返回错误描述字符串
// 返回值: 成功返回已注册的 CFNetServiceRef，失败返回 NULL
CFNetServiceRef startBonjour(const char *name, const char *type, unsigned short int port, const char *ty, const char *note, const char *url, const char *id, const char *cs, char **err) {
    // 将 C 字符串转换为 CFStringRef
    CFStringRef nameCF = CFStringCreateWithCString(NULL, name, kCFStringEncodingASCII);
    CFStringRef typeCF = CFStringCreateWithCString(NULL, type, kCFStringEncodingASCII);
    CFStringRef tyCF = CFStringCreateWithCString(NULL, ty, kCFStringEncodingASCII);
        CFStringRef noteCF = CFStringCreateWithCString(NULL, note, kCFStringEncodingASCII);
    CFStringRef urlCF = CFStringCreateWithCString(NULL, url, kCFStringEncodingASCII);
    CFStringRef idCF = CFStringCreateWithCString(NULL, id, kCFStringEncodingASCII);
    CFStringRef csCF = CFStringCreateWithCString(NULL, cs, kCFStringEncodingASCII);

    // 构造 TXT 记录字典
    CFMutableDictionaryRef dict = CFDictionaryCreateMutable(NULL, 0,
            &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
    CFDictionarySetValue(dict, CFSTR("txtvers"), CFSTR("1"));
    CFDictionarySetValue(dict, CFSTR("ty"), tyCF);
        if (CFStringGetLength(noteCF) > 0) {
        // 仅在备注非空时添加 note 字段
        CFDictionarySetValue(dict, CFSTR("note"), noteCF);
        }
    CFDictionarySetValue(dict, CFSTR("url"), urlCF);
    CFDictionarySetValue(dict, CFSTR("type"), CFSTR("printer"));
    CFDictionarySetValue(dict, CFSTR("id"), idCF);
    CFDictionarySetValue(dict, CFSTR("cs"), csCF);

    // 将字典序列化为 TXT 记录数据
    CFDataRef txt = CFNetServiceCreateTXTDataWithDictionary(NULL, dict);

    // 创建 CFNetService 并设置 TXT 数据
    CFNetServiceRef service = CFNetServiceCreate(NULL, CFSTR("local"), typeCF, nameCF, port);
    CFNetServiceSetTXTData(service, txt);

    // 设置客户端上下文：context 拥有 nameCF，服务释放时会自动调用 CFRelease
    CFNetServiceClientContext context = {0, (void *) nameCF, NULL, CFRelease, NULL};
    CFNetServiceSetClient(service, registerCallback, &context);
    CFNetServiceScheduleWithRunLoop(service, CFRunLoopGetCurrent(), kCFRunLoopCommonModes);

    // 禁用自动重命名，名称冲突时由 Go 侧处理
    CFOptionFlags options = kCFNetServiceFlagNoAutoRename;
    CFStreamError error;

    if (!CFNetServiceRegisterWithOptions(service, options, &error)) {
        // 注册失败，构造错误信息
        char *errorString = streamErrorToString(&error);
        asprintf(err, "Failed to register Bonjour service: %s", errorString);
        free(errorString);
        CFRelease(service);
        service = NULL;
    }

    // 释放临时 CoreFoundation 对象
    CFRelease(typeCF);
    CFRelease(tyCF);
    CFRelease(noteCF);
    CFRelease(urlCF);
    CFRelease(idCF);
    CFRelease(csCF);
    CFRelease(dict);
    CFRelease(txt);

    return service;
}

// updateBonjour 更新已有 Bonjour 服务的 TXT 记录。
// 重建 TXT 字典并设置到服务上，用于更新在线状态等属性。
// 参数:
//   - service: 已注册的 Bonjour 服务引用
//   - ty: TXT 记录中的 ty 字段（打印机型号描述）
//   - note: TXT 记录中的 note 字段（打印机备注，可为空）
//   - url: TXT 记录中的 url 字段
//   - id: TXT 记录中的 id 字段（设备标识）
//   - cs: TXT 记录中的 cs 字段（连接状态，online/offline）
void updateBonjour(CFNetServiceRef service, const char *ty, const char *note, const char *url, const char *id, const char *cs) {
    // 将 C 字符串转换为 CFStringRef
    CFStringRef tyCF = CFStringCreateWithCString(NULL, ty, kCFStringEncodingASCII);
    CFStringRef noteCF = CFStringCreateWithCString(NULL, note, kCFStringEncodingASCII);
    CFStringRef urlCF = CFStringCreateWithCString(NULL, url, kCFStringEncodingASCII);
    CFStringRef idCF = CFStringCreateWithCString(NULL, id, kCFStringEncodingASCII);
    CFStringRef csCF = CFStringCreateWithCString(NULL, cs, kCFStringEncodingASCII);

    // 重建 TXT 记录字典
    CFMutableDictionaryRef dict = CFDictionaryCreateMutable(NULL, 0,
            &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
    CFDictionarySetValue(dict, CFSTR("txtvers"), CFSTR("1"));
    CFDictionarySetValue(dict, CFSTR("ty"), tyCF);
        if (CFStringGetLength(noteCF) > 0) {
        CFDictionarySetValue(dict, CFSTR("note"), noteCF);
        }
    CFDictionarySetValue(dict, CFSTR("url"), urlCF);
    CFDictionarySetValue(dict, CFSTR("type"), CFSTR("printer"));
    CFDictionarySetValue(dict, CFSTR("id"), idCF);
    CFDictionarySetValue(dict, CFSTR("cs"), csCF);

    // 将新字典序列化并更新到服务
    CFDataRef txt = CFNetServiceCreateTXTDataWithDictionary(NULL, dict);
    CFNetServiceSetTXTData(service, txt);

    // 释放临时 CoreFoundation 对象
    CFRelease(tyCF);
    CFRelease(noteCF);
    CFRelease(urlCF);
    CFRelease(idCF);
    CFRelease(csCF);
    CFRelease(dict);
    CFRelease(txt);
}

// stopBonjour 停止 Bonjour 服务并释放关联资源。
// 从 RunLoop 中移除、清除客户端回调、取消服务、释放引用。
// 参数:
//   - service: 要停止的 Bonjour 服务引用
void stopBonjour(CFNetServiceRef service) {
    CFNetServiceUnscheduleFromRunLoop(service, CFRunLoopGetCurrent(), kCFRunLoopCommonModes);
    CFNetServiceSetClient(service, NULL, NULL);
    CFNetServiceCancel(service);
    CFRelease(service);
}
