package proxy

import (
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strings"
)

const chainSocks5Prefix = "chain+socks5://"

type chainSocks5Hop struct {
	Protocol string                 `json:"protocol"`
	Server   string                 `json:"server"`
	Port     int                    `json:"port"`
	Username string                 `json:"username,omitempty"`
	Password string                 `json:"password,omitempty"`
	Node     map[string]interface{} `json:"node,omitempty"`
	TLS      bool                   `json:"tls,omitempty"`
}

type chainSocks5Config struct {
	LocalPort int              `json:"localPort,omitempty"`
	Hops      []chainSocks5Hop `json:"hops,omitempty"`
	First     chainSocks5Hop   `json:"first"`
	Second    chainSocks5Hop   `json:"second"`
}

func IsChainSocks5Proxy(src string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(src)), chainSocks5Prefix)
}

func ParseChainSocks5Config(src string) (*chainSocks5Config, error) {
	raw := strings.TrimSpace(src)
	if !IsChainSocks5Proxy(raw) {
		return nil, fmt.Errorf("不是链式代理配置")
	}
	encoded := raw[len(chainSocks5Prefix):]
	if strings.TrimSpace(encoded) == "" {
		return nil, fmt.Errorf("链式代理配置为空")
	}

	decoded, err := url.QueryUnescape(encoded)
	if err != nil {
		return nil, fmt.Errorf("链式代理配置解码失败: %w", err)
	}

	var payload struct {
		LocalPort int              `json:"localPort"`
		Hops      []chainSocks5Hop `json:"hops"`
		First     *chainSocks5Hop  `json:"first"`
		Second    *chainSocks5Hop  `json:"second"`
	}
	if err := json.Unmarshal([]byte(decoded), &payload); err != nil {
		return nil, fmt.Errorf("链式代理配置 JSON 解析失败: %w", err)
	}
	cfg := chainSocks5Config{LocalPort: payload.LocalPort, Hops: payload.Hops}
	if payload.First != nil || payload.Second != nil {
		if cfg.Hops != nil {
			return nil, fmt.Errorf("链式代理不能同时指定 hops 和 first/second")
		}
		if payload.First == nil || payload.Second == nil {
			return nil, fmt.Errorf("链式代理缺少第一跳或第二跳")
		}
		cfg.Hops = []chainSocks5Hop{*payload.First, *payload.Second}
	}
	if len(cfg.Hops) < 2 {
		return nil, fmt.Errorf("链式代理至少需要两跳")
	}
	if cfg.LocalPort < 0 || cfg.LocalPort > 65535 {
		return nil, fmt.Errorf("本地监听端口必须在 1-65535 之间")
	}
	for i := range cfg.Hops {
		hop := &cfg.Hops[i]
		if hop.Node != nil {
			hop.Protocol = getMapString(hop.Node, "type")
			hop.Server = getMapString(hop.Node, "server")
			hop.Port = getMapInt(hop.Node, "port")
		}
		hop.Protocol = normalizeChainHopProtocol(hop.Protocol)
		hop.Server = strings.TrimSpace(hop.Server)
		hop.Username = strings.TrimSpace(hop.Username)
		if hop.TLS && hop.Protocol == "http" {
			hop.Protocol = "https"
		}
		if err := validateChainSocks5Hop(fmt.Sprintf("第 %d 跳", i+1), *hop); err != nil {
			return nil, err
		}
		if hop.Port == cfg.LocalPort && (strings.EqualFold(hop.Server, "localhost") || net.ParseIP(hop.Server).IsLoopback()) {
			return nil, fmt.Errorf("第 %d 跳不能指向链式代理自身的监听端口", i+1)
		}
	}
	cfg.First, cfg.Second = cfg.Hops[0], cfg.Hops[1]
	return &cfg, nil
}

func normalizeChainHopProtocol(protocol string) string {
	normalized := strings.ToLower(strings.TrimSpace(protocol))
	if normalized == "" {
		return "socks5"
	}
	return normalized
}

func validateChainSocks5Hop(label string, hop chainSocks5Hop) error {
	if strings.TrimSpace(hop.Server) == "" {
		return fmt.Errorf("%s代理地址不能为空", label)
	}
	if hop.Port < 1 || hop.Port > 65535 {
		return fmt.Errorf("%s代理端口必须在 1-65535 之间", label)
	}
	protocol := strings.ToLower(strings.TrimSpace(hop.Protocol))
	if strings.ContainsAny(hop.Server, "/@?# ") || (strings.Contains(hop.Server, ":") && net.ParseIP(hop.Server) == nil) {
		return fmt.Errorf("%s代理地址只能填写主机名或 IP", label)
	}
	if hop.Node != nil {
		if getMapString(hop.Node, "dialer-proxy") != "" {
			return fmt.Errorf("%s不能再引用其他前置代理", label)
		}
		switch protocol {
		case "vmess", "vless":
			if getMapString(hop.Node, "uuid") == "" {
				return fmt.Errorf("%s缺少 UUID", label)
			}
		case "ss", "trojan":
			if getMapString(hop.Node, "password") == "" {
				return fmt.Errorf("%s缺少密码", label)
			}
			if protocol == "ss" && (getMapString(hop.Node, "cipher") == "" || getMapString(hop.Node, "plugin") != "") {
				return fmt.Errorf("%s需要指定加密方式且不带插件的 SS 节点", label)
			}
		default:
			return fmt.Errorf("%s不支持该 Clash 节点类型", label)
		}
		return nil
	}
	if protocol != "socks5" && protocol != "http" && protocol != "https" {
		return fmt.Errorf("%s协议仅支持 http、https 或 socks5", label)
	}
	if hop.TLS && protocol == "socks5" {
		return fmt.Errorf("%s暂不支持 SOCKS5 over TLS", label)
	}
	if hop.Password != "" && strings.TrimSpace(hop.Username) == "" {
		return fmt.Errorf("%s填写密码时请同时填写账号", label)
	}
	return nil
}

// ParseProxyNode 解析代理节点
func ParseProxyNode(node string) (string, map[string]interface{}, error) {
	src := strings.TrimSpace(node)
	if src == "" {
		return "", nil, fmt.Errorf("代理节点为空")
	}
	l := strings.ToLower(src)
	if strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://") || strings.HasPrefix(l, "socks5://") {
		return src, nil, nil
	}
	if strings.HasPrefix(l, "clash://") || strings.Contains(l, "type:") || strings.Contains(l, "proxies:") {
		outbound, standard, err := parseClashNode(src)
		if err != nil {
			return "", nil, err
		}
		if standard != "" {
			return standard, nil, nil
		}
		if outbound != nil {
			return "", outbound, nil
		}
	}
	outbound, err := buildXrayOutbound(src)
	if err != nil {
		return "", nil, err
	}
	return "", outbound, nil
}

func buildXrayOutbound(node string) (map[string]interface{}, error) {
	l := strings.ToLower(node)
	if strings.HasPrefix(l, "vmess://") {
		return buildOutboundVmess(node)
	}
	if strings.HasPrefix(l, "vless://") {
		return buildOutboundVless(node)
	}
	if strings.HasPrefix(l, "trojan://") {
		return buildOutboundTrojan(node)
	}
	if strings.HasPrefix(l, "ss://") {
		return buildOutboundSS(node)
	}
	if strings.HasPrefix(l, "ssr://") {
		return nil, fmt.Errorf("不支持 ShadowsocksR 协议，Xray 不支持 SSR，请使用 SS/vmess/vless/trojan")
	}
	if strings.HasPrefix(l, "hysteria2://") || strings.HasPrefix(l, "hysteria://") {
		return buildOutboundHysteria2(node)
	}
	return nil, fmt.Errorf("不支持的节点协议")
}
