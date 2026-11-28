package frontend

import (
	"context"
	"errors"

	"github.com/egoist/mygo/ui"
)

const (
	themePreference       = "theme"
	backupPreference      = "backup"
	updateCheckPreference = "update_check"
	modulesPreference     = "modules"
)

func (w *Workbench) settingWritePending(key string) bool {
	_, pending := w.settingWrites[key]
	return pending
}

// Settings controls can change while a write waits for Store. Keep only the
// latest unsaved value per preference behind the active write.
func (w *Workbench) saveSetting(key string, work func() func()) {
	w.loadVersions["settings"]++
	if w.settingWritePending(key) {
		w.settingWrites[key] = work
		return
	}
	if w.settingWrites == nil {
		w.settingWrites = make(map[string]func() func())
	}
	w.startSettingWrite(key, work)
}

func (w *Workbench) startSettingWrite(key string, work func() func()) {
	w.settingWrites[key] = nil
	finish := func(apply func()) {
		next := w.settingWrites[key]
		if next == nil {
			delete(w.settingWrites, key)
		}
		w.loadVersions["settings"]++
		if apply != nil {
			apply()
		}
		if next != nil {
			w.startSettingWrite(key, next)
		}
	}
	if dispatch := w.host.Dispatch; dispatch != nil {
		w.taskWG.Go(func() {
			apply := work()
			dispatch(func() { finish(apply) })
		})
		return
	}
	finish(work())
}

// A queued newer preference owns its eventual feedback, so older completions cannot replace it.
func (w *Workbench) setSettingError(key string, err error) {
	if w.settingWritePending(key) {
		return
	}
	if err == nil {
		delete(w.settingErrors, key)
	} else {
		w.settingErrors[key] = err.Error()
	}
}

func operationError(err error) string {
	if err == nil || errors.Is(err, context.Canceled) {
		return ""
	}
	return err.Error()
}

func (w *Workbench) renderSettingErrors(c *ui.Context) {
	ui.Column(c.Key("setting-errors")).Shrink(0).Gap(8).AlignSelf(ui.Stretch).Children(func() {
		for _, pref := range []struct{ key, title string }{
			{themePreference, "外观设置失败"},
			{backupPreference, "备份设置失败"},
			{updateCheckPreference, "更新检查设置失败"},
			{modulesPreference, "模块显示设置失败"},
		} {
			if message := w.settingErrors[pref.key]; message != "" {
				uiAlert(c.Key("setting-error-"+pref.key), pref.title, alertProps{Type: alertError, Description: message})
			}
		}
	})
}
