# 链享浏览器与叠号的桌面架构对比

2026 年 12 月 15 日对照链享 1.9.6 工作区和[叠号 v0.8.0 的源码快照](https://github.com/ldjx7/multi-agent-account-manager/tree/86049d670bdad731fc23c75c91815340e1fcc2c0)。以下是源码层面的比较，未测量实际网络质量或站点识别结果。

## 隔离与代理池

| 维度 | 链享浏览器 | 叠号 |
| --- | --- | --- |
| 管理对象 | 每个浏览器实例绑定独立数据目录、浏览器内核、指纹配置和代理。 | 账号绑定 WebView 存储容器及代理路由。Windows 按账号指定 WebView2 数据目录，macOS 使用独立网站数据存储。 |
| 浏览器指纹 | 支持按实例选择兼容内核、设置参数、对比预期与运行时结果。生效范围取决于所选内核。 | 在核对的 WebView 创建路径里，主要隔离网站数据。未发现与链享相同的逐实例 Chromium 内核选择和指纹自测流程。代理引擎里的 TLS 指纹字段不能用来证明浏览器指纹隔离。 |
| 代理组织 | 按实例绑定节点，支持订阅刷新、预热、测速、连通性检查和 IP 健康检查。 | 按账号选择代理池或池内节点，提供订阅过滤、固定节点、动态分配、故障切换和全局前置线路。 |
| 连接实现 | `xray` 为 Xray 和 sing-box 组合栈，`mihomo` 为独立栈。所有相关操作遵循当前选择。 | 订阅节点主要使用 sing-box 转发，也支持直接配置 HTTP、HTTPS 和 SOCKS5 代理。 |

**结论**　链享继续按实例管理浏览器环境。两套连接栈保持独立，未改变现有节点分配、浏览器启动或指纹逻辑。详见[代理连接栈](proxy-connector-stacks.md)。

本地核对入口包括 [实例启动](../backend/app_instance_start_prepare.go)、[指纹自测](../backend/app_browser_fingerprint_check.go)、[代理绑定](../backend/app_proxy_binding.go) 和 [代理下载](../backend/app_proxy_core_download_client.go)。叠号对应的入口包括 [WebView 生命周期](https://github.com/ldjx7/multi-agent-account-manager/blob/86049d670bdad731fc23c75c91815340e1fcc2c0/src-tauri/src/session_manager/webview_lifecycle.rs)、[账号代理](https://github.com/ldjx7/multi-agent-account-manager/blob/86049d670bdad731fc23c75c91815340e1fcc2c0/src-tauri/src/session_manager/accounts_proxy.rs) 和 [项目说明](https://github.com/ldjx7/multi-agent-account-manager/blob/86049d670bdad731fc23c75c91815340e1fcc2c0/README.md)。

## 界面与更新

叠号 v0.8.0 的最新提交主要调整移动端液态玻璃界面。链享沿用桌面导航和原有默认主题，主题预览直接读取各主题的 CSS 变量。可选的「紫藤」以淡紫背景和侧栏高亮区分当前页面。Windows 用户可在「系统设置 → 外观与窗口」修改关闭行为，备份导入期间始终询问。

参考[叠号的更新实现](https://github.com/ldjx7/multi-agent-account-manager/blob/86049d670bdad731fc23c75c91815340e1fcc2c0/src-tauri/src/updater.rs)，链享的 [Windows 发布脚本](../.github/scripts/windows-release.py) 在验证安装包之后生成 `latest.json`，并将清单与其余发布资产一同校验后发布。清单沿用 GitHub 的 `tag_name` 和 `assets` 字段。旧版本没有清单，或清单无法提供有效新安装包时，客户端回退到 GitHub Releases API。

Windows x64 安装版由用户确认后才会下载。后端重新检查版本、仓库地址、安装包大小和 SHA-256，通过后关闭应用及受管理的浏览器并启动安装程序。Windows 仍可能要求管理员授权。便携版可从发布页手动更新。校验值来自同一发布渠道，不能替代独立的代码签名。
