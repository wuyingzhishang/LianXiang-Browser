package proxy

import (
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"lianxiang-browser/backend/internal/config"
)

// IPDiagnostic is recorded separately from the configured endpoint's original response.
type IPDiagnostic struct {
	IPPure     *IPPureResult `json:"ippure,omitempty"`
	Engine     string        `json:"engine"`
	Target     string        `json:"target"`
	LatencyMs  int64         `json:"latencyMs"`
	SpeedError string        `json:"speedError"`
	Sources    []string      `json:"sources"`
	Score      *int          `json:"score"`
	Fraud      *int          `json:"fraud"`
	ProxyVPN   *bool         `json:"proxyVpn"`
	Tor        *bool         `json:"tor"`
	Hosting    *bool         `json:"hosting"`
	Mobile     *bool         `json:"mobile"`
	Broadcast  *bool         `json:"broadcast"`
	ASN        string        `json:"asn"`
	Org        string        `json:"org"`
}

// IPPureResult is tied to the exact exit IP observed by the selected proxy.
// Missing fields, particularly IPv6 scores, must not be interpreted as zero risk.
type IPPureResult struct {
	Error          string `json:"error"`
	FraudScore     *int   `json:"fraudScore"`
	IsResidential  *bool  `json:"isResidential"`
	IsBroadcast    *bool  `json:"isBroadcast"`
	ASN            uint32 `json:"asn"`
	AsOrganization string `json:"asOrganization"`
	Country        string `json:"country"`
	CountryCode    string `json:"countryCode"`
	Region         string `json:"region"`
	City           string `json:"city"`
}

func parseIPPureResult(data map[string]any, err error, exit netip.Addr) *IPPureResult {
	if err != nil {
		var timeout interface{ Timeout() bool }
		switch {
		case data["_statusCode"] != nil:
			return &IPPureResult{Error: fmt.Sprintf("HTTP %v", data["_statusCode"])}
		case errors.As(err, &timeout) && timeout.Timeout():
			return &IPPureResult{Error: "请求超时"}
		default:
			return &IPPureResult{Error: "未获取到有效结果"}
		}
	}
	if !matchesExit(mapString(data, "ip"), exit) {
		return &IPPureResult{Error: "出口 IP 不一致，已忽略该结果"}
	}

	result := &IPPureResult{
		AsOrganization: mapString(data, "asOrganization"),
		Country:        mapString(data, "country"), CountryCode: mapString(data, "countryCode"),
		Region: mapString(data, "region"), City: mapString(data, "city"),
	}
	if asn, err := strconv.ParseUint(strings.TrimPrefix(mapString(data, "asn"), "AS"), 10, 32); err == nil {
		result.ASN = uint32(asn)
	}
	if value, ok := data["isResidential"].(bool); ok {
		result.IsResidential = &value
	}
	if value, ok := data["isBroadcast"].(bool); ok {
		result.IsBroadcast = &value
	}
	if score, err := strconv.Atoi(mapString(data, "fraudScore")); exit.Is4() && err == nil && score >= 0 && score <= 100 {
		result.FraudScore = &score
	}
	return result
}

// DiagnoseIP holds one bridge reference for all requests, including the reputation lookups.
func DiagnoseIP(id string, proxies []config.BrowserProxy, xray *XrayManager, sing *SingBoxManager,
	clash *ClashManager, mieru *MieruManager, connector string, health *IPHealthConfig, speed *SpeedTestConfig,
) (map[string]any, *IPDiagnostic, error) {
	src := resolveProxyConfig("", proxies, id)
	if src == "" || strings.EqualFold(src, "direct://") {
		return nil, nil, fmt.Errorf("请先选择有效的代理节点")
	}
	client, release, err := buildSpeedTestHTTPClient(src, id, proxies, xray, sing, clash, mieru, connector, speed)
	if err != nil {
		return nil, nil, err
	}
	defer release()
	if client.Transport == nil {
		return nil, nil, fmt.Errorf("代理未建立，已阻止直连检测")
	}
	engine := speedTestProbeEngine(src, proxies, id, connector)
	return diagnoseWithClient(client, engine, health, speed)
}

func diagnoseWithClient(client *http.Client, engine string, health *IPHealthConfig, speed *SpeedTestConfig) (map[string]any, *IPDiagnostic, error) {
	if health == nil {
		health = &IPHealthConfig{}
	}
	report := &IPDiagnostic{Engine: engine, Sources: []string{}}
	target := primarySpeedTestURL(speed)
	if u, err := url.Parse(target); err == nil {
		report.Target = u.Hostname()
	}
	// Delay and exit are independent. A blocked speed target must not discard a valid exit.
	done := make(chan struct{})
	go func() {
		defer close(done)
		ms, status, err := doSpeedTestRequest(client, target)
		report.LatencyMs = ms
		if err != nil {
			report.SpeedError = err.Error()
		} else if !speedTestStatusOK(status, speed) {
			report.SpeedError = fmt.Sprintf("HTTP %d", status)
		}
	}()
	defer func() { <-done }()
	probe := http.Client{Transport: client.Transport, Timeout: health.Timeout}
	if probe.Timeout <= 0 {
		probe.Timeout = 10 * time.Second
	}
	targetURL := strings.TrimSpace(health.URL)
	if targetURL == "" {
		targetURL = DefaultIPHealthURL
	}
	source, parser := resolveIPHealthSource(health, targetURL), resolveIPHealthParser(health.Parser)
	query := func() (map[string]any, netip.Addr, error) {
		meta := map[string]any{"_source": source, "_targetUrl": targetURL, "_parser": parser}
		data, err := requestIPHealth(&probe, targetURL, source, parser, meta)
		if err != nil {
			return data, netip.Addr{}, err
		}
		ip, ok := publicExitIP(data)
		if !ok {
			return data, netip.Addr{}, fmt.Errorf("检测源 %s 未返回有效的公网出口 IP", source)
		}
		data["ip"] = ip.String()
		return data, ip, nil
	}
	data, ip, err := query()
	if targetURL == DefaultIPHealthURL {
		// Capture the original response before location enrichment or fallback.
		report.IPPure = parseIPPureResult(data, err, ip)
	}
	// Keep custom targets authoritative. Only the built-in service has a fallback.
	if err != nil && strings.TrimSpace(health.URL) == "" {
		targetURL, source, parser = "https://www.cloudflare.com/cdn-cgi/trace", "cloudflare", "cloudflare_trace"
		data, ip, err = query()
	}
	if err != nil {
		return data, report, err
	}
	var extraIPPure chan *IPPureResult
	if report.IPPure == nil {
		// Custom exit services remain authoritative. IPPure sees the same transport
		// and has its own timeout, independent of the three-source grace period.
		ippure := http.Client{
			Transport: probe.Transport, Timeout: probe.Timeout,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
		if ippure.Timeout > 6*time.Second {
			ippure.Timeout = 6 * time.Second
		}
		extraIPPure = make(chan *IPPureResult, 1)
		go func() {
			reply, err := requestIPHealth(&ippure, DefaultIPHealthURL, "ippure", "json", map[string]any{})
			extraIPPure <- parseIPPureResult(reply, err, ip)
		}()
	}
	signals := lookupIPSignals(&probe, ip)
	if extraIPPure != nil {
		report.IPPure = <-extraIPPure
	}
	combineIPSignals(signals, report, data)
	return data, report, nil
}
