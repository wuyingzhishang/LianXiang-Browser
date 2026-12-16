// Package syncset stores authenticated, immutable batches of profile metadata.
// A revision references its parents instead of trusting device clocks.
package syncset

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"sort"
	"strings"
)

const MaxSize = 8 << 20

var ErrInvalid = errors.New("同步数据不完整、版本不兼容或密钥错误")

type Profile struct {
	ID             string
	Name           string
	Tags, Keywords []string
	Direct         bool
}
type Change struct {
	Profile Profile
	Parents []string
}
type Batch struct {
	Device, Created string
	Changes         []Change
}
type Heads map[string]map[string]Profile
type Key [32]byte

func NewKey() (string, error) {
	var k Key
	if _, err := rand.Read(k[:]); err != nil {
		return "", err
	}
	return "LXS1-" + base64.RawURLEncoding.EncodeToString(k[:]), nil
}
func Parse(s string) (Key, error) {
	var k Key
	s = strings.TrimSpace(s)
	b, err := base64.RawURLEncoding.Strict().DecodeString(strings.TrimPrefix(s, "LXS1-"))
	if !strings.HasPrefix(s, "LXS1-") || err != nil || len(b) != 32 {
		return k, errors.New("请输入完整的 LXS1 同步密钥")
	}
	copy(k[:], b)
	return k, nil
}
func Hash(b []byte) string     { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func Digest(v any) string      { b, _ := json.Marshal(v); return Hash(b) }
func (k Key) Prefix() string   { return "lx1-" + Hash(k[:])[:24] + "-" }
func (k Key) box() cipher.AEAD { b, _ := aes.NewCipher(k[:]); g, _ := cipher.NewGCM(b); return g }
func (k Key) Seal(batch Batch) ([]byte, error) {
	b, err := json.Marshal(batch)
	if err != nil || len(b)+28 > MaxSize || !batch.valid() {
		return nil, ErrInvalid
	}
	nonce := make([]byte, 12)
	if _, err = rand.Read(nonce); err != nil {
		return nil, err
	}
	return k.box().Seal(nonce, nonce, b, []byte(k.Prefix())), nil
}
func (k Key) Open(data []byte) (Batch, error) {
	var batch Batch
	if len(data) < 28 || len(data) > MaxSize {
		return batch, ErrInvalid
	}
	b, err := k.box().Open(nil, data[:12], data[12:], []byte(k.Prefix()))
	if err != nil || json.Unmarshal(b, &batch) != nil || !batch.valid() {
		return Batch{}, ErrInvalid
	}
	return batch, nil
}
func (b Batch) valid() bool {
	if len(b.Changes) == 0 || len(b.Changes) > 10000 || uuid.Validate(b.Device) != nil {
		return false
	}
	seen := map[string]bool{}
	for _, c := range b.Changes {
		p := c.Profile
		id, err := uuid.Parse(p.ID)
		if err != nil || id.String() != p.ID || seen[p.ID] || strings.TrimSpace(p.Name) == "" || len(p.Name) > 1024 || len(c.Parents) > 512 || len(p.Tags)+len(p.Keywords) > 1024 {
			return false
		}
		seen[p.ID] = true
	}
	return true
}

// Build rejects missing ancestors and cycles, including when the server omits
// a parent. Several concurrent heads remain visible until explicitly merged.
func Build(batches map[string]Batch) (Heads, error) {
	graph := map[string]map[string]Change{}
	heads := Heads{}
	for rev, b := range batches {
		for _, c := range b.Changes {
			id := c.Profile.ID
			if graph[id] == nil {
				graph[id] = map[string]Change{}
				heads[id] = map[string]Profile{}
			}
			graph[id][rev] = c
			heads[id][rev] = c.Profile
		}
	}
	for id, nodes := range graph {
		marked := map[string]int{}
		var visit func(string) bool
		visit = func(rev string) bool {
			if marked[rev] != 0 {
				return marked[rev] == 2
			}
			c, ok := nodes[rev]
			if !ok {
				return false
			}
			marked[rev] = 1
			for _, parent := range c.Parents {
				delete(heads[id], parent)
				if !visit(parent) {
					return false
				}
			}
			marked[rev] = 2
			return true
		}
		for rev := range nodes {
			if !visit(rev) {
				return nil, ErrInvalid
			}
		}
	}
	return heads, nil
}
func Revisions(heads map[string]Profile) []string {
	keys := make([]string, 0, len(heads))
	for k := range heads {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

type Base struct{ Revision, Content string }

func Content(p Profile) string { p.Direct = false; return Digest(p) }
func Action(local Profile, remote map[string]Profile, base Base) string {
	if len(remote) > 1 {
		return "conflict"
	}
	if len(remote) == 0 {
		if base.Revision != "" {
			return "missing"
		}
		return "upload"
	}
	for rev, p := range remote {
		if local.ID == "" {
			if base.Revision != "" {
				return "removed"
			}
			if !p.Direct {
				return "proxy"
			}
			return "add"
		}
		if Content(local) == Content(p) {
			return "same"
		}
		if base.Revision == rev {
			return "upload"
		}
		if base.Content == Content(local) {
			return "download"
		}
	}
	return "conflict"
}
