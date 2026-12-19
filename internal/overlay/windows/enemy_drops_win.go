//go:build windows

package windows

import (
	"corvin101/assets"
	"corvin101/internal/data/drops"
	"corvin101/internal/data/enemies"
	"corvin101/internal/i18n"
	"corvin101/internal/overlay/theme"
	"corvin101/internal/overlay/widget"
	"fmt"
	"log"
	"slices"
	"strings"
	"sync"
	"unsafe"
)

var itemIcons = sync.OnceValue(func() map[string]*schoolIcon {
	icons := make(map[string]*schoolIcon)
	for _, key := range append([]string{"gold", "event"}, itemCategories[:]...) {
		filename := key
		if key == "music_scrolls" {
			filename = "music_scroll"
		}
		file, err := assets.Items.Open("items/" + filename + ".png")
		if err != nil {
			continue
		}
		icon, err := decodeIcon(file)
		file.Close()
		if err != nil {
			log.Printf("[overlay] item icon %s: %v", key, err)
			continue
		}
		icons[key] = icon
	}
	return icons
})

type dropTab struct {
	category drops.Category
	bounds   widget.Rect
}

func layoutDropTabs(bounds widget.Rect, top, rowHeight int32, categories []drops.Category) []dropTab {
	var tabs []dropTab
	left := bounds.Left
	add := func(category drops.Category) {
		tabWidth := rowHeight
		if itemIcons()[category.Key] == nil {
			tabWidth = rowHeight * 4
		}
		tabWidth = min(tabWidth, bounds.Width())
		if left > bounds.Left && left+tabWidth > bounds.Right {
			left = bounds.Left
			top += rowHeight + 8
		}
		tabs = append(tabs, dropTab{category, widget.Rect{Left: left, Top: top, Right: left + tabWidth, Bottom: top + rowHeight}})
		left += tabWidth + 14
	}
	primary := [...]string{"treasurecards", "reagents", "spellements"}
	for _, key := range primary {
		for _, category := range categories {
			if category.Key == key && len(category.Items) > 0 {
				add(category)
			}
		}
	}
	for _, category := range categories {
		if len(category.Items) > 0 && category.Key != "jewels" && !slices.Contains(primary[:], category.Key) {
			add(category)
		}
	}
	for _, category := range categories {
		if category.Key == "jewels" && len(category.Items) > 0 {
			add(category)
		}
	}
	return tabs
}

func drawEnemyDrops(hdc uintptr, pixels unsafe.Pointer, width, height int32, bounds widget.Rect, top, fontSize int32, enemy enemies.EnemyInfo, selected string, scroll int, cursor widget.Point) int {
	rowHeight := max(int32(26), fontSize*2)
	if enemy.DropsUnavailable {
		line := bounds
		line.Top = top
		line.Bottom = top + rowHeight
		if line.Bottom <= bounds.Bottom {
			drawPanelLine(hdc, pixels, width, height, line, i18n.Text("drops.unavailable"), fontSize)
		}
		return 0
	}
	if len(enemy.DropCategories) == 0 {
		line := bounds
		line.Top = top
		line.Bottom = top + rowHeight
		if line.Bottom <= bounds.Bottom {
			drawPanelLine(hdc, pixels, width, height, line, i18n.Text("drops.empty"), fontSize)
		}
		return 0
	}
	for _, category := range enemy.DropCategories {
		if category.Gold == nil {
			continue
		}
		line := widget.Rect{Left: bounds.Left, Top: top, Right: bounds.Right, Bottom: top + rowHeight}
		if line.Bottom > bounds.Bottom {
			return 0
		}
		iconSize := rowHeight - 2
		drawIconImage(pixels, width, height, itemIcons()["gold"], line.Left+iconSize/2, top, iconSize)
		line.Left += iconSize + 8
		text := fmt.Sprintf("%d–%d", category.Gold.Min, category.Gold.Max)
		if category.Gold.Min == category.Gold.Max {
			text = fmt.Sprintf("%d", category.Gold.Min)
		}
		drawBestiaryText(hdc, pixels, width, height, line, text, fontSize+3, false)
		top += rowHeight + fontSize/2
	}
	tabs := layoutDropTabs(bounds, top, rowHeight, enemy.DropCategories)
	if len(tabs) == 0 {
		return 0
	}
	if !slices.ContainsFunc(tabs, func(tab dropTab) bool { return tab.category.Key == selected }) {
		selected = tabs[0].category.Key
	}
	for _, tab := range tabs {
		button := tab.bounds
		if button.Bottom > bounds.Bottom {
			break
		}
		if icon := itemIcons()[tab.category.Key]; icon != nil {
			drawIconImage(pixels, width, height, icon, (button.Left+button.Right)/2, button.Top+2, rowHeight-4)
		} else {
			drawPanelLine(hdc, pixels, width, height, button, tab.category.Name, fontSize)
		}
		if selected == tab.category.Key {
			fillPanelRect(pixels, width, height, widget.Rect{Left: button.Left, Right: button.Right, Top: button.Bottom, Bottom: button.Bottom + 2}, 0xffd3ad55)
		}
	}
	top = tabs[len(tabs)-1].bounds.Bottom + 8
	fillPanelRect(pixels, width, height, widget.Rect{Left: bounds.Left, Right: bounds.Right, Top: top - 4, Bottom: top - 3}, 0xff6f563a)
	for _, category := range enemy.DropCategories {
		if category.Key != selected {
			continue
		}
		rows := int((bounds.Bottom - top) / rowHeight)
		if rows <= 0 {
			return 0
		}
		maxScroll := max(0, len(category.Items)-rows)
		scroll = min(scroll, maxScroll)
		right := bounds.Right
		if maxScroll > 0 {
			trackHeight := int32(rows) * rowHeight
			track := widget.Rect{Left: right - 2, Right: right, Top: top, Bottom: top + trackHeight}
			fillPanelRect(pixels, width, height, track, 0xff403744)
			thumbHeight := max(12, trackHeight*int32(rows)/int32(len(category.Items)))
			track.Top += int32(scroll) * (trackHeight - thumbHeight) / int32(maxScroll)
			track.Bottom = track.Top + thumbHeight
			fillPanelRect(pixels, width, height, track, 0xffa38a54)
			right -= 8
		}
		var hovered widget.Rect
		for _, item := range category.Items[scroll:min(scroll+rows, len(category.Items))] {
			line := widget.Rect{Left: bounds.Left + 6, Top: top, Right: right, Bottom: top + rowHeight}
			if icon := drawDropItem(hdc, pixels, width, height, line, item, fontSize); icon.Contains(cursor) {
				hovered = icon
			}
			top += rowHeight
		}
		if hovered.Width() > 0 {
			drawDropEventTooltip(hdc, pixels, width, height, bounds, hovered, fontSize)
		}
		return maxScroll
	}
	drawPanelLine(hdc, pixels, width, height, widget.Rect{Left: bounds.Left + 6, Right: bounds.Right, Top: top, Bottom: top + rowHeight}, i18n.Text("drops.empty"), fontSize)
	return 0
}

func drawDropSource(hdc uintptr, pixels unsafe.Pointer, width, height int32, bounds widget.Rect, top, fontSize int32, enemy enemies.EnemyInfo, source enemies.CheatEnemyReference) []strategyEnemyLink {
	rowHeight := max(int32(26), fontSize*2)
	for _, category := range enemy.DropCategories {
		if category.Gold != nil {
			top += rowHeight + fontSize/2
		}
	}
	text := i18n.Text("drops.source", "{source}")
	textWidth := panelTextWidth(hdc, i18n.Text("drops.source", source.Label), fontSize)
	if len(source.Schools) > 0 {
		textWidth += panelTextWidth(hdc, " ()", fontSize) + int32(len(source.Schools))*(fontSize+6)
	}
	// Reserve the icon buttons on the left and align the reference on the right.
	left := bounds.Left
	for _, tab := range layoutDropTabs(bounds, top, rowHeight, enemy.DropCategories) {
		if tab.bounds.Top == top {
			left = max(left, tab.bounds.Right+8)
		}
	}
	bounds.Left = max(left, bounds.Right-textWidth-8)
	bounds.Top, bounds.Bottom = top, min(bounds.Bottom, top+rowHeight)
	if bounds.Width() < textWidth+4 {
		return nil
	}
	_, links := drawStrategyParagraph(hdc, pixels, width, height, bounds, top, fontSize, enemies.CheatNote{
		Text: text, Enemies: []enemies.CheatEnemyReference{source},
	})
	return links
}

func drawDropItem(hdc uintptr, pixels unsafe.Pointer, width, height int32, line widget.Rect, item drops.Item, fontSize int32) widget.Rect {
	if item.Rolls > 0 {
		value := float64(item.Total) / float64(item.Rolls)
		format := "drops.average"
		if item.Total < item.Rolls {
			value *= 100
			format = "drops.percent"
		}
		mean := fmt.Sprintf("%.2f", value)
		mean = strings.TrimRight(strings.TrimRight(mean, "0"), ".")
		rate := i18n.Text(format, strings.ReplaceAll(mean, ".", i18n.Text("number.decimal")))
		rollUnit := i18n.Text("drops.rolls")
		if item.Rolls == 1 {
			rollUnit = i18n.Text("drops.roll")
		}
		rolls := fmt.Sprintf(" · %d %s", item.Rolls, rollUnit)
		statsSize := max(int32(10), fontSize-2)
		sample := line
		sample.Right -= 6
		sample.Left = max(line.Left, sample.Right-panelTextWidth(hdc, rolls, statsSize)-2)
		average := sample
		average.Right = sample.Left
		average.Left = max(line.Left, average.Right-panelTextWidth(hdc, rate, statsSize)-2)
		drawPanelTextColor(hdc, pixels, width, height, average, rate, statsSize, theme.UIFontFamily, theme.RGB{R: 245, G: 220, B: 160})
		drawPanelTextColor(hdc, pixels, width, height, sample, rolls, statsSize, theme.UIFontFamily, theme.RGB{R: 175, G: 173, B: 180})
		line.Right = max(line.Left, average.Left-10)
	}
	var eventBounds widget.Rect
	if icon := itemIcons()["event"]; item.Event && icon != nil {
		size := min(line.Height()-4, fontSize+5)
		if line.Width() > size+6 {
			line.Right -= size + 6
			left := min(line.Right, line.Left+panelTextWidth(hdc, item.Name, fontSize)) + 6
			top := (line.Top + line.Bottom - size) / 2
			eventBounds = widget.Rect{Left: left, Right: left + size, Top: top, Bottom: top + size}
			drawIconImage(pixels, width, height, icon, left+size/2, top, size)
		}
	}
	drawPanelLine(hdc, pixels, width, height, line, item.Name, fontSize)
	return eventBounds
}

func drawDropEventTooltip(hdc uintptr, pixels unsafe.Pointer, width, height int32, bounds, icon widget.Rect, fontSize int32) {
	text := i18n.Text("drops.event_only")
	fontSize = max(10, fontSize-2)
	labelWidth := min(bounds.Width(), panelTextWidth(hdc, text, fontSize)+16)
	lineHeight := fontSize + 6
	labelHeight := 2*lineHeight + 10
	top := icon.Bottom + 4
	if top+labelHeight > bounds.Bottom {
		top = max(bounds.Top, icon.Top-labelHeight-4)
	}
	left := max(bounds.Left, min(icon.Left, bounds.Right-labelWidth))
	label := widget.Rect{Left: left, Right: left + labelWidth, Top: top, Bottom: min(bounds.Bottom, top+labelHeight)}
	fillPanelRect(pixels, width, height, label, 0xff241832)
	panelRule(pixels, width, height, label, 0xff826642)
	label = panelInset(label, 6)
	drawWrappedCheatText(hdc, pixels, width, height, label, label.Top, fontSize, text, theme.RGB{R: 235, G: 219, B: 180})
}

// Caller holds w.mu. Match the detail header and optional gold row.
func (w *Window) dropCategoryAtLocked(p widget.Point) string {
	if !w.detailDrops || w.selectedEnemy == "" {
		return ""
	}
	_, bounds := enemyPanelColumns(w.width, w.height)
	bounds = panelInset(bounds, max(10, w.height/60))
	fontSize := max(int32(12), min(w.width, w.height)/50)
	rowHeight := max(int32(26), fontSize*2)
	top := bounds.Top + fontSize*5
	for _, enemy := range w.panelEntriesLocked() {
		if enemy.Key != w.selectedEnemy {
			continue
		}
		if enemy.DropsUnavailable || len(enemy.DropCategories) == 0 {
			return ""
		}
		for _, category := range enemy.DropCategories {
			if category.Gold != nil {
				top += rowHeight + fontSize/2
			}
		}
		for _, tab := range layoutDropTabs(bounds, top, rowHeight, enemy.DropCategories) {
			if tab.bounds.Contains(p) {
				return tab.category.Key
			}
		}
		break
	}
	return ""
}
