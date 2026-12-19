//go:build windows

package windows

import (
	"corvin101/internal/overlay/widget"
)

// Caller holds w.mu. The selected enemy is independent of page navigation.
func (w *Window) changePanelPageLocked(step int) {
	pages := max(1, (len(w.panelEntriesLocked())+panelRows(w.height)-1)/panelRows(w.height))
	w.panelPage = max(0, min(w.panelPage+step, pages-1))
}

func (w *Window) wheelPanel(p widget.Point, delta int) bool {
	w.mu.Lock()
	if w.panelOpen && w.itemsOpen {
		_, details := enemyPanelColumns(w.width, w.height)
		if w.selectedItem.ID != "" && details.Contains(p) {
			rows := itemSourceRows(panelInset(details, max(10, w.height/60)), w.height)
			w.itemSourceWheel += delta
			steps := w.itemSourceWheel / 120
			w.itemSourceWheel %= 120
			w.itemSourcePage = max(0, min(w.itemSourcePage-steps, (len(w.itemSources)-1)/rows))
			w.mu.Unlock()
			if steps != 0 {
				w.render()
			}
			return true
		}
		if !itemListBounds(w.width, w.height).Contains(p) {
			w.itemWheelDelta = 0
			w.mu.Unlock()
			return false
		}
		w.itemWheelDelta += delta
		steps := w.itemWheelDelta / 120
		w.itemWheelDelta %= 120
		w.changeItemPageLocked(-steps)
		w.mu.Unlock()
		if steps != 0 {
			w.render()
		}
		return true
	}
	_, details := enemyPanelColumns(w.width, w.height)
	if w.panelOpen && !w.worldMenuOpen && !w.panelLoading && w.detailDrops && details.Contains(p) {
		w.dropWheelDelta += delta
		steps := w.dropWheelDelta / 120
		w.dropWheelDelta %= 120
		w.dropScroll = max(0, min(w.dropScroll-steps, w.dropScrollMax))
		w.mu.Unlock()
		if steps != 0 {
			w.render()
		}
		return true
	}
	if w.panelOpen && !w.worldMenuOpen && !w.panelLoading && w.detailCheats && details.Contains(p) {
		w.cheatWheelDelta += delta
		steps := w.cheatWheelDelta / 120
		w.cheatWheelDelta %= 120
		w.cheatScroll = max(0, min(w.cheatScroll-int32(steps)*max(int32(30), w.height/18), w.cheatScrollMax))
		w.mu.Unlock()
		if steps != 0 {
			w.render()
		}
		return true
	}
	list, _ := enemyPanelColumns(w.width, w.height)
	if !w.panelOpen || w.worldMenuOpen || w.panelLoading || !list.Contains(p) {
		w.panelWheelDelta = 0
		w.mu.Unlock()
		return false
	}
	w.panelWheelDelta += delta
	steps := w.panelWheelDelta / 120
	w.panelWheelDelta %= 120
	w.changePanelPageLocked(-steps)
	w.mu.Unlock()
	if steps != 0 {
		w.render()
	}
	return true
}
