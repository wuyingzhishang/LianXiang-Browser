package backend

import (
	"database/sql"
	"errors"
	"fmt"

	"lianxiang-browser/backend/internal/browser"
)

// Check the final IDs after the importer has mapped source nodes to existing
// nodes and moved any overwritten profiles to the trash.
func validateRestoredProxyBindings(tx *sql.Tx) error {
	var owner string
	err := tx.QueryRow(`
		SELECT MAX(CASE WHEN proxy_exclusive != 0 THEN profile_name END)
		FROM browser_profiles
		WHERE COALESCE(deleted_at, '') = ''
		AND lower(trim(COALESCE(proxy_mode, ''))) NOT IN ('local', 'dynamic')
		AND trim(COALESCE(proxy_id, '')) != ''
		GROUP BY lower(trim(proxy_id))
		HAVING COUNT(*) > 1 AND MAX(proxy_exclusive) != 0
		LIMIT 1`).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("校验导入代理绑定失败: %w", err)
	}
	return fmt.Errorf("导入会导致实例「%s」独占的代理被多个实例绑定，请先调整绑定", owner)
}

func (a *App) validatePackageProxyBindingsLocked(tx *sql.Tx, prepared []preparedProfilePackageImport) error {
	if tx != nil {
		if err := validateRestoredProxyBindings(tx); err != nil {
			return err
		}
	}
	// Running group members and file-only profiles are absent from the SQL check.
	view := browser.Manager{Profiles: make(map[string]*browser.Profile)}
	if a.browserMgr != nil {
		for id, p := range a.browserMgr.Profiles {
			view.Profiles[id] = p
		}
	}
	for _, item := range prepared {
		delete(view.Profiles, item.ReplacedProfileID)
	}
	for i := range prepared {
		p := &prepared[i].Profile
		if browser.NormalizeProxyMode(p.ProxyMode) == browser.ProxyModeFixed {
			if err := view.ValidateProxyUseLocked(p.ProfileId, p.ProxyId, p.ProxyExclusive); err != nil {
				return err
			}
		} else if p.ProxyExclusive {
			return fmt.Errorf("实例「%s」仅固定代理支持独占", p.ProfileName)
		}
		view.Profiles[p.ProfileId] = p
	}
	return nil
}
