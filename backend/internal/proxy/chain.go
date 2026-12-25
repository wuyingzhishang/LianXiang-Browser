package proxy

import (
	"fmt"
	"strings"
)

// Both kernels dial the exit through its predecessor, recursively. Only the exit
// is selectable, so a failed intermediate hop cannot become a shorter route.
func hopTag(index int) string {
	switch index {
	case 0:
		return "first-hop"
	case 1:
		return "second-hop"
	default:
		return fmt.Sprintf("hop-%d", index+1)
	}
}

func (cfg *chainSocks5Config) xrayChain() ([]interface{}, []interface{}, error) {
	outbounds := make([]interface{}, 0, len(cfg.Hops))
	previous := ""
	for index, hop := range cfg.Hops {
		tag := hopTag(index)
		var outbound map[string]interface{}
		var err error
		switch hop.Protocol {
		case "vless":
			outbound, _, err = buildOutboundFromClashVless(hop.Node)
		case "vmess":
			outbound, _, err = buildOutboundFromClashVmess(hop.Node)
		case "trojan":
			outbound, _, err = buildOutboundFromClashTrojan(hop.Node)
		case "ss":
			outbound, _, err = buildOutboundFromClashSS(hop.Node)
		default:
			outbound = chainSocks5Outbound(hop, tag, "")
		}
		if err != nil {
			return nil, nil, fmt.Errorf("第 %d 跳: %w", index+1, err)
		}
		outbound["tag"] = tag
		if previous != "" {
			outbound["proxySettings"] = map[string]interface{}{"tag": previous, "transportLayer": true}
		}
		outbounds = append(outbounds, outbound)
		previous = tag
	}
	return outbounds, []interface{}{map[string]interface{}{
		"type":        "field",
		"inboundTag":  []string{"socks-in"},
		"outboundTag": previous,
	}}, nil
}

func buildMihomoProxies(src string) ([]map[string]interface{}, int, error) {
	if !IsChainSocks5Proxy(src) {
		node, err := buildMihomoNode(src)
		if err != nil {
			return nil, 0, err
		}
		if strings.TrimSpace(getMapString(node, "name")) == "" {
			node["name"] = "node"
		}
		return []map[string]interface{}{node}, 0, nil
	}
	cfg, err := ParseChainSocks5Config(src)
	if err != nil {
		return nil, 0, err
	}
	nodes := make([]map[string]interface{}, 0, len(cfg.Hops))
	for i, hop := range cfg.Hops {
		node := map[string]interface{}{
			"name":   hopTag(i),
			"type":   hop.Protocol,
			"server": hop.Server,
			"port":   hop.Port,
		}
		if hop.Node != nil {
			node = cloneStringInterfaceMap(hop.Node)
			node["name"] = hopTag(i)
			node["type"] = hop.Protocol
			delete(node, "dialer-proxy")
		}
		if hop.Protocol == "https" {
			node["type"] = "http"
			node["tls"] = true
		}
		if hop.Node == nil && hop.Username != "" {
			node["username"] = hop.Username
			node["password"] = hop.Password
		}
		if i > 0 {
			node["dialer-proxy"] = hopTag(i - 1)
		}
		nodes = append(nodes, node)
	}
	return nodes, cfg.LocalPort, nil
}
