## 为什么需要配置？

您可能完全不需要配置客户端。默认配置已启用本地（Privet）打印，因此客户端开箱即用：它通过 mDNS/DNS-SD 发现将您的打印机共享给本地子网上的客户端（ChromeOS、Android 等），无需 Internet 连接。

仅在需要调整行为时才创建配置文件：调整本地 HTTP API 端口范围、使用黑名单/白名单过滤打印机、更改日志详细程度或设置 CUPS 专用选项。

## 快速开始

运行以下命令创建名为 `print-client.config.json` 的配置文件。

Unix：
```sh
$ client-util init
```

Windows：
```sh
client-util.exe init
```

初始化器仅配置本地（Privet）打印；远程打印已不再支持，因此 `local_printing_enable` 必须保持 `true`。

要使用配置文件，运行客户端。`--config-filename` 参数是可选的；不指定时，客户端将查找名为 `print-client.config.json` 的文件：
```sh
$ print-client --config-filename print-client.config.json
```

## 配置文件参数

### 文件格式

客户端配置文件为 JSON 格式，结构如下：

```
{
  "string_name": "value",
  "boolean_name": true,
  "integer_name": 123,
  "list_name": [
    "value0",
    "value1"
  ]
}
```

### 通用选项

这些选项适用于所有平台（Linux、macOS、Windows）。

| 选项 | 说明 |
|------|------|
| `local_printing_enable` | 启用本地（Privet）打印，即打印客户端与本地子网上的客户端直接通信。必须为 `true`；远程打印已不再支持。 |
| `cups_job_queue_size` | 限制本机打印系统中排队的作业数量。超出限制的作业将在客户端队列中等待。> **注意**：虽然 JSON key 含 `cups_` 前缀，但此选项在所有平台（包括 Windows）上均生效，待后续重命名。 |
| `cups_printer_poll_interval` | 检查本机打印系统打印机变更（状态、能力）的间隔时间。当客户端与打印服务器在同一主机上时，此值可以安全地设置得较小（如 `10s`）。> **注意**：虽然 JSON key 含 `cups_` 前缀，但此选项在所有平台（包括 Windows）上均生效，待后续重命名。 |
| `cups_job_full_username` | 创建本机打印作业时是否使用完整用户名（joe@example.com 而非 joe）。> **注意**：虽然 JSON key 含 `cups_` 前缀，但此选项在所有平台（包括 Windows）上均生效，待后续重命名。 |
| `prefix_job_id_to_job_title` | 将客户端作业 ID 添加到本机打印作业标题的开头。用于调试。 |
| `display_name_prefix` | 为每台打印机的显示名称添加前缀。 |
| `printer_blacklist` | 要忽略的打印机名称。Windows 默认黑名单为 `Fax`、`CutePDF Writer`、`Microsoft XPS Document Writer`、`Microsoft Print to PDF`；Unix 默认为空列表。 |
| `printer_whitelist` | 要共享的打印机名称。如果为空或不存在，则共享所有已发现的打印机（减去 `printer_blacklist` 中的打印机）。 |
| `log_level` | 最低日志严重级别阈值。可选值为 `"FATAL"`、`"ERROR"`、`"WARNING"`、`"INFO"`、`"DEBUG"`。 |
| `local_port_low` | Privet 本地 API 使用的 HTTP API 端口范围下限。 |
| `local_port_high` | Privet 本地 API 使用的 HTTP API 端口范围上限。 |

### CUPS 专用选项

这些选项仅在 Linux、macOS 和 FreeBSD 上使用，这些平台的本机打印系统为 CUPS。

| 选项 | 说明 |
|------|------|
| `cups_max_connections` | 限制与 CUPS 服务器的连接数量。 |
| `cups_connect_timeout` | 打开与 CUPS 服务器的新连接时的等待时间。 |
| `cups_printer_attributes` | 转换为能力标签的 CUPS 打印机属性。可用于监控某个 CUPS 打印机属性。默认列表是客户端正常运行所必需的。 |
| `cups_vendor_ppd_options` | 要启用的 CUPS PPD 选项，按 PPD MainKeyword 列出。要启用所有 PPD 选项，请列出 `"all"` 而非逐个 MainKeyword（注意：某些打印机会暴露数十个无法正确转换的 PPD 选项）。 |
| `cups_ignore_raw_printers` | 默认忽略原始打印机；可在此更改。 |
| `cups_ignore_class_printers` | 默认忽略 CUPS 类。 |
| `copy_printer_info_to_display_name` | 使用 CUPS `printer-info` 属性作为打印机的显示名称。否则使用 `printer-name` 属性。 |
| `log_file_name` | 日志文件名。 |
| `log_file_max_megabytes` | 日志文件最大大小。 |
| `log_max_files` | 日志文件最大数量。 |
| `log_to_journal` | 记录到 systemd journal 而非文件。 |
| `monitor_socket_filename` | `client-util -monitor` 工具使用此 Unix 套接字查询客户端。默认将此文件放在 `/tmp`；更传统的位置是 `/var/spool`。 |

### Windows 专用说明

Windows 平台无额外配置选项。配置文件查找顺序为：
1. `--config-filename` 指定的绝对路径
2. 相对于当前工作目录的路径
3. 相对于 `print-client.exe` 所在目录的路径

Windows 默认黑名单包含 `Fax`、`CutePDF Writer`、`Microsoft XPS Document Writer`、`Microsoft Print to PDF`，可在 `printer_blacklist` 中修改。
