//go:build windows

package windows

import (
	"context"
	"corvin101/internal/i18n"
	"errors"
	"io/fs"
	"log"
	"sort"
	"strings"
	"unsafe"

	"corvin101/internal/data/items"
	"corvin101/internal/overlay/theme"
	"corvin101/internal/overlay/widget"
)

type itemDropSource struct {
	enemy, world string
}

type catalogItem struct {
	items.Info
	categoryKey string
	category    string
}

var itemCategories = [...]string{
	"amulets", "athames", "boots", "decks", "furniture", "hats", "housing", "jewels", "mounts", "music_scrolls", "pets", "pins", "reagents", "rings", "robes", "seeds", "snacks", "spellements", "treasurecards", "wands",
}

func panelTabs(width, height int32) [2]widget.Rect {
	bounds := panelBounds(width, height)
	tabWidth := min(bounds.Width()/4, max(106, width/11))
	bottom := bounds.Top + height/12
	iconSize := max(1, height/12-13)
	left := bounds.Left + 7 + max(4, width/140) + iconSize + 12
	top := max(bounds.Top+8, bottom-searchHeight(height)-4)
	return [2]widget.Rect{
		{Left: left, Right: left + tabWidth, Top: top, Bottom: bottom},
		{Left: left + tabWidth + 6, Right: left + 2*tabWidth + 6, Top: top, Bottom: bottom},
	}
}

func (w *Window) drawPanelTabs(hdc uintptr, pixels unsafe.Pointer, width, height int32, itemsOpen bool) {
	header := panelInset(panelBounds(width, height), 7)
	header.Bottom = panelBounds(width, height).Top + height/12
	panelGradient(pixels, width, height, header, [3]int32{25, 16, 39}, 5, false)
	rule := header
	rule.Top = rule.Bottom - 1
	fillPanelRect(pixels, width, height, rule, 0xff967343)
	iconLeft := header.Left + max(4, width/140)
	iconSize := max(1, header.Height()-6)
	drawIconImage(pixels, width, height, loadLoadingRaven(), iconLeft+iconSize/2, header.Top+3, iconSize)
	for i, bounds := range panelTabs(width, height) {
		active := (i == 1) == itemsOpen
		color := theme.RGB{R: 184, G: 171, B: 196}
		fill, outline := uint32(0xff21172e), uint32(0xff69523d)
		if active {
			color = theme.RGB{R: 246, G: 214, B: 152}
			fill, outline = 0xff443024, 0xffc7a361
		}
		drawHeaderTab(pixels, width, height, bounds, fill, outline, active)
		label := [...]string{i18n.Text("tab.bestiary"), i18n.Text("tab.items")}[i]
		fontSize := max(12, height/60)
		bounds.Left += max(4, (bounds.Width()-panelTextWidth(hdc, label, fontSize))/2)
		drawPanelTextColor(hdc, pixels, width, height, bounds, label, fontSize, theme.UIFontFamily, color)
	}
}

func (w *Window) clickPanelTab(p widget.Point) bool {
	w.mu.Lock()
	if !w.panelOpen {
		w.mu.Unlock()
		return false
	}
	for i, tab := range panelTabs(w.width, w.height) {
		if !tab.Contains(p) {
			continue
		}
		w.itemsOpen = i == 1
		w.worldMenuOpen = false
		load := w.itemsOpen && !w.itemsLoading && !w.itemsLoaded && w.itemRepository != nil
		if load {
			w.itemsLoading = true
		}
		w.mu.Unlock()
		w.deactivateSearch(true)
		if load {
			go w.loadItemCatalog()
		}
		w.render()
		return true
	}
	w.mu.Unlock()
	return false
}

func (w *Window) loadItemCatalog() {
	var catalog []catalogItem
	failures := 0
	for _, category := range itemCategories {
		entries, err := w.itemRepository.Category(context.Background(), category)
		if err != nil {
			failures++
			log.Printf("[items] load %s: %v", category, err)
			continue
		}
		for _, item := range entries {
			catalog = append(catalog, catalogItem{Info: item, categoryKey: category, category: i18n.Text("category." + category)})
		}
	}
	sort.Slice(catalog, func(i, j int) bool {
		a, b := catalog[i], catalog[j]
		if nameA, nameB := strings.ToLower(a.Name), strings.ToLower(b.Name); nameA != nameB {
			return nameA < nameB
		}
		if a.category != b.category {
			return a.category < b.category
		}
		return a.ID < b.ID
	})
	grouped := append([]catalogItem(nil), catalog...)
	sort.SliceStable(grouped, func(i, j int) bool { return grouped[i].category < grouped[j].category })
	var browseRows []catalogItem
	for i, item := range grouped {
		if i == 0 || item.categoryKey != grouped[i-1].categoryKey {
			browseRows = append(browseRows, catalogItem{category: item.category})
		}
		browseRows = append(browseRows, item)
	}
	w.mu.Lock()
	w.itemCatalog, w.itemLoadFailures = catalog, failures
	w.itemBrowseRows = browseRows
	w.itemsLoading = false
	w.itemsLoaded = failures == 0
	w.mu.Unlock()
	w.render()
}

func (w *Window) itemMatchesLocked() []catalogItem {
	query := strings.ToLower(strings.TrimSpace(w.itemQuery))
	if query == "" {
		return w.itemBrowseRows
	}
	var matches []catalogItem
	for _, item := range w.itemCatalog {
		if strings.Contains(strings.ToLower(item.Name), query) || strings.Contains(strings.ToLower(item.ID), query) {
			matches = append(matches, item)
		}
	}
	return matches
}

func itemListBounds(width, height int32) widget.Rect {
	list, _ := enemyPanelColumns(width, height)
	return list
}

func (w *Window) clickItemPanel(p widget.Point) bool {
	w.mu.Lock()
	if !w.panelOpen || !w.itemsOpen {
		w.mu.Unlock()
		return false
	}
	matches := w.itemMatchesLocked()
	rows := panelRows(w.height)
	start := min(w.itemPage, max(0, (len(matches)-1)/rows)) * rows
	list := itemListBounds(w.width, w.height)
	for i := start; i < min(len(matches), start+rows); i++ {
		item := matches[i]
		if item.ID == "" || !enemyPanelRow(list, w.height, i-start).Contains(p) || item == w.selectedItem {
			continue
		}
		w.selectedItem = item
		w.itemSources = nil
		w.itemSourcesLoading = true
		w.itemSourcesPartial = false
		w.itemSourcePage, w.itemSourceWheel = 0, 0
		go w.loadItemSources(item)
		break
	}
	w.mu.Unlock()
	w.deactivateSearch(true)
	w.render()
	return true
}

func (w *Window) loadItemSources(item catalogItem) {
	ctx := context.Background()
	var sources []itemDropSource
	partial := w.worldRepository == nil || w.panelRepository == nil
	if !partial {
		worlds, err := w.worldRepository.ListWorlds(ctx)
		partial = err != nil
		for _, world := range worlds {
			if world.Key == "Housing" || world.Key == "Minigames" {
				continue
			}
			entries, err := w.panelRepository.ListWorld(ctx, world.Key)
			if err != nil {
				partial = partial || !errors.Is(err, fs.ErrNotExist)
				continue
			}
			for _, enemy := range entries {
				partial = partial || enemy.DropsUnavailable
				for _, category := range enemy.DropCategories {
					if category.Key != item.categoryKey {
						continue
					}
					for _, drop := range category.Items {
						if drop.ID == item.ID {
							name := enemy.Name
							if enemy.Mode == "challenge" {
								name += i18n.Text("items.challenge_suffix")
							}
							sources = append(sources, itemDropSource{enemy: name, world: world.Name})
							break
						}
					}
				}
			}
		}
	}
	w.mu.Lock()
	if w.selectedItem == item {
		w.itemSources = sources
		w.itemSourcesLoading = false
		w.itemSourcesPartial = partial
	}
	w.mu.Unlock()
	w.render()
}

func (w *Window) changeItemPageLocked(step int) {
	rows := panelRows(w.height)
	w.itemPage = max(0, min(w.itemPage+step, (len(w.itemMatchesLocked())-1)/rows))
}

func (w *Window) drawItemPanel(hdc uintptr, pixels unsafe.Pointer, width, height int32) {
	w.mu.RLock()
	matches := w.itemMatchesLocked()
	searching := strings.TrimSpace(w.itemQuery) != ""
	count := len(matches)
	if !searching {
		count = len(w.itemCatalog)
	}
	page, cursor, loading, failures := w.itemPage, w.cursor, w.itemsLoading, w.itemLoadFailures
	selected, sources := w.selectedItem, w.itemSources
	sourcePage, sourceLoading, sourcePartial := w.itemSourcePage, w.itemSourcesLoading, w.itemSourcesPartial
	w.mu.RUnlock()
	bounds := panelBounds(width, height)
	drawBestiaryFrame(pixels, width, height, bounds)
	list := itemListBounds(width, height)
	title := worldPickerBounds(width, height)
	label := i18n.Text("items.count", count)
	if loading {
		label = i18n.Text("items.loading")
	} else if failures > 0 {
		label += i18n.Text("items.incomplete")
	}
	drawBestiaryText(hdc, pixels, width, height, title, label, max(18, height/34), true)
	w.drawSearch(hdc, pixels, width, height)
	rows := panelRows(height)
	pages := max(1, (len(matches)+rows-1)/rows)
	page = min(page, pages-1)
	fontSize := max(12, height/55)
	if len(matches) == 0 && !loading {
		status := i18n.Text("search.empty")
		if failures > 0 {
			status = i18n.Text("items.partial_empty")
		}
		row := enemyPanelRow(list, height, 0)
		drawPanelLine(hdc, pixels, width, height, row, status, fontSize)
	}
	for i := page * rows; i < min(len(matches), (page+1)*rows); i++ {
		item := matches[i]
		row := enemyPanelRow(list, height, i-page*rows)
		if item.ID == "" {
			panelRule(pixels, width, height, row, 0xff69533c)
			row.Left += 10
			drawBestiaryText(hdc, pixels, width, height, row, item.category, fontSize, true)
			continue
		}
		drawBestiaryRow(pixels, width, height, row, item == selected, row.Contains(cursor))
		row.Left += 10
		if searching {
			drawItemSearchResult(hdc, pixels, width, height, row, item, fontSize)
		} else {
			drawPanelLine(hdc, pixels, width, height, row, item.Name, fontSize)
		}
	}
	if selected.ID != "" {
		_, details := enemyPanelColumns(width, height)
		panelRule(pixels, width, height, details, 0xff69533c)
		details = panelInset(details, max(10, height/60))
		header := enemyPanelRow(details, height, 0)
		drawBestiaryText(hdc, pixels, width, height, header, selected.Name, fontSize+4, true)
		status := i18n.Text("items.sources", len(sources))
		if sourceLoading {
			status = i18n.Text("items.sources_loading")
		} else if sourcePartial {
			status += i18n.Text("items.sources_partial")
		}
		sourceRows := itemSourceRows(details, height)
		sourcePages := max(1, (len(sources)+sourceRows-1)/sourceRows)
		sourcePage = min(sourcePage, sourcePages-1)
		if sourcePages > 1 {
			status += " · " + i18n.Text("page.number", sourcePage+1, sourcePages)
		}
		drawPanelLine(hdc, pixels, width, height, enemyPanelRow(details, height, 1), status, fontSize)
		for i := sourcePage * sourceRows; i < min(len(sources), (sourcePage+1)*sourceRows); i++ {
			row := enemyPanelRow(details, height, i-sourcePage*sourceRows+2)
			drawPanelLine(hdc, pixels, width, height, row, sources[i].enemy+" · "+sources[i].world, fontSize)
		}
	}
}

func itemSourceRows(bounds widget.Rect, height int32) int {
	return max(1, int(bounds.Height()/max(44, height/20))-2)
}

func drawItemSearchResult(hdc uintptr, pixels unsafe.Pointer, width, height int32, row widget.Rect, item catalogItem, fontSize int32) {
	icon := itemIcons()[item.categoryKey]
	iconSize := min(row.Height()-8, fontSize+6)
	suffixSize := max(11, fontSize-2)
	suffixWidth := iconSize
	if icon == nil {
		suffixWidth = panelTextWidth(hdc, item.category, suffixSize) + 4
	}
	name := row
	name.Right = max(name.Left, row.Right-suffixWidth-16)
	drawPanelLine(hdc, pixels, width, height, name, item.Name, fontSize)
	left := min(name.Right, name.Left+panelTextWidth(hdc, item.Name, fontSize)) + 8
	if icon != nil {
		drawIconImage(pixels, width, height, icon, left+iconSize/2, row.Top+(row.Height()-iconSize)/2, iconSize)
		return
	}
	row.Left = left
	drawPanelTextColor(hdc, pixels, width, height, row, item.category, suffixSize, theme.UIFontFamily, theme.RGB{R: 175, G: 173, B: 180})
}
