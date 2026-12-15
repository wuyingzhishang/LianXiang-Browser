Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

# Inspect NSIS without running setup, closing processes or changing scheduled tasks.
function Test-InstallerPowerShell([string[]]$Lines) {
    $code = @($Lines | ForEach-Object { $_.Trim() } | Where-Object { $_ -and $_ -notmatch '^[;#]' })
    $source = $code -join "`n"
    $runner = @(
        '!macro RunSetupPowerShell SCRIPT ARGS RESULT'
        'nsExec::ExecToLog ''"${POWERSHELL_EXE}" -NoLogo -NoProfile -NonInteractive -WindowStyle Hidden -ExecutionPolicy Bypass -File "${SCRIPT}" ${ARGS}'''
        'Pop ${RESULT}'
        '!macroend'
    ) -join "`n"
    if (-not $source.Contains($runner)) { throw 'Expected hidden PowerShell and exactly one nsExec result pop' }
    $launches = @($code -match '^(?:Exec\w*|nsExec::\w+)\s+.*(?:powershell|pwsh|\.ps1\b)')
    if ($launches.Count -ne 1 -or @($code -match '^!insertmacro RunSetupPowerShell\b').Count -ne 6) {
        throw 'All six PowerShell calls must use the shared runner without direct launches'
    }

    $functions = @{}
    foreach ($match in [regex]::Matches($source, '(?ms)^Function (\S+)\n(.*?)^FunctionEnd$')) {
        $functions[$match.Groups[1].Value] = $match.Groups[2].Value
    }
    foreach ($prefix in @('', 'un.')) {
        $name = $prefix + 'CloseInstalledProcesses'
        $body = $functions[$name]
        $exclude = if ($prefix) { '"$INSTDIR\Uninstall.exe"' } else { '""' }
        $abort = if ($prefix) { 'uninstall_abort' } else { 'install_abort' }
        if ($code -notcontains "Call $name" -or -not $body.Contains("${abort}:`nAbort ")) {
            throw "Missing process check or abort path for $name"
        }
        # LogicLib == compares strings. An integer comparison can treat nsExec's "error" as zero.
        foreach ($force in @('', ' -Force')) {
            $call = '!insertmacro RunSetupPowerShell "$0" ''-InstallDir "$INSTDIR" -ExcludePath {0}{1}'' $2' -f $exclude, $force
            $check = @($call, '${If} $2 == 0', 'Goto done', '${EndIf}') -join "`n"
            if ($force) {
                $check = "force_powershell:`n$check`nMessageBox MB_RETRYCANCEL"
            } else {
                if (-not $prefix) { $check += "`nIfSilent install_abort 0" }
                $check += "`nMessageBox MB_YESNO"
            }
            if (-not $body.Contains($check)) { throw "Unexpected exit handling in $name for $call" }
        }
    }

    $watcher = '"$INSTDIR\data\diagnostics\install-lianxiang-browser-diagnostics-watcher.ps1"'
    foreach ($name in @('RegisterDiagnosticsWatcher', 'un.UnregisterDiagnosticsWatcher')) {
        $body = $functions[$name]
        $uninstall = $name -eq 'un.UnregisterDiagnosticsWatcher'
        $flag = if ($uninstall) { ' -Uninstall' } else { '' }
        $call = '!insertmacro RunSetupPowerShell {0} ''-InstallDir "$INSTDIR"{1}'' $0' -f $watcher, $flag
        $check = if ($uninstall) {
            @($call, '${If} $0 != 0', 'DetailPrint "Warning:')
        } else {
            @($call, '${If} $0 == 0', 'DetailPrint "Diagnostics watcher registered"', '${Else}', 'DetailPrint "Warning:')
        }
        if ($code -notcontains "Call $name" -or -not $body.StartsWith("IfFileExists $watcher 0 done`n") -or
            -not $body.Contains(($check -join "`n")) -or $body -match '(?m)^(Abort|Quit|MessageBox|SetErrorLevel)\b') {
            throw "$name must skip a missing script and only warn on failure"
        }
    }
    Write-Host 'PASS: hidden installer, uninstaller and diagnostics PowerShell calls and exit handling'
}

Test-InstallerPowerShell (Get-Content -LiteralPath (Join-Path $PSScriptRoot '../publish/installer.nsi') -Encoding UTF8)

# Load just the filesystem helpers; never invoke a build or touch the real output.
$sourcePath = Join-Path $PSScriptRoot 'publish.ps1'
$tokens = $null
$parseErrors = $null
$ast = [Management.Automation.Language.Parser]::ParseFile($sourcePath, [ref]$tokens, [ref]$parseErrors)
if ($parseErrors.Count) { throw ($parseErrors | Out-String) }
foreach ($name in @('Reset-PublishWorkspace', 'Add-ReleaseArtifact', 'Write-ReleaseChecksums', 'Remove-WindowsStaging', 'Assert-WindowsStagingPrivacy', 'Assert-ReleaseConfigPrivacy', 'Test-LocalBackupArtifact')) {
    $definition = $ast.Find({ param($node) $node -is [Management.Automation.Language.FunctionDefinitionAst] -and $node.Name -eq $name }, $true)
    if (-not $definition) { throw "Missing helper: $name" }
    Invoke-Expression $definition.Extent.Text
}

$testRoot = Join-Path ([IO.Path]::GetTempPath()) ('lianxiang-publish-test-' + [guid]::NewGuid().ToString('N'))
$repoRoot = $testRoot
$script:ResolvedVersion = '1.9.4'
$script:OutputDir = Join-Path $repoRoot 'publish/output'
$script:ReleaseArtifacts = New-Object System.Collections.Generic.List[string]
New-Item -ItemType Directory -Path (Join-Path $script:OutputDir 'data') -Force | Out-Null
$sentinels = @{
    'publish/output/config.yaml' = 'user configuration must survive'
    'publish/output/data/app.db' = 'user database must survive'
    'publish/staging/previous/data/app.db' = 'unrelated staging data must survive'
}
try {
    foreach ($entry in $sentinels.GetEnumerator()) {
        $file = Join-Path $repoRoot $entry.Key
        New-Item -ItemType Directory -Path (Split-Path $file) -Force | Out-Null
        [IO.File]::WriteAllText($file, $entry.Value)
    }
    Reset-PublishWorkspace
    foreach ($entry in $sentinels.GetEnumerator()) {
        if ([IO.File]::ReadAllText((Join-Path $repoRoot $entry.Key)) -ne $entry.Value) { throw 'Reset changed user data' }
    }

    $artifact = Join-Path $script:OutputDir 'LianXiangBrowser-1.9.4-windows-amd64.exe'
    [IO.File]::WriteAllText($artifact, 'fixture artifact')
    Add-ReleaseArtifact -Path $artifact
    Write-ReleaseChecksums
    $lines = @(Get-Content -LiteralPath (Join-Path $script:OutputDir 'SHA256SUMS.txt'))
    $expected = (Get-FileHash -LiteralPath $artifact -Algorithm SHA256).Hash.ToLowerInvariant() + '  ' + (Split-Path $artifact -Leaf)
    if ($lines.Count -ne 1 -or $lines[0] -ne $expected) { throw 'Checksums included local data or omitted the artifact' }

    $rejected = $false
    try { Remove-WindowsStaging -StagingDir $script:OutputDir } catch { $rejected = $true }
    if (-not $rejected) { throw 'Cleanup accepted output as staging' }

    New-Item -ItemType Directory -Path $script:WindowsStagingDir -Force | Out-Null
    [IO.File]::WriteAllText((Join-Path $script:WindowsStagingDir 'config.yaml'), "app:`n  name: fixture`n")
    Assert-WindowsStagingPrivacy -StagingDir $script:WindowsStagingDir
    [IO.File]::WriteAllText((Join-Path $script:WindowsStagingDir 'app.db'), 'must not ship')
    $rejected = $false
    try { Assert-WindowsStagingPrivacy -StagingDir $script:WindowsStagingDir } catch { $rejected = $true }
    if (-not $rejected) { throw 'Privacy check accepted a database' }
    Remove-WindowsStaging -StagingDir $script:WindowsStagingDir
    if (Test-Path -LiteralPath $script:WindowsStagingDir) { throw 'Owned staging was not cleaned' }
    foreach ($entry in $sentinels.GetEnumerator()) {
        if ([IO.File]::ReadAllText((Join-Path $repoRoot $entry.Key)) -ne $entry.Value) { throw 'Cleanup changed user data' }
    }
    Write-Host 'PASS: output preservation, checksum scope, cleanup boundary, payload privacy'
}
finally {
    $resolved = [IO.Path]::GetFullPath($testRoot)
    $tempRoot = [IO.Path]::GetFullPath([IO.Path]::GetTempPath()).TrimEnd('\') + '\'
    if (-not $resolved.StartsWith($tempRoot, [StringComparison]::OrdinalIgnoreCase) -or (Split-Path $resolved -Leaf) -notlike 'lianxiang-publish-test-*') {
        throw "Refusing to remove unexpected test directory: $resolved"
    }
    Remove-Item -LiteralPath $resolved -Recurse -Force
}
