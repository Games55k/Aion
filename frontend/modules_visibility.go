package frontend

import (
	"context"
	"slices"

	"aion/backend"
)

func (w *Workbench) VisibleModules() []backend.ModuleDescriptor {
	if len(w.modules) == 0 {
		return nil
	}
	out := make([]backend.ModuleDescriptor, 0, len(w.modules))
	for _, m := range w.modules {
		if !w.hiddenModules[m.ID] {
			out = append(out, m)
		}
	}
	if len(out) == 0 {
		return []backend.ModuleDescriptor{w.modules[0]}
	}
	return out
}

func (w *Workbench) IsModuleVisible(modID string) bool {
	return slices.ContainsFunc(w.VisibleModules(), func(m backend.ModuleDescriptor) bool { return m.ID == modID })
}

func (w *Workbench) hiddenModulesList() []string {
	out := make([]string, 0, len(w.hiddenModules))
	for _, m := range w.modules {
		if w.hiddenModules[m.ID] {
			out = append(out, m.ID)
		}
	}
	slices.Sort(out)
	return out
}

func (w *Workbench) applyHiddenModules(ids []string) {
	next := make(map[string]bool, len(ids))
	for _, id := range ids {
		next[id] = true
	}
	if len(w.modules) > 0 && !slices.ContainsFunc(w.modules, func(m backend.ModuleDescriptor) bool { return !next[m.ID] }) {
		delete(next, w.modules[0].ID)
	}
	w.hiddenModules = next
	w.ensureVisibleModuleSelection()
}

func (w *Workbench) ensureVisibleModuleSelection() {
	vis := w.VisibleModules()
	if len(vis) == 0 {
		return
	}
	if !w.IsModuleVisible(w.activeModule) {
		w.activeModule = vis[0].ID
	}
	if (isProjectNavPage(w.navPage) && !w.IsModuleVisible("projects")) || (isJobNavPage(w.navPage) && !w.IsModuleVisible("job_applications")) {
		w.navPage = w.defaultModulePage(vis[0].ID)
	}
}

func (w *Workbench) SetModuleVisible(modID string, visible bool) {
	if w.IsRestoring() || modID == "" || !slices.ContainsFunc(w.modules, func(m backend.ModuleDescriptor) bool { return m.ID == modID }) {
		return
	}
	if w.hiddenModules == nil {
		w.hiddenModules = map[string]bool{}
	}
	if (!w.hiddenModules[modID]) == visible || (!visible && len(w.VisibleModules()) <= 1) {
		return
	}
	if visible {
		delete(w.hiddenModules, modID)
	} else {
		w.hiddenModules[modID] = true
	}
	w.ensureVisibleModuleSelection()
	ctx := context.Background()
	if err := w.app.Settings.SetHiddenModules(ctx, w.hiddenModulesList()); err != nil {
		w.setSettingError(modulesPreference, err)
		if saved, lErr := w.app.Settings.HiddenModules(ctx); lErr == nil {
			w.applyHiddenModules(saved)
		}
		return
	}
	w.setSettingError(modulesPreference, nil)
}
