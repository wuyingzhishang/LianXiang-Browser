# 代理连接栈

`browser.default_connector_type` 决定当前连接栈。实例启动、测速、真实连通性检查、IP 健康、预热和代理下载都应使用当前栈。

| 配置值 | 协议与内核 |
| --- | --- |
| `xray` | Xray 与 sing-box 组合使用。VMess、VLESS、Trojan、Shadowsocks 和链式代理由 Xray 处理。Hysteria2、TUIC 和 AnyTLS 由 sing-box 处理。链式代理按 `hops` 顺序由前一跳承载后一跳。 |
| `mihomo` | 由独立 Mihomo 栈处理。节点选择和运行时均应遵守该栈的协议支持情况。链式代理使用每一跳的 `dialer-proxy`，出口组只选择最后一跳。 |

修改连接入口时，将当前连接类型传给已有的统一连接逻辑。遇到协议不兼容或所需内核缺失时，应向调用方返回原因。禁止跨栈自动回退；在组合栈中，应先按协议识别负责处理的内核。
