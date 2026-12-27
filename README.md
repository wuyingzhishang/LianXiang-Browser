# 链享浏览器

在 Windows 上管理多个独立的 Chrome 实例。每个实例有自己的用户数据目录、Cookie 和站点存储，可以分别选择内核、代理与扩展。日常使用时，按 `Ctrl + K` 搜索名称、标签或快捷码，就能找到要打开的实例。

**[下载 v1.9.13 · Windows x64](https://github.com/wuyingzhishang/LianXiang-Browser/releases/tag/v1.9.13)** · [本版简介](RELEASE-NOTES-v1.9.13.md) · [更新日志](CHANGELOG.md) · [备份与恢复](docs/desktop-secure-sync.md)

**v1.9.13 新增三项代理功能。** 在代理池查看哪些节点共用出口 IP，在实例里开启语言和时区自动匹配，或将一个固定节点留给指定实例。升级后保留原绑定，两个开关默认关闭。

## 下载与升级

| 我想做什么 | 选择哪个文件 | 下载后怎么用 |
| --- | --- | --- |
| 首次安装，或升级已安装的版本 | [安装包 EXE][setup] | 运行安装程序。升级时沿用原安装目录。 |
| 创建一个免安装的独立目录 | [便携包 ZIP][portable] | 完整解压到可写目录，双击 `lianxiang-browser.exe`。 |
| 更新已有的便携版 | [独立主程序 EXE][binary] | 校验后改名为 `lianxiang-browser.exe`，只替换原目录中的同名文件。 |

运行需要 Microsoft Edge WebView2 Runtime。安装包和便携包附带默认配置、Xray 和 sing-box。三个下载文件都不含 Chrome 内核，首次使用请在「内核管理」下载或导入。

**升级前先备份。** 可以在「系统设置 → 软件更新」检查新版。手动升级时，请先关闭实例并完全退出链享，保留原有的 `config.yaml`、数据目录和内核目录。不要用便携包里的默认配置覆盖个人配置。

<details>
<summary>用 PowerShell 核对 SHA-256</summary>

下载同一发布页的 [SHA256SUMS.txt][sums]，与下载的程序包放到同一目录。保留原文件名，在该目录打开 PowerShell 并运行以下命令。只下载了一个文件也能验证。

```powershell
$checked = 0
foreach ($line in Get-Content -LiteralPath .\SHA256SUMS.txt -ErrorAction Stop) {
    if ($line -notmatch '^([0-9a-f]{64})  (LianXiangBrowser-[\w.-]+)$') { throw "清单格式有误" }
    $expected, $file = $Matches[1], $Matches[2]
    if (Test-Path -LiteralPath $file -PathType Leaf) {
        $actual = (Get-FileHash -LiteralPath $file -Algorithm SHA256).Hash
        if ($actual -ne $expected) { throw "校验失败，请勿运行 $file" }
        Write-Output "校验通过 $file"
        $checked++
    }
}
if (!$checked) { throw "没有匹配的文件，请在改名前校验" }
```

校验失败请重新下载。GitHub 发布包和本地构建包分别使用各自的校验清单。应用内更新会验证 `latest.json` 的签名和下载文件的大小、SHA-256，无需手动下载该清单。

</details>

## 创建第一个实例

1. 在 **内核管理** 添加一个兼容的 Chrome 内核，设为默认。
2. 在 **实例列表** 新建配置并命名。保留自动生成的用户数据目录，让每个实例单独保存登录状态。
3. 在 **代理与定位** 选择直连或代理。需要使用代理池时，先到 **代理池** 导入节点、测速并检测 IP 健康。
4. 保存后启动实例。可以按用途加标签，例如「工作」「个人」「测试」，再按标签筛选和批量启动。

![实例列表、标签与批量操作](images/readme/001首页.png)

## 检查出口 IP 和设置实例代理

### 哪些实例共用一个出口？

在 **代理池** 点击 **检测IP健康**。发现重复时，点击表格里的 **出口重复** 或上方的全池提示，查看出口 IP、节点名称、关联实例和检测时间。

- 不同节点测得相同的出口 IP，或同一节点关联多个实例，都会触发提醒。提醒不会阻止启动。
- 批量检测针对当前筛选出的可检测节点。查重使用全池最近 **12 小时** 的有效检测结果。需要重新确认全池时，先清除筛选再检测。
- 运行中的实例按本次实际使用的节点统计，包括动态代理和虚拟分组。未运行的实例只统计固定节点绑定。检测结果反映当时的出口，不能证明几个实例正在同时使用该 IP。

### 如何让语言和时区跟随出口？

打开 **实例列表 → 编辑配置 → 代理与定位**，勾选 **启动时按出口 IP 匹配语言和时区**，保存后重新启动实例。

每次启动会通过实际选中的代理访问配置的 IP 健康服务，最多等待 3 秒。匹配时优先采用服务返回的有效时区，缺少时区时再根据城市或国家和地区推断。多时区地区的默认值可能不够精确。

匹配结果仅用于本次启动参数，实际效果取决于内核支持。直连跳过查询。服务不可用或地区无法匹配时会提示，并沿用手动设置。只想手动填写一次时，可选择固定节点并点击 **按代理匹配定位**。

### 如何把一个节点留给指定实例？

在 **代理与定位** 选择 **固定代理** 和具体的非直连节点，勾选 **独占此代理节点**。其他实例已经绑定或正在使用该节点时，按提示调整绑定或停止占用它的实例，再保存。

动态代理和虚拟分组启动时会跳过其他实例独占的节点。如果没有可用节点，启动会失败。**独占按节点 ID 生效。** 两个独立节点仍可能共用一个公网 IP，建议同时检查出口重复提醒。

<details>
<summary>代理池界面与多跳代理配置</summary>

![代理池与节点管理](images/readme/002代理池.png)

在 **代理池 → 导入代理 → 链式代理** 中，双跳可以直接填表。每一跳既可以手填，也可以从代理池选取 HTTP、HTTPS、SOCKS5 或 Clash 的 VMess、VLESS、Trojan、Shadowsocks 节点。

选择现有节点时会保存当时的配置快照。以后修改或删除源节点，已保存的链路不会自动更新，需要重新选取。手动修改某一跳的字段后，该跳转为手动配置。

三跳及以上使用 **JSON 辅助**。把示例中的占位地址换成自己的节点，点击 **应用 JSON**，核对后导入。连接按数组顺序建立，最后一跳是出口。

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

表单编辑前两跳，保存时保留后续节点。调整第三跳及以后请使用 JSON。旧版双跳配置仍支持 `first` 和 `second`，同一份配置请勿混用两种写法。

| 连接栈 | 协议分工 |
| --- | --- |
| `xray` | Xray 处理链式代理、VMess、VLESS、Trojan 和 Shadowsocks，sing-box 处理 Hysteria2、TUIC、AnyTLS 等单节点。 |
| `mihomo` | 独立使用 Mihomo。链式代理通过 `dialer-proxy` 按顺序连接。 |

启动、测速、IP 健康检测、预热和代理下载沿用当前[连接栈](docs/proxy-connector-stacks.md)。连接失败时请检查协议和对应运行文件，两套连接栈不会自动切换。

</details>

## 导入、备份与同步

| 目标 | 操作与范围 |
| --- | --- |
| 从本机 Chrome 导入部分数据 | 完全退出 Chrome 后，在 **导入实例 → 从本机 Chrome 导入** 选择 **选择性迁移**，按用户勾选书签、历史记录等内容，跳过密码库和 Cookie 数据库。 |
| 保留多个 Chrome 用户 | **完整克隆 → 分别克隆** 为每个用户创建独立实例。**整体克隆** 在一个实例中保留多个用户目录。 |
| 整机迁移或离线备份 | 关闭实例，在 **备份与同步 → 加密备份与恢复** 创建 `.lxbak` 文件。请分开保管备份和恢复密钥，恢复前核对合并摘要。 |
| 在多台电脑之间同步实例信息 | **多端同步** 支持名称、标签和关键词。浏览器目录、登录状态和代理凭据不会随这些字段同步。 |

导入会保留原 Chrome 目录，新实例默认直连。完整克隆可能包含敏感文件，部分网站可能要求重新登录。换机前请阅读[备份与恢复指南](docs/desktop-secure-sync.md)。

<details>
<summary>查看导入方式与默认书签设置</summary>

![选择性迁移](images/readme/005本机Chrome导入.png)
![完整克隆](images/readme/004完整克隆.png)

在 **默认书签** 中使用 `工作/文档` 这样的分组名创建多级目录。保存后重启对应实例，或停止实例并点击 **手动同步**。停用默认书签前，若个人书签的分组路径、标题和网址完全相同，请先改名或移到其他分组，避免一起移除。

![默认书签与分组](images/readme/003书签分组.png)

</details>

## 本地开发与发布

项目使用 Go、Wails 和 React。先按[开发环境说明](bat/README.md)准备工具链。在仓库根目录用 `bat\dev.bat` 启动开发环境，或在 PowerShell 运行以下命令生成 Windows x64 发布文件。

```powershell
./bat/publish.ps1 -Target WINDOWS -WindowsFormat BOTH
```

主程序位于 `build/bin/lianxiang-browser.exe`。安装包、便携包、独立 EXE 和对应的 `SHA256SUMS.txt` 位于 `publish/output/v<版本>/`。详见 [Windows 发布流程](docs/release-windows.md) 和[发布检查清单](docs/build-and-release-checklist.md)。

## 许可与致谢

源代码采用 [PolyForm Noncommercial License 1.0.0](LICENSE)，限非商业用途。第三方内核和运行时遵循各自许可证。感谢 [Ant-Browser](https://github.com/black-ant/Ant-Browser)、[fingerprint-chromium](https://github.com/adryfish/fingerprint-chromium)、Wails、Xray、sing-box 和 Mihomo 社区。

[setup]: https://github.com/wuyingzhishang/LianXiang-Browser/releases/download/v1.9.13/LianXiangBrowser-Setup-1.9.13.exe
[portable]: https://github.com/wuyingzhishang/LianXiang-Browser/releases/download/v1.9.13/LianXiangBrowser-1.9.13-windows-amd64-portable.zip
[binary]: https://github.com/wuyingzhishang/LianXiang-Browser/releases/download/v1.9.13/LianXiangBrowser-1.9.13-windows-amd64.exe
[sums]: https://github.com/wuyingzhishang/LianXiang-Browser/releases/download/v1.9.13/SHA256SUMS.txt
