package backend

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"lianxiang-browser/backend/internal/syncset"
)

// Deliberately no config structs, network credentials, sessions, arguments,
// paths, code or executable content cross this boundary.
func syncMetadata(p *BrowserProfile) syncset.Profile {
	return syncset.Profile{ID: p.ProfileId, Name: p.ProfileName, Tags: append([]string(nil), p.Tags...), Keywords: append([]string(nil), p.Keywords...), Direct: p.ProxyId == "__direct__" && p.ProxyConfig == "direct://" && p.ProxyMode == "fixed"}
}
func (a *App) syncProfiles() map[string]syncset.Profile {
	m := a.browserMgr
	m.InitData()
	m.Mutex.Lock()
	defer m.Mutex.Unlock()
	out := map[string]syncset.Profile{}
	for id, p := range m.Profiles {
		if p != nil && p.DeletedAt == "" {
			out[id] = syncMetadata(p)
		}
	}
	return out
}
func (a *App) applySyncProfiles(before map[string]syncset.Profile, changes []syncset.Profile) error {
	if len(changes) == 0 {
		return nil
	}
	m := a.browserMgr
	m.Mutex.Lock()
	defer m.Mutex.Unlock()
	if m.ProfileDAO == nil {
		return fmt.Errorf("同步需要 SQLite 实例库")
	}
	// A partial in-memory load must never turn an existing profile into a
	// fresh direct connection or revive a deleted profile during an upsert.
	stored, err := m.ProfileDAO.List()
	if err != nil {
		return err
	}
	active := make(map[string]bool, len(stored))
	for _, p := range stored {
		active[p.ProfileId] = true
	}
	trash, err := m.ProfileDAO.ListDeleted()
	if err != nil {
		return err
	}
	deleted := map[string]bool{}
	for _, p := range trash {
		deleted[p.ProfileId] = true
	}
	now := time.Now().Format(time.RFC3339)
	pending := make([]*BrowserProfile, 0, len(changes))
	for _, v := range changes {
		p := m.Profiles[v.ID]
		var next BrowserProfile
		if deleted[v.ID] {
			return fmt.Errorf("%s 在回收站中，请先手动处理", v.Name)
		}
		if active[v.ID] != (p != nil) {
			return fmt.Errorf("实例库与内存状态不一致，请重新加载后再同步")
		}
		if p == nil {
			if !v.Direct || before[v.ID].ID != "" {
				return fmt.Errorf("实例已删除或需要本地代理，请重新预览")
			}
			// Never reuse a directory supplied by a peer, even for a known UUID.
			next = BrowserProfile{ProfileId: v.ID, UserDataDir: uuid.NewString(), CreatedAt: now, ProxyMode: "fixed", ProxyId: "__direct__", ProxyConfig: "direct://"}
			if _, err := os.Lstat(m.ResolveUserDataDir(&next)); !os.IsNotExist(err) {
				return fmt.Errorf("新实例目录不可用")
			}
		} else {
			if syncset.Digest(syncMetadata(p)) != syncset.Digest(before[v.ID]) || browserProfileHasRuntime(a, p, m.BrowserProcesses[v.ID]) {
				return fmt.Errorf("%s 正在运行或已修改，请关闭后重新预览", p.ProfileName)
			}
			next = *p
		}
		next.ProfileName = v.Name
		next.Tags = v.Tags
		next.Keywords = v.Keywords
		next.UpdatedAt = now
		pending = append(pending, &next)
	}
	if err = m.ProfileDAO.UpsertMany(pending); err != nil {
		return err
	}
	for _, p := range pending {
		if existing := m.Profiles[p.ProfileId]; existing != nil {
			*existing = *p
		} else {
			m.Profiles[p.ProfileId] = p
		}
	}
	return nil
}

type syncIndex struct {
	Device string
	Bases  map[string]syncset.Base
	Seen   map[string]bool
}
type SyncRow struct {
	ID, Local, Action string
	Versions          map[string]string
}
type SyncPreview struct {
	Token, Device string
	Rows          []SyncRow
	History       []string
	Updated       int
}

func (a *App) NewSyncKey() (string, error) { return syncset.NewKey() }
func loadSyncIndex(path string) (syncIndex, error) {
	idx := syncIndex{uuid.NewString(), map[string]syncset.Base{}, map[string]bool{}}
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return idx, saveSyncIndex(path, idx)
	}
	if err != nil {
		return idx, err
	}
	if json.Unmarshal(b, &idx) != nil || idx.Bases == nil || idx.Seen == nil || uuid.Validate(idx.Device) != nil {
		return idx, syncset.ErrInvalid
	}
	return idx, nil
}
func saveSyncIndex(path string, idx syncIndex) error {
	b, err := json.Marshal(idx)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "state-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}
func fetchSync(ctx context.Context, c encryptedChannel, k syncset.Key, dir string, idx *syncIndex) (map[string]syncset.Batch, error) {
	files, err := c.ListSync(ctx)
	if err != nil {
		return nil, err
	}
	batches := map[string]syncset.Batch{}
	var total int
	for _, f := range files {
		if !strings.HasPrefix(f.Name, k.Prefix()) {
			continue
		}
		rev := strings.TrimSuffix(strings.TrimPrefix(f.Name, k.Prefix()), ".lxsync")
		if _, err := hex.DecodeString(rev); err != nil || len(rev) != 64 || len(batches) >= 512 || f.Size > syncset.MaxSize {
			return nil, syncset.ErrInvalid
		}
		path := filepath.Join(dir, rev)
		data, err := os.ReadFile(path)
		if err != nil || syncset.Hash(data) != rev {
			if err = c.Download(ctx, f.Name, path); err != nil {
				return nil, err
			}
			data, err = os.ReadFile(path)
			if err != nil {
				return nil, err
			}
		}
		total += len(data)
		if total > 64<<20 || syncset.Hash(data) != rev {
			return nil, syncset.ErrInvalid
		}
		batch, err := k.Open(data)
		if err != nil {
			return nil, err
		}
		batches[rev] = batch
	}
	for rev := range idx.Seen {
		if _, ok := batches[rev]; !ok {
			return nil, fmt.Errorf("云端缺少已同步版本，已暂停以免覆盖。请检查目录或恢复历史文件")
		}
	}
	return batches, nil
}
func syncLabel(p syncset.Profile) string {
	return strings.Join([]string{p.Name, strings.Join(p.Tags, "、"), strings.Join(p.Keywords, "、")}, " · ")
}
func planSync(local map[string]syncset.Profile, heads syncset.Heads, idx syncIndex) SyncPreview {
	plan := SyncPreview{Device: idx.Device, Rows: []SyncRow{}}
	ids := map[string]bool{}
	for id := range local {
		ids[id] = true
	}
	for id := range heads {
		ids[id] = true
	}
	for id := range ids {
		v, remote := local[id], heads[id]
		row := SyncRow{ID: id, Action: syncset.Action(v, remote, idx.Bases[id]), Versions: map[string]string{}}
		if v.ID != "" {
			row.Local = syncLabel(v)
		}
		for rev, p := range remote {
			row.Versions[rev] = syncLabel(p)
		}
		plan.Rows = append(plan.Rows, row)
	}
	sort.Slice(plan.Rows, func(i, j int) bool { return plan.Rows[i].ID < plan.Rows[j].ID })
	plan.Token = syncset.Digest([]any{idx.Device, idx.Bases, local, heads})
	return plan
}

// An empty token performs preview only. Apply always rechecks both sides and
// accepts only the exact revisions shown. Concurrent uploads create branches.
func (a *App) SyncDesktop(channel, secret, token string, choices map[string]string) (SyncPreview, error) {
	var none SyncPreview
	if !a.maintenanceMu.TryLock() {
		return none, fmt.Errorf("已有维护任务正在执行")
	}
	defer a.maintenanceMu.Unlock()
	if a.browserMgr == nil || a.isQuitRequested() {
		return none, fmt.Errorf("实例库未就绪")
	}
	k, err := syncset.Parse(secret)
	if err != nil {
		return none, err
	}
	client, err := a.secureChannel(channel)
	if err != nil {
		return none, err
	}
	home, err := os.UserConfigDir()
	if err != nil {
		return none, err
	}
	dir := filepath.Join(home, "链享浏览器", "sync", syncset.Hash([]byte(a.appStateRootAbs()))[:16], channel, k.Prefix())
	if err = os.MkdirAll(dir, 0700); err != nil {
		return none, err
	}
	state := filepath.Join(dir, "index.json")
	idx, err := loadSyncIndex(state)
	if err != nil {
		return none, err
	}
	ctx, cancel := context.WithTimeout(a.ctx, 2*time.Minute)
	defer cancel()
	batches, err := fetchSync(ctx, client, k, dir, &idx)
	if err != nil {
		return none, err
	}
	heads, err := syncset.Build(batches)
	if err != nil {
		return none, err
	}
	local := a.syncProfiles()
	plan := planSync(local, heads, idx)
	for rev, b := range batches {
		idx.Seen[rev] = true
		plan.History = append(plan.History, fmt.Sprintf("%s · %s · %d 项", b.Created, b.Device[:8], len(b.Changes)))
	}
	sort.Sort(sort.Reverse(sort.StringSlice(plan.History)))
	if token == "" {
		return plan, nil
	}
	if token != plan.Token {
		return none, fmt.Errorf("本地或远端数据已变化，请重新预览")
	}
	batch := syncset.Batch{Device: idx.Device, Created: time.Now().UTC().Format(time.RFC3339)}
	var pulls []syncset.Profile
	for _, row := range plan.Rows {
		id := row.ID
		choice := choices[id]
		if choice == "" {
			continue
		}
		v := local[id]
		remote := heads[id]
		parents := syncset.Revisions(remote)
		if row.Action == "removed" || row.Action == "proxy" || row.Action == "missing" {
			return none, fmt.Errorf("实例不可自动恢复")
		}
		if choice == "local" {
			if v.ID == "" {
				return none, syncset.ErrInvalid
			}
		} else {
			p, ok := remote[choice]
			if !ok || v.ID == "" && !p.Direct {
				return none, syncset.ErrInvalid
			}
			if v.ID != "" {
				p.Direct = v.Direct
			}
			v = p
			if row.Action != "same" {
				pulls = append(pulls, v)
			}
		}
		if row.Action != "same" && (choice == "local" || len(parents) > 1) {
			batch.Changes = append(batch.Changes, syncset.Change{Profile: v, Parents: parents})
		} else if len(parents) == 1 {
			idx.Bases[id] = syncset.Base{Revision: parents[0], Content: syncset.Content(v)}
		}
		if row.Action != "same" {
			plan.Updated++
		}
	}
	if len(batch.Changes) > 0 {
		if len(batches) >= 512 {
			return none, fmt.Errorf("此同步组已达到 512 个历史批次，请先核对各设备后更换同步密钥")
		}

		data, err := k.Seal(batch)
		if err != nil {
			return none, err
		}
		size := int64(len(data))
		for known := range batches {
			stat, err := os.Stat(filepath.Join(dir, known))
			if err != nil {
				return none, err
			}
			size += stat.Size()
		}
		if size > 64<<20 {
			return none, fmt.Errorf("同步历史超过 64 MiB，请核对各设备后更换同步密钥")
		}
		rev := syncset.Hash(data)
		path := filepath.Join(dir, rev)
		if err = os.WriteFile(path, data, 0600); err != nil {
			return none, err
		}
		if _, err = client.Upload(ctx, path, k.Prefix()+rev+".lxsync"); err != nil {
			return none, err
		}
		idx.Seen[rev] = true
		for _, c := range batch.Changes {
			idx.Bases[c.Profile.ID] = syncset.Base{Revision: rev, Content: syncset.Content(c.Profile)}
		}
	}
	if err = a.applySyncProfiles(local, pulls); err != nil {
		return none, fmt.Errorf("本地未合并，已上传的版本保留，请刷新：%w", err)
	}
	if err = saveSyncIndex(state, idx); err != nil {
		return none, fmt.Errorf("数据已合并，但同步索引未保存：%w", err)
	}
	return plan, nil
}
