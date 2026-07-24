## 客户端

客户端（client）是一个守护进程，用于桥接本机打印系统与局域网打印客户端。它将本机已有的打印机通过 Privet 协议发布到局域网，使网络内的客户端无需专用驱动即可发现并使用这些打印机。

## Print Client

本项目即 Print Client，它将 CUPS（Linux/macOS/FreeBSD）或 Windows Print Spooler 上的打印机通过 Privet 协议发布到本地网络。主要特性：

- 使用 [Go 语言](https://go.dev/) 实现，运行高效、并发良好。
  - 在树莓派上带单台打印机也能稳定运行。
  - 也能在数百台打印机的高负载下稳定服务。
- 简化多打印机管理。
  - 一台 CUPS/Windows 服务器，一个 Print Client，即可管理数百台打印机。
  - 即使部分打印机自带网络打印能力，也可统一接入 Print Client 以便集中管理。
- 本地打印质量通常优于打印机内置的网络打印实现。
- 相比升级打印机固件，升级本机软件更加便捷。
- 完全本地化，无云依赖。
  - 打印作业始终在本机与局域网内完成，不会上传至任何云端服务。这对以下场景尤为重要：
    - 需满足 HIPAA 等合规要求的站点
    - 无 Internet 接入的站点
    - Internet 接入不稳定的站点
  - Print Client 在未提供配置文件时，默认即以本地模式运行。

### 平台差异

- **Linux/FreeBSD**：CUPS + Avahi（mDNS 自动发现可用）
- **macOS**：CUPS + Bonjour（mDNS 自动发现可用）
- **Windows**：WinSpool（mDNS 自动发现未实现；客户端必须直接连接 HTTP API 端口，参见配置中的 `local_port_low`/`local_port_high`）
