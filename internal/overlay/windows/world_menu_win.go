//go:build windows

package windows

import (
	"context"
	"corvin101/assets"
	"corvin101/internal/i18n"
	"maps"
	"slices"
	"strings"
	"sync"
	"unsafe"

	"corvin101/internal/data/zones"
	"corvin101/internal/overlay/theme"
	"corvin101/internal/overlay/widget"
	"golang.org/x/sys/windows"
)

func panelBounds(width, height int32) widget.Rect {
	return (widget.Placement{Anchor: widget.AnchorCenter, X: 0.5, Y: 0.5, Width: max(1, width*7/10), Height: max(1, height*7/10)}).Bounds(widget.Viewport{Width: width, Height: height})
}

func (w *Window) loadPanelWorlds(ctx context.Context) {
	if w.worldRepository == nil {
		return
	}
	w.mu.Lock()
	w.worldMenuStatus = i18n.Text("worlds.loading")
	w.mu.Unlock()
	worlds, err := w.worldRepository.ListWorlds(ctx)
	worlds = slices.DeleteFunc(worlds, func(world zones.WorldInfo) bool {
		return world.Type != "main" && world.Type != "side"
	})
	w.mu.Lock()
	w.panelWorlds = worlds
	w.worldMenuStatus = i18n.Text("worlds.empty")
	if err != nil {
		w.worldMenuStatus = i18n.Text("worlds.error")
	}
	w.mu.Unlock()
	w.render()
}

type worldTile struct {
	world  zones.WorldInfo
	bounds widget.Rect
}

func worldMenuLabelHeight(bounds widget.Rect) int32 {
	return max(20, bounds.Height()/28)
}

func worldTiles(bounds widget.Rect, top int32, worlds []zones.WorldInfo) []worldTile {
	columns := make(map[int][]zones.WorldInfo)
	var side []zones.WorldInfo
	mainRows := 0
	// ListWorlds supplies the configured order within each group.
	for _, world := range worlds {
		switch world.Type {
		case "main":
			columns[world.Arc] = append(columns[world.Arc], world)
			mainRows = max(mainRows, len(columns[world.Arc]))
		case "side":
			side = append(side, world)
		}
	}
	arcs := slices.Sorted(maps.Keys(columns))
	if len(arcs) > 0 && arcs[0] == 0 {
		arcs = append(arcs[1:], 0)
	}
	rows := mainRows
	if len(side) > 0 {
		rows++
	}
	if rows == 0 {
		return nil
	}
	padding := max(int32(8), bounds.Width()/80)
	gap := max(int32(6), bounds.Height()/65)
	footer := max(int32(24), bounds.Height()/20)
	labelHeight := worldMenuLabelHeight(bounds)
	if mainRows > 0 {
		top += labelHeight
	}
	sideGap := int32(0)
	if len(side) > 0 {
		sideGap = 2 * gap
	}
	stride := (bounds.Width() - 2*padding) / int32(max(len(arcs), len(side)))
	rowHeight := (bounds.Bottom - top - footer - sideGap) / int32(rows)
	size := min(108, stride-gap, (rowHeight-gap)*9/10)
	if size <= 0 {
		return nil
	}

	tiles := make([]worldTile, 0, len(worlds))
	add := func(world zones.WorldInfo, x, y int32) {
		tiles = append(tiles, worldTile{world, widget.Rect{Left: x, Top: y, Right: x + size, Bottom: y + size}})
	}
	center := (bounds.Left + bounds.Right) / 2
	for i, arc := range arcs {
		left := center - (int32(len(arcs)-1)*stride+size)/2 + int32(i)*stride
		for row, world := range columns[arc] {
			add(world, left, top+int32(row)*(size+gap))
		}
	}
	left := center - (int32(len(side)-1)*stride+size)/2
	for i, world := range side {
		add(world, left+int32(i)*stride, top+int32(mainRows)*(size+gap)+sideGap)
	}
	return tiles
}

var worldImages = sync.OnceValue(func() map[string]*schoolIcon {
	images := make(map[string]*schoolIcon)
	files, _ := assets.Worlds.ReadDir("worlds")
	for _, entry := range files {
		file, err := assets.Worlds.Open("worlds/" + entry.Name())
		if err != nil {
			continue
		}
		icon, err := decodeIcon(file)
		file.Close()
		if err == nil {
			images[strings.TrimSuffix(entry.Name(), ".png")] = icon
		}
	}
	return images
})

// Caller holds w.mu.
func (w *Window) worldAtLocked(p widget.Point) string {
	if !w.panelOpen || !w.worldMenuOpen || w.itemsOpen {
		return ""
	}
	bounds := panelBounds(w.width, w.height)
	for _, tile := range worldTiles(bounds, worldPickerBounds(w.width, w.height).Bottom+6, w.panelWorlds) {
		if tile.bounds.Contains(p) {
			return tile.world.Key
		}
	}
	return ""
}

func (w *Window) drawWorldMenu(hdc uintptr, pixels unsafe.Pointer, width, height int32, bounds widget.Rect, top int32) {
	w.mu.RLock()
	worlds, selected, status, cursor := w.panelWorlds, w.panelWorld, w.worldMenuStatus, w.cursor
	w.mu.RUnlock()
	if len(worlds) == 0 {
		body := bounds
		body.Top = top
		drawPanelLine(hdc, pixels, width, height, body, status, max(12, height/50))
		return
	}
	fontSize := max(int32(12), min(width, height)/48)
	images := worldImages()
	hovered := ""
	var hoverTile widget.Rect
	labelHeight := worldMenuLabelHeight(bounds)
	seenArcs := make(map[int]bool)
	headingFont := max(14, height/55)
	sideRuleDrawn := false
	for _, tile := range worldTiles(bounds, top, worlds) {
		cell, world := tile.bounds, tile.world
		hover := cell.Contains(cursor)
		centerX := (cell.Left + cell.Right) / 2
		if world.Type == "main" && world.Arc > 0 && !seenArcs[world.Arc] {
			seenArcs[world.Arc] = true
			label := i18n.Text("worlds.arc", world.Arc)
			labelWidth := panelFontTextWidth(hdc, label, headingFont, theme.DisplayFontFamily)
			line := widget.Rect{Left: centerX - labelWidth/2, Right: centerX + labelWidth/2 + 4, Top: cell.Top - labelHeight, Bottom: cell.Top}
			drawBestiaryText(hdc, pixels, width, height, line, label, headingFont, false)
		}
		if world.Type == "side" && !sideRuleDrawn {
			sideRuleDrawn = true
			ruleY := cell.Top - max(int32(6), bounds.Height()/65)
			rule := widget.Rect{Left: bounds.Left + max(8, bounds.Width()/80), Right: bounds.Right - max(8, bounds.Width()/80), Top: ruleY, Bottom: ruleY + 1}
			fillPanelRect(pixels, width, height, rule, 0xff69533c)
		}
		if world.Key == selected {
			drawWorldGlow(pixels, width, height, cell, 160)
		} else if hover {
			drawWorldGlow(pixels, width, height, cell, 80)
		}
		if icon := images[world.Image]; icon != nil {
			drawIconImage(pixels, width, height, icon, centerX, cell.Top+3, cell.Width()-6)
		} else {
			cell.Left += 4
			cell.Right -= 4
			drawPanelLine(hdc, pixels, width, height, cell, world.Name, min(fontSize, max(8, cell.Width()/8)))
		}
		if hover {
			hovered = world.Name
			hoverTile = tile.bounds
		}
	}
	if hovered != "" {
		labelWidth := min(bounds.Width()-16, panelTextWidth(hdc, hovered, fontSize)+18)
		labelHeight := fontSize + 10
		left := hoverTile.Right + 7
		if left+labelWidth > bounds.Right-8 {
			left = hoverTile.Left - 7 - labelWidth
		}
		left = max(bounds.Left+8, left)
		top := (hoverTile.Top + hoverTile.Bottom - labelHeight) / 2
		label := widget.Rect{Left: left, Right: left + labelWidth, Top: top, Bottom: top + labelHeight}
		fillPanelRect(pixels, width, height, label, 0xff241832)
		panelRule(pixels, width, height, label, 0xff826642)
		label.Left += 9
		label.Right -= 9
		drawPanelLine(hdc, pixels, width, height, label, hovered, fontSize)
	}

}

func drawWorldGlow(pixels unsafe.Pointer, width, height int32, cell widget.Rect, strength float64) {
	buffer := unsafe.Slice((*uint32)(pixels), int(width)*int(height))
	cx, cy := (cell.Left+cell.Right)/2, (cell.Top+cell.Bottom)/2
	radius := max(int32(1), cell.Width()/2+cell.Width()/8)
	radiusSquared := float64(radius * radius)
	for y := max(0, cy-radius); y < min(height, cy+radius); y++ {
		for x := max(0, cx-radius); x < min(width, cx+radius); x++ {
			dx, dy := x-cx, y-cy
			falloff := 1 - float64(dx*dx+dy*dy)/radiusSquared
			if falloff > 0 {
				alpha := uint32(strength * falloff * falloff)
				index := int(y)*int(width) + int(x)
				buffer[index] = alphaBlendPixel(buffer[index], alpha<<24|0xffcd69)
			}
		}
	}
}

func (w *Window) clickPanel(p widget.Point) {
	if w.clickPanelTab(p) || w.clickSearch(p) || w.clickItemPanel(p) {
		return
	}
	w.deactivateSearch(true)
	w.mu.Lock()
	if !w.panelOpen {
		w.mu.Unlock()
		return
	}
	if w.worldHeader.Contains(p) {
		w.worldMenuOpen = !w.worldMenuOpen
		w.mu.Unlock()
		w.render()
		return
	}
	if index := w.modeButtonAtLocked(p); index >= 0 {
		mode := "standard"
		if index == 1 {
			mode = "challenge"
		}
		w.setPanelModeLocked(mode)
		w.mu.Unlock()
		w.render()
		return
	}
	if link := w.strategyLinkAtLocked(p); link != nil {
		family, mode := link.Family, link.Mode
		if link.Head != "" {
			if w.encounterHeads == nil {
				w.encounterHeads = map[string]string{}
			}
			w.encounterHeads[family] = link.Head
		}
		w.selectedEnemy = family
		if w.enemyModes == nil {
			w.enemyModes = map[string]string{}
		}
		w.enemyModes[family] = mode
		w.searchQuery = ""
		w.detailCheats = false
		w.dropCategory = ""
		w.strategyLinks = nil
		w.cheatScroll = 0
		w.panelPage = 0
		for i, e := range w.panelEntriesLocked() {
			if e.Key == family {
				w.panelPage = i / panelRows(w.height)
				break
			}
		}
		w.mu.Unlock()
		w.render()
		return
	}
	if head := w.headButtonAtLocked(p); head != "" {
		if w.encounterHeads == nil {
			w.encounterHeads = map[string]string{}
		}
		w.encounterHeads[w.selectedEnemy] = head
		for _, entry := range w.modeEntriesLocked() {
			if entry.Key == w.selectedEnemy {
				for _, member := range entry.Heads {
					if member.Key == head && member.VariantOf != "" {
						w.encounterHeads[w.selectedEnemy] = member.VariantOf
					}
				}
			}
		}
		w.mu.Unlock()
		w.render()
		return
	}
	selected := ""
	if w.worldMenuOpen {
		selected = w.worldAtLocked(p)
		w.worldMenuOpen = false
	} else {
		if w.panelLoading {
			w.mu.Unlock()
			return
		}
		if tab := w.detailTabAtLocked(p); tab >= 0 {
			w.detailDrops = tab == 1
			w.detailCheats = tab == 2
			w.mu.Unlock()
			w.render()
			return
		}
		if category := w.dropCategoryAtLocked(p); category != "" {
			w.dropCategory = category
			w.mu.Unlock()
			w.render()
			return
		}
		entries := w.panelEntriesLocked()
		rows := panelRows(w.height)
		page := min(w.panelPage, max(0, (len(entries)-1)/rows))
		list, _ := enemyPanelColumns(w.width, w.height)
		for i := page * rows; i < min(len(entries), (page+1)*rows); i++ {
			if enemyPanelRow(list, w.height, i-page*rows).Contains(p) {
				if w.selectedEnemy != entries[i].Key {
					w.detailDrops = false
					w.detailCheats = false
					w.cheatScroll = 0
					w.cheatScrollMax = 0
					w.cheatWheelDelta = 0
					w.dropCategory = ""
				}
				w.selectedEnemy = entries[i].Key
				break
			}
		}
	}
	w.mu.Unlock()
	if selected != "" {
		w.selectPanelWorld(selected)
	}
	w.render()
}

// Only the open panel receives mouse clicks. Keep the game focused.
func (w *Window) setPanelMouseInput() {
	w.mu.RLock()
	hwnd := w.hwnd
	w.mu.RUnlock()
	if hwnd != 0 {
		user32.NewProc("PostMessageW").Call(uintptr(hwnd), wmPanelInput, 0, 0)
	}
}

func (w *Window) applyPanelMouseInput() {
	w.mu.RLock()
	hwnd := w.hwnd
	open := w.panelOpen
	searchActive := w.searchActive
	w.mu.RUnlock()
	style := uintptr(wsExToolWindow | wsExLayered | wsExNoActivate)
	if searchActive {
		style &^= wsExNoActivate
	}
	if !open {
		style |= wsExTransparent
	}
	index := int32(-20) // GWL_EXSTYLE
	user32.NewProc("SetWindowLongPtrW").Call(uintptr(hwnd), uintptr(index), style)
}

func panelTextWidth(hdc uintptr, text string, fontSize int32) int32 {
	return panelFontTextWidth(hdc, text, fontSize, theme.UIFontFamily)
}

func panelFontTextWidth(hdc uintptr, text string, fontSize int32, family string) int32 {
	name, _ := windows.UTF16PtrFromString(family)
	font, _, _ := procCreateFontW.Call(uintptr(-fontSize), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(name)))
	if font == 0 {
		return int32(len([]rune(text))) * fontSize / 2
	}
	defer procDeleteObject.Call(font)
	old, _, _ := procSelectObject.Call(hdc, font)
	defer procSelectObject.Call(hdc, old)
	value, err := windows.UTF16FromString(text)
	if err != nil {
		return 0
	}
	area := rect{}
	procDrawTextW.Call(hdc, uintptr(unsafe.Pointer(&value[0])), uintptr(len(value)-1), uintptr(unsafe.Pointer(&area)), dtSingleLine|0x400|0x800)
	return area.Right - area.Left
}
