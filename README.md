# 链享浏览器

在 Windows 上管理多个独立的 Chrome 环境。每个实例分别管理自己的用户数据目录、浏览器内核、代理与指纹配置，也可单独设置书签和扩展。桌面应用使用 Go、Wails、React 和 WebView2。关于实例隔离与代理池设计，参见[链享与叠号的对比](docs/desktop-comparison-2026-12-15.md)。

[下载最新正式版](https://github.com/wuyingzhishang/LianXiang-Browser/releases/latest) · [v1.9.6 更新简介](RELEASE-NOTES-v1.9.6.md) · [更新日志](CHANGELOG.md)

## 安装与首次启动

| Windows x64 文件 | 用途 |
| --- | --- |
| `LianXiangBrowser-Setup-版本.exe` | 安装到本机，或覆盖升级已有安装 |
| `LianXiangBrowser-版本-windows-amd64-portable.zip` | 解压到可写目录后启动，包含代理运行时和默认配置 |
| `LianXiangBrowser-版本-windows-amd64.exe` | 更新已有完整运行目录中的主程序 |
| `SHA256SUMS.txt` | 与同一批文件的 SHA-256 逐项核对 |

1. 安装或解压程序。主界面依赖 Microsoft Edge WebView2 Runtime。
2. 打开 **内核管理**，下载或导入兼容的 Chrome 内核，设为默认。常用内核见 [fingerprint-chromium](https://github.com/adryfish/fingerprint-chromium)。
3. 在 **实例列表** 新建实例，选择内核及代理。使用直连时明确选择“直连”，保存后启动。已有 Chrome 多开用户可以从“导入实例”选择关闭占用后的用户数据根目录。
4. 用 `Ctrl + K` 按名称、标签或快捷码找到实例。批量启动遵循当前列表顺序，按钮显示本次可启动数量。

![实例列表与筛选](images/readme/001首页.png)

## 日常管理

| 操作 | 入口与说明 |
| --- | --- |
| 配置网络 | 在代理池导入节点、刷新订阅、测试真实连通性和 IP 健康。启动、预热、测速及代理下载遵循当前连接栈。 |
| 查看磁盘占用 | 在 **系统设置 → 实例存储** 按需扫描，按占用查看实例。对已停止的实例清理浏览器缓存，可保留站点存储、书签和扩展。 |
| 管理书签和扩展 | 创建书签分组、指定启动打开项，为指定实例启用书签或扩展。 |
| 外观与窗口 | 在 **系统设置 → 外观与窗口** 保留原有默认主题，或选择淡紫色的「紫藤主题」；Windows 上可设置关闭主窗口时每次询问、最小化到托盘、仅退出应用，或退出应用与浏览器。备份导入期间仍会逐次询问。 |
| 自动化 | 导入脚本、选择实例执行任务并查看记录；本地启动接口说明位于应用内。 |
| 备份与迁移 | 支持本地、OpenList、S3 以及选择性实例备份。导入前可预览冲突。迁移密码保护单独导出的 Cookie 副本，普通 ZIP 条目仍可直接读取。 |

`xray` 使用 Xray + sing-box 组合栈，hysteria2、tuic、anytls 等由 sing-box 负责。`mihomo` 使用独立 Mihomo 栈。详见[代理连接栈说明](docs/proxy-connector-stacks.md)。

## 升级和校验

Windows x64 安装版会每小时检查更新，也可在 **系统设置 → 软件更新** 手动检查。发现新版本后由你确认再下载；应用会显示下载进度，并校验安装包大小和 SHA-256 后启动安装。便携版请从[最新正式版发布页](https://github.com/wuyingzhishang/LianXiang-Browser/releases/latest)下载新版并手动替换程序文件。

如需手动核验安装包，在下载目录运行 `Get-FileHash .\LianXiangBrowser-Setup-版本.exe -Algorithm SHA256`，并与同次下载的 `SHA256SUMS.txt` 对照。便携版保留自己的配置、数据库和实例目录。数据目录以系统设置中的路径为准；Chrome 登录数据可能受 Windows 用户身份和浏览器加密方式影响。

## 开发与发布

本地开发运行 `bat\dev.bat`。使用 `bat\publish.ps1 -Target WINDOWS -WindowsFormat BOTH` 构建本地程序、安装包、便携包和校验清单。推送产品变更到 `main` 会触发 GitHub Actions，正式附件发布在 GitHub Releases。详见 [Windows 发布说明](docs/release-windows.md) 和[发布检查清单](docs/build-and-release-checklist.md)。

源代码采用 [PolyForm Noncommercial License 1.0.0](LICENSE)，限非商业用途。第三方运行时和内核遵循各自许可证。感谢 [Ant-Browser](https://github.com/black-ant/Ant-Browser)、fingerprint-chromium、Wails、Xray、sing-box 和 Mihomo 社区。
