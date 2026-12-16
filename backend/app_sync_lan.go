package backend

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
	"lianxiang-browser/backend/internal/syncset"
)

type lanSession struct {
	mu      sync.Mutex
	server  *http.Server
	pending syncset.Heads
	expires time.Time
}

func (a *App) LANAddresses() []string {
	var addresses []string
	list, _ := net.InterfaceAddrs()
	for _, addr := range list {
		if ip, ok := addr.(*net.IPNet); ok && ip.IP.To4() != nil && ip.IP.IsPrivate() {
			addresses = append(addresses, ip.IP.String())
		}
	}
	sort.Strings(addresses)
	return addresses
}
func (a *App) StopLANShare() {
	a.lan.mu.Lock()
	defer a.lan.mu.Unlock()
	if a.lan.server != nil {
		a.lan.server.Close()
		a.lan.server = nil
	}
	a.lan.pending = nil
}
func lanProof(k syncset.Key) string {
	mac := hmac.New(sha256.New, k[:])
	mac.Write([]byte("LX LAN request v1"))
	return hex.EncodeToString(mac.Sum(nil))
}
func (a *App) StartLANShare(address string, ids []string) (string, error) {
	if !a.maintenanceMu.TryLock() {
		return "", fmt.Errorf("维护任务进行中")
	}
	defer a.maintenanceMu.Unlock()
	allowed := false
	for _, ip := range a.LANAddresses() {
		if ip == address {
			allowed = true
		}
	}
	if !allowed || len(ids) == 0 {
		return "", fmt.Errorf("请指定本机局域网地址并选择实例")
	}
	local := a.syncProfiles()
	batch := syncset.Batch{Device: uuid.NewString(), Created: time.Now().UTC().Format(time.RFC3339)}
	for _, id := range ids {
		p, ok := local[id]
		if !ok {
			return "", fmt.Errorf("实例已变更")
		}
		batch.Changes = append(batch.Changes, syncset.Change{Profile: p})
	}
	secret, err := syncset.NewKey()
	if err != nil {
		return "", err
	}
	key, _ := syncset.Parse(secret)
	data, err := key.Seal(batch)
	if err != nil {
		return "", err
	}
	l, err := net.Listen("tcp4", net.JoinHostPort(address, "0"))
	if err != nil {
		return "", err
	}
	a.StopLANShare()
	s := &http.Server{ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 100 * time.Second, IdleTimeout: 5 * time.Second, MaxHeaderBytes: 4096}
	var claimed atomic.Bool
	expiry := time.Now().Add(3 * time.Minute)
	s.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peer, err := netip.ParseAddrPort(r.RemoteAddr)
		if err != nil || !peer.Addr().IsPrivate() || r.Method != "GET" || r.URL.Path != "/lx-transfer/v1" || !hmac.Equal([]byte(r.Header.Get("X-LX-Proof")), []byte(lanProof(key))) || !claimed.CompareAndSwap(false, true) {
			http.NotFound(w, r)
			return
		}
		defer func() {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				s.Shutdown(ctx)
			}()
		}()
		choice, err := wr.MessageDialog(a.ctx, wr.MessageDialogOptions{Type: wr.QuestionDialog, Title: "确认局域网传输", Message: fmt.Sprintf("是否向 %s 发送 %d 个实例的名称、标签与关键词？", peer.Addr(), len(ids)), Buttons: []string{"Yes", "No"}, DefaultButton: "No", CancelButton: "No"})
		if err != nil || choice != "Yes" || time.Now().After(expiry) || r.Context().Err() != nil {
			http.Error(w, "cancelled", 403)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Write(data)
	})
	a.lan.mu.Lock()
	a.lan.server = s
	a.lan.mu.Unlock()
	go func() {
		timer := time.AfterFunc(time.Until(expiry), func() { s.Close() })
		defer timer.Stop()
		s.Serve(l)
		a.lan.mu.Lock()
		current := a.lan.server == s
		if current {
			a.lan.server = nil
		}
		a.lan.mu.Unlock()
		if current {
			a.emitRuntimeEvent("sync:lan:closed")
		}
	}()
	return "LXLAN1|" + l.Addr().String() + "|" + secret, nil
}
func parseLANCode(code string) (string, syncset.Key, error) {
	parts := strings.Split(strings.TrimSpace(code), "|")
	invalid := fmt.Errorf("请检查局域网同步串")
	if len(parts) != 3 || parts[0] != "LXLAN1" {
		return "", syncset.Key{}, invalid
	}
	addr, err := netip.ParseAddrPort(parts[1])
	if err != nil || !addr.Addr().Is4() || !addr.Addr().IsPrivate() || addr.Port() < 1024 {
		return "", syncset.Key{}, invalid
	}
	key, err := syncset.Parse(parts[2])
	return addr.String(), key, err
}
func (a *App) ReceiveLANShare(code string) (SyncPreview, error) {
	var none SyncPreview
	addr, k, err := parseLANCode(code)
	if err != nil {
		return none, err
	}
	req, err := http.NewRequestWithContext(a.ctx, "GET", "http://"+addr+"/lx-transfer/v1", nil)
	if err != nil {
		return none, err
	}
	req.Header.Set("X-LX-Proof", lanProof(k))
	client := &http.Client{Timeout: 90 * time.Second, Transport: &http.Transport{DisableKeepAlives: true, DisableCompression: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return none, fmt.Errorf("无法连接发送端，请检查网络和有效期")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return none, fmt.Errorf("共享已失效或被拒绝")
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, syncset.MaxSize+1))
	if err != nil {
		return none, err
	}
	batch, err := k.Open(b)
	if err != nil {
		return none, err
	}
	heads, err := syncset.Build(map[string]syncset.Batch{syncset.Hash(b): batch})
	if err != nil {
		return none, err
	}
	if !a.maintenanceMu.TryLock() {
		return none, fmt.Errorf("维护任务进行中")
	}
	defer a.maintenanceMu.Unlock()
	a.lan.mu.Lock()
	defer a.lan.mu.Unlock()
	a.lan.pending = heads
	a.lan.expires = time.Now().Add(3 * time.Minute)
	return lanPlan(a.syncProfiles(), heads), nil
}
func lanPlan(profiles map[string]syncset.Profile, heads syncset.Heads) SyncPreview {
	local := map[string]syncset.Profile{}
	for id := range heads {
		if p, ok := profiles[id]; ok {
			local[id] = p
		}
	}
	return planSync(local, heads, syncIndex{})
}
func (a *App) AcceptLANShare(token string, ids []string) error {
	if !a.maintenanceMu.TryLock() {
		return fmt.Errorf("维护任务进行中")
	}
	defer a.maintenanceMu.Unlock()
	a.lan.mu.Lock()
	defer a.lan.mu.Unlock()
	heads := a.lan.pending
	local := a.syncProfiles()
	if heads == nil || time.Now().After(a.lan.expires) || token != lanPlan(local, heads).Token {
		return fmt.Errorf("预览已过期或本地数据已发生变化")
	}
	var changes []syncset.Profile
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] || len(heads[id]) != 1 {
			return syncset.ErrInvalid
		}
		seen[id] = true
		for _, p := range heads[id] {
			changes = append(changes, p)
		}
	}
	if err := a.applySyncProfiles(local, changes); err != nil {
		return err
	}
	a.lan.pending = nil
	return nil
}
