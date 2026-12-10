param([scriptblock]$ReportFailure = {
    param([string]$Text)
    Add-Type -AssemblyName System.Windows.Forms
    [Windows.Forms.MessageBox]::Show($Text, '链享浏览器更新') | Out-Null
})

$ErrorActionPreference = 'Stop'
$ownerExited = $false
$package = $null
$failure = ''
$target = Split-Path -LiteralPath $env:LX_UPDATE_APP
try {
    $owner = Get-Process -Id $env:LX_UPDATE_PID -ErrorAction SilentlyContinue
    if ($owner -and !$owner.WaitForExit(120000)) { throw '应用退出超时，已取消安装。' }
    $ownerExited = $true
    # A launcher from PowerShell 7 may pass its module search path to Windows PowerShell 5.
    Import-Module "$PSHOME\Modules\Microsoft.PowerShell.Utility\Microsoft.PowerShell.Utility.psd1"
    # Keep the verified file read-only through the UAC prompt and installer process.
    $package = [IO.File]::OpenRead($env:LX_UPDATE_FILE)
    if ((Get-FileHash -InputStream $package -Algorithm SHA256).Hash -ne $env:LX_UPDATE_HASH) {
        throw '安装包 SHA-256 校验失败。'
    }
    $arguments = '/S /LXROOT="' + $target + '"'
    $setup = Start-Process -FilePath $env:LX_UPDATE_FILE -ArgumentList $arguments -Verb RunAs -WorkingDirectory $env:SystemRoot -Wait -PassThru
    if ($setup.ExitCode -ne 0) { throw "安装程序返回退出码 $($setup.ExitCode)。" }
} catch {
    $failure = $_.Exception.Message
    $cause = $_.Exception.GetBaseException()
    if ($cause -is [System.ComponentModel.Win32Exception] -and $cause.NativeErrorCode -eq 1223) {
        $failure = '已取消 Windows 安装授权。'
    }
} finally {
    if ($package) { $package.Dispose() }
    Remove-Item -LiteralPath $env:LX_UPDATE_FILE -Force -ErrorAction SilentlyContinue
    # Leave a nonempty or locked directory untouched.
    try { [IO.Directory]::Delete((Split-Path -LiteralPath $env:LX_UPDATE_FILE)) } catch {}
}

if ($ownerExited) {
    try {
        Start-Process -FilePath $env:LX_UPDATE_APP -WorkingDirectory $target
        if ($failure) { $failure += [Environment]::NewLine + '已重新打开链享浏览器。' }
    } catch {
        $failure = ($failure + [Environment]::NewLine + "无法重新打开 $env:LX_UPDATE_APP，请从原安装目录启动或使用官方安装包修复。").Trim()
    }
}
if ($failure) { & $ReportFailure $failure }
