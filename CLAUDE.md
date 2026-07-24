# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## 项目概览

Print Client：一个 Go 守护进程，将本机打印系统（Unix 上的 CUPS、Windows 上的 WinSpool）通过 Privet 协议向局域网客户端提供本地打印能力。

Go module：`print-client`（go 1.26）。依赖 urfave/cli v1、golang.org/x/sys、coreos/go-systemd。

## 目录结构（扁平化）

根目录是 `package main`，含客户端入口 + 编排逻辑（合并自原 manager/monitor/cups-client/windows-client 四个单文件文件夹）：
- `print-client_unix.go`（build tag `linux || darwin || freebsd`）：Unix 入口 main()
- `print-client_windows.go`（build tag `windows`）：Windows 入口 main()
- `printermanager.go`：PrinterManager + NativePrintSystem 接口（无 main，所有平台编译）
- `monitor.go`（build tag `linux || darwin || freebsd`）：Unix 监控（无 main）

库包（子目录）：`cdd`、`cups`、`lib`、`log`、`privet`、`winspool`。`client-util/` 是独立的 package main（工具，5 文件）。

同平台 build tag 互斥：Unix 编译 `print-client_unix.go` + `printermanager.go` + `monitor.go`；Windows 编译 `print-client_windows.go` + `printermanager.go`。`printermanager.go`/`monitor.go` 无 main()，与入口 main() 同包共存不冲突。

## 常用命令

### 构建与测试
```bash
go build ./...                          # 编译全部包
go test ./...                           # 全部测试
go test ./cups -run TestTranslatePPD    # 单个测试
go vet ./...                            # 静态检查
```

### 构建二进制（注入构建日期）
```bash
# 二进制名 = 目录名（print-client）；BuildDate 默认 DEV，ldflags 注入
go install -ldflags "-X print-client/lib.BuildDate=$(date +%Y.%m.%d)" .   # 客户端
go install ./client-util
```

### 运行与配置
- Unix：`./print-client --config-filename <path> --log-to-console`（也可作 systemd 服务，见 `systemd/print-client.service`）
- Windows：`./print-client.exe --config-filename <path>`（交互模式；或 `client-util create-service` 注册服务）
- 生成配置：`client-util init`
- 监控（Unix）：`client-util monitor`
- 本地打印测试（Windows curl）：见 `testdata/test-print.sh`

### CGo 原生依赖（缺则编译失败）
- Linux/Debian：`sudo apt-get install build-essential libcups2-dev libavahi-client-dev`
- Fedora/CentOS：`gcc cups-devel avahi-devel`
- macOS：Xcode 命令行工具（Privet 用 Bonjour，`privet/bonjour.go`）
- Windows：MSYS2/MinGW-w64，`mingw-w64-x86_64-gcc pkg-config cairo poppler glib2`（WinSpool 用 cairo/poppler 渲染 PDF）。构建需 `CGO_ENABLED=1` 且 PATH 含 `C:\msys64\mingw64\bin`。Git 自带 mingw64 不含 gcc/cairo/poppler，不可用。运行 `print-client.exe` 时 PATH 也须含该目录（DLL 依赖）。

> build tag 隔离：Windows 上 `go build ./...` 只构建 Windows 路径（cups/monitor 等被 unix tag 排除），反之亦然。跨平台改动务必同步 `_unix.go`/`_windows.go` 孪生文件。

## 高层架构

### 核心抽象：NativePrintSystem 接口
`printermanager.go` 定义 `NativePrintSystem` 接口（本机打印系统与上层唯一接缝）：
```go
type NativePrintSystem interface {
    GetPrinters() ([]lib.Printer, error)
    GetJobState(printerName string, jobID uint32) (*cdd.PrintJobStateDiff, error)
    Print(printer *lib.Printer, fileName, title, user, jobID, contentType string, ticket *cdd.JobTicket) (uint32, error)
    ReleaseJob(printerName string, jobID uint32) error
    RemoveCachedPPD(printerName string)
}
```
- `cups.CUPS`（Unix，CGo libcups）与 `winspool.WinSpool`（Windows，syscall + cairo/poppler）分别实现。

### 编排核心：PrinterManager
`printermanager.go` 的 `PrinterManager` 协调 native（NativePrintSystem）与 privet（Privet）。通过单个 channel 解耦：
- `jobs chan *lib.Job`：Privet HTTP API 收到作业后写入，PrinterManager 读取调 `native.Print` 出纸。

本地打印数据流（无云服务）：
`/privet/printer/submitdoc`（写临时 PDF）-> `jobs` channel -> `PrinterManager.printJob` -> `native.Print`（CUPS/WinSpool）-> 轮询 `native.GetJobState` -> `lib.Job.UpdateJob` 回调写回 privet jobCache -> `/privet/printer/jobstate` 查询。

### Privet 本地发现（平台差异）
- Linux：`privet/avahi.go`（CGo avahi-client，完整 mDNS）
- macOS：`privet/bonjour.go`（CGo CoreServices，完整 mDNS）
- Windows：`privet/windows.go` 为 no-op 占位（mDNS 未实现），`newZeroconf()` 返回空实现使 Privet 可启动监听 HTTP 端口，但客户端无法自动发现，需 curl 直连端口（`local_port_low`/`high`，默认 26000-26999，每台打印机各占一端口）。

### 平台隔离（build tags）
- `lib/config_unix.go` ↔ `lib/config_windows.go`：Config 结构体、DefaultConfig、Backfill/Sparse、getConfigFilename（Unix 走 XDG，Windows 走可执行文件目录）
- `log/log_unix.go` ↔ `log/log_windows.go`：日志后端（Unix 文件滚动/journal；Windows 事件日志）
- `client-util/main_unix.go` ↔ `main_windows.go`：util 命令集与 createLocalConfig

### 配置系统（lib/config.go + 平台文件）
- JSON 配置，默认 `print-client.config.json`（两平台统一）。
- `lib.GetConfig` 读取；`Config.Backfill` 用 DefaultConfig 补缺失键；`Sparse` 移除默认值键（`client-util backfill-config-file`/`sparse-config-file`）。
- 仅本地模式：`local_printing_enable` 必须为 true（入口校验）。无云端开关。
- 改配置字段需同步：结构体 tag、DefaultConfig、commonBackfill/commonSparse（config.go）、平台 Backfill/Sparse、util init flags 与 createLocalConfig。

### 数据契约：cdd 包
`cdd/` 定义 Device Description 结构体，是本机打印能力 ↔ Privet JSON 的序列化契约。`cups/translate-*.go` 负责 CUPS 属性/PPD/ticket 与 cdd 双向转换，测试最密集。

### 包职责
| 包 | 职责 |
|---|---|
| 根（package main） | 客户端入口（unix/windows）+ PrinterManager + monitor |
| `cdd` | CDD/CDS/CJS/CJT 数据结构 |
| `lib` | Config/Printer/Job/ConcurrentPrinterMap/Semaphore/Backoff/DeepHash |
| `privet` | 本地打印：mDNS 发现（Avahi/Bonjour，Windows no-op）+ 本地 HTTP API |
| `cups` | Unix CUPS 集成（CGo libcups）、PPD 缓存、属性/ticket 转换 |
| `winspool` | Windows 打印后台、Cairo/Poppler PDF 渲染 |
| `client-util` | 工具（init/monitor/backfill/sparse + Windows service 管理） |
| `log` | 日志（滚动文件/journal/事件日志） |

## 测试约定

测试与源码同目录，重点覆盖纯逻辑转换层：
- `cups/translate-*_test.go`：CUPS 属性/PPD/ticket ↔ cdd
- `lib/backoff_test.go`、`lib/deephash_test.go`：退避与深哈希
- `privet/portmanager_test.go`、`privet/xsrf_test.go`：端口管理与 XSRF
- `log/logroller_test.go`：日志滚动

CGo 包（cups/winspool 主体）难以跨平台/无依赖环境测试，测试集中在可纯 Go 验证的转换逻辑。

## Windows 服务/交互双模式
`print-client_windows.go` 的 `runService`：`svc.IsWindowsService()` 检测，服务模式走 `svc.Run`+eventlog，命令行交互模式走 `debug.Run`+console 日志（`log.Start` 分支对应）。原代码两分支反了导致命令行无法运行，已修正。

## Privet 本地打印测试（Windows）
1. `/privet/info`（带任意 `X-Privet-Token` header）-> 响应 body 的 `x-privet-token` 字段为有效 token
2. `/privet/printer/createjob`（带 ticket）-> 返回 job_id
3. `/privet/printer/submitdoc?job_id=<id>`（提交 PDF，Content-Type: application/pdf）-> 触发 native.Print
4. `/privet/printer/jobstate?job_id=<id>` -> 查状态

注意：createjob 必须关联 ticket（submitdoc 带 job_id），否则 winspool.Print 报 nil ticket。见 `testdata/test-print.sh`。

## 其他约定
- 许可证：BSD-style（见 LICENSE），新文件保留版权头。
- `doc/` 为 wiki 文档；`wix/` 为 Windows MSI 脚本（需 WiX Toolset）。
- `systemd/print-client.service`：Linux 服务单元。
- `testdata/` 测试资源（PDF/文本/图片样本 + 本地打印测试脚本）。
