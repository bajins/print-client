# 系统要求
* 64 位 Windows 服务器或客户端操作系统
  * Windows 10 客户端或更高版本
  * Windows Server 2016 或更高版本
* 不支持 32 位 Windows
* 内存和 CPU 需求因用户数量、打印机和打印作业数量而异。大多数机器可以轻松应对十余台打印机及常规用户使用。对于服务器环境中数百台打印机的情况，建议使用专用服务器。
* 网络：客户端仅在本局域网子网上通过 HTTP 提供本地（Privet）打印服务；无需互联网连接。同一子网上的客户端必须能够访问客户端的 HTTP API 端口（默认范围为 26000-26999；参见配置中的 `local_port_low`/`local_port_high`）。

# 安装
Windows MSI 安装过程对于单台服务器来说相当简单。高级安装选项请参阅 [Windows MSI 参数](Windows-MSI-Parameters) 和 [Windows 静默安装](Windows-MSI-Silent-Install) 文章。

1. 从项目的发布页面下载最新的 MSI 版本。
1. 双击 MSI 安装程序启动安装。
1. 接受许可证后，系统会提示您设置安装路径，然后客户端文件将被安装。
1. 文件安装完成后，需要对客户端进行配置才能成功完成 MSI 安装并启动客户端。此时会打开一个黑色控制台窗口并运行 `client-util init`，该命令会写入 `print-client.config.json`。
1. 本地（Privet）打印是唯一支持的模式。初始化步骤默认启用该模式，仅询问本地打印相关选项（如 HTTP API 端口范围）。不涉及任何账户、OAuth 或令牌。
1. 服务文件的安装和客户端服务的启动现在应该会完成。服务名称为 **Print Client**。如果服务启动失败，可能是您在控制台窗口中的回答有问题；请尝试取消安装并重新运行 MSI。

# 维护
* 客户端以名为 **Print Client** 的 Windows 服务运行。您可以从"管理工具 > 服务"中停止/启动/重启该服务。
* 也可使用 `client-util` 管理服务：
  ```sh
  client-util create-service    # 创建服务
  client-util start-service     # 启动服务
  client-util stop-service      # 停止服务
  client-util delete-service    # 删除服务
  ```
* 手动运行客户端（交互模式）：
  1. 从 Windows 服务工具中停止客户端服务。
  1. 在客户端服务属性中，复制"可执行路径"。这应该是 `print-client.exe` 的完整 Windows 路径，后跟 `--config-filename` 参数及配置文件的完整路径。
  1. 打开命令提示符，运行上面复制的完整命令；客户端将启动并在控制台中打印进度信息。
* 客户端的配置文件为 `print-client.config.json`，默认位于 `print-client.exe` 所在目录。详情请参阅[配置](Configuration)文章。
