package proxy

import (
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

func TestIPDiagnosticIPPure(t *testing.T) {
	for _, tc := range []struct {
		name, target, reply string
		status              int
		wantErr             string
	}{
		{"default", "", `{"ip":"1.1.1.1","asn":13335,"fraudScore":0,"isResidential":false,"isBroadcast":true}`, 200, ""},
		{"explicit", DefaultIPHealthURL, `{"ip":"1.1.1.1","asn":13335,"fraudScore":0,"isResidential":false,"isBroadcast":true}`, 200, ""},
		{"custom", "https://exit.example", `{"ip":"::ffff:1.1.1.1","asn":13335,"fraudScore":0,"isResidential":false,"isBroadcast":true}`, 200, ""},
		{"rotating", "https://exit.example", `{"ip":"8.8.8.8","fraudScore":99,"isResidential":true,"city":"Wrong"}`, 200, "出口 IP 不一致"},
		{"limited", "", "private response", 429, "HTTP 429"},
		{"unavailable", "https://exit.example", "private response", 503, "HTTP 503"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			client := &http.Client{Transport: ipTestTransport(func(req *http.Request) (int, string) {
				switch req.URL.Hostname() {
				case "my.ippure.com":
					calls.Add(1)
					return tc.status, tc.reply
				case "exit.example":
					return 200, `{"ip":"1.1.1.1","fraudScore":73}`
				case "www.cloudflare.com":
					return 200, "ip=1.1.1.1\nloc=AU"
				case "api.ipquery.io":
					return 200, `{"ip":"1.1.1.1","location":{"city":"Sydney","country_code":"AU"},"risk":{"risk_score":21}}`
				default:
					return 204, ""
				}
			})}
			data, d, err := diagnoseWithClient(client, "native", &IPHealthConfig{URL: tc.target}, nil)
			wantSources := "IPPure,IPQuery"
			if tc.wantErr != "" {
				wantSources = "IPQuery"
			}
			if err != nil || calls.Load() != 1 || data["ip"] != "1.1.1.1" || d.IPPure == nil || d.Fraud == nil || *d.Fraud != 21 || strings.Join(d.Sources, ",") != wantSources {
				t.Fatalf("calls=%d data=%v report=%+v err=%v", calls.Load(), data, d, err)
			}
			if tc.target == "https://exit.example" && data["fraudScore"] != float64(73) {
				t.Fatalf("configured source overwritten: %v", data)
			}
			p := d.IPPure
			if tc.wantErr != "" {
				if !strings.Contains(p.Error, tc.wantErr) || strings.Contains(p.Error, "private response") || p.FraudScore != nil || p.IsResidential != nil || p.City != "" {
					t.Fatalf("unsafe failure: %+v", p)
				}
				return
			}
			if p.Error != "" || p.ASN != 13335 || p.FraudScore == nil || *p.FraudScore != 0 || p.IsResidential == nil || *p.IsResidential || p.IsBroadcast == nil || !*p.IsBroadcast || p.City != "" {
				t.Fatalf("unexpected IPPure fields: %+v", p)
			}
		})
	}
}

func TestIPDiagnosticIPPureUnknownFields(t *testing.T) {
	for _, body := range []string{
		`{"ip":"2606:4700:4700::1111","fraudScore":0}`,
		`{"ip":"1.1.1.1","fraudScore":-1}`,
		`{"ip":"1.1.1.1","fraudScore":101}`,
		`{"ip":"1.1.1.1","fraudScore":null,"isResidential":null}`,
		`{"ip":"1.1.1.1"}`,
	} {
		client := &http.Client{Transport: ipTestTransport(func(req *http.Request) (int, string) {
			if req.URL.Hostname() == "my.ippure.com" {
				return 200, body
			}
			return 204, ""
		})}
		_, d, err := diagnoseWithClient(client, "native", nil, nil)
		if err != nil || d.IPPure == nil || d.IPPure.FraudScore != nil || d.IPPure.IsResidential != nil || d.IPPure.IsBroadcast != nil {
			t.Fatalf("%s result=%+v err=%v", body, d.IPPure, err)
		}
	}
}
