# 链享浏览器

在 Windows 上把工作、个人等不同用途的 Chrome 环境分开管理。每个实例使用独立的用户数据目录，可以分别设置内核、代理、启动参数、书签和扩展。

**[下载 v1.9.9 · Windows x64](https://github.com/wuyingzhishang/LianXiang-Browser/releases/tag/v1.9.9)**　[本次补丁说明](RELEASE-NOTES-v1.9.9.md)　[更新日志](CHANGELOG.md)　[备份与同步](docs/desktop-secure-sync.md)

## 下载与升级

| 使用场景 | 选择文件 | 操作 |
| --- | --- | --- |
| 首次安装，或升级已有安装版 | [Windows 安装包](https://github.com/wuyingzhishang/LianXiang-Browser/releases/download/v1.9.9/LianXiangBrowser-Setup-1.9.9.exe) | 退出旧版后运行安装程序。升级时沿用原安装目录。 |
| 免安装，在独立目录使用 | [便携 ZIP](https://github.com/wuyingzhishang/LianXiang-Browser/releases/download/v1.9.9/LianXiangBrowser-1.9.9-windows-amd64-portable.zip) | 完整解压到可写目录，再运行 `lianxiang-browser.exe`。 |
| 已有完整便携目录，只更换程序 | [独立主程序 EXE](https://github.com/wuyingzhishang/LianXiang-Browser/releases/download/v1.9.9/LianXiangBrowser-1.9.9-windows-amd64.exe) | 退出旧版，将下载文件重命名为 `lianxiang-browser.exe`，仅替换同名文件。 |

**升级前先备份，不要用新包里的 `config.yaml` 覆盖个人配置。** 已安装 v1.9.8 的用户也可以在 **系统设置 → 软件更新** 检查更新。

桌面界面需要 Microsoft Edge WebView2 Runtime。安装包和便携包提供默认配置、Xray 和 sing-box；独立 EXE 只含主程序。三个下载项均不含 Chrome 内核，首次使用请先在 **内核管理** 下载或导入兼容内核，设为默认。

## 从日常使用的 Chrome 迁移

完全退出 Google Chrome，包括后台进程。打开 **实例列表 → 导入实例 → 从本机 Chrome 导入**。无需提前创建多开目录，也不用手动寻找 Chrome 数据路径。

以本机有「个人」「工作」两个 Chrome 用户为例：

| 想要的结果 | 迁移方式 | 会复制什么 |
| --- | --- | --- |
| 只带走工作书签和历史记录 | **选择性迁移**（默认） | 勾选「工作」和需要的类别。也可选常用设置、扩展及其数据、网站本地存储。不复制密码库和 Cookie 数据库。 |
| 个人、工作各有一个独立实例 | **完整克隆 → 分别克隆** | 每个选中的用户目录复制为新实例的 `Default`，保留配置文件、扩展和会话文件，不带其他用户或全局设置。 |
| 仍在同一个浏览器中切换用户 | **完整克隆 → 整体克隆** | 整个用户数据目录复制为一个实例，保留原目录结构、所有用户配置和 `Local State`。 |

![完整克隆可分别创建实例，也可把所有用户保留在一个实例中](images/readme/004完整克隆.png)

<details>
<summary>查看选择性迁移界面</summary>

![勾选用户、书签、历史记录、扩展和网站存储](images/readme/005本机Chrome导入.png)

</details>

- **原数据不变。** 每次导入都新建实例，不覆盖上一次的副本。导入期间不要重新打开 Chrome。若导入失败，本批次新建的实例会回滚。
- **新实例默认直连。** 如果需要代理，请先配置，再启动实例。
- **文件复制不代表登录状态可用。** 完整克隆跳过常见缓存、锁、临时文件和链接，不复制目录外的下载文件。副本可能包含密码库、Cookie 等敏感文件，链享不会在克隆时解密。网站可能要求重新登录，部分扩展可能需要重新启用或安装。

如果你使用自定义 `--user-data-dir`，选 **Chrome 多开目录**。如果手上是链享导出的实例 ZIP，选 **链享实例包**。整包 `.lxbak` 请在 **备份与同步** 中恢复。

## 创建和管理实例

1. 在 **实例列表** 新建配置，输入名称并选择内核。要使用代理，先到 **代理池** 添加并测试节点；不使用代理则明确选择「直连」。
2. 保存并启动。用 `Ctrl + K` 按名称、标签或快捷码查找实例。批量启动遵循当前列表顺序。
3. 在 **默认书签** 和 **插件包管理** 分配各实例使用的书签与扩展。需要释放空间时，在 **系统设置 → 实例存储** 扫描并清理已停止实例的缓存。

![实例列表、筛选与批量操作](images/readme/001首页.png)

<details>
<summary>代理池和书签分组</summary>

代理可选 Xray + sing-box 组合栈或独立 Mihomo 栈。测速、预热、下载和实例启动使用当前连接栈，不会自动跨栈切换。详见[连接栈说明](docs/proxy-connector-stacks.md)。

![代理池](images/readme/002代理池.png)
![书签分组](images/readme/003书签分组.png)

</details>

## 备份、换机和同步

- **迁移到另一台电脑**：关闭实例，在 **备份与同步 → 加密备份与恢复** 创建 `.lxbak`，保存到本地、OpenList/WebDAV 或 S3。将恢复密钥和备份文件分开保管。在目标电脑上核对摘要，再确认恢复。恢复会合并数据，不是磁盘镜像回滚。
- **只同步实例信息**：使用云端或局域网同步名称、标签和关键词。按实例 ID 匹配，可预览差异并处理冲突。同步不传输浏览器目录、登录状态或代理凭据，不能代替备份。
- **定时备份**：在 OpenList 定时任务中单独开启整包加密。普通 ZIP 不会自动加密。详见[密码、恢复密钥和同步限制](docs/desktop-secure-sync.md)。

## 校验下载文件

在下载目录打开 PowerShell，计算文件的 SHA-256，与同一发行页的 [SHA256SUMS.txt](https://github.com/wuyingzhishang/LianXiang-Browser/releases/download/v1.9.9/SHA256SUMS.txt) 按文件名逐行对照。结果不一致时不要运行。

```powershell
Get-FileHash .\LianXiangBrowser*1.9.9* -Algorithm SHA256 | Format-List Path, Hash
```

应用内更新使用签名清单 `latest.json`，校验签名、文件大小和 SHA-256 后才允许安装，无需手动导入清单。更新前的本机恢复点只包含数据库和配置，不含浏览器用户目录。

## 开发与许可

项目使用 Go、Wails、React 和 WebView2。运行 `bat\dev.bat` 启动开发环境，运行 `./bat/publish.ps1 -Target WINDOWS -WindowsFormat BOTH` 构建 Windows 发布包。[构建环境](bat/README.md) · [发布流程](docs/release-windows.md) · [发布检查清单](docs/build-and-release-checklist.md)

源代码采用 [PolyForm Noncommercial License 1.0.0](LICENSE)，限非商业用途。第三方运行时与内核遵循各自许可证。感谢 [Ant-Browser](https://github.com/black-ant/Ant-Browser)、[fingerprint-chromium](https://github.com/adryfish/fingerprint-chromium)、Wails、Xray 和 sing-box 社区。
