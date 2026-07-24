# 使用 Systemd 的系统（包括 Ubuntu 15 及更高版本，以及 Raspbian）

前提条件：

1. 系统用户/组 `print-client` 已存在
2. `print-client` 位于 `/opt/print-client/print-client`
3. `print-client` 用户对 `/opt/print-client/print-client` 有执行权限
4. `print-client.config.json` 位于 `/opt/print-client/print-client.config.json`
5. `print-client` 用户对 `/opt/print-client/print-client.config.json` 有读取权限

从仓库中的示例 systemd 服务文件开始并安装：

    sudo install -o root -m 0664 systemd/print-client.service /etc/systemd/system

启用 Print Client 服务：

    sudo systemctl enable print-client.service

启动 Print Client 服务：

    sudo systemctl start print-client.service

查看 Print Client 服务状态：

    sudo systemctl status print-client.service

停止 Print Client 服务：

    sudo systemctl stop print-client.service

# 使用 Upstart 的系统（包括 Ubuntu 14 及更早版本）

> **注意**：Ubuntu 14.04 已于 2019 年停止支持。以下内容仅供仍在运行旧系统的用户参考，建议升级到使用 Systemd 的版本。

创建非特权 `print-client` 系统用户：

    sudo useradd -s /usr/sbin/nologin -r -M print-client

将二进制文件的所有者更改为 print-client：

    sudo chown print-client:print-client /opt/print-client/print-client
    sudo chown print-client:print-client /opt/print-client/client-util

将配置文件的所有者更改为 print-client：

    sudo chown print-client:print-client /opt/print-client/print-client.config.json

创建文件 `/etc/init/print-client.conf`，内容如下：

```sh
description "Print Client daemon to forward requests to CUPS"
author      "LinuxLover <linux@klomp.ca>"

start on (local-filesystems and net-device-up and started cups)
stop on runlevel [!2345]

respawn
exec su -l -s /bin/sh -c "/opt/print-client/print-client --config-filename /opt/print-client/print-client.config.json" print-client
```

# 其他系统

> **注意**：`/etc/rc.local` 在现代 Linux 发行版中已被弃用（Systemd 已取代 init.d）。以下内容仅供仍在使用 rc.local 的旧系统参考。

在 `/etc/rc.local` 文件末尾的 `exit 0` 行之前添加以下内容。注意：此处假设 `print-client` 安装在 `/home/pi/print-client/print-client`。

```sh
# Print Client:
#   sleep:                                      等待网络接口启动的权宜之计
#   su ... pi:                                  以用户 "pi" 运行
#   --login:                                    使用 "pi" 而非 "root" 的环境
#   --command:                                  运行此命令
#   /home/pi/print-client/print-client:   要运行的程序
#   &:                                          在"后台"运行该命令
sleep 60
su --login --command /home/pi/print-client/print-client pi &
```

# Debian init.d 即 start-stop-daemon

> **注意**：SysV init.d 在现代 Debian/Ubuntu 中已被 Systemd 取代。以下内容仅供仍在使用 SysV init 的旧系统参考。

以下示例启动脚本应在 SysV init.d/ 目录中正常工作。
假设 2 和 4 中的二进制文件和配置文件位置不同：

2. 二进制文件位于 `/usr/local/bin/print-client`

4. 配置文件位于 `/etc/print-client/print-client.config.json`

PID 文件创建在标准位置 `/var/run/print-client/print-client.pid`。

```
#! /bin/sh
### BEGIN INIT INFO
# Provides:          print-client
# Required-Start:    $syslog
# Required-Stop:     $syslog
# Should-Start:      $network avahi-daemon
# Should-Stop:       $network
# X-Start-Before:
# X-Stop-After:
# Default-Start:     2 3 4 5
# Default-Stop:      1
# Short-Description: Print Client
# Description:       轮询本地 (Privet) 打印作业并转发至 CUPS
### END INIT INFO

# 作者：Ulrich Hahn

PATH=/usr/local/sbin:/usr/local/bin:/sbin:/bin:/usr/sbin:/usr/bin
OPTS='--config-filename /etc/print-client/print-client.config.json'
DAEMON=/usr/local/bin/print-client
NAME=print-client
PIDFILE=/var/run/$NAME/$NAME.pid
DESC="Print Client"
SCRIPTNAME=/etc/init.d/print-client
USER=print-client

unset TMPDIR

# 如果软件包未安装则退出
test -x $DAEMON || exit 0

. /lib/lsb/init-functions

# 获取时区设置。
if [ -z "$TZ" -a -e /etc/timezone ]; then
    TZ=`cat /etc/timezone`
    export TZ
fi


case "$1" in
  start)
        log_daemon_msg "正在启动 $DESC" "$NAME"

        mkdir -p `dirname "$PIDFILE"`

        start-stop-daemon --make-pidfile --background --chuid $USER --start --oknodo --pidfile "$PIDFILE" --exec $DAEMON --\
 $OPTS
        status=$?
        log_end_msg $status
        ;;
  stop)
        log_daemon_msg "正在停止 $DESC" "$NAME"
        start-stop-daemon --stop --quiet --retry 5 --oknodo --exec $DAEMON
        status=$?
        log_end_msg $status
        ;;
  reload|force-reload)
       log_daemon_msg "正在重新加载 $DESC" "$NAME"
       start-stop-daemon --stop --quiet --exec $DAEMON --signal 1
       status=$?
       log_end_msg $status
       ;;
  restart)
        log_daemon_msg "正在重启 $DESC" "$NAME"
        if start-stop-daemon --stop --quiet --retry 5 --oknodo --exec $DAEMON -- $OPTS; then
                start-stop-daemon --chuid $USER --start --quiet --pidfile "$PIDFILE" --exec $DAEMON $OPTS &
        fi
        status=$?
        log_end_msg $status
        ;;
  status)
        status_of_proc -p "$PIDFILE" "$DAEMON" "$NAME" && exit 0 || exit $?
        ;;
  *)
        echo "用法: $SCRIPTNAME {start|stop|restart|force-reload|status}" >&2
        exit 3
        ;;
esac

exit 0
```
