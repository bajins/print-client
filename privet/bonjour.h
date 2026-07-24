// +build darwin

// 文件名: bonjour.h
// 描述: Bonjour (macOS) mDNS 服务封装的头文件，声明 Bonjour 服务发布相关的 C 函数。
//       这些函数供 Go 通过 CGo 调用，实现 macOS 上的 Privet mDNS 发现。

#ifndef BONJOUR_H
#define BONJOUR_H

#include <CFNetwork/CFNetServices.h>
#include <CoreFoundation/CFString.h>
#include <CoreFoundation/CFStream.h>

#include <stdio.h>  // asprintf
#include <stdlib.h> // free

// startBonjour 创建并注册 Bonjour 服务。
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
CFNetServiceRef startBonjour(const char *name, const char *type,
        unsigned short int port, const char *ty, const char *note, const char *url,
        const char *id, const char *cs, char **err);

// updateBonjour 更新已有 Bonjour 服务的 TXT 记录。
// 参数:
//   - service: 已注册的 Bonjour 服务引用
//   - ty: TXT 记录中的 ty 字段（打印机型号描述）
//   - note: TXT 记录中的 note 字段（打印机备注，可为空）
//   - url: TXT 记录中的 url 字段
//   - id: TXT 记录中的 id 字段（设备标识）
//   - cs: TXT 记录中的 cs 字段（连接状态，online/offline）
void updateBonjour(CFNetServiceRef service, const char *ty, const char *note, const char *url,
        const char *id, const char *cs);

// stopBonjour 停止 Bonjour 服务并释放关联资源。
// 参数:
//   - service: 要停止的 Bonjour 服务引用
void stopBonjour(CFNetServiceRef service);

#endif
