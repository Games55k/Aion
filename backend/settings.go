package backend

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"aion/backend/model"
	"aion/backend/store"
)

const (
	OnboardingVersion     = 1
	onboardingSettingsKey = "app.onboarding"
)

type OnboardingState struct {
	Version   int  `json:"version"`
	Dismissed bool `json:"dismissed"`
}

func parseOnboardingState(raw string) (OnboardingState, error) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &obj); err != nil {
		return OnboardingState{Version: OnboardingVersion, Dismissed: true}, err
	}
	if obj == nil {
		return OnboardingState{Version: OnboardingVersion, Dismissed: true}, fmt.Errorf("%w: onboarding setting must be a JSON object", model.ErrInvalid)
	}
	if vRaw, ok := obj["version"]; ok {
		var version int
		if err := json.Unmarshal(vRaw, &version); err != nil {
			return OnboardingState{Version: OnboardingVersion, Dismissed: true}, err
		}
		if version > OnboardingVersion {
			return OnboardingState{Version: version, Dismissed: true}, nil
		}
	}
	var state OnboardingState
	if err := json.Unmarshal([]byte(raw), &state); err != nil {
		return OnboardingState{Version: OnboardingVersion, Dismissed: true}, err
	}
	if state.Version <= 0 {
		state.Version = OnboardingVersion
	}
	return state, nil
}

type UpdateCheckPolicy struct {
	Enabled  bool          `json:"enabled"`
	Interval time.Duration `json:"interval"`
}

const (
	defaultUpdateCheckInterval = 24 * time.Hour
	minUpdateCheckInterval     = time.Minute
	maxUpdateCheckInterval     = 365 * 24 * time.Hour
)

func DefaultUpdateCheckPolicy() UpdateCheckPolicy {
	return UpdateCheckPolicy{Enabled: true, Interval: defaultUpdateCheckInterval}
}

func clampUpdateCheckPolicy(p UpdateCheckPolicy) UpdateCheckPolicy {
	if p.Interval < minUpdateCheckInterval || p.Interval > maxUpdateCheckInterval {
		p.Interval = defaultUpdateCheckInterval
	}
	return p
}

type Settings struct{ s *store.Store }

func (s *Settings) Get(ctx context.Context, key string, out any) error {
	if !validKey(key) {
		return model.ErrInvalid
	}
	var value string
	err := s.s.Read(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, "SELECT value FROM settings WHERE key=?", key).Scan(&value); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return model.ErrNotFound
			}
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(value), out)
}

func (s *Settings) Set(ctx context.Context, key string, value any) error {
	if !validKey(key) {
		return model.ErrInvalid
	}
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if len(b) > 1024*1024 {
		return fmt.Errorf("%w: setting too large", model.ErrInvalid)
	}
	return s.s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", key, string(b))
		return err
	})
}

func getOrDefault[T any](s *Settings, ctx context.Context, key string, def T) (T, error) {
	var v T
	if err := s.Get(ctx, key, &v); errors.Is(err, model.ErrNotFound) {
		return def, nil
	} else if err != nil {
		return v, err
	}
	return v, nil
}

func (s *Settings) Theme(ctx context.Context) (string, error) {
	return getOrDefault(s, ctx, "app.theme", "system")
}

func (s *Settings) SetTheme(ctx context.Context, theme string) error {
	if theme != "light" && theme != "dark" && theme != "system" {
		return model.ErrInvalid
	}
	return s.Set(ctx, "app.theme", theme)
}

func (s *Settings) UpdateCheckPolicy(ctx context.Context) (UpdateCheckPolicy, error) {
	pol, err := getOrDefault(s, ctx, "app.update_check", DefaultUpdateCheckPolicy())
	if err != nil {
		return UpdateCheckPolicy{}, err
	}
	return clampUpdateCheckPolicy(pol), nil
}

func (s *Settings) SetUpdateCheckPolicy(ctx context.Context, pol UpdateCheckPolicy) error {
	if pol.Interval < minUpdateCheckInterval || pol.Interval > maxUpdateCheckInterval {
		return fmt.Errorf("%w: update check interval must be between 1m and 365d", model.ErrInvalid)
	}
	return s.Set(ctx, "app.update_check", pol)
}

type WorkbenchSettings struct {
	Theme                    string
	ThemeErr                 error
	UpdateCheckPolicy        UpdateCheckPolicy
	UpdateCheckErr           error
	HiddenModules            []string
	HiddenModulesErr         error
	BoardAutoSortPriority    bool
	BoardAutoSortPriorityErr error
	Onboarding               OnboardingState
	OnboardingPresent        bool
	OnboardingErr            error
	Shortcuts                map[string]string
	ShortcutsErr             error
}

func (s *Settings) LoadWorkbenchSettings(ctx context.Context) WorkbenchSettings {
	res := WorkbenchSettings{
		Theme:             "system",
		UpdateCheckPolicy: DefaultUpdateCheckPolicy(),
		HiddenModules:     []string{},
		Onboarding:        OnboardingState{Version: OnboardingVersion, Dismissed: false},
		Shortcuts:         DefaultShortcuts(),
	}
	raw := make(map[string]string, 6)
	err := s.s.Read(ctx, func(tx *sql.Tx) error {
		_, err := store.QueryRows(ctx, tx, "SELECT key, value FROM settings WHERE key IN ('app.theme', 'app.update_check', 'app.hidden_modules', 'app.board_auto_sort_priority', 'app.onboarding', 'app.shortcuts')", func(rows *sql.Rows) (struct{}, error) {
			var k, v string
			err := rows.Scan(&k, &v)
			raw[k] = v
			return struct{}{}, err
		})
		return err
	})
	if err != nil {
		res.ThemeErr, res.UpdateCheckErr, res.HiddenModulesErr, res.BoardAutoSortPriorityErr, res.OnboardingErr, res.ShortcutsErr = err, err, err, err, err, err
		res.Onboarding = OnboardingState{Version: OnboardingVersion, Dismissed: true}
		return res
	}
	if v, ok := raw["app.theme"]; ok {
		res.Theme = ""
		res.ThemeErr = json.Unmarshal([]byte(v), &res.Theme)
	}
	if v, ok := raw["app.update_check"]; ok {
		var pol UpdateCheckPolicy
		res.UpdateCheckErr = json.Unmarshal([]byte(v), &pol)
		res.UpdateCheckPolicy = clampUpdateCheckPolicy(pol)
		if res.UpdateCheckErr != nil {
			res.UpdateCheckPolicy = UpdateCheckPolicy{}
		}
	}
	if v, ok := raw["app.hidden_modules"]; ok {
		var hidden []string
		err := json.Unmarshal([]byte(v), &hidden)
		if err == nil {
			hidden, err = normalizeModuleIDs(hidden)
		}
		res.HiddenModules, res.HiddenModulesErr = hidden, err
	}
	if v, ok := raw["app.board_auto_sort_priority"]; ok {
		res.BoardAutoSortPriorityErr = json.Unmarshal([]byte(v), &res.BoardAutoSortPriority)
	}
	if v, ok := raw[onboardingSettingsKey]; ok {
		res.OnboardingPresent = true
		res.Onboarding, res.OnboardingErr = parseOnboardingState(v)
	}
	if v, ok := raw[shortcutsSettingsKey]; ok {
		res.Shortcuts, res.ShortcutsErr = parseShortcutsSetting(v)
	}
	return res
}

func parseShortcutsSetting(raw string) (map[string]string, error) {
	return ParseShortcutsJSON(raw)
}

func (s *Settings) Shortcuts(ctx context.Context) (map[string]string, error) {
	var raw string
	var present bool
	err := s.s.Read(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, "SELECT value FROM settings WHERE key=?", shortcutsSettingsKey).Scan(&raw); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil
			}
			return err
		}
		present = true
		return nil
	})
	if err != nil {
		return DefaultShortcuts(), err
	}
	if !present {
		return DefaultShortcuts(), nil
	}
	return parseShortcutsSetting(raw)
}

func (s *Settings) SetShortcuts(ctx context.Context, overrides map[string]string) error {
	normalized, err := NormalizeShortcutsMap(overrides)
	if err != nil {
		return err
	}
	defaults := DefaultShortcuts()
	toStore := make(map[string]string)
	for _, action := range shortcutActionOrder {
		if combo := normalized[action]; combo != defaults[action] {
			toStore[action] = combo
		}
	}
	return s.Set(ctx, shortcutsSettingsKey, toStore)
}

func (s *Settings) Onboarding(ctx context.Context) (OnboardingState, bool, error) {
	var raw string
	var present bool
	err := s.s.Read(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, "SELECT value FROM settings WHERE key=?", onboardingSettingsKey).Scan(&raw); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil
			}
			return err
		}
		present = true
		return nil
	})
	if err != nil {
		return OnboardingState{Version: OnboardingVersion, Dismissed: true}, false, err
	}
	if !present {
		return OnboardingState{Version: OnboardingVersion, Dismissed: false}, false, nil
	}
	state, err := parseOnboardingState(raw)
	return state, true, err
}

func (s *Settings) SetOnboarding(ctx context.Context, state OnboardingState) error {
	if state.Version <= 0 {
		state.Version = OnboardingVersion
	}
	versionRaw, err := json.Marshal(state.Version)
	if err != nil {
		return err
	}
	dismissedRaw, err := json.Marshal(state.Dismissed)
	if err != nil {
		return err
	}
	return s.s.Write(ctx, func(tx *sql.Tx) error {
		var obj map[string]json.RawMessage
		var existing string
		err := tx.QueryRowContext(ctx, "SELECT value FROM settings WHERE key=?", onboardingSettingsKey).Scan(&existing)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err == nil {
			if unmarshalErr := json.Unmarshal([]byte(existing), &obj); unmarshalErr != nil {
				obj = nil
			}
		}
		if obj == nil {
			obj = make(map[string]json.RawMessage, 2)
		}
		obj["version"] = versionRaw
		obj["dismissed"] = dismissedRaw
		b, err := json.Marshal(obj)
		if err != nil {
			return err
		}
		if len(b) > 1024*1024 {
			return fmt.Errorf("%w: setting too large", model.ErrInvalid)
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", onboardingSettingsKey, string(b))
		return err
	})
}

func (s *Settings) BoardAutoSortPriority(ctx context.Context) (bool, error) {
	return getOrDefault(s, ctx, "app.board_auto_sort_priority", false)
}

func (s *Settings) SetBoardAutoSortPriority(ctx context.Context, enabled bool) error {
	return s.Set(ctx, "app.board_auto_sort_priority", enabled)
}

func (s *Settings) HiddenModules(ctx context.Context) ([]string, error) {
	raw, err := getOrDefault(s, ctx, "app.hidden_modules", []string{})
	if err != nil {
		return nil, err
	}
	return normalizeModuleIDs(raw)
}

func (s *Settings) SetHiddenModules(ctx context.Context, ids []string) error {
	norm, err := normalizeModuleIDs(ids)
	if err != nil {
		return err
	}
	return s.Set(ctx, "app.hidden_modules", norm)
}

func normalizeModuleIDs(ids []string) ([]string, error) {
	out := make([]string, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if !validModuleID(id) {
			return nil, fmt.Errorf("%w: invalid module id %q", model.ErrInvalid, id)
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out, nil
}

func validKey(key string) bool {
	if len(key) == 0 || len(key) > 128 || !strings.Contains(key, ".") {
		return false
	}
	for _, r := range key {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-') {
			return false
		}
	}
	return true
}
