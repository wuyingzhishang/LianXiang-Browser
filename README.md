# 链享浏览器 · Windows x64

链享浏览器用来在一台电脑上管理多个独立的 Chrome 环境。每个实例都有自己的用户数据目录，可分别指定内核、代理、启动参数、书签和扩展。你可以从日常使用的 Chrome 复制一份配置，也可以从空白实例开始。

**[下载 v1.9.8](https://github.com/wuyingzhishang/LianXiang-Browser/releases/tag/v1.9.8)** · [本版更新](RELEASE-NOTES-v1.9.8.md) · [历史版本](CHANGELOG.md) · [备份与同步指南](docs/desktop-secure-sync.md)

## 先选一个下载包

| 你的场景 | 下载 | 怎么用 |
| --- | --- | --- |
| 第一次使用，或升级安装版 | [安装包](https://github.com/wuyingzhishang/LianXiang-Browser/releases/download/v1.9.8/LianXiangBrowser-Setup-1.9.8.exe) | 运行安装程序。升级时退出旧版，沿用原安装目录。 |
| 不想安装，或需要独立目录 | [便携 ZIP](https://github.com/wuyingzhishang/LianXiang-Browser/releases/download/v1.9.8/LianXiangBrowser-1.9.8-windows-amd64-portable.zip) | 完整解压到可写目录，再运行 `lianxiang-browser.exe`。不要在压缩包内直接启动。 |
| 已有完整便携目录，只更新程序 | [独立 EXE](https://github.com/wuyingzhishang/LianXiang-Browser/releases/download/v1.9.8/LianXiangBrowser-1.9.8-windows-amd64.exe) | 退出旧版，将文件改名为 `lianxiang-browser.exe` 后替换原主程序，保留配置、数据和运行时。 |

系统需要 Microsoft Edge WebView2 Runtime。安装包和便携包附带 Xray、sing-box 及默认配置，**不含 Chrome 内核**。独立 EXE 不含这些配套文件。

## 启动第一个实例

1. 进入 **内核管理**，下载或导入兼容的 Chrome 内核并设为默认。
2. 在 **实例列表** 新建实例，填写名称。需要代理时先在 **代理池** 配置并测试节点；不使用代理时明确选择「直连」。
3. 保存后启动实例。用 `Ctrl + K` 按名称、标签或快捷码查找；批量启动会遵循当前列表顺序。

![链享浏览器的实例列表与筛选](images/readme/001首页.png)

## 从已有 Chrome 迁移

先完全退出 Chrome，包括后台进程。进入 **实例列表 → 导入实例**，按数据来源选择：

- **从本机 Chrome 导入**：自动列出日常使用的用户配置。可以勾选书签、历史和下载记录、常用设置、扩展及其数据、网站本地存储。每个配置复制为一个新实例，原目录不变，重复导入不会覆盖上次结果。
- **Chrome 多开目录**：手动选择 `--user-data-dir` 指定的根目录，整体复制为一个实例。
- **链享实例包**：导入链享导出的实例 ZIP。整包加密备份请走下方的恢复入口。

![从本机 Chrome 选择用户配置与迁移内容](images/readme/005本机Chrome导入.png)

**本机 Chrome 导入的新实例默认直连**。如需代理，请在首次启动前设置。导入不复制密码库、Cookie 数据库或下载文件；部分网站需要重新登录，部分扩展需要重新启用。网站本地存储和扩展数据仍可能含敏感信息，请按需选择。

## 备份、换机与多端同步

| 目的 | 操作 | 重要区别 |
| --- | --- | --- |
| 留一份可恢复的完整备份 | 关闭实例，进入 **备份与同步 → 加密备份与恢复**，保存到本地、OpenList/WebDAV 或 S3 | `.lxbak` 整包加密。手动导出后将一次性显示的恢复密钥与文件分开保管。 |
| 恢复已有备份 | 选择「恢复 .lxbak」，输入密码或该文件的恢复密钥，核对摘要后确认 | 按原有恢复规则合并数据并应用配置，不是磁盘镜像回滚。 |
| 定时保存到 OpenList | 配好渠道，在定时备份中开启「整包加密」 | 密码由当前 Windows 账户保护，换机前请另行保管。普通 ZIP 不会自动加密。 |
| 两台电脑共享实例信息 | 打开 **多端同步**，使用同一云端目录和同步密钥，或用局域网一次性二维码、同步串传输 | 只同步**名称、标签、关键词**，不复制浏览器目录、登录态或代理凭据。冲突由你选择。 |

多端同步按实例 ID 匹配，不按名称合并。自动同步只在本次运行内生效。首次使用建议先用一个测试实例验证。详见[密钥、冲突和恢复限制](docs/desktop-secure-sync.md)。

## 日常管理

- **代理池**：管理节点与订阅，测试连通性和 IP 健康。`xray` 使用 Xray + sing-box 组合栈，`mihomo` 使用独立栈，两者不会自动混用。[连接栈说明](docs/proxy-connector-stacks.md)
- **书签与扩展**：按组维护常用网站，指定哪些实例启用书签、启动页和扩展。
- **系统设置 → 实例存储**：按需扫描占用，清理已停止实例的缓存，保留站点存储、书签和扩展。
- **系统设置 → 外观与窗口**：切换主题，设置关闭主窗口时询问、最小化到托盘或退出。
- **自动化**：导入脚本、选择实例执行并查看记录。本地启动接口说明可在应用内查阅。

<details>
<summary>查看代理池和书签管理界面</summary>

![代理池](images/readme/002代理池.png)
![书签分组](images/readme/003书签分组.png)

</details>

## 更新与校验

**系统设置 → 软件更新** 支持检查版本、仅下载、断点续传及跳过提醒。v1.9.8 起，应用内安装需要通过 Ed25519 清单验签及文件大小、SHA-256 校验。后台下载不会自动安装。确认安装前请保存工作，更新会关闭应用和受管理的实例。

安装前会创建本机数据库和配置恢复点，不包含浏览器用户文件。便携版只替换主程序；安装版通过安装程序更新。升级前建议另做一次加密备份，切勿用默认配置覆盖自己的 `config.yaml`。

手动下载时，在下载目录打开 PowerShell，运行下方命令，再与**同一发行页**的 [SHA256SUMS.txt](https://github.com/wuyingzhishang/LianXiang-Browser/releases/download/v1.9.8/SHA256SUMS.txt) 对照。校验不一致时请勿运行。

```powershell
Get-FileHash .\LianXiangBrowser-Setup-1.9.8.exe -Algorithm SHA256
```

## 开发与许可

桌面端使用 Go、Wails、React 和 WebView2。运行 `bat\dev.bat` 开发，运行 `./bat/publish.ps1 -Target WINDOWS -WindowsFormat BOTH` 构建 Windows 发布包。详见[构建环境](bat/README.md)、[发布流程](docs/release-windows.md)与[检查清单](docs/build-and-release-checklist.md)。

源代码使用 [PolyForm Noncommercial License 1.0.0](LICENSE)，限非商业用途。第三方运行时、内核各自遵循原许可证。感谢 [Ant-Browser](https://github.com/black-ant/Ant-Browser)、[fingerprint-chromium](https://github.com/adryfish/fingerprint-chromium)、Wails、Xray 和 sing-box 社区。
