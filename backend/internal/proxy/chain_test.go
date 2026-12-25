package proxy

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter"
	"gopkg.in/yaml.v3"
	"lianxiang-browser/backend/internal/config"
)

func TestChainRouteAndDiagnostic(t *testing.T) {
	src := chainSocks5Prefix + url.QueryEscape(`{"localPort":19090,"hops":[
 {"server":"one.test","port":1080},
 {"protocol":"https","server":"two.test","port":443,"username":"test-login","password":"test+secret"},
 {"protocol":"http","server":"three.test","port":8080}]}`)
	nodes, port, err := buildMihomoProxies(src)
	if err != nil || len(nodes) != 3 || port != 19090 {
		t.Fatalf("nodes=%v port=%d err=%v", nodes, port, err)
	}
	if nodes[0]["dialer-proxy"] != nil || nodes[1]["dialer-proxy"] != nodes[0]["name"] || nodes[2]["dialer-proxy"] != nodes[1]["name"] ||
		nodes[1]["type"] != "http" || nodes[1]["tls"] != true || nodes[1]["password"] != "test+secret" {
		t.Fatalf("wrong hops: %v", nodes)
	}
	for _, node := range nodes {
		if _, err := adapter.ParseProxy(node); err != nil {
			t.Fatal(err)
		}
	}
	cfg := config.DefaultConfig()
	cfg.Browser.UserDataRoot = t.TempDir()
	m := &ClashManager{Config: cfg}
	file, err := m.buildMihomoNodeConfig("test", nodes, port, 19091)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var runtime struct {
		Groups []struct{ Proxies []string } `yaml:"proxy-groups"`
		Rules  []string
	}
	if err := yaml.Unmarshal(data, &runtime); err != nil {
		t.Fatal(err)
	}
	if len(runtime.Groups) != 1 || len(runtime.Groups[0].Proxies) != 1 || runtime.Groups[0].Proxies[0] != nodes[2]["name"] || strings.Join(runtime.Rules, "") != "MATCH,proxy-out" {
		t.Fatalf("unexpected routes: %v", runtime)
	}
	for _, engine := range []string{"xray", "mihomo"} {
		diag := BuildProxyDiagnostic(src, nil, "", BuildDiagnosticOptions{ConnectorType: engine})
		if !diag.Ok || diag.Engine != engine || len(diag.Outbounds) != 3 {
			t.Fatalf("diagnostic: %+v", diag)
		}
		encoded, _ := json.Marshal(diag)
		if strings.Contains(string(encoded), "test-login") || strings.Contains(string(encoded), "secret") || diag.RawConfigMasked != chainSocks5Prefix+"***" {
			t.Fatal("unmasked credentials")
		}
		if engine == "xray" {
			last := diag.Outbounds[2].(map[string]interface{})
			if last["proxySettings"].(map[string]interface{})["tag"] != "second-hop" || diag.Routes[0].(map[string]interface{})["outboundTag"] != last["tag"] {
				t.Fatal("unexpected Xray route")
			}
		}
	}
	legacy, _, err := buildMihomoProxies(buildTestChainHTTPConfig(t))
	if err != nil || len(legacy) != 2 || legacy[1]["dialer-proxy"] != legacy[0]["name"] {
		t.Fatalf("legacy chain: %v %v", legacy, err)
	}
}

func TestChainRejectsInvalidHops(t *testing.T) {
	for _, raw := range []string{
		`{"hops":[{"server":"a","port":80}]}`,
		`{"hops":[{"server":"a","port":80},{"server":"b","port":0},{"server":"c","port":80}]}`,
		`{"first":{"server":"a","port":80},"second":{"server":"b","port":80},"hops":[]}`,
		`{"localPort":8080,"hops":[{"server":"::1","port":8080},{"server":"b","port":80}]}`,
		`{"hops":[{"server":"a","port":80},{"server":"b","port":80,"password":"p"}]}`,
	} {
		if _, err := ParseChainSocks5Config(chainSocks5Prefix + url.QueryEscape(raw)); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
}

func TestChainSupportsClashProtocolHop(t *testing.T) {
	src := chainSocks5Prefix + url.QueryEscape(`{"hops":[
{"node":{"name":"entry","type":"vmess","server":"entry.test","port":443,"uuid":"00000000-0000-0000-0000-000000000000","cipher":"auto"}},
{"protocol":"socks5","server":"127.0.0.1","port":1080}]}`)
	cfg, err := ParseChainSocks5Config(src)
	if err != nil {
		t.Fatal(err)
	}
	outbounds, routes, err := cfg.xrayChain()
	if err != nil || len(outbounds) != 2 || len(routes) != 1 {
		t.Fatalf("unexpected chain config: outbounds=%v routes=%v err=%v", outbounds, routes, err)
	}
	if outbounds[0].(map[string]interface{})["protocol"] != "vmess" {
		t.Fatalf("first hop protocol = %v", outbounds[0].(map[string]interface{})["protocol"])
	}
	nodes, _, err := buildMihomoProxies(src)
	if err != nil || nodes[0]["type"] != "vmess" || nodes[1]["dialer-proxy"] != "first-hop" {
		t.Fatalf("mihomo nodes = %v, err=%v", nodes, err)
	}
}

func TestChainMasksWSHeaders(t *testing.T) {
	src := chainSocks5Prefix + url.QueryEscape(`{"hops":[
{"node":{"type":"vless","server":"entry.test","port":443,"uuid":"00000000-0000-0000-0000-000000000000",
"network":"ws","ws-opts":{"headers":{"Cookie":"cookie-placeholder","X-API-Key":"key-placeholder"}}}},
{"protocol":"https","server":"exit.test","port":443}]}`)
	for _, engine := range []string{"xray", "mihomo"} {
		diag := BuildProxyDiagnostic(src, nil, "", BuildDiagnosticOptions{ConnectorType: engine})
		if !diag.Ok {
			t.Fatalf("%s: %v", engine, diag.Errors)
		}
		data, err := json.Marshal(diag)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "-placeholder") {
			t.Errorf("%s exposes credential headers in chain diagnostics", engine)
		}
	}
}

// A local CONNECT server only accepts the next expected address in the chain.
func chainTestProxy(t *testing.T, next string, visits chan<- string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "CONNECT" || r.Host != next {
			http.Error(w, "unexpected target", 400)
			return
		}
		dst, err := net.DialTimeout("tcp", next, time.Second)
		if err != nil {
			http.Error(w, "dial error", 502)
			return
		}
		defer dst.Close()
		src, buf, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer src.Close()
		visits <- r.Host
		fmt.Fprint(src, "HTTP/1.1 200 Connection Established\r\n\r\n")
		go io.Copy(dst, buf.Reader)
		io.Copy(src, dst)
	}))
	t.Cleanup(server.Close)
	return server
}

func TestChainLocalBridge(t *testing.T) {
	for _, engine := range []string{"xray", "mihomo"} {
		t.Run(engine, func(t *testing.T) {
			binary := os.Getenv("CHAIN_TEST_" + strings.ToUpper(engine))
			if binary == "" {
				t.Skip("set CHAIN_TEST_" + strings.ToUpper(engine) + " to the core executable")
			}
			target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }))
			defer target.Close()
			visits := make(chan string, 16)
			next := target.Listener.Addr().String()
			hops := make([]chainSocks5Hop, 3)
			expected := make([]string, 3)
			for i := 2; i >= 0; i-- {
				expected[i] = next
				s := chainTestProxy(t, next, visits)
				next = s.Listener.Addr().String()
				hops[i] = chainSocks5Hop{Server: "127.0.0.1", Port: s.Listener.Addr().(*net.TCPAddr).Port, Protocol: "http"}
			}
			port, err := nextAvailablePort()
			if err != nil {
				t.Fatal(err)
			}
			payload, _ := json.Marshal(map[string]interface{}{"hops": hops, "localPort": port})
			src := chainSocks5Prefix + url.QueryEscape(string(payload))
			cfg := config.DefaultConfig()
			cfg.Browser.UserDataRoot = t.TempDir()
			cfg.Browser.XrayBinaryPath = binary
			cfg.Browser.ClashBinaryPath = binary
			var endpoint, key string
			if engine == "mihomo" {
				m := &ClashManager{Config: cfg}
				endpoint, key, err = m.AcquireNodeBridge(src, nil, "")
				defer m.ReleaseNodeBridge(key)
			} else {
				m := NewXrayManager(cfg, t.TempDir())
				defer m.StopAll()
				endpoint, _, err = m.AcquireBridge(src, nil, "")
			}
			if err != nil {
				t.Fatal(err)
			}
			u, err := url.Parse(endpoint)
			if err != nil || u.Port() != fmt.Sprint(port) {
				t.Fatalf("endpoint %s: %v", endpoint, err)
			}
			client := http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(u), DisableKeepAlives: true}, Timeout: 5 * time.Second}
			resp, err := client.Get(target.URL)
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.StatusCode != 204 {
				t.Fatalf("status=%v visits=%v", resp.StatusCode, len(visits))
			}
			for _, want := range expected {
				select {
				case got := <-visits:
					if got != want {
						t.Fatalf("got %s want %s", got, want)
					}
				default:
					t.Fatalf("skipped hop to %s", want)
				}
			}
		})
	}
}
