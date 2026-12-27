package backend

import (
	"net/netip"
	"strings"
	"time"
	_ "time/tzdata" // Windows users may not have a system IANA database.

	"lianxiang-browser/backend/internal/proxy"
)

// Use the actual launch endpoint, never a cached group member or a new bridge.
func (a *App) resolveLaunchLocation(endpoint, nodeID string) (ProxyLocationResolveResult, string) {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" || strings.EqualFold(endpoint, "direct://") {
		return ProxyLocationResolveResult{}, ""
	}
	data, err := proxy.FetchLaunchIPHealth(endpoint, *a.proxyIPHealthConfig())
	if err != nil {
		return ProxyLocationResolveResult{}, "代理地区检测失败，已沿用手动语言和时区"
	}
	health := buildProxyIPHealthResult(nodeID, data, nil)
	if ip, err := netip.ParseAddr(strings.TrimSpace(health.IP)); err != nil || ip.IsUnspecified() {
		return ProxyLocationResolveResult{}, "未检测到有效出口 IP，已沿用手动语言和时区"
	}
	if nodeID != "" && a.browserMgr != nil {
		a.persistProxyIPHealthResult(health)
	}
	location := buildProxyLocationResolveResult(nodeID, health, health.Source, health.UpdatedAt)
	if !location.Ok {
		return ProxyLocationResolveResult{}, "出口地区无法匹配，已沿用手动语言和时区"
	}
	return location, ""
}

// Prefer a verified IANA name from the response over a country-wide default.
func reportedTimezone(data map[string]interface{}) string {
	for _, key := range []string{"timezone", "timeZone", "time_zone", "tz"} {
		name, _ := data[key].(string)
		name = strings.TrimSpace(name)
		if name == "" || len(name) > 96 || (name != "UTC" && !strings.Contains(name, "/")) {
			continue
		}
		if _, err := time.LoadLocation(name); err == nil {
			return name
		}
	}
	return ""
}

func withoutLocaleArgs(args []string) []string {
	var kept []string
	for _, arg := range args {
		switch browserFingerprintArgKey(arg) {
		case browserLangArg, browserAcceptLangArg, "--timezone":
			continue
		}
		kept = append(kept, arg)
	}
	return kept
}

func applyLaunchLocation(args []string, location ProxyLocationResolveResult) []string {
	return append(withoutLocaleArgs(args), browserLangArg+"="+location.Lang,
		browserAcceptLangArg+"="+buildAcceptLanguage(location.Lang), "--timezone="+location.Timezone)
}
