# 链享浏览器

在 Windows 上用一张实例列表管理多个 Chrome 环境。每个实例有独立的用户目录、Cookie 和站点存储，也可以分别指定内核、扩展和代理。把常用环境加上标签，按 `Ctrl + K` 输入名称、标签或快捷码即可查找。

**[下载 v1.9.14 · Windows x64][release]**　[本版简介](RELEASE-NOTES-v1.9.14.md)　[更新日志](CHANGELOG.md)　[备份与恢复](docs/desktop-secure-sync.md)

**本版新增「测速查 IP」**，在代理池或编辑实例时都可以查看节点延迟和四源检测结果。实例列表也会记住调整后的列宽，重新打开链享时自动恢复。

![实例列表、标签和批量操作](images/readme/001首页.png)

## 下载与升级

| 你的使用场景 | 下载文件 | 操作 |
| --- | --- | --- |
| 第一次安装，或升级已安装的版本 | [安装包 EXE][setup] | 运行安装向导。升级时沿用原安装目录。 |
| 创建一个独立的便携目录 | [便携包 ZIP][portable] | 完整解压到可写目录，运行 `lianxiang-browser.exe`。 |
| 已有完整的便携目录 | [独立主程序 EXE][binary] | 校验后改名为 `lianxiang-browser.exe`，只替换原目录中的同名文件。 |

运行需安装 Microsoft Edge WebView2 Runtime。安装包和便携包附带默认配置、Xray 和 sing-box。三个文件都不含 Chrome 内核，首次使用请在「内核管理」下载或导入。

**升级前先备份。** 可在「系统设置 → 软件更新」检查更新。手动替换文件前请关闭实例并完全退出链享，保留原有的 `config.yaml`、数据目录和内核目录。请勿用便携包里的默认配置覆盖个人配置。

<details>
<summary>如何确认下载文件完整？</summary>

将同一发布页的 [SHA256SUMS.txt][sums] 放在下载文件旁边。在改名、解压或运行之前，打开该目录的 PowerShell，执行以下命令。只下载其中一个文件也可以校验。

```powershell
$checked = 0
foreach ($line in Get-Content -LiteralPath .\SHA256SUMS.txt -ErrorAction Stop) {
    if ($line -notmatch '^([0-9a-f]{64})  (LianXiangBrowser-[\w.-]+)$') { throw "清单格式有误" }
    $expected, $file = $Matches[1], $Matches[2]
    if (Test-Path -LiteralPath $file -PathType Leaf) {
        $actual = (Get-FileHash -LiteralPath $file -Algorithm SHA256 -ErrorAction Stop).Hash
        if ($actual -ne $expected) { throw "校验失败，请勿运行 $file" }
        Write-Output "校验通过 $file"
        $checked++
    }
}
if (!$checked) { throw "没有匹配的文件，请检查目录和原始文件名" }
```

校验失败请重新下载。GitHub 和本地构建的文件请分别使用各自的清单。应用内更新会自动验证 `latest.json` 签名、文件大小和 SHA-256。

</details>

## 创建第一个实例

1. 打开 **内核管理**，下载或导入一个兼容的 Chrome 内核，设为默认。
2. 在 **实例列表** 新建配置，填写名称，例如「工作」。保留自动生成的用户目录，方便分别保存各个实例的登录状态。
3. 在 **代理与定位** 选择直连或代理。需要固定代理时，先在 **代理池** 导入节点，再回到实例选择该节点。
4. 保存并启动。为实例添加标签，即可按标签筛选并批量启动。

**调整列表列宽**　拖动表头右侧分隔线，松开后自动保存。切换视图或重新启动链享时会恢复上次的宽度。双击某条分隔线即可单独重置这一列。

## 检查代理出口

| 想确认什么 | 在哪里操作 |
| --- | --- |
| 一个节点的延迟、出口和风险信息 | 在 **代理池** 选定节点，点击 **测速查 IP**。也可以在 **编辑配置 → 代理与定位** 的固定代理旁直接检测。 |
| 哪些节点和实例共用出口 | 在 **代理池** 点击 **检测IP健康**，再点击 **出口重复** 查看节点、关联实例和检测时间。 |
| 让语言和时区随出口变化 | 在 **代理与定位** 勾选 **启动时按出口 IP 匹配语言和时区**。保存后重新启动实例。 |
| 将一个节点留给指定实例 | 选择非直连的固定节点，勾选 **独占此代理节点**。如有冲突，请先调整其他实例的绑定或停止占用该节点的实例。 |

### 如何看懂四源检测结果

- **先看出口和来源。** 详情展示本次出口 IP、延迟、地区、ASN 和运营商。IPPure、IPQuery、IP-API 和 ipwho.is 中，只有与本次出口一致并返回有效信息的服务才计入来源数。看到「3 源交叉验证」表示这次有三个来源可用。
- **再看风险分和网络标记。** 纯净度越高越好，欺诈风险越低越好。IPPure 和 IPQuery 的风险分分别展示，计算纯净度时只取两者中的较高值，再结合代理或 VPN、Tor、机房托管和广播标记。缺失的分数显示为未知，评分仅供参考。
- **留意查询范围。** 点击「测速查 IP」会通过所选节点向第三方查询出口 IP，其中 IP-API 使用明文 HTTP。默认出口查询失败时会尝试通过该节点向 Cloudflare 获取出口 IP。批量健康检测、实例启动和定位匹配不会发起整套四源查询。

<details>
<summary>为什么独占节点后仍会提示出口重复？</summary>

独占按节点 ID 生效。两个节点仍可能使用同一个公网 IP。动态代理和虚拟分组会跳过其他实例独占的节点，没有可用节点时启动会失败。

批量检测只处理当前筛选出的可检测节点，查重会参考全池最近 12 小时的有效结果。要刷新整个代理池，请先清除筛选。运行中的实例按本次实际使用的节点统计，未运行时只统计固定绑定。重复提醒不会阻止启动，也不代表这些实例此刻正同时使用该出口。

启动时自动匹配语言和时区最多等待 3 秒，直连会跳过查询。优先使用服务提供的有效时区，缺少时区时按城市或国家和地区推断。匹配失败会提示并沿用手动设置。实际效果取决于内核支持。仅需匹配一次时，可选中固定节点并点击「按代理匹配定位」。

</details>

<details>
<summary>配置多跳代理和选择连接栈</summary>

![代理池与节点管理](images/readme/002代理池.png)

进入「代理池 → 导入代理 → 链式代理」。双跳可以直接填表，也可以逐跳选择已有的 HTTP、HTTPS、SOCKS5 或 Clash 的 VMess、VLESS、Trojan、Shadowsocks 节点。选择时会复制节点当时的配置。源节点变更后需要重新选取，手动修改某一跳的字段会将该跳转为手动配置。

三跳及以上使用「JSON 辅助」。替换示例地址后点击「应用 JSON」，核对链路再导入。连接按数组顺序建立，最后一跳是出口。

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

表单编辑前两跳时会保留后续节点。修改第三跳及以后请使用 JSON。旧版双跳仍支持 `first` 和 `second`，请勿与 `hops` 混用。

| `browser.default_connector_type` | 协议分工 |
| --- | --- |
| `xray` | Xray 处理链式代理、VMess、VLESS、Trojan 和 Shadowsocks，sing-box 处理 Hysteria2、TUIC、AnyTLS 等单节点。 |
| `mihomo` | 独立使用 Mihomo，链式代理通过 `dialer-proxy` 顺序连接。 |

实例启动、测速、连通性检查、IP 健康检测、预热和代理下载沿用当前[连接栈](docs/proxy-connector-stacks.md)。两套连接栈不会自动切换，连接失败时请检查对应的协议和运行文件。

</details>

## 导入、备份与同步

**从本机 Chrome 导入**　完全退出 Chrome，进入「导入实例 → 从本机 Chrome 导入」。导入会保留原目录，新实例默认直连。

| 方式 | 适用情况 |
| --- | --- |
| 选择性迁移 | 按用户选择书签、历史记录等内容，跳过密码库和 Cookie 数据库。 |
| 完整克隆 → 分别克隆 | 为每个 Chrome 用户创建一个独立实例。 |
| 完整克隆 → 整体克隆 | 在一个实例中保留多个 Chrome 用户目录。 |

完整克隆可能包含敏感文件。部分网站在迁移后会要求重新登录。

**备份或换机**　关闭实例，进入「备份与同步 → 加密备份与恢复」，创建 `.lxbak` 文件。备份和恢复密钥请分开保管，恢复前核对合并摘要。[备份与恢复指南](docs/desktop-secure-sync.md) 说明了备份范围和恢复步骤。

**多端同步**　可在多台电脑之间同步实例名称、标签和关键词。浏览器目录、登录状态和代理凭据不会随这些字段同步。

<details>
<summary>查看 Chrome 导入界面和默认书签设置</summary>

![选择性迁移](images/readme/005本机Chrome导入.png)
![完整克隆](images/readme/004完整克隆.png)

在「默认书签」里输入 `工作/文档` 这样的分组名，即可创建多级目录。保存后重启实例，或停止实例并点击「手动同步」。停用默认书签前，如果个人书签的分组路径、标题和网址都与默认书签相同，请先改名或移到其他分组，避免一起移除。

![默认书签与分组](images/readme/003书签分组.png)

</details>

## 本地开发与构建

项目使用 Go、Wails 和 React。按[开发环境说明](bat/README.md)准备工具链后，在仓库根目录执行 `bat\dev.bat` 启动开发环境。构建 Windows x64 版本时，在 PowerShell 执行以下命令。

```powershell
./bat/publish.ps1 -Target WINDOWS -WindowsFormat BOTH
```

本地主程序位于 `build/bin/lianxiang-browser.exe`。安装包、便携包、独立主程序和同批 `SHA256SUMS.txt` 位于 `publish/output/v<版本>/`。详见 [Windows 发布流程](docs/release-windows.md)和[发布检查清单](docs/build-and-release-checklist.md)。

## 许可与致谢

源代码采用 [PolyForm Noncommercial License 1.0.0](LICENSE)，限非商业用途。第三方内核和运行时遵循各自许可证。感谢 [Ant-Browser](https://github.com/black-ant/Ant-Browser)、[fingerprint-chromium](https://github.com/adryfish/fingerprint-chromium)、Wails、Xray、sing-box 和 Mihomo 社区。

[release]: https://github.com/wuyingzhishang/LianXiang-Browser/releases/tag/v1.9.14
[setup]: https://github.com/wuyingzhishang/LianXiang-Browser/releases/download/v1.9.14/LianXiangBrowser-Setup-1.9.14.exe
[portable]: https://github.com/wuyingzhishang/LianXiang-Browser/releases/download/v1.9.14/LianXiangBrowser-1.9.14-windows-amd64-portable.zip
[binary]: https://github.com/wuyingzhishang/LianXiang-Browser/releases/download/v1.9.14/LianXiangBrowser-1.9.14-windows-amd64.exe
[sums]: https://github.com/wuyingzhishang/LianXiang-Browser/releases/download/v1.9.14/SHA256SUMS.txt
