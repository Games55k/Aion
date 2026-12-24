package backend

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"aion/backend/model"
)

const (
	ShortcutNavFocus       = "nav_focus"
	ShortcutNavProjects    = "nav_projects"
	ShortcutNavJobs        = "nav_jobs"
	ShortcutNavSettings    = "nav_settings"
	ShortcutCommandPalette = "command_palette"
	ShortcutPageSearch     = "page_search"

	shortcutsSettingsKey = "app.shortcuts"
)

var shortcutActionOrder = [...]string{
	ShortcutNavFocus,
	ShortcutNavProjects,
	ShortcutNavJobs,
	ShortcutNavSettings,
	ShortcutCommandPalette,
	ShortcutPageSearch,
}

var defaultShortcuts = map[string]string{
	ShortcutNavFocus:       "mod+1",
	ShortcutNavProjects:    "mod+2",
	ShortcutNavJobs:        "mod+3",
	ShortcutNavSettings:    "mod+,",
	ShortcutCommandPalette: "mod+k",
	ShortcutPageSearch:     "mod+f",
}

var shortcutModifierOrder = [...]string{"mod", "ctrl", "alt", "shift", "super"}

var reservedShortcuts = map[string]bool{
	"mod+c":       true,
	"mod+v":       true,
	"mod+x":       true,
	"mod+a":       true,
	"mod+z":       true,
	"mod+shift+z": true,
	"mod+q":       true,
	"mod+w":       true,
	"mod+h":       true,
	"mod+m":       true,
}

// ShortcutActionOrder returns the canonical display order of shortcut action IDs.
func ShortcutActionOrder() []string {
	out := make([]string, len(shortcutActionOrder))
	copy(out, shortcutActionOrder[:])
	return out
}

// DefaultShortcuts returns a fresh copy of the default shortcut bindings.
func DefaultShortcuts() map[string]string {
	out := make(map[string]string, len(defaultShortcuts))
	for k, v := range defaultShortcuts {
		out[k] = v
	}
	return out
}

func modifierIndex(tok string) int {
	for i, m := range shortcutModifierOrder {
		if tok == m {
			return i
		}
	}
	return -1
}

func isAllowedShortcutKey(tok string) bool {
	if len(tok) == 1 {
		b := tok[0]
		if (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') {
			return true
		}
		switch b {
		case ',', '.', '/', '-', '=', ';', '\'', '[', ']', '\\', '`':
			return true
		}
		return false
	}
	if tok == "space" {
		return true
	}
	switch tok {
	case "f1", "f2", "f3", "f4", "f5", "f6", "f7", "f8", "f9", "f10", "f11", "f12":
		return true
	}
	return false
}

// NormalizeShortcut validates and canonicalizes a shortcut combination string.
func NormalizeShortcut(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("%w: 快捷键不能为空", model.ErrInvalid)
	}
	parts := strings.Split(strings.ToLower(trimmed), "+")
	var mods [len(shortcutModifierOrder)]bool
	var key string
	for _, p := range parts {
		tok := strings.TrimSpace(p)
		if tok == "" {
			return "", fmt.Errorf("%w: 快捷键格式无效", model.ErrInvalid)
		}
		if idx := modifierIndex(tok); idx >= 0 {
			mods[idx] = true
			continue
		}
		if !isAllowedShortcutKey(tok) {
			return "", fmt.Errorf("%w: 不支持的按键 %q", model.ErrInvalid, tok)
		}
		if key != "" {
			return "", fmt.Errorf("%w: 快捷键只能包含一个按键", model.ErrInvalid)
		}
		key = tok
	}
	if key == "" {
		return "", fmt.Errorf("%w: 快捷键必须包含一个有效按键", model.ErrInvalid)
	}
	// Require at least one non-shift modifier (mod, ctrl, alt, or super).
	if !mods[0] && !mods[1] && !mods[2] && !mods[4] {
		return "", fmt.Errorf("%w: 快捷键必须包含 Command / Ctrl / Alt 修饰键", model.ErrInvalid)
	}

	tokens := make([]string, 0, len(shortcutModifierOrder)+1)
	for i, m := range shortcutModifierOrder {
		if mods[i] {
			tokens = append(tokens, m)
		}
	}
	tokens = append(tokens, key)
	canonical := strings.Join(tokens, "+")
	if reservedShortcuts[canonical] {
		return "", fmt.Errorf("%w: 该快捷键为系统保留快捷键，无法占用", model.ErrInvalid)
	}
	return canonical, nil
}

// NormalizeShortcutsMap strictly validates shortcut overrides against the full registry,
// returning the normalized effective binding map for all known actions.
func NormalizeShortcutsMap(in map[string]string) (map[string]string, error) {
	out := DefaultShortcuts()
	if len(in) > 0 {
		keys := make([]string, 0, len(in))
		for k := range in {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, action := range keys {
			if _, known := defaultShortcuts[action]; !known {
				return nil, fmt.Errorf("%w: 未知快捷键动作 %q", model.ErrInvalid, action)
			}
			norm, err := NormalizeShortcut(in[action])
			if err != nil {
				return nil, err
			}
			out[action] = norm
		}
	}

	seen := make(map[string]string, len(shortcutActionOrder))
	for _, action := range shortcutActionOrder {
		combo := out[action]
		if prev, dup := seen[combo]; dup {
			return nil, fmt.Errorf("%w: 快捷键 %q 冲突（%s 与 %s）", model.ErrInvalid, combo, prev, action)
		}
		seen[combo] = action
	}
	return out, nil
}

// ParseShortcutsJSON leniently decodes a persisted app.shortcuts JSON payload.
// Malformed or non-object JSON returns defaults with a non-nil error.
// Valid JSON objects ignore unknown action IDs, invalid combos, and colliding entries
// while guaranteeing every returned binding is valid and unique.
func ParseShortcutsJSON(raw string) (map[string]string, error) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &obj); err != nil {
		return DefaultShortcuts(), err
	}
	if obj == nil {
		return DefaultShortcuts(), fmt.Errorf("%w: shortcuts setting must be a JSON object", model.ErrInvalid)
	}

	defaults := DefaultShortcuts()
	candidates := make(map[string]string, len(shortcutActionOrder))
	for _, action := range shortcutActionOrder {
		vRaw, ok := obj[action]
		if !ok {
			continue
		}
		var s string
		if err := json.Unmarshal(vRaw, &s); err != nil {
			continue
		}
		norm, err := NormalizeShortcut(s)
		if err != nil {
			continue
		}
		if norm != defaults[action] {
			candidates[action] = norm
		}
	}

	for {
		changed := false
		fixedUsed := make(map[string]bool, len(shortcutActionOrder))
		for _, action := range shortcutActionOrder {
			if _, overridden := candidates[action]; !overridden {
				fixedUsed[defaults[action]] = true
			}
		}
		for _, action := range shortcutActionOrder {
			if combo, overridden := candidates[action]; overridden && fixedUsed[combo] {
				delete(candidates, action)
				changed = true
			}
		}
		if changed {
			continue
		}
		overrideUsed := make(map[string]bool, len(candidates))
		for _, action := range shortcutActionOrder {
			combo, overridden := candidates[action]
			if !overridden {
				continue
			}
			if overrideUsed[combo] {
				delete(candidates, action)
				changed = true
				break
			}
			overrideUsed[combo] = true
		}
		if !changed {
			break
		}
	}

	out := defaults
	for action, combo := range candidates {
		out[action] = combo
	}
	return out, nil
}
