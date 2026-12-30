package proxy

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"lianxiang-browser/backend/internal/config"
)

type ipTestTransport func(*http.Request) (int, string)

func (f ipTestTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	status, body := f(r)
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

func TestIPDiagnosticFourSources(t *testing.T) {
	client := &http.Client{Transport: ipTestTransport(func(r *http.Request) (int, string) {
		switch r.URL.Hostname() {
		case "speed.example":
			return 204, ""
		case "my.ippure.com":
			return 200, `{"ip":"172.233.144.180","countryCode":"US","fraudScore":0}`
		}
		if !strings.HasSuffix(r.URL.Path, "/172.233.144.180") {
			t.Errorf("wrong target %s", r.URL)
		}
		switch r.URL.Hostname() {
		case "api.ipquery.io":
			return 200, `{"ip":"172.233.144.180","isp":{"asn":"AS63949","org":"Akamai"},"risk":{"risk_score":0,"is_vpn":false,"is_proxy":false,"is_tor":false},"location":{"country_code":"US","city":"Los Angeles"}}`
		case "ip-api.com":
			return 200, `{"query":"172.233.144.180","status":"success","hosting":true,"countryCode":"US"}`
		case "ipwho.is":
			return 200, `{"ip":"172.233.144.180","success":true,"country_code":"GB","city":"London"}`
		}
		t.Errorf("unexpected request %s", r.URL)
		return 404, ""
	})}
	data, d, err := diagnoseWithClient(client, "xray", &IPHealthConfig{}, &SpeedTestConfig{URLs: []string{"https://speed.example/check"}})
	if err != nil || d.SpeedError != "" || d.Engine != "xray" || d.Target != "speed.example" || strings.Join(d.Sources, ",") != "IPPure,IPQuery,IP-API,ipwho.is" || d.ASN != "AS63949" ||
		d.Score == nil || *d.Score != 64 || d.Fraud == nil || *d.Fraud != 0 || data["fraudScore"] != float64(0) || data["city"] != "Los Angeles" || d.Broadcast == nil || !*d.Broadcast {
		t.Fatalf("report=%+v data=%v err=%v", d, data, err)
	}
}

func TestIPDiagnosticTwoRiskScores(t *testing.T) {
	for _, tc := range []struct{ query, pure, want int }{
		{10, 65, 35}, {65, 10, 35}, {65, 65, 35}, {0, 0, 100},
	} {
		r := &IPDiagnostic{Fraud: &tc.query, IPPure: &IPPureResult{FraudScore: &tc.pure}}
		if got := purityScore(r); got == nil || *got != tc.want || *r.Fraud != tc.query || *r.IPPure.FraudScore != tc.pure {
			t.Fatalf("risk scores %+v were not kept separate", tc)
		}
	}
}

func TestIPDiagnosticFallbackAndPartialResults(t *testing.T) {
	client := &http.Client{Transport: ipTestTransport(func(r *http.Request) (int, string) {
		switch r.URL.Hostname() {
		case "my.ippure.com":
			return 429, ""
		case "www.cloudflare.com":
			return 200, "ip=2606:4700:4700::1111\nloc=US\n"
		case "api.ipquery.io":
			return 200, `{"ip":"1.1.1.1","risk":{"risk_score":0}}`
		case "ipwho.is":
			return 200, `{"success":true,"ip":"2606:4700:4700:0:0:0:0:1111","connection":{"asn":13335}}`
		case "ip-api.com":
			return 200, `{"status":"fail"}`
		default:
			return 503, ""
		}
	})}
	data, d, err := diagnoseWithClient(client, "sing-box", &IPHealthConfig{}, nil)
	if err != nil || d.SpeedError != "HTTP 503" || data["_source"] != "cloudflare" || d.Score != nil || d.Tor != nil || d.Fraud != nil || d.ASN != "AS13335" || len(d.Sources) != 1 {
		t.Fatalf("unexpected partial diagnosis %+v %v %v", d, data, err)
	}
}

func TestIPDiagnosticRejectsPrivateExitAndHonorsCustomTarget(t *testing.T) {
	for _, ip := range []string{"", "127.0.0.1", "10.0.0.7", "100.64.1.1", "::1", "::ffff:192.168.1.2", "fe80::1", "8.8.8.8/evil"} {
		client := &http.Client{Transport: ipTestTransport(func(r *http.Request) (int, string) {
			if r.Method == "HEAD" {
				return 204, ""
			}
			if r.URL.Hostname() != "configured.example" {
				t.Errorf("unexpected request %s", r.URL)
			}
			return 200, `{"ip":"` + ip + `"}`
		})}
		_, d, err := diagnoseWithClient(client, "native", &IPHealthConfig{URL: "https://configured.example/ip"}, nil)
		if err == nil || d.SpeedError != "" || len(d.Sources) != 0 {
			t.Fatalf("accepted %q", ip)
		}
	}
}

func TestIPDiagnosticAllRequestsUseSelectedProxy(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		switch r.Host {
		case "speed.invalid":
			w.WriteHeader(204)
		case "exit.invalid":
			io.WriteString(w, `{"ip":"1.1.1.1"}`)
		case "ip-api.com":
			io.WriteString(w, `{"status":"success","query":"1.1.1.1","hosting":false}`)
		case "api.ipquery.io:443", "ipwho.is:443", "my.ippure.com:443":
			w.WriteHeader(502)
		default:
			t.Errorf("unexpected proxy target %q", r.Host)
			w.WriteHeader(400)
		}
	}))
	defer server.Close()
	_, d, err := DiagnoseIP("id", []config.BrowserProxy{{ProxyId: "id", ProxyConfig: server.URL}}, nil, nil, nil, nil, "xray",
		&IPHealthConfig{URL: "http://exit.invalid", Timeout: time.Second}, &SpeedTestConfig{URLs: []string{"http://speed.invalid"}, Timeout: time.Second})
	if err != nil || d.SpeedError != "" || requests.Load() != 7 || len(d.Sources) != 1 || d.Score != nil || d.IPPure == nil || d.IPPure.Error == "" {
		t.Fatalf("requests=%d result=%+v err=%v", requests.Load(), d, err)
	}
}

func TestIPDiagnosticStackIsolation(t *testing.T) {
	for _, tc := range []struct{ src, connector, want string }{
		{"direct://", "xray", "代理节点"},
		{"trojan://password@example.org:443", "xray", "xray 管理器"},
		{"hysteria2://password@example.org:443", "xray", "sing-box 管理器"},
		{"tuic://password@example.org:443", "xray", "sing-box 管理器"},
		{"anytls://password@example.org:443", "xray", "sing-box 管理器"},
		{"trojan://password@example.org:443", "mihomo", "Mihomo 管理器"},
		{"hysteria2://password@example.org:443", "mihomo", "Mihomo 管理器"},
	} {
		_, _, err := DiagnoseIP("id", []config.BrowserProxy{{ProxyId: "id", ProxyConfig: tc.src}}, nil, nil, nil, nil, tc.connector, &IPHealthConfig{}, nil)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s/%s: %v", tc.src, tc.connector, err)
		}
	}
}

func TestIPDiagnosticTimeout(t *testing.T) {
	client := &http.Client{Transport: ipTestTransport(func(r *http.Request) (int, string) {
		if r.Method == "HEAD" {
			return 204, ""
		}
		if r.URL.Host == "my.ippure.com" {
			return 200, `{"ip":"1.1.1.1"}`
		}
		<-r.Context().Done()
		return 504, ""
	})}
	_, d, err := diagnoseWithClient(client, "native", &IPHealthConfig{Timeout: 50 * time.Millisecond}, nil)
	if err != nil || d.Score != nil || len(d.Sources) != 0 {
		t.Fatalf("%+v %v", d, err)
	}
}
