# Print Client

通过 Privet 协议将 Windows、Linux、FreeBSD 或 macOS 计算机上的打印机共享给局域网客户端（ChromeOS、Android 等），无需任何外部依赖。

## 简介

Print Client 是一个专用的系统进程，将本机打印系统（Unix 上的 CUPS、Windows 上的 WinSpool）桥接到 Privet 本地打印协议。它可以在高性能服务器上共享数百台打印机，也可以在树莓派上共享一台打印机。

## 平台

- **Linux/FreeBSD**：CUPS + Avahi（mDNS 自动发现可用）
- **macOS**：CUPS + Bonjour（mDNS 自动发现可用）
- **Windows**：WinSpool（mDNS 自动发现未实现；客户端必须直接连接 HTTP API 端口，参见 `local_port_low`/`local_port_high`）

## 构建

### 原生依赖（CGo）

- Linux/Debian：`sudo apt-get install build-essential libcups2-dev libavahi-client-dev`
- Fedora/CentOS：`gcc cups-devel avahi-devel`
- macOS：Xcode 命令行工具
- Windows：MSYS2/MinGW-w64，运行 `pacman -S --needed mingw-w64-x86_64-gcc mingw-w64-x86_64-pkg-config mingw-w64-x86_64-cairo mingw-w64-x86_64-poppler mingw-w64-x86_64-glib2`

### 构建二进制文件

```sh
go install .          # Unix / Windows（需要 CGo 工具链，CGO_ENABLED=1）
go install ./client-util
```

## 配置

```sh
client-util init
```

编辑生成的配置文件（`print-client.config.json`）；确保 `local_printing_enable: true`。

## 运行

```sh
print-client --config-filename <配置文件路径>             # Unix
print-client.exe --config-filename <配置文件路径>      # Windows
```

## 本地打印测试（Windows）

客户端运行后，从日志中找到 HTTP 端口（范围 26000-26999），然后使用 `testdata/test-print.sh` 通过 Privet API 提交 PDF：

```sh
PORT=26001 PDF=testdata/test.pdf ./testdata/test-print.sh
```

## 项目结构

```
.
├── .github/
│   └── workflows/
│       └── ci.yml                          # CI 构建流程
├── cdd/                                    # CDD/CDS/CJS/CJT 数据结构（Privet JSON 序列化契约）
│   ├── cdd.go
│   ├── cds.go
│   ├── cjs.go
│   └── cjt.go
├── client-util/                            # 工具 CLI（init/monitor/backfill/sparse + Windows 服务管理）
│   ├── init.go
│   ├── main_unix.go
│   ├── main_windows.go
│   ├── monitor.go
│   └── util.go
├── cups/                                   # Unix CUPS 集成（CGo libcups）、PPD 缓存、属性/ticket 转换
│   ├── core.go
│   ├── cups.c                              # CGo C 桥接
│   ├── cups.go
│   ├── cups.h
│   ├── ppdcache.go
│   ├── translate-attrs.go                  # CUPS 属性 ↔ cdd 转换
│   ├── translate-attrs_test.go
│   ├── translate-ppd.go                    # PPD ↔ cdd 转换
│   ├── translate-ppd_test.go
│   ├── translate-ticket.go                 # ticket ↔ cdd 转换
│   └── translate-ticket_test.go
├── doc/                                    # wiki 文档
│   ├── (Linux)-Run-Client-Automatically-on-Boot.md
│   ├── Build-from-source.md
│   ├── Common-problems.md
│   ├── Configuration.md
│   ├── Home.md
│   ├── Install.md
│   ├── Installing-on-Raspberry-Pi-Raspbian-Jessie.md
│   ├── What-is-a-client.md
│   ├── Windows-Event-Log-and-Troubleshooting.md
│   ├── Windows-MSI-Installation.md
│   ├── Windows-MSI-Parameters.md
│   └── Windows-MSI-Silent-Install.md
├── lib/                                    # Config/Printer/Job/ConcurrentPrinterMap/Semaphore/Backoff/DeepHash
│   ├── backoff.go
│   ├── backoff_test.go
│   ├── concprintermap.go
│   ├── config.go
│   ├── config_unix.go
│   ├── config_windows.go
│   ├── deephash.go
│   ├── deephash_test.go
│   ├── job.go
│   ├── printer.go
│   └── semaphore.go
├── log/                                    # 日志（滚动文件/journal/事件日志）
│   ├── log.go
│   ├── log_unix.go
│   ├── log_windows.go
│   ├── logroller.go
│   └── logroller_test.go
├── privet/                                 # 本地打印：mDNS 发现 + HTTP API
│   ├── api-server.go                       # Privet HTTP API 端点
│   ├── avahi.c                             # Linux Avahi mDNS（CGo C 桥接）
│   ├── avahi.go
│   ├── avahi.h
│   ├── bonjour.c                           # macOS Bonjour mDNS（CGo C 桥接）
│   ├── bonjour.go
│   ├── bonjour.h
│   ├── jobcache.go
│   ├── portmanager.go
│   ├── portmanager_test.go
│   ├── privet.go
│   ├── windows.go                          # Windows no-op 占位（mDNS 未实现）
│   ├── xsrf.go
│   └── xsrf_test.go
├── systemd/
│   └── print-client.service                # Linux systemd 服务单元
├── testdata/                               # 测试资源（PDF/文本/图片样本 + 本地打印测试脚本）
│   ├── test-print.sh
│   ├── test.emf
│   ├── test.pdf
│   ├── test.png
│   └── test.txt
├── winspool/                               # Windows 打印后台（syscall + Cairo/Poppler PDF 渲染）
│   ├── cairo.go
│   ├── poppler.go
│   ├── utf16.go
│   ├── win32.go
│   └── winspool.go
├── wix/                                    # Windows MSI 安装包脚本（需 WiX Toolset）
│   ├── LICENSE.rtf
│   ├── README.md
│   ├── build-msi.sh
│   ├── generate-dependencies.sh
│   ├── print-client-x64.wxs
│   └── print-client-x86.wxs
├── print-client_unix.go                    # Unix 入口 main()（build tag: linux/darwin/freebsd）
├── print-client_windows.go                 # Windows 入口 main()（build tag: windows）
├── printermanager.go                       # PrinterManager + NativePrintSystem 接口
├── monitor.go                              # Unix 监控（build tag: linux/darwin/freebsd）
├── print-client.config.json                # 默认配置文件
├── build.sh                                # 构建脚本
├── go.mod
├── go.sum
├── CLAUDE.md
├── LICENSE
└── README.md
```

## 参考

- [https://github.com/google/cloud-print-connector](https://github.com/google/cloud-print-connector)
