- [环境准备](#环境准备)
  - [Linux](#linux)
  - [macOS](#macos)
  - [Windows](#windows)
- [构建](#构建)

## 环境准备

### Linux

客户端在最近的 Ubuntu 和 Debian 版本上开发和测试。

[安装 Go](https://go.dev/doc/install)（1.26 或更高版本）。检查您拥有的 Go 版本：

```
$ go version
go version go1.26 linux/amd64
```

安装原生开发包。客户端使用：
- 构建工具，用于[通过 cgo](https://go.dev/cmd/cgo/) 与 C 库交互
- [CUPS](https://www.cups.org/) 用于打印
- [Avahi](https://avahi.org/) 用于通过 mDNS/DNS-SD 在本地子网上发布自身

如果您的发行版基于 Debian（Ubuntu、Raspbian、Mint 等），以下一行命令即可安装所有依赖：
```
$ sudo apt-get install build-essential libcups2-dev libavahi-client-dev
```

#### Fedora
```sh
$ sudo dnf install gcc cups-devel avahi-devel
```

#### OpenSUSE
```sh
$ sudo zypper install cups-devel avahi-devel
```

#### CentOS 及相关发行版
```sh
$ sudo yum install gcc cups-devel avahi-devel
```

### macOS

安装 Xcode：https://apps.apple.com/app/xcode/id497799835

安装命令行开发者工具：

```
$ xcode-select --install
```

接受许可协议：

```
$ xcodebuild -license
```

### Windows

[安装 MSYS2。](https://www.msys2.org/) 按照说明完成操作，确保 MSYS2 完全更新。

安装开发包。客户端使用 cgo，因此需要 MinGW-w64 C 工具链，且必须设置 `CGO_ENABLED=1`：

```
$ pacman -S --needed mingw-w64-x86_64-gcc mingw-w64-x86_64-pkg-config mingw-w64-x86_64-cairo mingw-w64-x86_64-poppler mingw-w64-x86_64-glib2
```

然后打开 "MSYS2 UCRT64" 或 "MSYS2 MINGW64" 终端并按照下面的构建说明操作。

> **注意**：Git 自带的 mingw64 不含 gcc/cairo/poppler，不可用于构建。运行 `print-client.exe` 时 PATH 也须含 `C:\msys64\mingw64\bin`（DLL 依赖）。

### 其他操作系统

理论上可在任何 BSD 上运行，但需要调整约 10 行代码。如果您想在 BSD 上使用客户端，请通过 GitHub issue 告知我们。

## 构建

在仓库根目录下执行：

```sh
$ go install .
$ go install ./client-util
```

您现在应该有两个新的二进制文件。Windows 下为：`print-client.exe` 和 `client-util.exe`。其他平台为：`print-client` 和 `client-util`。

也可使用构建脚本，自动编译并打包到 `dist/` 目录：

```sh
$ bash build.sh              # 编译 + 打包
$ bash build.sh --no-pack    # 仅编译，不打包
```
