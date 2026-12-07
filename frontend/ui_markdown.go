package frontend

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	mmd "github.com/egoist/mygo/ui/markdown"
)

func renderCodeBlock(c *ui.Context, tk *uiTokens, src, lang string) ui.Element {
	src = strings.TrimRight(strings.TrimLeft(src, "\r\n"), " \t\r\n")
	name, groupLabel := "Plaintext", "Code"
	if l := editor.LanguageNamed(lang); l != nil {
		name = l.Name
	}
	if lang != "" {
		groupLabel = "Code, " + name
	}
	root := ui.Column(c).AlignSelf(ui.Stretch).Radius(tk.BorderRadius).Clip().Background(tk.FillQuaternary).Role(ui.RoleGroup).Label(groupLabel)
	open := ui.Local(root, "open", func() bool { return true })
	root.Children(func() {
		col := ui.CollapsibleBase(c, open)
		ui.Row(c).AlignItems(ui.Center).Gap(4).Padding(4).AlignSelf(ui.Stretch).Children(func() {
			col.Trigger.Row().Grow(1).MinWidth(0).AlignSelf(ui.Stretch).AlignItems(ui.Center).PaddingX(8).Cursor(ui.CursorPointer).Label(name).Children(func() {
				ui.Text(c, name).FontSize(13).SingleLine().TextColor(tk.Text)
			})
			if uiActionIcon(c, iconCopy(), actionIconProps{Title: "Copy"}).Clicked() {
				c.WriteClipboard(src)
			}
			chevron, label := iconChevronDown(), "Collapse"
			if !*open {
				chevron, label = iconChevronRight(), "Expand"
			}
			if uiActionIcon(c, chevron, actionIconProps{}).Label(label).Clicked() {
				*open = !*open
			}
		})
		col.Panel(func() {
			ui.Column(c).AlignSelf(ui.Stretch).BorderWidth(1, 0, 0, 0).BorderColor(tk.BorderSecondary).Children(func() {
				ui.ScrollHorizontal(c).AlignSelf(ui.Stretch).Font("monospace").FontSize(12).LineHeight(1.7).TabSize(4).Children(func() {
					ui.Column(c).Padding(14).Shrink(0).Children(func() { ui.Text(c, src).NoWrap().TextColor(tk.Text) })
				})
			})
		})
	})
	return root
}

func uiMarkdown(c *ui.Context, src string) ui.Element {
	var md ui.Element
	ui.Column(c).AlignSelf(ui.Stretch).Children(func() {
		md = mmd.View(c, src, &mmd.Options{
			CodeBlock: func(c *ui.Context, b *mmd.CodeBlockView) { renderCodeBlock(c, tokensOf(c), b.Code(), b.Language) },
		})
	})
	return md
}
