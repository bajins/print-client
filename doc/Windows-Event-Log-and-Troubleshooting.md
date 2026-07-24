在 Windows 上运行时，客户端将日志写入原生 [Windows 事件日志](https://learn.microsoft.com/en-us/windows/win32/eventlog/event-logging)。在事件查看器中，Windows 日志 > 应用程序下，您应该能看到来源为 **Print Client** 的事件。日志条目内容为 "The following information was included with the event:" 之后的部分。

事件日志来源必须在事件显示之前注册。客户端二进制文件会打开名为 `Print Client` 的来源；如果没有事件显示，请以管理员权限运行以下命令注册来源：

```
client-util install-event-log
```

在 PowerShell 中，可以提取客户端的日志：

### 导出为 CSV（推荐）

```powershell
Get-WinEvent -LogName Application -FilterXPath "*[System[Provider[@Name='Print Client']]]" |
  Select-Object TimeCreated, LevelDisplayName, Message |
  Export-Csv -Path C:\client-event.csv -NoTypeInformation -Encoding UTF8
```

### 仅导出错误级别日志

```powershell
Get-WinEvent -LogName Application -FilterXPath "*[System[Provider[@Name='Print Client'] and Level=2]]" |
  Select-Object TimeCreated, LevelDisplayName, Message |
  Export-Csv -Path C:\client-event-errors.csv -NoTypeInformation -Encoding UTF8
```

### 输出到控制台

```powershell
Get-WinEvent -LogName Application -FilterXPath "*[System[Provider[@Name='Print Client']]]" -Oldest |
  ForEach-Object { Write-Host "$($_.TimeCreated) [$($_.LevelDisplayName)] $($_.Message)" }
```

> **注意**：`Get-EventLog` cmdlet 已被微软标记为过时，推荐使用 `Get-WinEvent` 替代。
