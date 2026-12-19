//go:build windows

package windows

import (
	"corvin101/internal/data/zones"
	"corvin101/internal/overlay/widget"
	"testing"
)

func TestWorldGridHitAreas(t *testing.T) {
	worlds := []zones.WorldInfo{
		{Key: "WizardCity", Type: "main", Arc: 1},
		{Key: "Krokotopia", Type: "main", Arc: 1},
		{Key: "Marleybone", Type: "main", Arc: 1},
		{Key: "MooShu", Type: "main", Arc: 1},
		{Key: "DragonSpire", Type: "main", Arc: 1},
		{Key: "Celestia", Type: "main", Arc: 2},
		{Key: "Polaris", Type: "main", Arc: 3},
		{Key: "Arcanum", Type: "main"},
		{Key: "Mirage", Type: "main", Arc: 3},
		{Key: "Karamelle", Type: "main", Arc: 4},
		{Key: "Darkmoor", Type: "main", Arc: 5},
		{Key: "Grizzleheim", Type: "side"},
		{Key: "Wysteria", Type: "side"},
		{Key: "Aquila", Type: "side"},
		{Key: "Catacombs", Type: "side"},
		{Key: "Housing", Type: "system"},
		{Key: "Dungeons", Type: "side"},
	}
	for _, viewport := range []widget.Viewport{{Width: 1920, Height: 1080}, {Width: 1280, Height: 720}, {Width: 800, Height: 600}} {
		bounds := panelBounds(viewport.Width, viewport.Height)
		top := worldPickerBounds(viewport.Width, viewport.Height).Bottom + 6
		tiles := worldTiles(bounds, top, worlds)
		if len(tiles) != len(worlds)-1 {
			t.Fatalf("unexpected tile count: %d", len(tiles))
		}
		w := &Window{width: viewport.Width, height: viewport.Height, panelOpen: true, worldMenuOpen: true, panelWorlds: worlds}
		cells := make(map[string]widget.Rect)
		for i, tile := range tiles {
			cell := tile.bounds
			cells[tile.world.Key] = cell
			center := widget.Point{X: (cell.Left + cell.Right) / 2, Y: (cell.Top + cell.Bottom) / 2}
			if cell.Left < bounds.Left || cell.Right > bounds.Right || cell.Top < top || cell.Bottom > bounds.Bottom {
				t.Fatalf("cell %d outside panel: %+v", i, cell)
			}
			if hit := w.worldAtLocked(center); hit != tile.world.Key {
				t.Fatalf("clicked %s instead of %s", hit, tile.world.Key)
			}
			hits := 0
			for _, other := range tiles {
				if other.bounds.Contains(center) {
					hits++
				}
			}
			if hits != 1 {
				t.Fatalf("cell %d has %d hit targets", i, hits)
			}
		}
		for _, pair := range [][2]string{{"WizardCity", "Celestia"}, {"Celestia", "Polaris"}, {"Polaris", "Karamelle"}, {"Karamelle", "Darkmoor"}, {"Darkmoor", "Arcanum"}} {
			if cells[pair[0]].Left >= cells[pair[1]].Left || cells[pair[0]].Top != cells[pair[1]].Top {
				t.Fatalf("wrong story columns: %v", pair)
			}
		}
		if cells["Polaris"].Left != cells["Mirage"].Left || cells["Polaris"].Top >= cells["Mirage"].Top {
			t.Fatal("wrong order in arc 3")
		}
		if cells["Grizzleheim"].Top <= cells["DragonSpire"].Bottom || cells["Grizzleheim"].Top != cells["Dungeons"].Top || cells["Grizzleheim"].Left >= cells["Dungeons"].Left {
			t.Fatal("side worlds do not form an ordered row below the arcs")
		}
	}
}

func TestManualWorldSurvivesZoneUpdates(t *testing.T) {
	w := &Window{}
	w.updatePanelWorld("WizardCity/Hub")
	w.selectPanelWorld("Avalon")
	w.updatePanelWorld("WizardCity/Hub")
	w.updatePanelWorld("WizardCity/OtherZone")
	if w.panelWorld != "Avalon" {
		t.Fatalf("manual selection overwritten: %s", w.panelWorld)
	}
	// Reopening uses the real zone, not the browsed world.
	w.selectPanelWorld("WizardCity")
	if w.panelWorld != "WizardCity" || w.panelPage != 0 {
		t.Fatalf("reset failed: %s / %d", w.panelWorld, w.panelPage)
	}
}
