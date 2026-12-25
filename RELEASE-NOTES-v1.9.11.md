# 链享浏览器 v1.9.11｜多跳链式代理与可调列宽

2026 年 12 月 25 日 · Windows x64

在代理池的「链式代理 → JSON 辅助」中，用 `hops` 按连接顺序列出两个或更多节点，最后一跳作为出口。Xray 和 Mihomo 各自按选定的连接栈运行。原有双跳配置可继续使用，无需重新导入。

- 编辑前两跳时保留后续节点、HTTPS 协议和 Clash 节点参数。调整第三跳及以后的节点请使用 JSON。
- 代理诊断隐藏 WebSocket 请求头中的 Cookie、API 密钥等敏感值。
- 实例列表的表格视图支持拖动表头右侧边界调整列宽。双击边界可恢复该列默认宽度。

## 下载与升级

升级前请先备份，关闭实例并完全退出程序。手动下载后，请在改名前按同一发布页的 `SHA256SUMS.txt` 核对 SHA-256。

- **安装版**　运行 `LianXiangBrowser-Setup-1.9.11.exe`，升级时选择原安装目录。
- **便携版**　完整解压 `LianXiangBrowser-1.9.11-windows-amd64-portable.zip`，运行 `lianxiang-browser.exe`。
- **已有便携目录**　将 `LianXiangBrowser-1.9.11-windows-amd64.exe` 改名为 `lianxiang-browser.exe`，仅替换主程序，保留配置和数据目录。

首次使用请在「内核管理」下载或导入 Chrome 内核。应用内更新会自动读取 `latest.json`，无需手动下载。
