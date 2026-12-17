# bat

> 脚本入口运行于 Windows。`publish.bat` 支持 Windows 打包，也可通过 Docker Desktop 调用 Linux 发布脚本。

## 用途

- `dev.bat`：统一的本地开发入口
- `build.bat`：本地构建可执行文件
- `publish.bat`：发布打包入口（Windows / Linux / 两者）
- `recover-profiles.ps1`：从现有 `user_data_root` 目录补回丢失的实例配置

## 本地构建环境

本机工具链放在仓库的 `.local-tools` 目录（已被 Git 忽略）：

- `.local-tools/go/bin/go.exe`：Go 1.24.13，用于兼容 Wails 2.12 的绑定生成工具。
- `.local-tools/bin/wails.exe`：Wails CLI 2.12.0，与 `go.mod` 保持一致。
- `.local-tools/nsis/makensis.exe`：NSIS 3.11，用于生成 Windows 安装包。
- Node.js 使用系统已安装版本，本机为 26.13.1；前端依赖使用 `npm.cmd ci` 按锁文件安装。
- Windows 需要 WebView2 Runtime；可将上述两个工具目录临时加入 `PATH` 后执行 `wails doctor` 检查。

`build.bat`、`publish.bat`、`dev.bat` 和 `generate-bindings.bat` 会优先使用本地工具链。Windows 批处理文件使用 CRLF 换行，避免 `cmd.exe` 解析异常。

重新编译可在仓库根目录执行 `bat\build.bat`；构建便携包可执行 `./bat/publish.ps1 -Target WINDOWS -WindowsFormat PORTABLE`，同时生成安装包和便携包可将 `PORTABLE` 换成 `BOTH`。Go 1.27.4 与当前 Wails 绑定生成依赖不兼容，会出现 `package ... without types`，请使用上述兼容工具链。

## 用法

### `dev.bat`

统一入口，按参数切换开发模式，避免多个 bat 文件误导使用者。

```bat
bat\dev.bat
bat\dev.bat live
bat\dev.bat limited
```

模式说明：

- `bat\dev.bat`：默认稳定模式。先生成 Wails bindings，再构建 `frontend/dist`，最后以静态资源模式启动 Wails
- `bat\dev.bat live`：显式启动 `frontend/scripts/dev-watcher.mjs`，并通过 `-frontenddevserverurl` 接入 Vite dev server
- `bat\dev.bat limited`：在 `live` 基础上通过 `scripts/run-limited-frontend-dev.ps1` 给 watcher 及其子进程附加 Windows Job Object 内存限制

Linux 或其他 POSIX shell 环境使用 `scripts/dev.sh`：

```bash
./scripts/dev.sh
./scripts/dev.sh live
./scripts/dev.sh help
```

该入口默认使用 `stable` 模式；Windows 开发请继续使用 `bat\dev.bat`。

默认行为：

- 稳定模式不依赖外部 Vite dev server，因此不会因为 watcher 或 `5218` 端口异常直接白屏
- `live` 模式默认优先使用 `5218`，若端口被其他程序占用，会自动切换到下一个可用端口
- watcher 默认 `FRONTEND_NODE_RSS_HARD_LIMIT_MB=0`，即只告警，不默认 RSS 强杀
- `limited` 模式默认 `FRONTEND_PROCESS_MEMORY_LIMIT_MB=512`

常用内存控制变量：

```text
FRONTEND_PROCESS_MEMORY_LIMIT_MB
FRONTEND_NODE_MAX_OLD_SPACE_SIZE_MB
FRONTEND_NODE_MAX_SEMI_SPACE_SIZE_MB
FRONTEND_NODE_RSS_WARN_MB
FRONTEND_NODE_RSS_HARD_LIMIT_MB
FRONTEND_NODE_RSS_HARD_LIMIT_HITS
FRONTEND_NODE_RSS_AUTO_RESTART
FRONTEND_NODE_RSS_RESTART_DELAY_MS
FRONTEND_NODE_RSS_RESTART_MAX_COUNT
FRONTEND_NODE_RSS_RESTART_WINDOW_MS
FRONTEND_NODE_MEMORY_POLL_MS
FRONTEND_DISABLE_HMR
```

开发代理相关变量：

```text
DEV_PROXY_URL   -> 为 npm / Node / Go 下载流量注入 HTTP(S) 代理
DEV_NO_PROXY    -> 设置 NO_PROXY / no_proxy
DEV_GOPROXY     -> 覆盖 GOPROXY；未设置时默认使用 https://goproxy.cn,direct
```

日志：

- `live` / `limited` 模式的 watcher 日志会写入仓库根目录：
- `tmp-npm-dev.log`
- `tmp-npm-dev.err.log`

FAQ：

- 为什么默认模式没有 HMR：因为默认入口优先保证桌面壳可用性，不依赖外部 Vite
- 什么情况下用 `bat\dev.bat live`：页面样式、交互、接口联调需要快速热更新时
- 什么情况下用 `bat\dev.bat limited`：低内存机器、复现 Vite 内存膨胀、或需要显式进程级内存约束时

### `build.bat`

构建 `build\bin\lianxiang-browser.exe`。

```bat
bat\build.bat
```

说明：

- 开发分支默认按完整源码构建
- 若缺少 `go.mod`、`main.go`、`wails.json` 等核心入口文件，脚本会直接失败，避免复用旧产物掩盖问题

### `publish.bat`

直接运行 `bat\publish.bat` 可选择 Windows、Linux 或两个平台。脚本使用 `wails.json` 的 `productVersion`，可用 `-Version` 指定本次构建的版本号。

在仓库根目录运行以下 PowerShell 命令，可跳过交互选择。

```powershell
./bat/publish.ps1 -Target WINDOWS -WindowsFormat BOTH
./bat/publish.ps1 -Target WINDOWS -WindowsFormat PORTABLE
./bat/publish.ps1 -Target LINUX
./bat/publish.ps1 -Target BOTH -WindowsFormat BOTH
```

Windows 打包依赖 NSIS，默认查找顺序：

```text
MAKENSIS_PATH -> 直接指向 makensis.exe
NSIS_PATH     -> NSIS 目录或 makensis.exe
NSIS_HOME     -> NSIS 安装目录
PATH          -> where makensis.exe
```

默认兜底目录：

```text
C:\Program Files (x86)\NSIS\makensis.exe
C:\Program Files\NSIS\makensis.exe
```

完整的 Windows 本地构建默认输出到 `publish\output\v<版本号>\`。该目录包含独立主程序、NSIS 安装包、便携 ZIP 和 `SHA256SUMS.txt`。单独打包与 GitHub Actions 默认输出到 `publish\output\`。脚本只清理本次创建的临时目录，保留已有的输出和本地数据。

安装包和便携包使用 `build\bin\lianxiang-browser.exe`、`publish\config.init.yaml`、`bin\xray.exe` 和 `bin\sing-box.exe`。若 `chrome\` 根目录或其一级子目录有可用的 Windows 内核，脚本会将其打包。发布前请核对内容和再分发许可。

Linux 分支会通过 Docker Desktop 调用：

```text
docker build -f publish/linux/linux-builder.Dockerfile -t lianxiang-browser-linux-builder:local publish/linux
docker run --rm -v <repo>:/workspace -w /workspace lianxiang-browser-linux-builder:local ^
  bash -c "bash publish/linux/publish-linux.sh --arch <Docker当前架构>"
```

要求：Docker Desktop 已安装并启动，且 Linux 容器引擎可用。

Linux 产物输出目录：

```text
publish\output\
```

常用环境变量：

```text
NO_PAUSE=1  -> 运行结束不 pause（适合 CI 或脚本调用）
CI=1        -> 同样不 pause
```

校验方法见 [README](../README.md#下载与升级)，发布前请核对 [Windows 发布检查清单](../docs/build-and-release-checklist.md)。

### `recover-profiles.ps1`

用于“实例配置丢了，但 `data\<userDataDir>` 目录还在”的恢复场景。

默认只预览，不写数据库：

```powershell
pwsh -File bat/recover-profiles.ps1 -AppRoot 'E:\software\链享浏览器'
```

确认结果后再写回 `app.db`：

```powershell
pwsh -File bat/recover-profiles.ps1 -AppRoot 'E:\software\链享浏览器' -Apply
```

如果旧目录来自备份恢复，且怀疑存在跨内核残留状态，可同时为“风险目录”创建一份 `__repair_时间戳` 副本，再将新配置指向副本：

```powershell
pwsh -File bat/recover-profiles.ps1 -AppRoot 'E:\software\链享浏览器' -Apply -RepairRisky
```

说明：

- 脚本会调用 `go run ./backend/cmd/profile-recover`
- `-Apply` 模式会先在 `data\recovery-backups\` 下备份当前数据库文件
- 默认不会删除旧目录，也不会主动清理登录态文件
- 运行 `-Apply` 前应先关闭 链享浏览器，避免并发写库

## 备注

- `generate-bindings.bat` 是辅助脚本，通常由 `build.bat` 调用。
- `generate-bindings.bat`、`build.bat`、`dev.bat` 都假定当前分支是完整源码仓库。
- 如果这些脚本报告缺少 `go.mod`、`main.go`、`wails.json`，应先恢复源码入口，而不是继续复用旧二进制。
