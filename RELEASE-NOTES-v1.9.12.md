# 链享浏览器 v1.9.12｜链式代理可直接从代理池选节点

2026 年 12 月 26 日 · Windows x64

在代理池的链式代理表单中，每一跳新增「从代理池选择（可选）」。选中已有节点后，地址、端口和凭据自动填入，效果类似 Clash 的 `dialer-proxy`，不用再手动抄写一遍节点信息。

- 支持 HTTP、HTTPS、SOCKS5 以及 Clash 的 VMess、VLESS、Trojan、Shadowsocks 节点。直连、虚拟分组、链式代理本身，以及只填了密码没有账号的普通代理不会出现在可选列表。
- 引用保存的是选择时的配置快照：之后修改或删除池中节点，已引用的跳不会自动更新，需要重新选择；手动改动该跳任一字段后即转为手动配置。来源信息以 `proxyRef` 字段随配置保存，旧版本读取时自动忽略，不影响连接。
- 代理池和虚拟分组表格支持拖动表头右侧边界调整列宽，并记住上次调整结果；修复了部分列宽设置未生效的问题。

## 下载与升级

升级前请先备份，关闭实例并完全退出程序。手动下载后，请在改名前按同一发布页的 `SHA256SUMS.txt` 核对 SHA-256。

- **安装版**　运行 `LianXiangBrowser-Setup-1.9.12.exe`，升级时选择原安装目录。
- **便携版**　完整解压 `LianXiangBrowser-1.9.12-windows-amd64-portable.zip`，运行 `lianxiang-browser.exe`。
- **已有便携目录**　将 `LianXiangBrowser-1.9.12-windows-amd64.exe` 改名为 `lianxiang-browser.exe`，仅替换主程序，保留配置和数据目录。

首次使用请在「内核管理」下载或导入 Chrome 内核。应用内更新会自动读取 `latest.json`，无需手动下载。
