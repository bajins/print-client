## 概述

以下步骤将使 CUPS 服务器上的所有打印机通过 Privet 协议共享给本地子网客户端（ChromeOS、Android 等），通过 mDNS/DNS-SD 发现。此过程无需创建或维护任何配置文件。

如果您想调整客户端（本地 API 端口范围、打印机过滤、日志、CUPS 选项），请在完成这些步骤后参阅[配置](Configuration)。

## 二进制文件

我们目前没有可供下载的二进制文件。
请参阅[从源码构建](Build-from-source)。

## 平台准备

运行客户端之前，确保所需的客户端库已就绪：CUPS 和 Avahi。

如果您的发行版基于 Debian（Ubuntu、Raspbian、Mint 等），以下一行命令即可安装所有依赖：
```
$ sudo apt-get install cups libcups2 libavahi-client3 avahi-daemon
```

OpenSUSE：
```sh
$ sudo zypper install cups cups-libs libavahi-client3 avahi
```

CentOS 及相关发行版：
```sh
$ sudo yum install cups cups-libs avahi-libs avahi
```

## 运行客户端

您还需要一个运行中的 CUPS 服务器。标准 CUPS 客户端配置适用：
- [`/etc/cups/client.conf`](https://www.cups.org/doc/man-client.conf.html)
- `~/.cups/client.conf`
- 环境变量 `CUPS_SERVER` 和 `CUPS_ENCRYPTION`

运行客户端：
```sh
$ print-client
```

客户端默认将日志写入 `/tmp/print-client.INFO`（及其他日志文件）。也可通过 `--log-to-console` 参数将日志同时输出到控制台：
```sh
$ print-client --log-to-console
```

如果 CUPS 服务器上安装了打印机，那么这些打印机现在应该可以通过 Privet 协议在本地子网上使用。在同一网络上的 ChromeOS 或 Android 客户端上打印到新发现的打印机来测试。

Ctrl-C 将停止客户端。

## 创建配置文件

如果您需要配置文件，这是[创建配置文件](Configuration)的好时机。

## 开机自动运行

请参阅 [(Linux) 开机自动运行客户端]((Linux)-Run-Client-Automatically-on-Boot) 说明。

**注意：**
- 由于我默认有一台 PDF 打印机，我必须为 `print-client` 用户创建一个主目录
- 并将自己添加到 `print-client` 组以读取 `/home/print-client/PDF` 文件夹
```
sudo mkhomedir_helper print-client
sudo chmod -R 776 /home/print-client
sudo adduser YOURNAME print-client
```
