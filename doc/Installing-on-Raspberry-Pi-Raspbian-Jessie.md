以下说明假设您的树莓派上已经有一个正常运行的 CUPS 服务器。
如果没有，此教程可能对您有帮助：https://samhobbs.co.uk/2014/07/raspberry-pi-print-scanner-server

> **注意**：Raspbian Jessie 已于 2020 年停止支持。以下步骤同样适用于 Raspberry Pi OS（Bullseye/Bookworm 及更新版本），建议使用受支持的系统版本。

首先，[从源码构建](Build-from-source)。

创建无特权 `print-client` 系统用户：
```
sudo useradd -s /usr/sbin/nologin -r -M print-client
```
创建 /opt/print-client：
```
sudo mkdir /opt/print-client
```
将二进制文件移动到 /opt/print-client：
```
sudo mv ~/go/bin/print-client /opt/print-client
```
```
sudo mv ~/go/bin/client-util /opt/print-client
```
确保二进制文件可执行：
```
sudo chmod 755 /opt/print-client/print-client
```
```
sudo chmod 755 /opt/print-client/client-util
```
将二进制文件的所有者更改为 print-client：
```
sudo chown print-client:print-client /opt/print-client/print-client
```
```
sudo chown print-client:print-client /opt/print-client/client-util
```
创建配置（仅本地/Privet 打印；远程打印已不再支持）：
```
sudo /opt/print-client/client-util init
```
示例会话：
```
"本地打印"是指客户端直接通过本地子网打印到客户端，
不需要也不使用 Internet 连接。
启用本地打印？
y

配置文件 /home/pi/print-client.config.json 已准备就绪。
```
将配置文件移动到 /opt/print-client/：
```
sudo mv ~/print-client.config.json /opt/print-client/
```
更改配置文件的权限：
```
sudo chmod 660 /opt/print-client/print-client.config.json
```
将配置文件的所有者更改为 print-client：
```
sudo chown print-client:print-client /opt/print-client/print-client.config.json
```

如果您希望客户端开机自动启动，请参阅 [(Linux) 开机自动运行客户端]((Linux)-Run-Client-Automatically-on-Boot)，然后
重启您的树莓派即可！
