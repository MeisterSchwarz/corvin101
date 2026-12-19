//go:build windows

package windows

import (
	"context"
	"corvin101/internal/i18n"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"sort"
	"strings"
	"time"
	"unsafe"

	"corvin101/internal/data/enemies"
	"corvin101/internal/data/zones"
	"corvin101/internal/overlay/theme"
	"corvin101/internal/overlay/widget"
	"golang.org/x/sys/windows"
)

func (w *Window) updatePanelWorld(zoneKey string) {
	world := zones.WorldKey(zoneKey)
	w.mu.RLock()
	previous := zones.WorldKey(w.panelZone)
	w.mu.RUnlock()
	w.mu.Lock()
	if w.panelZone != zoneKey {
		w.panelPage = 0
		w.panelZone = zoneKey
		if w.panelWorld == world {
			w.autoPanelModeLocked()
		}
	}
	w.panelZone = zoneKey
	w.mu.Unlock()
	if previous == world {
		return
	}
	w.selectPanelWorld(world)
}

func (w *Window) selectPanelWorld(world string) {
	w.mu.RLock()
	itemsOpen := w.itemsOpen
	w.mu.RUnlock()
	if !itemsOpen {
		w.deactivateSearch(true)
	}
	w.mu.Lock()
	w.worldMenuOpen = false
	if world == w.panelWorld && !w.panelLoadFailed {
		w.autoPanelModeLocked()
		w.mu.Unlock()
		return
	}
	w.panelWorld, w.panelPage = world, 0
	w.panelLoadGeneration++
	generation := w.panelLoadGeneration
	w.panelLoading = false
	w.panelWheelDelta = 0
	w.panelCombatIDs = combatEnemyIDs(w.lastSnapshot, world)
	w.selectedEnemy = ""
	w.detailDrops = false
	w.detailCheats = false
	w.cheatScroll = 0
	w.cheatScrollMax = 0
	w.cheatWheelDelta = 0
	w.searchQuery = ""
	w.panelLoadFailed = false
	w.panelEnemies = nil
	w.panelStatus = i18n.Text("world.waiting")
	if world == "" || w.panelRepository == nil {
		w.mu.Unlock()
		return
	}
	if entries, cached := w.panelRepository.CachedWorld(world); cached {
		w.panelEnemies = entries
		w.autoPanelModeLocked()
		w.panelStatus = i18n.Text("enemies.empty")
		w.mu.Unlock()
		w.render()
		return
	}
	w.panelStatus = i18n.Text("enemies.loading")
	w.panelLoading = true
	w.panelLoadStarted = time.Now()
	w.mu.Unlock()
	go func() {
		entries, err := w.panelRepository.ListWorld(context.Background(), world)
		w.mu.Lock()
		if w.panelWorld != world || w.panelLoadGeneration != generation {
			w.mu.Unlock()
			return
		}
		w.panelEnemies = entries
		w.autoPanelModeLocked()
		w.panelLoading = false
		w.panelLoadFailed = err != nil
		w.panelStatus = i18n.Text("enemies.empty")
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				w.panelStatus = i18n.Text("enemies.missing")
			} else {
				w.panelStatus = i18n.Text("enemies.error")
			}
			log.Printf("[overlay] load enemies for %s: %v", world, err)
		}
		w.mu.Unlock()
		w.render()
	}()
}

func panelRows(height int32) int {
	return max(1, int((height*7/10-height/6-2*(searchHeight(height)+6)-6+height/40)/max(44, height/20)))
}

func worldPickerBounds(width, height int32) widget.Rect {
	search := searchBounds(width, height)
	search.Bottom = search.Top - 6
	search.Top = search.Bottom - searchHeight(height)
	return search
}

func (w *Window) drawEnemyPanel(hdc uintptr, pixels unsafe.Pointer, width, height int32) {
	w.mu.RLock()
	world, entries, status, page := w.panelWorld, w.panelEnemies, w.panelStatus, w.panelPage
	total := len(w.modeEntriesLocked())
	location := w.currentPanelLocationLocked()
	entries = w.panelEntriesLocked()
	selected := w.selectedEnemy
	combatIDs := w.panelCombatIDs
	loading, started := w.panelLoading, w.panelLoadStarted
	w.mu.RUnlock()
	if world == "" {
		world = i18n.Text("world.unknown")
		status = i18n.Text("world.waiting")
	}
	bounds := panelBounds(width, height)
	drawBestiaryFrame(pixels, width, height, bounds)
	scale := float64(min(width, height)) / 1080
	title := worldPickerBounds(width, height)
	titleSize := max(int32(16), int32(27*scale))
	worldImage := strings.ToLower(world)
	w.mu.RLock()
	menuOpen := w.worldMenuOpen
	for _, option := range w.panelWorlds {
		if option.Key == world {
			world = option.Name
			worldImage = option.Image
			break
		}
	}
	w.mu.RUnlock()
	label := fmt.Sprintf("%s (%d)", world, total)
	textLeft := title.Left
	if icon := worldImages()[worldImage]; icon != nil {
		size := title.Height() - 2
		drawIconImage(pixels, width, height, icon, title.Left+size/2, title.Top+1, size)
		textLeft += size + 8
	}
	// Measure with the same font used by drawPanelLine so the arrow follows the count.
	textWidth := panelFontTextWidth(hdc, label, titleSize, theme.DisplayFontFamily)
	title.Right = min(title.Right, textLeft+textWidth+titleSize+8)
	textBounds := title
	textBounds.Left = textLeft
	textBounds.Right -= titleSize
	drawBestiaryText(hdc, pixels, width, height, textBounds, label, titleSize, true)
	drawWorldArrow(pixels, width, height, textBounds.Right+10, (title.Top+title.Bottom)/2-titleSize/8, max(8, titleSize/3), menuOpen)
	w.mu.Lock()
	w.worldHeader = title
	w.mu.Unlock()
	if menuOpen {
		w.drawWorldMenu(hdc, pixels, width, height, bounds, title.Bottom+6)
		return
	}
	if loading {
		drawEnemyLoading(hdc, pixels, width, height, bounds, started)
		return
	}
	w.drawSearch(hdc, pixels, width, height)
	rows := panelRows(height)
	pages := max(1, (len(entries)+rows-1)/rows)
	page = min(page, pages-1)
	list, details := enemyPanelColumns(width, height)
	card := details
	panelGradient(pixels, width, height, card, [3]int32{25, 16, 38}, 7, true)
	panelRule(pixels, width, height, card, 0xff69533c)
	details = panelInset(details, max(10, height/60))
	if len(entries) == 0 {
		body := list
		body.Bottom = body.Top + max(32, height/20)
		if total > 0 {
			status = i18n.Text("search.empty")
		}
		drawPanelLine(hdc, pixels, width, height, body, status, max(12, height/60))
	}
	for i := page * rows; i < min(len(entries), (page+1)*rows); i++ {
		row := enemyPanelRow(list, height, i-page*rows)
		if entries[i].Key == selected {
			marker := widget.Rect{Left: row.Left, Right: row.Left + 2, Top: row.Top + 7, Bottom: row.Bottom - 7}
			fillPanelRect(pixels, width, height, marker, 0xffc7a361)
		}
		if i+1 < len(entries) {
			color := uint32(0)
			if entries[i].InCombat(combatIDs) && !entries[i+1].InCombat(combatIDs) {
				color = 0xffb96c50
			} else if !entries[i].InCombat(combatIDs) && enemyInLocation(entries[i], location) && !entries[i+1].InCombat(combatIDs) && !enemyInLocation(entries[i+1], location) {
				color = 0xff648bb3
			}
			if color != 0 {
				fillPanelRect(pixels, width, height, widget.Rect{Left: row.Left, Right: row.Right, Top: row.Bottom - 2, Bottom: row.Bottom}, color)
			}
		}
		row.Left += 10
		name := entries[i].Name
		if entries[i].InCombat(combatIDs) {
			name = "⚔ " + name
		}
		drawEnemyListName(hdc, pixels, width, height, row, name, entries[i].Schools, max(12, int32(18*scale)))
	}
	separator := details
	separator.Left -= 8
	separator.Right = separator.Left + 1
	fillPanelRect(pixels, width, height, separator, 0xFF65536A)
	w.drawEnemyDetails(hdc, pixels, width, height, details, entries, selected)
}

func drawEnemyListName(hdc uintptr, pixels unsafe.Pointer, width, height int32, bounds widget.Rect, name string, schools []enemies.School, fontSize int32) {
	if len(schools) == 0 {
		drawBestiaryText(hdc, pixels, width, height, bounds, name, fontSize, false)
		return
	}
	iconSize := min(bounds.Height()-8, max(int32(20), fontSize+6))
	gap := int32(4)
	iconWidth := int32(len(schools)) * (iconSize + gap)
	textBounds := bounds
	textBounds.Right = max(bounds.Left, bounds.Right-iconWidth-8)
	drawBestiaryText(hdc, pixels, width, height, textBounds, name, fontSize, false)
	left := min(textBounds.Right, bounds.Left+panelFontTextWidth(hdc, name, fontSize, theme.DisplayFontFamily)) + 8
	for _, school := range schools {
		if left+iconSize > bounds.Right {
			break
		}
		drawSchoolIcon(pixels, width, height, school, left+iconSize/2, bounds.Top+(bounds.Height()-iconSize)/2, iconSize)
		left += iconSize + gap
	}
}

func drawPanelAffinities(hdc uintptr, pixels unsafe.Pointer, width, height int32, bounds widget.Rect, affinities map[enemies.School]int, fontSize int32) {
	if len(affinities) == 0 {
		drawPanelLine(hdc, pixels, width, height, bounds, i18n.Text("affinities.empty"), fontSize)
		return
	}
	keys := make([]string, 0, len(affinities))
	for school := range affinities {
		keys = append(keys, string(school))
	}
	sort.Strings(keys)
	cellWidth := min(fontSize*6, bounds.Width()/int32(len(keys)))
	iconSize := min(bounds.Height(), fontSize+6, cellWidth/2)
	gap := max(int32(2), fontSize/4)
	for index, key := range keys {
		school := enemies.School(key)
		left := bounds.Left + int32(index)*cellWidth
		valueBounds := bounds
		valueBounds.Left = left + iconSize + gap
		valueBounds.Right = left + cellWidth - gap
		drawPanelLine(hdc, pixels, width, height, valueBounds, fmt.Sprintf("%+d%%", affinities[school]), fontSize)
		drawSchoolIcon(pixels, width, height, school, left+iconSize/2, bounds.Top+(bounds.Height()-iconSize)/2, iconSize)
	}
}

func drawPanelLine(hdc uintptr, pixels unsafe.Pointer, width, height int32, bounds widget.Rect, text string, fontSize int32) {
	drawPanelText(hdc, pixels, width, height, bounds, text, fontSize, theme.UIFontFamily)
}

func drawPanelText(hdc uintptr, pixels unsafe.Pointer, width, height int32, bounds widget.Rect, text string, fontSize int32, family string) {
	drawPanelTextColor(hdc, pixels, width, height, bounds, text, fontSize, family, theme.RGB{R: 245, G: 220, B: 160})
}

func drawPanelTextColor(hdc uintptr, pixels unsafe.Pointer, width, height int32, bounds widget.Rect, text string, fontSize int32, family string, color theme.RGB) {
	name, _ := windows.UTF16PtrFromString(family)
	font, _, _ := procCreateFontW.Call(uintptr(-fontSize), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(name)))
	if font == 0 {
		return
	}
	defer procDeleteObject.Call(font)
	old, _, _ := procSelectObject.Call(hdc, font)
	defer procSelectObject.Call(hdc, old)
	procSetBkMode.Call(hdc, transparentBackground)
	procSetTextColor.Call(hdc, rgb(color.R, color.G, color.B))
	value, err := windows.UTF16FromString(text)
	if err != nil {
		return
	}
	area := rect{Left: bounds.Left, Top: bounds.Top, Right: bounds.Right, Bottom: bounds.Bottom}
	procDrawTextW.Call(hdc, uintptr(unsafe.Pointer(&value[0])), uintptr(len(value)-1), uintptr(unsafe.Pointer(&area)), dtVCenter|dtSingleLine|0x8000|0x800)
	ensureTextAlpha(pixels, width, height, bounds)
}
