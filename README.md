# 链享浏览器

在一台 Windows 电脑上管理多个 Chrome 环境。工作、测试和个人浏览可以各用一个实例，分别保存登录状态、扩展和站点数据。打开实例列表，按 `Ctrl + K` 输入名称、标签或快捷码，就能找到要用的环境。

**[下载 v1.9.15 · Windows x64][release]** · [发布简介](RELEASE-NOTES-v1.9.15.md) · [更新日志](CHANGELOG.md) · [备份与恢复](docs/desktop-secure-sync.md)

![链享浏览器实例列表，按标签筛选并批量启动](images/readme/001首页.png)

## 下载与升级

| 现在的使用情况 | 下载哪个文件 | 下载后怎么做 |
| --- | --- | --- |
| 初次安装，或已经用安装向导安装过 | [Windows 安装包][setup] | 运行安装向导。升级时沿用原安装目录。 |
| 想把程序放在独立目录中运行 | [便携包 ZIP][portable] | 完整解压到可写目录，运行其中的 `lianxiang-browser.exe`。 |
| 已有完整的便携版目录，只想升级 | [独立主程序 EXE][binary] | 校验后改名为 `lianxiang-browser.exe`，只替换原目录中的同名文件。 |

运行需要 Microsoft Edge WebView2 Runtime。安装包和便携包包含 Xray、sing-box 和初始配置。首次使用请在「内核管理」下载或导入 Chrome 内核。

### 旧版能查到更新，却没有下载按钮？

v1.9.15 修复了主入口获取清单失败时可能出现的签名误报。新版会从 GitHub 发布附件重新获取清单，核对签名和发布标签。后台下载仍须通过校验，安装前会询问。

1. 在「系统设置 → 软件更新」点击「检查更新」。如果可以下载，按提示操作即可。
2. 如果仍然提示「更新清单缺少有效签名」，请从上表选择对应的文件，用同一发布页的 [SHA256SUMS.txt][sums] 校验后手动升级一次。
3. 手动升级前先备份，关闭所有实例并完全退出链享。便携版请保留原有的 `config.yaml`、数据目录和内核目录。升级完成后可回到「软件更新」查看当前版本。

<details>
<summary>在 PowerShell 中校验下载文件</summary>

把安装包、便携包或独立程序与同一批次的 `SHA256SUMS.txt` 放到同一个目录。请在改名、解压或运行之前，在该目录执行以下命令。只下载一个文件也可以校验。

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

校验失败请重新下载。GitHub 与本地构建分别生成校验清单，请勿混用。发布页的 `latest.json` 供应用自动读取，无需手动下载。

</details>

## 启动第一个实例

1. **选内核。** 打开「内核管理」，将下载或导入的兼容内核设为默认。
2. **建实例。** 在「实例列表」新建配置，填写名称并保留自动生成的用户目录。不同实例各用一个目录，便于分别保留 Cookie 和站点存储。
3. **选网络。** 在「代理与定位」选择直连，或先在「代理池」导入节点，再回到实例指定固定代理。
4. **保存并启动。** 常用实例可加上标签，之后按标签筛选、批量启动。拖动表头分隔线可以调整并保存列宽，双击可单独重置一列。

### 从本机 Chrome 迁移

先完全退出 Chrome，再打开「导入实例 → 从本机 Chrome 导入」。导入保留原目录，新实例默认直连。

| 希望保留的内容 | 选择的方式 |
| --- | --- |
| 只需要书签、历史记录等指定内容 | 选择性迁移，跳过密码库和 Cookie 数据库 |
| 每个 Chrome 用户单独启动 | 完整克隆 → 分别克隆 |
| 在一个实例里切换多个 Chrome 用户 | 完整克隆 → 整体克隆 |

完整克隆可能包含敏感文件。部分网站在迁移后会要求重新登录。

<details>
<summary>查看迁移界面与默认书签设置</summary>

![选择 Chrome 用户和要迁移的数据](images/readme/005本机Chrome导入.png)
![分别克隆与整体克隆](images/readme/004完整克隆.png)

在「默认书签」中输入 `工作/文档` 可创建多级目录。保存后重启实例，或停止实例后点击「手动同步」。如果个人书签与默认书签的分组路径、标题和网址完全相同，停用默认书签前请先改名或移走个人书签，以免一起移除。

![默认书签分组](images/readme/003书签分组.png)

</details>

## 确认实例使用的网络

| 要检查的内容 | 操作 |
| --- | --- |
| 节点延迟、出口 IP、地区和运营商 | 在「代理池」点击「测速查 IP」，或在「编辑配置 → 代理与定位」的固定节点旁检测。 |
| 多个实例是否使用同一公网 IP | 在「代理池」执行「检测IP健康」，点击「出口重复」查看关联实例和检测时间。 |
| 每次启动都按出口设置语言和时区 | 在「代理与定位」勾选「启动时按出口 IP 匹配语言和时区」。直连跳过，查询失败保留手动设置。 |
| 固定节点只留给一个实例 | 选中节点并勾选「独占此代理节点」。其他实例的动态代理和虚拟分组将跳过该节点。 |

**节点独占和出口查重的区别**　独占按节点 ID 生效，两个不同节点仍可能共用同一公网 IP。查重参考全池最近 12 小时的有效结果。批量检测只刷新当前筛选范围，检查全部节点前请先清除筛选。

<details>
<summary>如何解读「测速查 IP」的结果</summary>

手动检测通过所选节点向 IPPure、IPQuery、IP-API 和 ipwho.is 查询。只统计返回有效信息且与本次出口一致的来源。IP-API 使用明文 HTTP，默认出口查询失败时还会通过该节点尝试 Cloudflare。实例启动、定位匹配和批量健康检测不会发起整套四源查询。

纯净度越高越好，欺诈风险越低越好。IPPure 与 IPQuery 的风险分分别显示，综合评分采用两者中较高的风险分，并参考代理、VPN、Tor、机房托管和广播标记。未知分数表示缺少数据，所有评分仅供参考。

</details>

<details>
<summary>使用链式代理和切换连接栈</summary>

![代理池和节点管理](images/readme/002代理池.png)

进入「代理池 → 导入代理 → 链式代理」，依次填写入口和出口，或逐跳从代理池选择已有节点。选择时会复制当前配置，源节点修改后需重新选取。三跳及以上使用「JSON 辅助」，替换示例地址后点击「应用 JSON」，核对顺序再导入。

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

`browser.default_connector_type` 决定当前[连接栈](docs/proxy-connector-stacks.md)。选择 `xray` 时，Xray 处理链式代理、VMess、VLESS、Trojan 和 Shadowsocks，sing-box 处理 Hysteria2、TUIC、AnyTLS 等单节点。选择 `mihomo` 时独立使用 Mihomo，链式代理通过 `dialer-proxy` 顺序连接。

实例启动、测速、连通性检查、IP 健康检测、预热和代理下载都沿用当前连接栈。连接失败时请检查对应的协议和运行文件，两套连接栈不会自动切换。

</details>

## 备份、换机与同步

**想换一台电脑继续用**　关闭所有实例，在「备份与同步 → 加密备份与恢复」中创建全量 `.lxbak` 备份。将备份文件与恢复密钥分开保管，在新电脑上选择恢复，核对内容后确认合并。登录状态能否沿用取决于网站和 Windows 账户。

**只想同步实例清单**　「多端同步」通过云端或局域网同步实例名称、标签和关键词。浏览器目录、登录状态和代理凭据留在本机。具体范围和恢复步骤见[备份与同步指南](docs/desktop-secure-sync.md)。

## 本地开发

项目使用 Go、Wails 和 React。按[开发环境说明](bat/README.md)准备工具链后，在仓库根目录运行 `bat\dev.bat`。构建 Windows x64 完整发行版可执行以下命令。

```powershell
./bat/publish.ps1 -Target WINDOWS -WindowsFormat BOTH
```

本地主程序位于 `build/bin/lianxiang-browser.exe`，三个发行文件及同批校验清单位于 `publish/output/v<版本>/`。参阅 [Windows 发布流程](docs/release-windows.md) 和[发布检查清单](docs/build-and-release-checklist.md)。

## 许可与致谢

源代码采用 [PolyForm Noncommercial License 1.0.0](LICENSE)，限非商业用途。第三方内核和运行时遵循各自许可证。感谢 [Ant-Browser](https://github.com/black-ant/Ant-Browser)、[fingerprint-chromium](https://github.com/adryfish/fingerprint-chromium)、Wails、Xray、sing-box 和 Mihomo 社区。

[release]: https://github.com/wuyingzhishang/LianXiang-Browser/releases/tag/v1.9.15
[setup]: https://github.com/wuyingzhishang/LianXiang-Browser/releases/download/v1.9.15/LianXiangBrowser-Setup-1.9.15.exe
[portable]: https://github.com/wuyingzhishang/LianXiang-Browser/releases/download/v1.9.15/LianXiangBrowser-1.9.15-windows-amd64-portable.zip
[binary]: https://github.com/wuyingzhishang/LianXiang-Browser/releases/download/v1.9.15/LianXiangBrowser-1.9.15-windows-amd64.exe
[sums]: https://github.com/wuyingzhishang/LianXiang-Browser/releases/download/v1.9.15/SHA256SUMS.txt
