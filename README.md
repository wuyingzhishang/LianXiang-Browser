# 链享浏览器

在 Windows 上分别管理工作、个人和测试用的 Chrome 环境。每个实例都有独立的用户数据目录，可以单独选择内核、代理、启动参数和扩展，也可以共用一组常用书签。

**[下载 v1.9.10 · Windows x64](https://github.com/wuyingzhishang/LianXiang-Browser/releases/tag/v1.9.10)**　[发布简介](RELEASE-NOTES-v1.9.10.md)　[更新日志](CHANGELOG.md)　[备份与同步](docs/desktop-secure-sync.md)

本版修复了两个常见的书签问题。选择性迁移能带上 Chrome 的账号书签和加密书签文件，使用加密书签的实例重启后也能按设置补齐或移除默认书签。

## 下载与升级

| 你的情况 | 下载文件 | 使用方法 |
| --- | --- | --- |
| 第一次使用，或已安装旧版 | [安装包 EXE](https://github.com/wuyingzhishang/LianXiang-Browser/releases/download/v1.9.10/LianXiangBrowser-Setup-1.9.10.exe) | 运行安装程序。升级时选择原安装目录。 |
| 希望解压即用 | [便携包 ZIP](https://github.com/wuyingzhishang/LianXiang-Browser/releases/download/v1.9.10/LianXiangBrowser-1.9.10-windows-amd64-portable.zip) | 完整解压到可写目录，再启动 `lianxiang-browser.exe`。 |
| 已有完整便携目录，只更新程序 | [独立主程序 EXE](https://github.com/wuyingzhishang/LianXiang-Browser/releases/download/v1.9.10/LianXiangBrowser-1.9.10-windows-amd64.exe) | 将下载文件改名为 `lianxiang-browser.exe`，只替换原目录中的同名文件。 |

**升级前请先备份。** v1.9.8 及以上版本可在 **系统设置 → 软件更新** 检查更新。手动升级前请关闭实例并完全退出链享，保留原有的 `config.yaml` 和数据目录。

桌面界面需要 Microsoft Edge WebView2 Runtime。安装包和便携包自带默认配置、Xray 和 sing-box。三个下载项均不含 Chrome 内核。

<details>
<summary>用 PowerShell 校验下载文件</summary>

将 [SHA256SUMS.txt](https://github.com/wuyingzhishang/LianXiang-Browser/releases/download/v1.9.10/SHA256SUMS.txt) 和下载的程序包放在同一目录。打开该目录的 PowerShell 窗口，运行以下命令。可以只下载其中一个包。

```powershell
$checked = 0
foreach ($line in Get-Content -LiteralPath .\SHA256SUMS.txt) {
    if ($line -notmatch '^([0-9a-f]{64})  (LianXiangBrowser-[\w.-]+)$') { throw "清单格式有误" }
    $expected, $file = $Matches[1], $Matches[2]
    if (Test-Path -LiteralPath $file -PathType Leaf) {
        if ((Get-FileHash -LiteralPath $file -Algorithm SHA256).Hash -ne $expected) {
            throw "校验失败，请勿运行 $file"
        }
        $checked++
        Write-Output "校验通过 $file"
    }
}
if (!$checked) { throw "未找到与清单同名的文件，请在改名前校验" }
```

校验失败时，请重新下载同一发行页的清单和程序包。应用内更新会自动验证 `latest.json` 的签名、文件大小和 SHA-256，无需手动下载清单。

</details>

## 启动第一个实例

1. 打开 **内核管理**，下载或导入兼容的 Chrome 内核，设为默认。
2. 在 **实例列表** 新建实例，填写名称，选择内核。已有 Chrome 数据时，也可以直接[从本机导入](#从本机-chrome-迁移)。
3. 选择直连或绑定代理。导入的实例默认直连，需要代理时先在 **代理池** 添加、测试节点并绑定到实例，再启动。
4. 用 `Ctrl + K` 按名称、标签或快捷码查找实例。批量启动时，实例按当前列表顺序打开。

![实例列表与批量操作](images/readme/001首页.png)

## 从本机 Chrome 迁移

完全退出 Chrome，包括后台进程。打开 **实例列表 → 导入实例 → 从本机 Chrome 导入**，按需要选择迁移方式。

| 想保留的内容 | 迁移方式 | 导入结果 |
| --- | --- | --- |
| 只带走书签、历史记录等指定内容 | 选择性迁移 | 勾选用户和数据类别，每位用户生成一个新实例。跳过密码库和 Cookie 数据库。 |
| 把工作和个人用户分开使用 | 完整克隆 → 分别克隆 | 每个选中的用户单独成为一个实例，保留各自的配置、扩展和会话文件。 |
| 继续在同一个浏览器里切换用户 | 完整克隆 → 整体克隆 | 所有用户目录和全局设置一起复制到一个新实例。 |

导入会新建实例，原 Chrome 目录保持不变。复制期间请保持 Chrome 关闭。完整克隆会跳过常见缓存、锁和链接，副本可能含有敏感文件。链享不会解密密码或 Cookie，部分网站可能要求重新登录。

<details>
<summary>查看迁移界面和其他导入入口</summary>

![按用户和类别选择迁移内容](images/readme/005本机Chrome导入.png)
![分别克隆与整体克隆](images/readme/004完整克隆.png)

已有自定义 `--user-data-dir` 目录时，选择 **Chrome 多开目录**。链享导出的实例 ZIP 使用 **链享实例包** 导入，整包备份 `.lxbak` 则在 **备份与同步** 里恢复。

</details>

## 管理默认书签

在 **默认书签** 中添加常用网址，用 `工作/文档` 这样的分组名建立多级目录。每条书签都可以全局停用，也可以只对指定实例停用。保存后重启对应实例，或先停止实例再点 **手动同步**。

如果 Chrome 优先读取加密书签，链享会在实例启动后打开临时后台书签管理页，核对完成后关闭。已有网址会跳过。停用时会按书签栏下的**分组路径、标题和网址**匹配，三项完全相同的个人书签也可能被匹配，请提前改名或移到其他分组。

![默认书签与分组](images/readme/003书签分组.png)

## 代理、备份与换机

- **代理选择**　Xray 与 sing-box 组成一套连接栈，Mihomo 独立运行。实例启动、测速、预热和下载都使用选定的连接栈。详见[协议与连接栈](docs/proxy-connector-stacks.md)。
- **备份或换机**　关闭实例，在 **备份与同步 → 加密备份与恢复** 创建 `.lxbak`，保存到本地、OpenList/WebDAV 或 S3。恢复密钥请分开保管。恢复前先核对摘要，恢复会合并数据。
- **多端同步**　通过云端或局域网同步实例名称、标签和关键词。同步不传输浏览器目录、登录状态或代理凭据。换机前请另做[完整备份](docs/desktop-secure-sync.md)。

<details>
<summary>查看代理池</summary>

![代理池与节点管理](images/readme/002代理池.png)

</details>

## 开发与许可

使用 Go、Wails、React 和 WebView2。按[本地构建说明](bat/README.md)准备工具链，运行 `bat\dev.bat` 启动开发环境。在仓库根目录运行以下命令生成 Windows 安装包、便携包、主程序及校验清单。

```powershell
./bat/publish.ps1 -Target WINDOWS -WindowsFormat BOTH
```

[Windows 发布流程](docs/release-windows.md) · [发布检查清单](docs/build-and-release-checklist.md)

源代码采用 [PolyForm Noncommercial License 1.0.0](LICENSE)，限非商业用途。第三方内核和运行时遵循各自许可证。感谢 [Ant-Browser](https://github.com/black-ant/Ant-Browser)、[fingerprint-chromium](https://github.com/adryfish/fingerprint-chromium)、Wails、Xray 和 sing-box 社区。
