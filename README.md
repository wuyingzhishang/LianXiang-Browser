# 链享浏览器

在一台 Windows 电脑上，为工作、个人和测试环境分别建立独立的 Chrome 实例。每个实例使用独立的用户数据目录，可以分别选择内核、代理和扩展；常用书签统一管理，实例支持按标签查找和批量启动。

**[下载 v1.9.12 · Windows x64](https://github.com/wuyingzhishang/LianXiang-Browser/releases/tag/v1.9.12)** · [本版简介](RELEASE-NOTES-v1.9.12.md) · [更新日志](CHANGELOG.md) · [备份与同步](docs/desktop-secure-sync.md)

## 选择下载包

| 使用场景 | 下载 | 操作 |
| --- | --- | --- |
| 首次安装或升级安装版 | [安装包 EXE](https://github.com/wuyingzhishang/LianXiang-Browser/releases/download/v1.9.12/LianXiangBrowser-Setup-1.9.12.exe) | 运行安装程序；升级时选择原安装目录。 |
| 无需安装，解压即用 | [便携包 ZIP](https://github.com/wuyingzhishang/LianXiang-Browser/releases/download/v1.9.12/LianXiangBrowser-1.9.12-windows-amd64-portable.zip) | 完整解压到可写目录，运行 `lianxiang-browser.exe`。 |
| 已有完整便携目录，只替换程序 | [独立主程序 EXE](https://github.com/wuyingzhishang/LianXiang-Browser/releases/download/v1.9.12/LianXiangBrowser-1.9.12-windows-amd64.exe) | 按校验清单核对后改名为 `lianxiang-browser.exe`，替换原目录中的同名文件。 |

三种下载均需 Microsoft Edge WebView2 Runtime，均不含 Chrome 内核。安装包和便携包附带默认配置、Xray 与 sing-box；独立主程序需沿用现有运行文件。

**升级前请先备份。** v1.9.8 及以上版本可在 **系统设置 → 软件更新** 检查更新。手动升级时，先关闭所有实例并完全退出链享，保留原来的 `config.yaml` 和数据目录。

<details>
<summary>用 PowerShell 校验下载文件</summary>

将程序包和同一发布页的 [SHA256SUMS.txt](https://github.com/wuyingzhishang/LianXiang-Browser/releases/download/v1.9.12/SHA256SUMS.txt) 放在同一目录，保留下载时的文件名。打开该目录的 PowerShell，运行以下命令；只下载一个包也能校验。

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
if (!$checked) { throw "未找到同名文件，请在改名前校验" }
```

校验失败时，请重新下载同一批次的文件。本地构建与 GitHub 发布的包分别使用各自的清单。应用内更新会核验更新清单签名、文件大小和 SHA-256。

</details>

## 启动第一个实例

1. 在 **内核管理** 下载或导入兼容的 Chrome 内核，设为默认。
2. 打开 **实例列表**，新建并命名实例，或选择 **导入实例 → 从本机 Chrome 导入**。
3. 需要代理时，先在 **代理池** 导入并测试节点，再绑定到实例。导入的 Chrome 实例默认直连。
4. 启动实例。按 `Ctrl + K` 可按名称、标签或快捷码查找。

**表格列宽可调。** 实例列表、代理池和虚拟分组的表格视图都支持拖动表头右侧分隔线调整列宽，并记住上次的调整结果；双击分隔线可恢复该列默认宽度。

![实例列表与批量操作](images/readme/001首页.png)

## 配置多跳代理

打开 **代理池 → 导入代理 → 链式代理**。双跳可以直接填表，每一跳都可以：

- **从代理池选择（可选）**：直接选用池中已有节点作为这一跳，地址、端口和凭据自动填入，无需重复填写。可选节点包括 HTTP、HTTPS、SOCKS5，以及 Clash 的 VMess、VLESS、Trojan、Shadowsocks 节点。直连、虚拟分组、链式代理本身，以及只填了密码没有账号的普通代理不会出现在列表中。
- **手动填写**：不选节点时按原有方式填写协议、地址、端口和凭据。

> **关于代理池引用：** 选择时保存的是该节点当时的配置快照。之后在代理池中修改或删除该节点，已引用的跳不会自动更新，需要重新选择或手动修改；修改该跳的任一字段后，该跳即转为手动配置，不再保留引用。引用信息以 `proxyRef` 字段随链式配置保存，旧版本读取时会自动忽略，不影响连接。

三跳及以上使用 **JSON 辅助**：粘贴配置后点击 **应用 JSON**，核对并导入。下面的示例使用占位地址，请换成自己的节点。

```json
{
  "name": "三跳示例",
  "hops": [
    { "protocol": "socks5", "server": "entry.example.com", "port": 1080 },
    { "protocol": "https", "server": "middle.example.com", "port": 443 },
    { "protocol": "http", "server": "exit.example.com", "port": 8080 }
  ]
}
```

连接按 `hops` 从上到下建立，最后一跳是出口。表单只编辑前两跳，保存时保留后续节点；调整第三跳及以后请使用 JSON。旧版双跳配置（`first` / `second`）仍可读取，同一份 JSON 请勿混用两种写法。

| 连接栈 | 处理方式 |
| --- | --- |
| `xray` | Xray 处理链式代理、VMess、VLESS、Trojan 和 Shadowsocks。Hysteria2、TUIC、AnyTLS 单节点由 sing-box 处理。 |
| `mihomo` | 独立使用 Mihomo，按节点顺序逐跳连接。 |

测速、启动、预热和代理下载沿用选定的[连接栈](docs/proxy-connector-stacks.md)。连接失败时，先检查节点顺序、协议和对应内核；两套连接栈之间不会自动切换。

<details>
<summary>查看代理池</summary>

![代理池与节点管理](images/readme/002代理池.png)

</details>

## 迁移与备份

从本机导入前，请完全退出 Chrome，包括后台进程。导入会创建新实例，保留原目录。

| 目标 | 选择 |
| --- | --- |
| 只带走书签、历史记录等指定内容 | **选择性迁移**，按用户和数据类别勾选，跳过密码库和 Cookie 数据库。 |
| 每个 Chrome 用户独立启动 | **完整克隆 → 分别克隆**，每个选中的用户生成一个实例。 |
| 在同一个浏览器内切换用户 | **完整克隆 → 整体克隆**，保留全部用户目录和全局设置。 |

克隆副本可能包含敏感文件。链享不会解密密码或 Cookie，部分网站可能要求重新登录。

<details>
<summary>查看导入界面和默认书签设置</summary>

![选择性迁移](images/readme/005本机Chrome导入.png)
![完整克隆](images/readme/004完整克隆.png)

在 **默认书签** 中使用 `工作/文档` 这样的分组名创建多级目录。保存后重启对应实例，或在实例停止时点击 **手动同步**。停用书签时，分组路径、标题和网址完全匹配的个人书签也可能被移除，请事先改名或移到其他分组。

![默认书签与分组](images/readme/003书签分组.png)

</details>

**换机前请单独备份。** 关闭实例，在 **备份与同步 → 加密备份与恢复** 创建 `.lxbak`，将恢复密钥分开保管。恢复会合并数据，请先核对摘要。多端同步只传输名称、标签和关键词等信息，不包含浏览器目录、登录状态或代理凭据。详见[备份与恢复指南](docs/desktop-secure-sync.md)。

## 开发与发布

项目使用 Go、Wails 和 React。按[本地构建说明](bat/README.md)准备工具链，用 `bat\dev.bat` 启动开发环境。在仓库根目录运行以下命令可生成三种 Windows 包及校验清单。

```powershell
./bat/publish.ps1 -Target WINDOWS -WindowsFormat BOTH
```

本地输出位于 `publish/output/v<版本>/`。参阅 [Windows 发布流程](docs/release-windows.md) 和[发布检查清单](docs/build-and-release-checklist.md)。

源代码采用 [PolyForm Noncommercial License 1.0.0](LICENSE)，限非商业用途。第三方内核和运行时遵循各自许可证。感谢 [Ant-Browser](https://github.com/black-ant/Ant-Browser)、[fingerprint-chromium](https://github.com/adryfish/fingerprint-chromium)、Wails、Xray、sing-box 和 Mihomo 社区。
