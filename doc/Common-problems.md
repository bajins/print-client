## 运行

### "pull 函数中出现 4097 错误"
```
$ print-client
E0914 23:30:21.437047    8860 print-client_unix.go:33] Print Client for CUPS version DEV-linux
Print Client for CUPS version DEV-linux
E0914 23:30:24.203739    8860 print-client_unix.go:119] 本地模式已就绪
本地模式已就绪
E0914 23:31:24.221903    8860 printermanager.go:207] Sync failed while calling GetPrinters(): Failed to call cupsDoRequest() [IPP_OP_CUPS_GET_PRINTERS]: Failed to connect to CUPS server /var/run/cups/cups.sock:631 because 4097 Error in the pull function.
```

尚不清楚此问题的原因，可能与 CUPS 和 TLS 有关。如果客户端与 CUPS 服务器运行在同一台机器上，一种变通方法是在与 CUPS 通信时不使用 TLS。

```
$ CUPS_ENCRYPTION=NEVER print-client
```

也可以在 `/etc/cups/client.conf` 中关闭加密。

### "Failed to register my-printer locally: Failed to add Avahi group: Not permitted"
此错误发生在 Avahi 守护进程被配置为禁止发布服务时。完整日志条目：

```
W0922 11:44:22.777678   29547 printermanager.go:116] Failed to register my-printer locally: Failed to add Avahi group: Not permitted
```

可以在 `/etc/avahi/avahi-daemon.conf` 中将 Avahi 守护进程配置从：
```
...
[publish]
disable-publishing=yes
disable-user-service-publishing=yes
...
```

改为：
```
...
[publish]
disable-publishing=no
disable-user-service-publishing=no
...
```

### 打印机已同步；数量为 0
在 Linux / macOS 上使用 CUPS 时，请确保服务器已启用共享，并且要共享的打印机也已标记为共享。这是 `print-client` 能够识别并通过本地（Privet）打印共享打印机的前提条件。

## Windows

### 打印机未显示
客户端会忽略原生名称匹配 `printer_blacklist` 配置项的打印机。默认黑名单为 `Fax`、`CutePDF Writer`、`Microsoft XPS Document Writer`、`Microsoft Print to PDF`。编辑 `print-client.config.json` 中的 `printer_blacklist`（或将该打印机添加到 `printer_whitelist`），然后重启 **Print Client** 服务即可使被屏蔽的打印机可见。

### 客户端无法发现打印机
在 Windows 上，mDNS/零配置广播尚未实现，因此客户端无法在网络上自动发现打印机。客户端必须直接连接到客户端的 HTTP API 端口。端口从 `local_port_low`-`local_port_high` 范围中选择（默认 26000-26999）；实际端口在客户端启动时打印在日志中。通过直接访问该端口来提交作业（例如使用 `curl`）。

### PDF 作业渲染失败
在 Windows 上，PDF 渲染通过 Cairo 和 Poppler 完成（通过 CGo 链接，需 `CGO_ENABLED=1`）。构建需要 MSYS2/MinGW-w64 软件包 `mingw-w64-x86_64-cairo`、`mingw-w64-x86_64-poppler` 和 `mingw-w64-x86_64-glib2`（以及 `gcc` 和 `pkg-config`），生成的依赖 DLL 必须与 `print-client.exe` 捆绑在一起。如果客户端启动但无法渲染或提交 PDF 作业，请验证 `print-client.exe` 旁边是否存在 Cairo/Poppler/GLib 的 DLL（MSI 安装时会将它们放置在二进制文件旁边）。
