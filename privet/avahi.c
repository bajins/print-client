// +build linux freebsd

// 文件名: avahi.c
// 描述: Avahi mDNS 客户端封装的实现，提供 Linux/FreeBSD 上 Privet 服务的 mDNS 发布能力。
//       核心逻辑包括：Avahi 客户端初始化、服务组创建/重置/更新/移除、客户端停止。
//       所有函数通过 CGo 被 Go 侧的 privet/avahi.go 调用。

#include "avahi.h"
#include "_cgo_export.h"

// SERVICE_TYPE: Privet 协议的 mDNS 服务类型标识
// SERVICE_SUBTYPE: 打印机子类型标识，用于 mDNS 浏览过滤
const char *SERVICE_TYPE = "_privet._tcp",
      *SERVICE_SUBTYPE   = "_printer._sub._privet._tcp";

// startAvahiClient 初始化 Avahi 线程化轮询对象和客户端。
// 创建轮询对象后创建客户端（注册状态变更回调），最后启动轮询线程。
// 参数:
//   - threaded_poll: 输出参数，返回新创建的线程化轮询对象
//   - client: 输出参数，返回新创建的 Avahi 客户端
// 返回值: 成功返回 NULL，失败返回错误描述字符串
const char *startAvahiClient(AvahiThreadedPoll **threaded_poll, AvahiClient **client) {
  // 创建线程化轮询对象
  *threaded_poll = avahi_threaded_poll_new();
  if (!*threaded_poll) {
    return avahi_strerror(avahi_client_errno(*client));
  }

  // 创建 Avahi 客户端，注册状态变更回调 handleClientStateChange
  int error;
  *client = avahi_client_new(avahi_threaded_poll_get(*threaded_poll),
      AVAHI_CLIENT_NO_FAIL, handleClientStateChange, NULL, &error);
  if (!*client) {
    avahi_threaded_poll_free(*threaded_poll);
    return avahi_strerror(error);
  }

  // 启动轮询线程，开始处理 mDNS 事件
  error = avahi_threaded_poll_start(*threaded_poll);
  if (AVAHI_OK != error) {
    avahi_client_free(*client);
    avahi_threaded_poll_free(*threaded_poll);
    return avahi_strerror(error);
  }
  return NULL;
}

// populateGroup 向服务组中添加服务条目、子类型并提交。
// 这是一个内部辅助函数，被 addAvahiGroup 和 resetAvahiGroup 调用。
// 参数:
//   - client: Avahi 客户端实例
//   - group: 服务组
//   - service_name: mDNS 服务名称
//   - port: 服务监听端口
//   - txt: TXT 记录字符串列表
// 返回值: 成功返回 NULL，失败返回错误描述字符串
static const char *populateGroup(AvahiClient *client, AvahiEntryGroup *group,
    const char *service_name, unsigned short port, AvahiStringList *txt) {
  // 添加主服务条目（_privet._tcp）
  int error = avahi_entry_group_add_service_strlst(
      group, AVAHI_IF_UNSPEC, AVAHI_PROTO_UNSPEC, 0, service_name,
      SERVICE_TYPE, NULL, NULL, port, txt);
  if (AVAHI_OK != error) {
    avahi_entry_group_free(group);
    return avahi_strerror(error);
  }

  // 添加打印机子类型（_printer._sub._privet._tcp），用于浏览过滤
  error = avahi_entry_group_add_service_subtype(group, AVAHI_IF_UNSPEC,
      AVAHI_PROTO_UNSPEC, 0, service_name, SERVICE_TYPE, NULL, SERVICE_SUBTYPE);
  if (AVAHI_OK != error) {
    avahi_entry_group_free(group);
    return avahi_strerror(error);
  }

  // 提交服务组，使 mDNS 发布生效
  error = avahi_entry_group_commit(group);
  if (AVAHI_OK != error) {
    avahi_entry_group_free(group);
    return avahi_strerror(error);
  }
  return NULL;
}

// addAvahiGroup 创建新的 Avahi 服务组并添加 mDNS 服务条目。
// 服务组的状态变更回调为 handleGroupStateChange，用户数据为 printer_name。
// 参数:
//   - client: Avahi 客户端实例
//   - group: 输出参数，返回新创建的服务组
//   - printer_name: 打印机名称，作为服务组的用户数据传入
//   - service_name: mDNS 服务名称
//   - port: 服务监听端口
//   - txt: TXT 记录字符串列表
// 返回值: 成功返回 NULL，失败返回错误描述字符串
const char *addAvahiGroup(AvahiClient *client, AvahiEntryGroup **group, const char *printer_name,
    const char *service_name, unsigned short port, AvahiStringList *txt) {
  // 创建服务组，注册状态变更回调
  *group = avahi_entry_group_new(client, handleGroupStateChange, (void *)printer_name);
  if (!*group) {
    return avahi_strerror(avahi_client_errno(client));
  }
  return populateGroup(client, *group, service_name, port, txt);
}

// resetAvahiGroup 重置已有服务组并重新填充服务条目。
// 用于名称冲突后以新名称重试注册。
// 参数:
//   - client: Avahi 客户端实例
//   - group: 已有的服务组
//   - service_name: 新的 mDNS 服务名称
//   - port: 服务监听端口
//   - txt: TXT 记录字符串列表
// 返回值: 成功返回 NULL，失败返回错误描述字符串
const char *resetAvahiGroup(AvahiClient *client, AvahiEntryGroup *group, const char *service_name,
    unsigned short port, AvahiStringList *txt) {
  // 重置服务组，清除所有已有条目
  avahi_entry_group_reset(group);
  return populateGroup(client, group, service_name, port, txt);
}

// updateAvahiGroup 更新已有服务组的 TXT 记录。
// 不改变服务名称和端口，仅更新 TXT 属性（如在线/离线状态）。
// 参数:
//   - group: 已有的服务组
//   - service_name: mDNS 服务名称
//   - txt: 新的 TXT 记录字符串列表
// 返回值: 成功返回 NULL，失败返回错误描述字符串
const char *updateAvahiGroup(AvahiEntryGroup *group, const char *service_name, AvahiStringList *txt) {
  int error = avahi_entry_group_update_service_txt_strlst(group, AVAHI_IF_UNSPEC,
      AVAHI_PROTO_UNSPEC, 0, service_name, SERVICE_TYPE, NULL, txt);
  if (AVAHI_OK != error) {
    return avahi_strerror(error);
  }
  return NULL;
}

// removeAvahiGroup 移除并释放 Avahi 服务组，停止该打印机的 mDNS 发布。
// 参数:
//   - group: 要移除的服务组
// 返回值: 成功返回 NULL，失败返回错误描述字符串
const char *removeAvahiGroup(AvahiEntryGroup *group) {
  int error = avahi_entry_group_free(group);
  if (AVAHI_OK != error) {
    return avahi_strerror(error);
  }
  return NULL;
}

// stopAvahiClient 停止 Avahi 客户端并释放所有资源。
// 依次停止轮询线程、释放客户端、释放轮询对象。
// 参数:
//   - threaded_poll: 线程化轮询对象
//   - client: Avahi 客户端实例
void stopAvahiClient(AvahiThreadedPoll *threaded_poll, AvahiClient *client) {
  avahi_threaded_poll_stop(threaded_poll);
  avahi_client_free(client);
  avahi_threaded_poll_free(threaded_poll);
}
