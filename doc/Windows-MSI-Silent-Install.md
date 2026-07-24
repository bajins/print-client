- [简介](#简介)
- [方法 A（预构建配置，完全静默）](#方法-a预构建配置完全静默)
- [方法 B（在每台目标机器上初始化）](#方法-b在每台目标机器上初始化)

# 简介
可以跨 Windows 机器自动安装 Print Client MSI。自动/静默安装允许在多台服务器上快速部署客户端（零售终端、远程打印客户端等）。

客户端仅执行本地（Privet）打印；不保存凭据、刷新令牌或账户绑定。因此单个配置文件可以安全地在多台机器间复用，无需保护任何实例级别的密钥。

# 方法 A（预构建配置，完全静默）
1. 在主设备上安装一次客户端（或仅运行 `client-util init`）以生成 `print-client.config.json`。检查并根据需要调整 `local_port_low`/`local_port_high`、`printer_blacklist`、`display_name_prefix` 等配置项。

2. 将该配置文件连同客户端 MSI 文件一起复制到每台目标机器。

3. 在每台目标机器上静默运行安装，并告诉安装程序使用预构建的配置而非运行初始化：
    ```
    msiexec /qr /i print-client.msi CONFIGFILE="c:\path\to\print-client.config.json"
    ```
   由于设置了 `CONFIGFILE`，安装程序会完全跳过 `client-util init`，因此不会打开控制台窗口，也不会出现任何提示。

# 方法 B（在每台目标机器上初始化）
如果您希望每台目标机器在安装时自行生成配置，可以通过 `INITPARAMS` 非交互式地传递初始化参数。本地打印是唯一支持的模式，因此只需 `--local-printing-enable=true` 即可跳过初始化提示：

```
msiexec /qr /i print-client.msi INITPARAMS="--local-printing-enable=true --local-port-low=26000 --local-port-high=26999"
```

运行 `client-util init --help` 查看完整的初始化参数列表。此方法会在每台目标机器上运行 `client-util init`，因此除非使用 `/qn`（无 UI）替代 `/qr`，否则控制台窗口可能会短暂闪现。
