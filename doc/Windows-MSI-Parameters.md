- 运行安装程序但不尝试启动服务：
    ```
    msiexec /i <file.msi> STARTSERVICE=NO
    ```
- 运行安装程序但不初始化配置文件（除非同时设置 STARTSERVICE=NO，否则服务启动可能失败）：
    ```
    msiexec /i <file.msi> RUNINIT=NO
    ```
- 向 init 追加参数（运行 `client-util init --help` 查看所有参数）：
    ```
    msiexec /i <file.msi> INITPARAMS="--local-printing-enable=true --local-port-low=26000 --local-port-high=26999"
    ```
- 告知安装程序使用现有文件作为配置，而非运行 init：
    ```
    msiexec /i <file.msi> CONFIGFILE="c:\path\to\print-client.config.json"
    ```