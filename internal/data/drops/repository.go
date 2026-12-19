package drops

import (
	"context"
	"corvin101/internal/data/items"
	"corvin101/internal/i18n"
	"errors"
	"fmt"
	"gopkg.in/yaml.v3"
	"io/fs"
	"slices"
	"sort"
)

type Category struct {
	Key   string
	Name  string
	Items []Item
	Gold  *GoldRange
}

type GoldRange struct{ Min, Max int }
type Item struct {
	items.Info
	Total int
	Rolls int
	Event bool
}

type reference struct {
	Item  string `yaml:"item"`
	Total *int   `yaml:"total"`
	Rolls *int   `yaml:"rolls"`
	Event bool   `yaml:"event"`
}

// Accept concise IDs while retaining compatibility with existing item objects.
func (r *reference) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode && node.Tag == "!!str" {
		r.Item = node.Value
	} else if node.Kind == yaml.MappingNode {
		type plain reference
		if err := node.Decode((*plain)(r)); err != nil {
			return err
		}
	} else {
		return fmt.Errorf("item reference must be a string or an item object")
	}
	if r.Item == "" {
		return fmt.Errorf("empty item reference")
	}
	if (r.Total == nil) != (r.Rolls == nil) {
		return fmt.Errorf("item %s: total and rolls must be supplied together", r.Item)
	}
	if r.Total != nil && (*r.Total < 0 || *r.Rolls <= 0) {
		return fmt.Errorf("item %s: total must be nonnegative and rolls must be positive", r.Item)
	}
	return nil
}

type Repository struct {
	files    items.FileReader
	items    *items.Repository
	language string
}

func NewRepository(files items.FileReader, language string) *Repository {
	return &Repository{files: files, items: items.NewRepository(files, language), language: language}
}

func (r *Repository) LoadWorld(ctx context.Context, world string) (map[string][]Category, map[string]string, error) {
	path := "core/drops/" + world + ".yaml"
	raw, err := r.files.ReadFile(ctx, path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	var source map[string]map[string]yaml.Node
	if err = yaml.Unmarshal(raw, &source); err != nil {
		return nil, nil, fmt.Errorf("parse %s: %w", path, err)
	}
	result := make(map[string][]Category, len(source))
	aliases := make(map[string]string)
	for enemy, categories := range source {
		if node, exists := categories["ref"]; exists {
			if len(categories) != 1 || node.Kind != yaml.ScalarNode || node.Tag != "!!str" || node.Value == "" {
				return nil, nil, fmt.Errorf("drops for %s: ref must be a non-empty string and the only field", enemy)
			}
			target, exists := source[node.Value]
			if _, chained := target["ref"]; !exists || chained {
				return nil, nil, fmt.Errorf("drops for %s: ref %q must point directly to an existing drop entry", enemy, node.Value)
			}
			aliases[enemy] = node.Value
			continue
		}
		keys := make([]string, 0, len(categories))
		for key := range categories {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			node := categories[key]
			if key == "gold" {
				if node.Kind != yaml.SequenceNode || len(node.Content) != 2 || node.Content[0].Tag != "!!int" || node.Content[1].Tag != "!!int" {
					return nil, nil, fmt.Errorf("gold for %s must contain exactly two integer amounts", enemy)
				}
				var amounts []int
				if err := node.Decode(&amounts); err != nil {
					return nil, nil, fmt.Errorf("gold for %s: %w", enemy, err)
				}
				if len(amounts) != 2 || amounts[0] < 0 || amounts[1] < amounts[0] {
					return nil, nil, fmt.Errorf("gold for %s must be [minimum, maximum] with 0 <= minimum <= maximum", enemy)
				}
				result[enemy] = append(result[enemy], Category{Key: "gold", Name: i18n.TextFor(r.language, "category.gold"), Gold: &GoldRange{Min: amounts[0], Max: amounts[1]}})
				continue
			}
			var references []reference
			if err := node.Decode(&references); err != nil {
				return nil, nil, fmt.Errorf("%s drops for %s: %w", key, enemy, err)
			}
			catalog, err := r.items.Category(ctx, key)
			if err != nil {
				return nil, nil, fmt.Errorf("load drop category %s: %w", key, err)
			}
			labelKey := "category." + key
			name := i18n.TextFor(r.language, labelKey)
			if name == labelKey {
				name = key
			}
			category := Category{Key: key, Name: name}
			seen := make(map[string]int)
			for _, ref := range references {
				item, ok := catalog[ref.Item]
				if !ok {
					return nil, nil, fmt.Errorf("unknown item reference %q for %s", ref.Item, enemy)
				}
				drop := Item{Info: item, Event: ref.Event}
				if ref.Rolls != nil {
					drop.Total, drop.Rolls = *ref.Total, *ref.Rolls
				}
				if index, exists := seen[item.ID]; !exists {
					seen[item.ID] = len(category.Items)
					category.Items = append(category.Items, drop)
				} else if category.Items[index].Rolls == 0 {
					category.Items[index] = drop
				}
			}
			sort.Slice(category.Items, func(i, j int) bool { return category.Items[i].Name < category.Items[j].Name })
			if len(category.Items) > 0 {
				result[enemy] = append(result[enemy], category)
			}
		}
	}
	for enemy, target := range aliases {
		result[enemy] = Clone(result[target])
	}
	return result, aliases, nil
}

func Clone(source []Category) []Category {
	result := slices.Clone(source)
	for i := range result {
		if result[i].Gold != nil {
			gold := *result[i].Gold
			result[i].Gold = &gold
		}
		result[i].Items = slices.Clone(result[i].Items)
	}
	return result
}
