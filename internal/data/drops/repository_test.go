package drops

import (
	"context"
	"io/fs"
	"testing"
)

type testDropFiles map[string]string

func (f testDropFiles) ReadFile(_ context.Context, path string) ([]byte, error) {
	if data, ok := f[path]; ok {
		return []byte(data), nil
	}
	return nil, fs.ErrNotExist
}

func TestSimpleItemListsAndGoldRange(t *testing.T) {
	repo := NewRepository(testDropFiles{
		"core/drops/Arcanum.yaml":          "enemy:\n  treasurecards:\n    - tc_storm_trap\n    - item: tc_ice_trap\n    - tc_storm_trap\n  gold: [10, 15]\n",
		"core/items/treasurecards.yaml":    "tc_storm_trap: {}\ntc_ice_trap: {}\n",
		"i18n/de/items/treasurecards.json": `{"tc_storm_trap":"Sturmfalle","tc_ice_trap":"Eisfalle"}`,
	}, "de")
	world, _, err := repo.LoadWorld(context.Background(), "Arcanum")
	if err != nil {
		t.Fatal(err)
	}
	categories := world["enemy"]
	if len(categories) != 2 || categories[0].Key != "gold" || categories[0].Gold == nil || categories[0].Gold.Min != 10 || categories[0].Gold.Max != 15 {
		t.Fatalf("gold range: %+v", categories)
	}
	if categories[1].Key != "treasurecards" || len(categories[1].Items) != 2 || categories[1].Items[0].Name != "Eisfalle" || categories[1].Items[1].ID != "tc_storm_trap" {
		t.Fatalf("item references: %+v", categories[1])
	}
	copy := Clone(categories)
	copy[0].Gold.Min = 999
	if categories[0].Gold.Min != 10 {
		t.Fatal("gold clone shares mutable range")
	}
}

func TestInvalidGoldRanges(t *testing.T) {
	for _, value := range []string{"[15, 10]", "[-1, 15]", "[10]", "[10, 15, 20]", "[10.5, 15]", "['10', 15]", "{}"} {
		t.Run(value, func(t *testing.T) {
			repo := NewRepository(testDropFiles{"core/drops/World.yaml": "enemy:\n  gold: " + value}, "de")
			if _, _, err := repo.LoadWorld(context.Background(), "World"); err == nil {
				t.Fatal("invalid range accepted")
			}
		})
	}
}

func TestEncounterDropReference(t *testing.T) {
	repo := NewRepository(testDropFiles{
		"core/drops/Ahmarra.yaml":       "tribunal_judges:\n  gold: [10, 15]\n  treasurecards: [{item: tc_ice_trap, total: 5, rolls: 1}]\ntribunal_judges_challenge:\n  ref: tribunal_judges\nenemy:\n  treasurecards: [{item: tc_ice_trap, total: 2, rolls: 3}]\n",
		"core/items/treasurecards.yaml": "tc_ice_trap: {}",
	}, "de")
	world, _, err := repo.LoadWorld(context.Background(), "Ahmarra")
	if err != nil {
		t.Fatal(err)
	}
	standard, challenge := world["tribunal_judges"], world["tribunal_judges_challenge"]
	if len(challenge) != 2 || challenge[0].Gold == nil || *challenge[0].Gold != (GoldRange{Min: 10, Max: 15}) || len(challenge[1].Items) != 1 || challenge[1].Items[0].ID != "tc_ice_trap" {
		t.Fatalf("unexpected shared drops: %+v", challenge)
	}
	challenge[0].Gold.Min = 0
	if item := challenge[1].Items[0]; item.Total != 5 || item.Rolls != 1 {
		t.Fatalf("reference lost drop observations: %+v", item)
	}
	if item := world["enemy"][0].Items[0]; item.Total != 2 || item.Rolls != 3 {
		t.Fatalf("enemy lost drop observations: %+v", item)
	}
	challenge[1].Items[0].Name = "Changed"
	if standard[0].Gold.Min != 10 || standard[1].Items[0].Name == "Changed" {
		t.Fatal("reference shares mutable drop data")
	}
}

func TestInvalidDropReferences(t *testing.T) {
	for _, source := range []string{
		"a: {ref: missing}",
		"a: {ref: a}",
		"a: {ref: b}\nb: {ref: c}\nc: {}",
		"a: {ref: b, gold: [1, 2]}\nb: {}",
	} {
		repo := NewRepository(testDropFiles{"core/drops/Ahmarra.yaml": source}, "de")
		if _, _, err := repo.LoadWorld(context.Background(), "Ahmarra"); err == nil {
			t.Fatalf("invalid ref accepted: %s", source)
		}
	}
}
