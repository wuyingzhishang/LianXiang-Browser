$ErrorActionPreference = 'Stop'
$helper = [ScriptBlock]::Create([IO.File]::ReadAllText('windows_update_helper.ps1'))
$target = Join-Path $env:LX_TEST_UPDATE_ROOT '应用 路径'
$null = New-Item -ItemType Directory -Path $target
$env:LX_UPDATE_APP = Join-Path $target 'app.fixture'
[IO.File]::WriteAllText($env:LX_UPDATE_APP, 'application fixture')
$env:LX_UPDATE_PID = '123'

function Get-Process {
    param($Id, $ErrorAction)
    if ($case.Name -eq 'timeout') {
        $owner = [PSCustomObject]@{}
        Add-Member -InputObject $owner -MemberType ScriptMethod -Name WaitForExit -Value { param($ms) return $false }
        return $owner
    }
}

function Start-Process {
    param($FilePath, $ArgumentList, $Verb, $WorkingDirectory, [switch]$Wait, [switch]$PassThru)
    if ($FilePath -eq $env:LX_UPDATE_FILE) {
        $calls.Add('install')
        try {
            $mutable = [IO.File]::OpenWrite($env:LX_UPDATE_FILE)
            $mutable.Dispose()
            throw 'Verified installer could still be overwritten'
        } catch [IO.IOException] {}
        if ($Verb -ne 'RunAs' -or !$Wait -or !$PassThru -or $ArgumentList -ne ('/S /LXROOT="' + $target + '"')) {
            throw 'Unexpected installer arguments'
        }
        if ($case.Name -eq 'cancel') { throw [ComponentModel.Win32Exception]::new(1223) }
        return [PSCustomObject]@{ ExitCode = $case.ExitCode }
    }
    if ($FilePath -ne $env:LX_UPDATE_APP -or $Verb -or $WorkingDirectory -ne $target) {
        throw 'Unexpected application launch'
    }
    $calls.Add('restart')
    if ($PassThru) {
        if ([IO.File]::ReadAllText($FilePath) -ne 'installer fixture') { throw 'Expected swapped portable program' }
        $child = [PSCustomObject]@{ExitCode=$case.ExitCode}
        Add-Member -InputObject $child -MemberType ScriptMethod -Name WaitForExit -Value { param($ms) return $true }
        return $child
    }
    if ($case.Name -eq 'cannot restart') { throw 'fixture launch error' }
}

foreach ($case in @(
    @{ Name = 'portable-success'; ExitCode = 0; Calls = 'restart'; Message = '' }
    @{ Name = 'portable-failure'; ExitCode = 1; Calls = 'restart,restart'; Message = '已回滚' }
    @{ Name = 'success'; ExitCode = 0; Calls = 'install,restart'; Message = '' }
    @{ Name = 'cancel'; Calls = 'install,restart'; Message = '已取消 Windows 安装授权' }
    @{ Name = 'failed'; ExitCode = 2; Calls = 'install,restart'; Message = '退出码 2' }
    @{ Name = 'tampered'; Calls = 'restart'; Message = 'SHA-256 校验失败' }
    @{ Name = 'timeout'; Calls = ''; Message = '应用退出超时' }
    @{ Name = 'cannot restart'; ExitCode = 2; Calls = 'install,restart'; Message = '无法重新打开' }
)) {
    $env:LX_UPDATE_PORTABLE = if ($case.Name.StartsWith('portable')) { 'true' } else { 'false' }
    [IO.File]::WriteAllText($env:LX_UPDATE_APP, 'application fixture')
    $calls = [Collections.Generic.List[string]]::new()
    $messages = [Collections.Generic.List[string]]::new()
    $dir = New-Item -ItemType Directory -Path (Join-Path $env:LX_TEST_UPDATE_ROOT $case.Name)
    $env:LX_UPDATE_FILE = Join-Path $dir.FullName 'setup.fixture'
    [IO.File]::WriteAllText($env:LX_UPDATE_FILE, 'installer fixture')
    $hasher = [Security.Cryptography.SHA256]::Create()
    $env:LX_UPDATE_HASH = [BitConverter]::ToString($hasher.ComputeHash([IO.File]::ReadAllBytes($env:LX_UPDATE_FILE))).Replace('-', '')
    $hasher.Dispose()
    if ($case.Name -eq 'tampered') { $env:LX_UPDATE_HASH = '0' * 64 }
    & $helper -ReportFailure { param($Text) $messages.Add($Text) }
    if (($calls -join ',') -ne $case.Calls) { throw "$($case.Name): unexpected calls: $calls" }
    if ($case.Name -eq 'portable-failure' -and [IO.File]::ReadAllText($env:LX_UPDATE_APP) -ne 'application fixture') { throw 'Portable rollback failed' }
    if ($case.Message) {
        if ($messages.Count -ne 1 -or !$messages[0].Contains($case.Message)) { throw "$($case.Name): messages: $messages" }
    } elseif ($messages.Count) { throw "$($case.Name): unexpected message: $messages" }
    if (Test-Path -LiteralPath $dir.FullName) { throw "$($case.Name): temporary package still exists" }
}
