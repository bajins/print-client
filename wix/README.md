# Windows 安装程序

## 构建要求

构建 Windows 安装程序文件需要 WIX 工具集。可从 http://wixtoolset.org 下载。

## 构建说明

构建 Print Client 二进制文件。参见 https://print-client/wiki/Build-from-source

在 mingw64 bash shell 中运行 ./generate-dependencies.sh 以更新 dependencies.wxs 文件。

使用 WIX 工具构建 MSI。所使用的 WIX 工具为 candle.exe 和 light.exe。默认安装路径为
"C:\Program Files (x86)\WiX Toolset v3.10\bin"
（若使用 mingw bash shell 则为 /c/Program\ Files\ (x86)/WiX\ Toolset\ v3.10/bin/light.exe）。可将此目录添加到 PATH 中，以便运行以下两条命令。

运行 candle.exe 从 wxs 文件构建 wixobj 文件：

```
candle.exe -arch x64 print-client.wxs dependencies.wxs
```

预期输出：
> Windows Installer XML Toolset Compiler version 3.10.2.2516
> Copyright (c) Outercurve Foundation. All rights reserved.
>
> print-client.wxs
> dependencies.wxs


运行 light.exe 从 wixobj 文件构建 MSI 文件

```
light.exe -ext "C:\Program Files (x86)\WiX Toolset v3.10\bin\WixUIExtension.dll" print-client.wixobj dependencies.wixobj -o print-client.msi
```

预期输出：
> Windows Installer XML Toolset Linker version 3.10.2.2516
> Copyright (c) Outercurve Foundation. All rights reserved.

light.exe 命令行需要 WixUIExtension.dll 的路径，该 DLL 提供本安装程序所使用的 UI。
如果 WIX 工具集安装在其他目录，请使用该目录路径指定 UI 扩展 DLL。

如果构建的 Windows Client 二进制文件不在 $GOPATH\bin 中，则在 light.exe 命令行中添加 -dSourceDir=<路径>
以指定文件所在位置。

如果 mingw64 未安装在 C:\msys64\mingw64，则使用 -dDependencyDir=<路径>
指定其安装位置。

## 安装说明

通过任何常规安装 MSI 文件的方式安装（双击、自动部署等）。

在带有 UI 的安装过程中，client-util init 将作为最后一步运行，此时会打开一个控制台窗口来初始化客户端。

安装 MSI 时可设置以下公共属性
（参见 https://msdn.microsoft.com/en-us/library/windows/desktop/aa370912(v=vs.85).aspx）

* CONFIGFILE = 客户端配置文件路径，用于替代安装期间运行 client-util init

## 安装后修改配置文件

安装程序会将指定的配置文件创建（或复制）到公共应用数据目录
%PROGRAMDATA%\Print Client。客户端使用的即是此文件。修改此文件后重启服务即可更改配置。
