package browser

import (
	"fmt"
	"strings"
)

// ValidateProxyUseLocked checks the selected pool node, including temporary and
// group choices. The caller holds Manager.Mutex through validation and use.
func (m *Manager) ValidateProxyUseLocked(profileID, proxyID string, exclusive bool) error {
	key := normalizeProxyBindValue(proxyID)
	if key == "" || key == directProxyID {
		if exclusive {
			return fmt.Errorf("仅可独占代理池中的固定节点，请重新选择代理")
		}
		return nil
	}
	for _, other := range m.Profiles {
		if other == nil || other.ProfileId == profileID || other.DeletedAt != "" {
			continue
		}
		assigned := NormalizeProxyMode(other.ProxyMode) == ProxyModeFixed && normalizeProxyBindValue(other.ProxyId) == key
		if assigned && other.ProxyExclusive {
			return fmt.Errorf("此代理已由实例「%s」独占，请选择其他节点", other.ProfileName)
		}
		if exclusive && assigned {
			return fmt.Errorf("实例「%s」已绑定此代理，请先更换该实例的代理再开启独占", other.ProfileName)
		}
		if exclusive && other.Running && normalizeProxyBindValue(other.ActiveProxyID) == key {
			return fmt.Errorf("实例「%s」正在使用此代理，请先停止该实例再开启独占", other.ProfileName)
		}
	}
	return nil
}

func (m *Manager) validateProfileBindingLocked(profile *Profile) error {
	if profile.ProxyExclusive {
		if NormalizeProxyMode(profile.ProxyMode) != ProxyModeFixed {
			return fmt.Errorf("仅固定代理支持独占")
		}
		node, ok := m.GetProxyByID(profile.ProxyId)
		if !ok || strings.EqualFold(strings.TrimSpace(node.ProxyConfig), "direct://") {
			return fmt.Errorf("独占需要选择具体的非直连代理池节点")
		}
	}
	if NormalizeProxyMode(profile.ProxyMode) != ProxyModeFixed {
		return nil
	}
	return m.ValidateProxyUseLocked(profile.ProfileId, profile.ProxyId, profile.ProxyExclusive)
}

// RelinkProfileProxyLocked applies a recovered binding only after checking the
// replacement node. A conflict must leave the saved snapshot untouched.
func (m *Manager) RelinkProfileProxyLocked(profile *Profile, proxies []Proxy) (bool, bool, string, error) {
	if profile == nil {
		return false, false, "", nil
	}
	candidate := *profile
	changed, bound, mode := ResolveProfileProxyBindingIn(&candidate, proxies)
	if bound && (candidate.ProxyId != profile.ProxyId || candidate.ProxyExclusive) {
		if err := m.ValidateProxyUseLocked(candidate.ProfileId, candidate.ProxyId, candidate.ProxyExclusive); err != nil {
			return false, false, "", err
		}
	}
	if changed {
		*profile = candidate
	}
	return changed, bound, mode, nil
}
