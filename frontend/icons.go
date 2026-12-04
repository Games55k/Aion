package frontend

import (
	"strings"
	"sync"

	"aion/backend"

	"github.com/egoist/mygo/ui"
)

const (
	svgOpen  = `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">`
	svgClose = `</svg>`
)

// uiIconBox renders an 18px icon glyph (1.5px stroke) centered inside a 24x24 transparent box.
func uiIconBox(c *ui.Context, svg *ui.SVG, color ui.Color) ui.Element {
	return ui.Box(c).Size(24, 24).Center().Shrink(0).Children(func() {
		icon := ui.Icon(c, svg).FontSize(18)
		if color.A > 0 {
			icon.TextColor(color)
		}
	})
}

func lazyIcon(shapes string) func() *ui.SVG {
	return sync.OnceValue(func() *ui.SVG {
		return ui.MustParseSVG([]byte(svgOpen + shapes + svgClose))
	})
}

func lazyIconWithStroke(strokeWidth, shapes string) func() *ui.SVG {
	return sync.OnceValue(func() *ui.SVG {
		open := strings.Replace(svgOpen, `stroke-width="1.5"`, `stroke-width="`+strokeWidth+`"`, 1)
		return ui.MustParseSVG([]byte(open + shapes + svgClose))
	})
}

var (
	projectIconsOnce  sync.Once
	projectIconLookup map[string]*ui.SVG
	defaultIconSVG    *ui.SVG
	projectsModSVG    *ui.SVG
	jobsModSVG        *ui.SVG
)

func ensureIconCache() {
	projectIconsOnce.Do(func() {
		projectIconLookup = make(map[string]*ui.SVG, len(ProjectIconOptions))
		for _, opt := range ProjectIconOptions {
			projectIconLookup[opt.Key] = opt.SVG()
		}
		defaultIconSVG = iconFolder()
		projectsModSVG = iconFolderKanban()
		jobsModSVG = iconBriefcase()
	})
}

// ProjectIconOption defines a selectable project icon preset.
type ProjectIconOption struct {
	Key   string
	Label string
	SVG   func() *ui.SVG
}

// ProjectIconOptions lists the built-in project icon presets.
var ProjectIconOptions = []ProjectIconOption{
	{Key: "folder", Label: "文件夹", SVG: iconFolder},
	{Key: "code", Label: "代码", SVG: iconCode},
	{Key: "rocket", Label: "发布", SVG: iconRocket},
	{Key: "book", Label: "文档", SVG: iconBookOpen},
	{Key: "target", Label: "目标", SVG: iconTarget},
	{Key: "sparkles", Label: "灵感", SVG: iconSparkles},
	{Key: "layers", Label: "架构", SVG: iconLayers},
	{Key: "terminal", Label: "终端", SVG: iconTerminal},
	{Key: "briefcase", Label: "工作", SVG: iconBriefcase},
	{Key: "heart", Label: "生活", SVG: iconHeart},
}

// ProjectIconSVG resolves a stored project icon key to an SVG icon.
func ProjectIconSVG(icon string) *ui.SVG {
	ensureIconCache()
	key := strings.TrimSpace(icon)
	if svg, ok := projectIconLookup[key]; ok {
		return svg
	}
	if svg, ok := projectIconLookup[strings.ToLower(key)]; ok {
		return svg
	}
	return defaultIconSVG
}

// ModuleIconSVG resolves a registered module descriptor to an SVG icon.
func ModuleIconSVG(mod backend.ModuleDescriptor) *ui.SVG {
	ensureIconCache()
	switch mod.ID {
	case "projects":
		return projectsModSVG
	case "job_applications":
		return jobsModSVG
	default:
		return defaultIconSVG
	}
}

var (
	iconMessageSquare       = lazyIcon(`<path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/>`)
	iconArrowBigUp          = lazyIcon(`<path d="M9 19a1 1 0 0 0 1 1h4a1 1 0 0 0 1-1v-6a1 1 0 0 1 1-1h3.293a.707.707 0 0 0 .5-1.207l-7.086-7.086a1 1 0 0 0-1.414 0l-7.086 7.086a.707.707 0 0 0 .5 1.207H8a1 1 0 0 1 1 1z"/>`)
	iconArrowDown           = lazyIcon(`<path d="M12 5v14"/><path d="m19 12-7 7-7-7"/>`)
	iconArrowDownWideNarrow = lazyIcon(`<path d="m3 16 4 4 4-4"/><path d="M7 20V4"/><path d="M11 4h10"/><path d="M11 8h7"/><path d="M11 12h4"/>`)
	iconArrowLeft           = lazyIcon(`<path d="m12 19-7-7 7-7"/><path d="M19 12H5"/>`)
	iconArrowRight          = lazyIcon(`<path d="M5 12h14"/><path d="m12 5 7 7-7 7"/>`)
	iconArrowRightToLine    = lazyIcon(`<path d="M17 12H3"/><path d="m11 18 6-6-6-6"/><path d="M21 5v14"/>`)
	iconArrowUp             = lazyIcon(`<path d="m5 12 7-7 7 7"/><path d="M12 19V5"/>`)
	iconArrowUpDown         = lazyIcon(`<path d="m21 16-4 4-4-4"/><path d="M17 20V4"/><path d="m3 8 4-4 4 4"/><path d="M7 4v16"/>`)
	iconArrowUpNarrowWide   = lazyIcon(`<path d="m3 8 4-4 4 4"/><path d="M7 4v16"/><path d="M11 12h4"/><path d="M11 16h7"/><path d="M11 20h10"/>`)
	iconBan                 = lazyIcon(`<circle cx="12" cy="12" r="10"/><path d="M4.929 4.929 19.07 19.071"/>`)
	iconBookOpen            = lazyIcon(`<path d="M12 5v16"/><path d="M20.001 19A2 2 0 0022 17V5a2 2 0 00-1.999-2L16 3.002A5 5 0 0012 5a5 5 0 00-4-2H4a2 2 0 00-2 2v12a2 2 0 001.999 2H8a5 5 0 014 2 5 5 0 014-2z"/>`)
	iconBriefcase           = lazyIcon(`<path d="M16 20V4a2 2 0 0 0-2-2h-4a2 2 0 0 0-2 2v16"/><rect width="20" height="14" x="2" y="6" rx="2"/>`)
	iconCalendar            = lazyIcon(`<path d="M8 2v3"/><path d="M16 2v3"/><rect x="3" y="3" width="18" height="18" rx="2"/><path d="M3 9h18"/>`)
	iconCheck               = lazyIcon(`<path d="M20 6 9 17l-5-5"/>`)
	iconCheckCheck          = lazyIcon(`<path d="M18 6 7 17l-5-5"/><path d="m22 10-7.5 7.5L13 16"/>`)
	iconChevronDown         = lazyIcon(`<path d="m6 9 6 6 6-6"/>`)
	iconChevronLeft         = lazyIcon(`<path d="m15 18-6-6 6-6"/>`)
	iconChevronRight        = lazyIcon(`<path d="m9 18 6-6-6-6"/>`)
	iconChevronUp           = lazyIcon(`<path d="m18 15-6-6-6 6"/>`)
	iconChevronsLeft        = lazyIcon(`<path d="m11 17-5-5 5-5"/><path d="m18 17-5-5 5-5"/>`)
	iconChevronsRight       = lazyIcon(`<path d="m6 17 5-5-5-5"/><path d="m13 17 5-5-5-5"/>`)
	iconCircleArrowUp       = lazyIcon(`<circle cx="12" cy="12" r="10"/><path d="m16 12-4-4-4 4"/><path d="M12 16V8"/>`)
	iconCircleArrowUpMedium = lazyIconWithStroke("2", `<circle cx="12" cy="12" r="10"/><path d="m16 12-4-4-4 4"/><path d="M12 16V8"/>`)
	iconCircleCheck         = lazyIcon(`<circle cx="12" cy="12" r="10"/><path d="m16 9-5.5 5.5L8 12"/>`)
	iconCircleCheckMedium   = lazyIconWithStroke("2", `<circle cx="12" cy="12" r="10"/><path d="m16 9-5.5 5.5L8 12"/>`)
	iconCircleDashed        = lazyIcon(`<path d="M10.1 2.182a10 10 0 0 1 3.8 0"/><path d="M13.9 21.818a10 10 0 0 1-3.8 0"/><path d="M17.609 3.721a10 10 0 0 1 2.69 2.7"/><path d="M2.182 13.9a10 10 0 0 1 0-3.8"/><path d="M20.279 17.609a10 10 0 0 1-2.7 2.69"/><path d="M21.818 10.1a10 10 0 0 1 0 3.8"/><path d="M3.721 6.391a10 10 0 0 1 2.7-2.69"/><path d="M6.391 20.279a10 10 0 0 1-2.69-2.7"/>`)
	iconCircleX             = lazyIcon(`<circle cx="12" cy="12" r="10"/><path d="m15 9-6 6"/><path d="m9 9 6 6"/>`)
	iconCircleXMedium       = lazyIconWithStroke("2", `<circle cx="12" cy="12" r="10"/><path d="m15 9-6 6"/><path d="m9 9 6 6"/>`)
	iconCode                = lazyIcon(`<path d="m16 18 6-6-6-6"/><path d="m8 6-6 6 6 6"/>`)
	iconCommand             = lazyIcon(`<path d="M15 6v12a3 3 0 1 0 3-3H6a3 3 0 1 0 3 3V6a3 3 0 1 0-3 3h12a3 3 0 1 0-3-3"/>`)
	iconCopy                = lazyIcon(`<rect width="14" height="14" x="8" y="8" rx="2" ry="2"/><path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2"/>`)
	iconCornerDownLeft      = lazyIcon(`<path d="M20 4v7a4 4 0 0 1-4 4H4"/><path d="m9 10-5 5 5 5"/>`)
	iconDelete              = lazyIcon(`<path d="M10 5a2 2 0 0 0-1.344.519l-6.328 5.74a1 1 0 0 0 0 1.481l6.328 5.741A2 2 0 0 0 10 19h10a2 2 0 0 0 2-2V7a2 2 0 0 0-2-2z"/><path d="m12 9 6 6"/><path d="m18 9-6 6"/>`)
	iconExpand              = lazyIcon(`<path d="m15 15 6 6"/><path d="m15 9 6-6"/><path d="M21 16v5h-5"/><path d="M21 8V3h-5"/><path d="M3 16v5h5"/><path d="m3 21 6-6"/><path d="M3 8V3h5"/><path d="M9 9 3 3"/>`)
	iconExternalLink        = lazyIcon(`<path d="M15 3h6v6"/><path d="M10 14 21 3"/><path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/>`)
	iconFile                = lazyIcon(`<path d="M6 22a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h8a2.4 2.4 0 0 1 1.704.706l3.588 3.588A2.4 2.4 0 0 1 20 8v12a2 2 0 0 1-2 2z"/><path d="M14 2v5a1 1 0 0 0 1 1h5"/>`)
	iconFileText            = lazyIcon(`<path d="M6 22a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h8a2.4 2.4 0 0 1 1.704.706l3.588 3.588A2.4 2.4 0 0 1 20 8v12a2 2 0 0 1-2 2z"/><path d="M14 2v5a1 1 0 0 0 1 1h5"/><path d="M10 9H8"/><path d="M16 13H8"/><path d="M16 17H8"/>`)
	iconFolder              = lazyIcon(`<path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"/>`)
	iconFolderKanban        = lazyIcon(`<path d="M4 20h16a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.93a2 2 0 0 1-1.66-.9l-.82-1.2A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13c0 1.1.9 2 2 2Z"/><path d="M8 10v4"/><path d="M12 10v2"/><path d="M16 10v6"/>`)
	iconFolderPlus          = lazyIcon(`<path d="M12 10v6"/><path d="M9 13h6"/><path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"/>`)
	iconGrid2x2             = lazyIcon(`<path d="M12 3v18"/><path d="M3 12h18"/><rect x="3" y="3" width="18" height="18" rx="2"/>`)
	iconHeart               = lazyIcon(`<path d="M2 9.5a5.5 5.5 0 0 1 9.591-3.676.56.56 0 0 0 .818 0A5.49 5.49 0 0 1 22 9.5c0 2.29-1.5 4-3 5.5l-5.492 5.313a2 2 0 0 1-3 .019L5 15c-1.5-1.5-3-3.2-3-5.5"/>`)
	iconImage               = lazyIcon(`<rect width="18" height="18" x="3" y="3" rx="2" ry="2"/><circle cx="9" cy="9" r="2"/><path d="m21 15-3.086-3.086a2 2 0 0 0-2.828 0L6 21"/>`)
	iconInfo                = lazyIcon(`<circle cx="12" cy="12" r="10"/><path d="M12 16v-4"/><path d="M12 8h.01"/>`)
	iconInfoMedium          = lazyIconWithStroke("2", `<circle cx="12" cy="12" r="10"/><path d="M12 16v-4"/><path d="M12 8h.01"/>`)
	iconLayers              = lazyIcon(`<path d="M12.83 2.18a2 2 0 0 0-1.66 0L2.6 6.08a1 1 0 0 0 0 1.83l8.58 3.91a2 2 0 0 0 1.66 0l8.58-3.9a1 1 0 0 0 0-1.83z"/><path d="M2 12a1 1 0 0 0 .58.91l8.6 3.91a2 2 0 0 0 1.65 0l8.58-3.9A1 1 0 0 0 22 12"/><path d="M2 17a1 1 0 0 0 .58.91l8.6 3.91a2 2 0 0 0 1.65 0l8.58-3.9A1 1 0 0 0 22 17"/>`)
	iconLayoutGrid          = lazyIcon(`<rect width="7" height="7" x="3" y="3" rx="1"/><rect width="7" height="7" x="14" y="3" rx="1"/><rect width="7" height="7" x="14" y="14" rx="1"/><rect width="7" height="7" x="3" y="14" rx="1"/>`)
	iconMonitor             = lazyIcon(`<rect width="20" height="14" x="2" y="3" rx="2"/><line x1="8" x2="16" y1="21" y2="21"/><line x1="12" x2="12" y1="17" y2="21"/>`)
	iconMoon                = lazyIcon(`<path d="M20.985 12.486a9 9 0 1 1-9.473-9.472c.405-.022.617.46.402.803a6 6 0 0 0 8.268 8.268c.344-.215.825-.004.803.401"/>`)
	iconOption              = lazyIcon(`<path d="M14 3h7"/><path d="M3 3h5.28a1 1 0 0 1 .948.684l5.544 16.632a1 1 0 0 0 .949.684H21"/>`)
	iconPaperclip           = lazyIcon(`<path d="m16 6-8.414 8.586a2 2 0 0 0 2.829 2.829l8.414-8.586a4 4 0 1 0-5.657-5.657l-8.379 8.551a6 6 0 1 0 8.485 8.485l8.379-8.551"/>`)
	iconPencil              = lazyIcon(`<path d="M21.174 6.812a1 1 0 0 0-3.986-3.987L3.842 16.174a2 2 0 0 0-.5.83l-1.321 4.352a.5.5 0 0 0 .623.622l4.353-1.32a2 2 0 0 0 .83-.497z"/><path d="m15 5 4 4"/>`)
	iconPlus                = lazyIcon(`<path d="M5 12h14"/><path d="M12 5v14"/>`)
	iconRocket              = lazyIcon(`<path d="M12 15v5s3.03-.55 4-2c1.08-1.62 0-5 0-5"/><path d="M4.5 16.5c-1.5 1.26-2 5-2 5s3.74-.5 5-2c.71-.84.7-2.13-.09-2.91a2.18 2.18 0 0 0-2.91-.09"/><path d="M9 12a22 22 0 0 1 2-3.95A12.88 12.88 0 0 1 22 2c0 2.72-.78 7.5-6 11a22.4 22.4 0 0 1-4 2z"/><path d="M9 12H4s.55-3.03 2-4c1.62-1.08 5 .05 5 .05"/>`)
	iconRotateCcw           = lazyIcon(`<path d="M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8"/><path d="M3 3v5h5"/>`)
	iconRotateCw            = lazyIcon(`<path d="M21 12a9 9 0 1 1-9-9c2.52 0 4.93 1 6.74 2.74L21 8"/><path d="M21 3v5h-5"/>`)
	iconSearch              = lazyIcon(`<path d="m21 21-4.34-4.34"/><circle cx="11" cy="11" r="8"/>`)
	iconSettings            = lazyIcon(`<path d="M9.671 4.136a2.34 2.34 0 0 1 4.659 0 2.34 2.34 0 0 0 3.319 1.915 2.34 2.34 0 0 1 2.33 4.033 2.34 2.34 0 0 0 0 3.831 2.34 2.34 0 0 1-2.33 4.033 2.34 2.34 0 0 0-3.319 1.915 2.34 2.34 0 0 1-4.659 0 2.34 2.34 0 0 0-3.32-1.915 2.34 2.34 0 0 1-2.33-4.033 2.34 2.34 0 0 0 0-3.831A2.34 2.34 0 0 1 6.35 6.051a2.34 2.34 0 0 0 3.319-1.915"/><circle cx="12" cy="12" r="3"/>`)
	iconShrink              = lazyIcon(`<path d="m15 15 6 6m-6-6v4.8m0-4.8h4.8"/><path d="M9 19.8V15m0 0H4.2M9 15l-6 6"/><path d="M15 4.2V9m0 0h4.8M15 9l6-6"/><path d="M9 4.2V9m0 0H4.2M9 9 3 3"/>`)
	iconSpace               = lazyIcon(`<path d="M22 17v1c0 .5-.5 1-1 1H3c-.5 0-1-.5-1-1v-1"/>`)
	iconSparkles            = lazyIcon(`<path d="M11.017 2.814a1 1 0 0 1 1.966 0l1.051 5.558a2 2 0 0 0 1.594 1.594l5.558 1.051a1 1 0 0 1 0 1.966l-5.558 1.051a2 2 0 0 0-1.594 1.594l-1.051 5.558a1 1 0 0 1-1.966 0l-1.051-5.558a2 2 0 0 0-1.594-1.594l-5.558-1.051a1 1 0 0 1 0-1.966l5.558-1.051a2 2 0 0 0 1.594-1.594z"/><path d="M20 2v4"/><path d="M22 4h-4"/><circle cx="4" cy="20" r="2"/>`)
	iconSquareCheckBig      = lazyIcon(`<path d="M21 10.656V19a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h12.344"/><path d="m9 11 3 3L22 4"/>`)
	iconSquarePen           = lazyIcon(`<path d="M12 3H5a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"/><path d="M18.375 2.625a1 1 0 0 1 3 3l-9.013 9.014a2 2 0 0 1-.853.505l-2.873.84a.5.5 0 0 1-.62-.62l.84-2.873a2 2 0 0 1 .506-.852z"/>`)
	iconSun                 = lazyIcon(`<circle cx="12" cy="12" r="4"/><path d="M12 2v2"/><path d="M12 20v2"/><path d="m4.93 4.93 1.41 1.41"/><path d="m17.66 17.66 1.41 1.41"/><path d="M2 12h2"/><path d="M20 12h2"/><path d="m6.34 17.66-1.41 1.41"/><path d="m19.07 4.93-1.41 1.41"/>`)
	iconTarget              = lazyIcon(`<circle cx="12" cy="12" r="10"/><circle cx="12" cy="12" r="6"/><circle cx="12" cy="12" r="2"/>`)
	iconTerminal            = lazyIcon(`<path d="M12 19h8"/><path d="m4 17 6-6-6-6"/>`)
	iconTimer               = lazyIcon(`<line x1="10" x2="14" y1="2" y2="2"/><line x1="12" x2="15" y1="14" y2="11"/><circle cx="12" cy="14" r="8"/>`)
	iconTrash2              = lazyIcon(`<path d="M10 11v6"/><path d="M14 11v6"/><path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6"/><path d="M3 6h18"/><path d="M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/>`)
	iconTriangleAlert       = lazyIcon(`<path d="m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3"/><path d="M12 9v4"/><path d="M12 17h.01"/>`)
	iconTriangleAlertMedium = lazyIconWithStroke("2", `<path d="m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3"/><path d="M12 9v4"/><path d="M12 17h.01"/>`)
	iconUpload              = lazyIcon(`<path d="M12 3v12"/><path d="m17 8-5-5-5 5"/><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/>`)
	iconX                   = lazyIcon(`<path d="M18 6 6 18"/><path d="m6 6 12 12"/>`)
	iconXMedium             = lazyIconWithStroke("1.85", `<path d="M18 6 6 18"/><path d="m6 6 12 12"/>`)
	iconZoomIn              = lazyIcon(`<circle cx="11" cy="11" r="8"/><line x1="21" x2="16.65" y1="21" y2="16.65"/><line x1="11" x2="11" y1="8" y2="14"/><line x1="8" x2="14" y1="11" y2="11"/>`)
	iconZoomOut             = lazyIcon(`<circle cx="11" cy="11" r="8"/><line x1="21" x2="16.65" y1="21" y2="16.65"/><line x1="8" x2="14" y1="11" y2="11"/>`)
)
