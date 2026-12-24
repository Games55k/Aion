package frontend

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"time"

	"aion/backend"
	"aion/backend/model"

	"github.com/egoist/mygo/ui"
)

type shortcutActionMeta struct {
	Title       string
	Description string
}

var shortcutActionMetaMap = map[string]shortcutActionMeta{
	backend.ShortcutNavFocus: {
		Title:       "打开「今天」总览",
		Description: "快速切换到今日待推进任务与求职概览",
	},
	backend.ShortcutNavProjects: {
		Title:       "切换到「项目」工作区",
		Description: "打开当前项目看板或全部项目列表",
	},
	backend.ShortcutNavJobs: {
		Title:       "切换到「求职」工作区",
		Description: "进入求职投递管理与阶段时间线",
	},
	backend.ShortcutNavSettings: {
		Title:       "打开全局设置",
		Description: "查看外观、备份、工作区与快捷键配置",
	},
	backend.ShortcutCommandPalette: {
		Title:       "打开全局命令面板",
		Description: "搜索项目、任务、投递记录与快捷操作",
	},
	backend.ShortcutPageSearch: {
		Title:       "页内搜索与筛选",
		Description: "在项目看板或求职列表中快速聚焦搜索框",
	},
}

func shortcutMeta(id string) shortcutActionMeta {
	if meta, ok := shortcutActionMetaMap[id]; ok {
		return meta
	}
	return shortcutActionMeta{Title: id}
}

type shortcutKeyPair struct {
	token string
	key   ui.Key
}

var shortcutKeyPairs = [...]shortcutKeyPair{
	{"a", ui.KeyA}, {"b", ui.KeyB}, {"c", ui.KeyC}, {"d", ui.KeyD}, {"e", ui.KeyE},
	{"f", ui.KeyF}, {"g", ui.KeyG}, {"h", ui.KeyH}, {"i", ui.KeyI}, {"j", ui.KeyJ},
	{"k", ui.KeyK}, {"l", ui.KeyL}, {"m", ui.KeyM}, {"n", ui.KeyN}, {"o", ui.KeyO},
	{"p", ui.KeyP}, {"q", ui.KeyQ}, {"r", ui.KeyR}, {"s", ui.KeyS}, {"t", ui.KeyT},
	{"u", ui.KeyU}, {"v", ui.KeyV}, {"w", ui.KeyW}, {"x", ui.KeyX}, {"y", ui.KeyY},
	{"z", ui.KeyZ},
	{"0", ui.Key0}, {"1", ui.Key1}, {"2", ui.Key2}, {"3", ui.Key3}, {"4", ui.Key4},
	{"5", ui.Key5}, {"6", ui.Key6}, {"7", ui.Key7}, {"8", ui.Key8}, {"9", ui.Key9},
	{"f1", ui.KeyF1}, {"f2", ui.KeyF2}, {"f3", ui.KeyF3}, {"f4", ui.KeyF4},
	{"f5", ui.KeyF5}, {"f6", ui.KeyF6}, {"f7", ui.KeyF7}, {"f8", ui.KeyF8},
	{"f9", ui.KeyF9}, {"f10", ui.KeyF10}, {"f11", ui.KeyF11}, {"f12", ui.KeyF12},
	{",", ui.KeyComma}, {".", ui.KeyPeriod}, {"/", ui.KeySlash}, {"-", ui.KeyMinus},
	{"=", ui.KeyEqual}, {";", ui.KeySemicolon}, {"'", ui.KeyQuote},
	{"[", ui.KeyBracketLeft}, {"]", ui.KeyBracketRight}, {"\\", ui.KeyBackslash},
	{"`", ui.KeyBackquote}, {"space", ui.KeySpace},
}

var (
	shortcutTokenToKeyMap = func() map[string]ui.Key {
		m := make(map[string]ui.Key, len(shortcutKeyPairs))
		for _, p := range shortcutKeyPairs {
			m[p.token] = p.key
		}
		return m
	}()
	shortcutKeyToTokenMap = func() map[ui.Key]string {
		m := make(map[ui.Key]string, len(shortcutKeyPairs))
		for _, p := range shortcutKeyPairs {
			m[p.key] = p.token
		}
		return m
	}()
)

func parseShortcutCombo(combo string) (ui.Modifiers, ui.Key, bool) {
	trimmed := strings.TrimSpace(combo)
	if trimmed == "" {
		return 0, 0, false
	}
	parts := strings.Split(strings.ToLower(trimmed), "+")
	var mods ui.Modifiers
	var key ui.Key
	for _, raw := range parts {
		tok := strings.TrimSpace(raw)
		if tok == "" {
			return 0, 0, false
		}
		switch tok {
		case "mod":
			mods |= ui.Cmd
		case "ctrl":
			mods |= ui.Ctrl
		case "alt":
			mods |= ui.Alt
		case "shift":
			mods |= ui.Shift
		case "super":
			mods |= ui.Super
		default:
			k, ok := shortcutTokenToKeyMap[tok]
			if !ok || key != 0 {
				return 0, 0, false
			}
			key = k
		}
	}
	if key == 0 || mods&(ui.Cmd|ui.Ctrl|ui.Alt|ui.Super) == 0 {
		return 0, 0, false
	}
	return mods, key, true
}

func shortcutComboFromEvent(mods ui.Modifiers, key ui.Key) (string, bool) {
	keyTok, ok := shortcutKeyToTokenMap[key]
	if !ok {
		return "", false
	}
	tokens := make([]string, 0, 5)
	rem := mods
	if rem&ui.Cmd != 0 {
		tokens = append(tokens, "mod")
		rem &^= ui.Cmd
	}
	if rem&ui.Ctrl != 0 {
		tokens = append(tokens, "ctrl")
	}
	if rem&ui.Alt != 0 {
		tokens = append(tokens, "alt")
	}
	if rem&ui.Shift != 0 {
		tokens = append(tokens, "shift")
	}
	if rem&ui.Super != 0 {
		tokens = append(tokens, "super")
	}
	tokens = append(tokens, keyTok)
	return strings.Join(tokens, "+"), true
}

func formatShortcutLabel(combo string) string {
	return formatShortcutLabelForOS(combo, runtime.GOOS)
}

func formatShortcutLabelForOS(combo, goos string) string {
	trimmed := strings.TrimSpace(combo)
	if trimmed == "" {
		return ""
	}
	parts := strings.Split(strings.ToLower(trimmed), "+")
	isMac := goos == "darwin"
	tokens := make([]string, 0, len(parts))
	for _, raw := range parts {
		tok := strings.TrimSpace(raw)
		if tok == "" {
			continue
		}
		switch tok {
		case "mod":
			tokens = append(tokens, pick(isMac, "⌘", "Ctrl"))
		case "ctrl":
			tokens = append(tokens, pick(isMac, "⌃", "Ctrl"))
		case "alt":
			tokens = append(tokens, pick(isMac, "⌥", "Alt"))
		case "shift":
			tokens = append(tokens, pick(isMac, "⇧", "Shift"))
		case "super":
			tokens = append(tokens, pick(isMac, "⌘", "Super"))
		case "space":
			tokens = append(tokens, "Space")
		default:
			tokens = append(tokens, strings.ToUpper(tok))
		}
	}
	if isMac {
		return strings.Join(tokens, "")
	}
	return strings.Join(tokens, "+")
}

func shortcutErrText(err error) string {
	if err == nil {
		return ""
	}
	return strings.TrimPrefix(err.Error(), model.ErrInvalid.Error()+": ")
}

func (w *Workbench) shortcutCombo(id string) string {
	if combo := w.shortcuts[id]; combo != "" {
		return combo
	}
	return backend.DefaultShortcuts()[id]
}

func (w *Workbench) shortcutBinding(id string) (ui.Modifiers, ui.Key, bool) {
	return parseShortcutCombo(w.shortcutCombo(id))
}

func (w *Workbench) shortcutLabel(id string) string {
	return formatShortcutLabel(w.shortcutCombo(id))
}

func (w *Workbench) activePageSearchShortcut() (ui.Modifiers, ui.Key) {
	if w.recordingShortcutID != "" {
		return 0, 0
	}
	if mods, key, ok := w.shortcutBinding(backend.ShortcutPageSearch); ok {
		return mods, key
	}
	return 0, 0
}

func (w *Workbench) hasCustomShortcuts() bool {
	defaults := backend.DefaultShortcuts()
	for _, id := range backend.ShortcutActionOrder() {
		if w.shortcutCombo(id) != defaults[id] {
			return true
		}
	}
	return false
}

func (w *Workbench) isShortcutCustomized(id string) bool {
	return w.shortcutCombo(id) != backend.DefaultShortcuts()[id]
}

func (w *Workbench) StartRecordingShortcut(id string) {
	if w.IsRestoring() {
		return
	}
	if _, ok := backend.DefaultShortcuts()[id]; !ok {
		return
	}
	w.recordingShortcutID = id
	w.shortcutEditErr = ""
}

func (w *Workbench) CancelRecordingShortcut() {
	w.recordingShortcutID = ""
	w.shortcutEditErr = ""
}

func (w *Workbench) SaveShortcut(id, rawCombo string) bool {
	if w.IsRestoring() {
		return false
	}
	defaults := backend.DefaultShortcuts()
	if _, ok := defaults[id]; !ok {
		return false
	}
	norm, err := backend.NormalizeShortcut(rawCombo)
	if err != nil {
		w.shortcutEditErr = shortcutErrText(err)
		return false
	}
	order := backend.ShortcutActionOrder()
	for _, otherID := range order {
		if otherID == id {
			continue
		}
		if w.shortcutCombo(otherID) == norm {
			w.shortcutEditErr = fmt.Sprintf("快捷键 %s 已被「%s」占用", formatShortcutLabel(norm), shortcutMeta(otherID).Title)
			return false
		}
	}
	next := make(map[string]string, len(order))
	for _, actionID := range order {
		next[actionID] = w.shortcutCombo(actionID)
	}
	next[id] = norm
	if err := w.app.Settings.SetShortcuts(context.Background(), next); err != nil {
		w.shortcutEditErr = shortcutErrText(err)
		return false
	}
	w.shortcuts = next
	w.recordingShortcutID = ""
	w.shortcutEditErr = ""
	return true
}

func (w *Workbench) ResetShortcut(id string) bool {
	def, ok := backend.DefaultShortcuts()[id]
	if !ok {
		return false
	}
	return w.SaveShortcut(id, def)
}

func (w *Workbench) ResetAllShortcuts() bool {
	if w.IsRestoring() {
		return false
	}
	defaults := backend.DefaultShortcuts()
	if err := w.app.Settings.SetShortcuts(context.Background(), defaults); err != nil {
		w.shortcutEditErr = shortcutErrText(err)
		return false
	}
	w.shortcuts = defaults
	w.recordingShortcutID = ""
	w.shortcutEditErr = ""
	return true
}

func (w *Workbench) handleShortcutRecordKey(mods ui.Modifiers, key ui.Key) {
	if w.recordingShortcutID == "" {
		return
	}
	if key == ui.KeyEscape && mods == 0 {
		w.CancelRecordingShortcut()
		return
	}
	if key == ui.KeyUnknown {
		return
	}
	combo, ok := shortcutComboFromEvent(mods, key)
	if !ok {
		w.shortcutEditErr = "不支持绑定该按键，请使用字母、数字、F1–F12 或常用符号键"
		return
	}
	w.SaveShortcut(w.recordingShortcutID, combo)
}

func (w *Workbench) recordTopbarHintTarget(id string, el ui.Element) {
	if id == "" {
		return
	}
	if r := el.Bounds(); r.W > 0 {
		if w.topbarHintTargets == nil {
			w.topbarHintTargets = make(map[string]ui.Rect)
		}
		w.topbarHintTargets[id] = r
	}
}

const (
	cmdHintGraceDelay = 120 * time.Millisecond
	cmdHintFadeInDur  = 150 * time.Millisecond
	cmdHintFadeOutDur = 110 * time.Millisecond
)

type cmdHintAnim struct {
	held      bool
	holdStart time.Time
	showing   bool
	animStart time.Time
	fromAlpha float32
	alpha     float32
}

type topbarHintSpec struct {
	id     string
	label  string
	active bool
}

func (w *Workbench) renderCmdHintOverlay(c *ui.Context, tk *uiTokens) {
	cmdHeld := c.Modifiers() == ui.Cmd && !w.hasOpenModal() && w.recordingShortcutID == "" && !w.topMenuOpen
	anim := ui.Local(c.Root(), "cmd-hint-anim", func() cmdHintAnim { return cmdHintAnim{} })
	now := c.Now()

	var alpha, slideY float32
	if c.Preferences().ReduceMotion {
		anim.held = cmdHeld
		anim.showing = cmdHeld
		anim.alpha = pick(cmdHeld, float32(1), 0)
		alpha = anim.alpha
		slideY = 0
	} else {
		if cmdHeld && !anim.held {
			anim.held = true
			anim.holdStart = now
		} else if !cmdHeld && anim.held {
			anim.held = false
			if anim.showing {
				anim.showing = false
				anim.fromAlpha = anim.alpha
				anim.animStart = now
			}
		}

		if anim.held && !anim.showing {
			holdElapsed := now.Sub(anim.holdStart)
			if holdElapsed >= cmdHintGraceDelay {
				anim.showing = true
				anim.fromAlpha = anim.alpha
				anim.animStart = anim.holdStart.Add(cmdHintGraceDelay)
			} else {
				c.After(cmdHintGraceDelay - holdElapsed)
			}
		}

		if anim.showing {
			elapsed := now.Sub(anim.animStart)
			if elapsed >= cmdHintFadeInDur {
				anim.alpha = 1
				slideY = 0
			} else {
				p := clampF(float32(elapsed)/float32(cmdHintFadeInDur), 0, 1)
				eased := continuityEase(p)
				anim.alpha = anim.fromAlpha + (1-anim.fromAlpha)*eased
				slideY = -4 * (1 - eased)
				c.AnimationFrame()
			}
		} else if anim.alpha > 0 {
			elapsed := now.Sub(anim.animStart)
			if elapsed >= cmdHintFadeOutDur {
				anim.alpha = 0
				slideY = 0
			} else {
				p := clampF(float32(elapsed)/float32(cmdHintFadeOutDur), 0, 1)
				anim.alpha = anim.fromAlpha * (1 - ui.EaseInOut(p))
				slideY = 0
				c.AnimationFrame()
			}
		}
		alpha = anim.alpha
	}

	if alpha <= 0.01 {
		return
	}

	hints := make([]topbarHintSpec, 0, 5)
	hints = append(hints, topbarHintSpec{
		id:     "top-tab-focus",
		label:  w.shortcutLabel(backend.ShortcutNavFocus),
		active: w.navPage == NavFocus,
	})
	if w.IsModuleVisible("projects") {
		hints = append(hints, topbarHintSpec{
			id:     "top-tab-projects",
			label:  w.shortcutLabel(backend.ShortcutNavProjects),
			active: isProjectNavPage(w.navPage),
		})
	}
	if w.IsModuleVisible("job_applications") {
		hints = append(hints, topbarHintSpec{
			id:     "top-tab-jobs",
			label:  w.shortcutLabel(backend.ShortcutNavJobs),
			active: isJobNavPage(w.navPage),
		})
	}
	hints = append(hints,
		topbarHintSpec{
			id:     "top-tab-settings",
			label:  w.shortcutLabel(backend.ShortcutNavSettings),
			active: w.navPage == NavSettings,
		},
		topbarHintSpec{
			id:     "topbar-cmd-palette",
			label:  w.shortcutLabel(backend.ShortcutCommandPalette),
			active: w.cmdPaletteOpen,
		},
	)

	missingTarget := false
	for _, h := range hints {
		if r, ok := w.topbarHintTargets[h.id]; !ok || r.W <= 0 {
			missingTarget = true
			break
		}
	}
	if missingTarget {
		c.Invalidate()
	}

	bg := pick(tk.Dark, ui.RGBA(40, 40, 44, 0.96), ui.RGBA(255, 255, 255, 0.96))
	inactiveBorder := pick(tk.Dark, ui.RGBA(255, 255, 255, 0.16), ui.RGBA(24, 24, 24, 0.12))
	shadowColor := ui.RGBA(0, 0, 0, pick(tk.Dark, float32(0.42), 0.12))

	ui.Overlay(c.Key("cmd-hint-overlay"), func() {
		ui.Box(c.Key("cmd-hint-root")).Fill().PassThrough().IgnoreInput(true).Children(func() {
			for _, hint := range hints {
				rect, ok := w.topbarHintTargets[hint.id]
				if !ok || rect.W <= 0 || rect.H <= 0 {
					continue
				}
				y := rect.Y + rect.H + 8 + slideY
				border := pick(hint.active, tk.Primary.Alpha(0.45), inactiveBorder)
				fg := pick(hint.active, tk.Primary, tk.Text)

				ui.Row(c.Key("cmd-hint-wrap-" + hint.id)).
					Absolute().
					Left(rect.X + rect.W/2 - 70).
					Top(y).
					Width(140).
					Justify(ui.Center).
					PassThrough().
					IgnoreInput(true).
					Children(func() {
						ui.Row(c.Key("cmd-hint-"+hint.id)).
							Height(22).
							PaddingX(8).
							Radius(7).
							Center().
							Shrink(0).
							Opacity(alpha).
							Background(bg).
							Border(1, border).
							Shadow(0, 4, 12, 0, shadowColor).
							PassThrough().
							IgnoreInput(true).
							Label("快捷键提示 " + hint.label).
							Children(func() {
								ui.Text(c, hint.label).
									Font("monospace").
									FontSize(11.5).
									FontWeight(600).
									TextColor(fg).
									SingleLine()
							})
					})
			}
		})
	})
}
