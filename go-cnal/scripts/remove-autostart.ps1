# 移除 cnalw 开机自启（与 install-autostart.ps1 对称）。
param()
$ErrorActionPreference = "Stop"
$runKey = "HKCU:\Software\Microsoft\Windows\CurrentVersion\Run"
$name = "CampusNetAutoLogin-Go"

if (Get-ItemProperty $runKey -Name $name -ErrorAction SilentlyContinue) {
    Remove-ItemProperty -Path $runKey -Name $name
    Write-Output "OK 已移除自启: $name"
} else {
    Write-Output "无自启项（本来就未安装）"
}

# 看护计划任务（install.ps1 登记）：只卸自启不卸看护任务的话，5 分钟后
# 任务会把托盘重新拉起——用户以为「关掉自启」却还在自动运行。不存在不算错。
$watchdogName = "CampusNetAutoLogin-Go-Watchdog"
if (Get-ScheduledTask -TaskName $watchdogName -ErrorAction SilentlyContinue) {
    Unregister-ScheduledTask -TaskName $watchdogName -Confirm:$false
    Write-Output "OK 已移除看护任务: $watchdogName"
} else {
    Write-Output "无看护任务（本来就未安装）"
}
