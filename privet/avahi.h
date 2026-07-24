// +build linux freebsd

// 文件名: avahi.h
// 描述: Avahi mDNS 客户端封装的头文件，声明 Avahi 服务发布相关的 C 函数。
//       这些函数供 Go 通过 CGo 调用，实现 Linux/FreeBSD 上的 Privet mDNS 发现。

#ifndef AVAHI_H
#define AVAHI_H

#include <avahi-client/publish.h>
#include <avahi-common/alternative.h>
#include <avahi-common/error.h>
#include <avahi-common/malloc.h>
#include <avahi-common/strlst.h>
#include <avahi-common/thread-watch.h>

#include <stdlib.h> // free

// startAvahiClient 初始化 Avahi 线程化轮询对象和客户端。
// 参数:
//   - threaded_poll: 输出参数，返回新创建的线程化轮询对象
//   - client: 输出参数，返回新创建的 Avahi 客户端
// 返回值: 成功返回 NULL，失败返回错误描述字符串
const char *startAvahiClient(AvahiThreadedPoll **threaded_poll, AvahiClient **client);

// addAvahiGroup 创建新的 Avahi 服务组并添加 mDNS 服务条目。
// 参数:
//   - client: Avahi 客户端实例
//   - group: 输出参数，返回新创建的服务组
//   - printer_name: 打印机名称，作为服务组的用户数据传入
//   - service_name: mDNS 服务名称
//   - port: 服务监听端口
//   - txt: TXT 记录字符串列表
// 返回值: 成功返回 NULL，失败返回错误描述字符串
const char *addAvahiGroup(AvahiClient *client, AvahiEntryGroup **group, const char *printer_name,
    const char *service_name, unsigned short port, AvahiStringList *txt);

// resetAvahiGroup 重置已有服务组并重新填充服务条目（用于名称冲突后重试）。
// 参数:
//   - client: Avahi 客户端实例
//   - group: 已有的服务组
//   - service_name: mDNS 服务名称
//   - port: 服务监听端口
//   - txt: TXT 记录字符串列表
// 返回值: 成功返回 NULL，失败返回错误描述字符串
const char *resetAvahiGroup(AvahiClient *client, AvahiEntryGroup *group, const char *service_name,
    unsigned short port, AvahiStringList *txt);

// updateAvahiGroup 更新已有服务组的 TXT 记录。
// 参数:
//   - group: 已有的服务组
//   - service_name: mDNS 服务名称
//   - txt: 新的 TXT 记录字符串列表
// 返回值: 成功返回 NULL，失败返回错误描述字符串
const char *updateAvahiGroup(AvahiEntryGroup *group, const char *service_name, AvahiStringList *txt);

// removeAvahiGroup 移除并释放 Avahi 服务组。
// 参数:
//   - group: 要移除的服务组
// 返回值: 成功返回 NULL，失败返回错误描述字符串
const char *removeAvahiGroup(AvahiEntryGroup *group);

// stopAvahiClient 停止 Avahi 客户端并释放所有资源。
// 参数:
//   - threaded_poll: 线程化轮询对象
//   - client: Avahi 客户端实例
void stopAvahiClient(AvahiThreadedPoll *threaded_poll, AvahiClient *client);

#endif
