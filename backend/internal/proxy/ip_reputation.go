package proxy

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"
)

// The three services and score weights follow ldjx7/multi-agent-account-manager v0.9.19.
// Missing evidence stays unknown. In particular, a geolocation alone never earns 100.
type ipSignal struct {
	country, city, region, asn, org  string
	proxy, vpn, tor, hosting, mobile *bool
	fraud                            *int
}

type ipProvider struct {
	name, prefix, suffix string
	parse                func([]byte, netip.Addr) *ipSignal
}

var ipProviders = [...]ipProvider{
	{"IPQuery", "https://api.ipquery.io/", "", parseIPQuery},
	{"IP-API", "http://ip-api.com/json/", "?fields=status,query,countryCode,regionName,city,org,as,mobile,proxy,hosting", parseIPAPI},
	{"ipwho.is", "https://ipwho.is/", "", parseIPWho},
}

func matchesExit(raw string, ip netip.Addr) bool {
	parsed, err := netip.ParseAddr(strings.TrimSpace(raw))
	return err == nil && parsed.Unmap() == ip
}

func parseIPQuery(body []byte, ip netip.Addr) *ipSignal {
	var v struct {
		IP   string
		Risk struct {
			Proxy   *bool `json:"is_proxy"`
			VPN     *bool `json:"is_vpn"`
			Tor     *bool `json:"is_tor"`
			Hosting *bool `json:"is_datacenter"`
			Mobile  *bool `json:"is_mobile"`
			Score   *int  `json:"risk_score"`
		}
		ISP struct {
			ASN json.RawMessage
			Org string
		}
		Location struct {
			Country     string `json:"country_code"`
			City, State string
		}
	}
	if json.Unmarshal(body, &v) != nil || !matchesExit(v.IP, ip) {
		return nil
	}
	risk := v.Risk
	if risk.Score != nil && (*risk.Score < 0 || *risk.Score > 100) {
		risk.Score = nil
	}
	return &ipSignal{
		country: v.Location.Country, region: v.Location.State, city: v.Location.City,
		org: v.ISP.Org, asn: strings.Trim(string(v.ISP.ASN), `"`),
		proxy: risk.Proxy, vpn: risk.VPN, tor: risk.Tor, hosting: risk.Hosting, mobile: risk.Mobile, fraud: risk.Score,
	}
}

func parseIPAPI(body []byte, ip netip.Addr) *ipSignal {
	var v struct {
		Status, Query, CountryCode, RegionName, City, Org, As string
		Mobile, Proxy, Hosting                                *bool
	}
	if json.Unmarshal(body, &v) != nil || v.Status != "success" || !matchesExit(v.Query, ip) {
		return nil
	}
	asn, _, _ := strings.Cut(v.As, " ")
	return &ipSignal{country: v.CountryCode, region: v.RegionName, city: v.City, asn: asn, org: v.Org, proxy: v.Proxy, hosting: v.Hosting, mobile: v.Mobile}
}

func parseIPWho(body []byte, ip netip.Addr) *ipSignal {
	var v struct {
		Success          bool
		IP, City, Region string
		Country          string `json:"country_code"`
		Connection       struct {
			ASN            int
			Org, ISP, Type string
		}
	}
	if json.Unmarshal(body, &v) != nil || !v.Success || !matchesExit(v.IP, ip) {
		return nil
	}
	s := &ipSignal{country: v.Country, region: v.Region, city: v.City, org: v.Connection.Org}
	if s.org == "" {
		s.org = v.Connection.ISP
	}
	if v.Connection.ASN > 0 {
		s.asn = strconv.Itoa(v.Connection.ASN)
	}
	if strings.EqualFold(v.Connection.Type, "hosting") {
		s.hosting = boolValue(true)
	}
	return s
}

func lookupIPSignals(client *http.Client, ip netip.Addr) [len(ipProviders)]*ipSignal {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	type response struct {
		index  int
		signal *ipSignal
	}
	results := make(chan response, len(ipProviders))
	for i, p := range ipProviders {
		go func() {
			signal := p.query(ctx, client, ip)
			results <- response{i, signal}
		}()
	}
	var signals [len(ipProviders)]*ipSignal
	var grace *time.Timer
	for range ipProviders {
		r := <-results
		signals[r.index] = r.signal
		if r.signal != nil && grace == nil {
			grace = time.AfterFunc(2200*time.Millisecond, cancel)
			defer grace.Stop()
		}
	}
	return signals
}

// IPPure also identifies the exit by default. Count it once, only when the
// response matches the exit and contains more than an IP address.
func combineIPSignals(signals [len(ipProviders)]*ipSignal, report *IPDiagnostic, data map[string]any) {
	var firstCountry string
	if p := report.IPPure; p != nil && p.Error == "" {
		if p.FraudScore != nil || p.IsBroadcast != nil || p.IsResidential != nil || p.ASN != 0 || p.AsOrganization != "" || p.Country != "" || p.CountryCode != "" || p.City != "" {
			report.Sources = append(report.Sources, "IPPure")
			report.Broadcast = p.IsBroadcast
			if len(p.CountryCode) == 2 {
				firstCountry = strings.ToUpper(p.CountryCode)
			}
		} else {
			p.Error = "仅返回出口 IP，未参与交叉验证"
		}
	}
	// Stable priority regardless of which service completed first.
	for i, s := range signals {
		if s == nil {
			continue
		}
		report.Sources = append(report.Sources, ipProviders[i].name)
		report.ProxyVPN = mergeFlag(report.ProxyVPN, s.proxy)
		report.ProxyVPN = mergeFlag(report.ProxyVPN, s.vpn)
		report.Tor = mergeFlag(report.Tor, s.tor)
		report.Hosting = mergeFlag(report.Hosting, s.hosting)
		report.Mobile = mergeFlag(report.Mobile, s.mobile)
		if s.fraud != nil {
			report.Fraud = s.fraud
		}
		if report.Org == "" {
			report.Org = s.org
		}
		if report.ASN == "" {
			n, err := strconv.ParseUint(strings.TrimPrefix(strings.ToUpper(s.asn), "AS"), 10, 32)
			if err == nil && n > 0 {
				report.ASN = "AS" + strconv.FormatUint(n, 10)
			}
		}
		if len(s.country) != 2 {
			continue
		}
		cc := strings.ToUpper(s.country)
		if firstCountry == "" {
			firstCountry = cc
		} else if firstCountry != cc {
			report.Broadcast = boolValue(true)
		}
		existing := strings.ToUpper(mapString(data, "countryCode"))
		if len(existing) != 2 {
			existing = strings.ToUpper(mapString(data, "loc"))
		}
		if len(existing) == 2 && existing != cc {
			continue
		}
		// Never base saved locale defaults on an unauthenticated HTTP response.
		if ipProviders[i].name == "IP-API" {
			continue
		}
		for key, value := range map[string]string{"countryCode": cc, "country": cc, "city": s.city, "region": s.region} {
			if mapString(data, key) == "" && value != "" {
				data[key] = value
			}
		}
	}
	report.Score = purityScore(report)
}

func (p ipProvider) query(ctx context.Context, client *http.Client, ip netip.Addr) *ipSignal {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.prefix+ip.String()+p.suffix, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return nil
	}
	s := p.parse(body, ip)
	if s == nil || (s.country == "" && s.org == "" && s.asn == "" && s.proxy == nil && s.vpn == nil && s.tor == nil && s.hosting == nil && s.mobile == nil && s.fraud == nil) {
		return nil
	}
	return s
}

func boolValue(b bool) *bool { return &b }

func mergeFlag(a, b *bool) *bool {
	if a == nil || (b != nil && *b) {
		return b
	}
	return a
}

func purityScore(r *IPDiagnostic) *int {
	penalty := 0
	if r.Tor != nil && *r.Tor {
		penalty += 55
	}
	if r.ProxyVPN != nil && *r.ProxyVPN {
		penalty += 35
	}
	if r.Hosting != nil && *r.Hosting {
		penalty += 28
	}
	if r.Broadcast != nil && *r.Broadcast {
		penalty += 8
	}
	// Both risk scores describe the same IP. Use the higher value once, and
	// retain each original score separately for display.
	risk := r.Fraud
	if p := r.IPPure; p != nil && p.Error == "" && p.FraudScore != nil && (risk == nil || *p.FraudScore > *risk) {
		risk = p.FraudScore
	}
	if risk == nil && (r.ProxyVPN == nil || r.Tor == nil || r.Hosting == nil) {
		return nil
	}
	fraud := 0
	if risk != nil {
		fraud = min(*risk, 85)
	}
	score := max(0, 100-max(penalty, fraud)-min(penalty, fraud)/4)
	return &score
}
