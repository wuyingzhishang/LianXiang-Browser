param([scriptblock]$ReportFailure = {
    param([string]$Text)
    Add-Type -AssemblyName System.Windows.Forms
    [Windows.Forms.MessageBox]::Show($Text, '链享浏览器更新') | Out-Null
})

$ErrorActionPreference = 'Stop'
$ownerExited = $false
$rollback = $null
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
    if ($env:LX_UPDATE_PORTABLE -eq 'true') {
        $token = [Guid]::NewGuid().ToString('N')
        $pending = "$env:LX_UPDATE_APP.$token.new"
        $previous = "$env:LX_UPDATE_APP.$token.previous"
        [IO.File]::Copy($env:LX_UPDATE_FILE, $pending, $false)
        try {
            if ((Get-FileHash -LiteralPath $pending -Algorithm SHA256).Hash -ne $env:LX_UPDATE_HASH) { throw '便携版校验失败。' }
            [IO.File]::Replace($pending, $env:LX_UPDATE_APP, $previous)
            $rollback = $previous
        } finally {
            if ([IO.File]::Exists($pending)) { [IO.File]::Delete($pending) }
        }
    } else {
        $arguments = '/S /LXROOT="' + $target + '"'
        $setup = Start-Process -FilePath $env:LX_UPDATE_FILE -ArgumentList $arguments -Verb RunAs -WorkingDirectory $env:SystemRoot -Wait -PassThru
        if ($setup.ExitCode -ne 0) { throw "安装程序返回退出码 $($setup.ExitCode)。" }
    }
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
        if ($rollback) {
            try {
                $child = Start-Process -FilePath $env:LX_UPDATE_APP -WorkingDirectory $target -PassThru
                if ($child.WaitForExit(8000) -and $child.ExitCode -ne 0) { throw '新版提前退出' }
            } catch {
                [IO.File]::Replace($rollback, $env:LX_UPDATE_APP, $pending)
                [IO.File]::Delete($pending)
                $failure = '便携版启动失败，已回滚主程序。'
                Start-Process -FilePath $env:LX_UPDATE_APP -WorkingDirectory $target
            }
            if ([IO.File]::Exists($rollback)) { [IO.File]::Delete($rollback) }
        } else { Start-Process -FilePath $env:LX_UPDATE_APP -WorkingDirectory $target }
        if ($failure) { $failure += [Environment]::NewLine + '已重新打开链享浏览器。' }
    } catch {
        $failure = ($failure + [Environment]::NewLine + "无法重新打开 $env:LX_UPDATE_APP，请从原安装目录启动或使用官方安装包修复。").Trim()
    }
}
if ($failure) { & $ReportFailure $failure }
