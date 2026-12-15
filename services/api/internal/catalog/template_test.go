package catalog

import (
	"reflect"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
)

// Шаблоны записываются без проверок, поэтому все правила каталога проверяет тест.
func TestTemplatesAreValid(t *testing.T) {
	for name, template := range templates {
		var categories tree
		var attributes []Attribute
		var add func(parent pgtype.UUID, items []templateCategory)
		add = func(parent pgtype.UUID, items []templateCategory) {
			siblings := map[string]bool{}
			for _, item := range items {
				id := pgtype.UUID{Bytes: [16]byte{byte(len(categories) + 1)}, Valid: true}
				c := Category{ID: id, CategoryInput: CategoryInput{ParentID: parent, NameRU: item.ru, NameTG: item.tg}}
				if cleaned, err := clean(c.CategoryInput); err != nil || cleaned != c.CategoryInput || item.tg == "" || siblings[item.ru] {
					t.Errorf("%s: category %q / %q is invalid: %v", name, item.ru, item.tg, err)
				}
				siblings[item.ru] = true
				if err := categories.checkPlace(c); err != nil {
					t.Errorf("%s: %s: %v", name, item.ru, err)
				}
				categories = append(categories, c)
				for _, a := range item.attributes {
					cleaned, err := cleanAttribute(a.Type, a.AttributeInput)
					if err != nil || !reflect.DeepEqual(cleaned, a.AttributeInput) {
						t.Errorf("%s: %s: attribute %q is invalid: %v", name, item.ru, a.NameRU, err)
					}
					if a.Required || a.NameTG == "" || (a.UnitRU != "" && a.UnitTG == "") {
						t.Errorf("%s: %s: attribute %q is required or not translated", name, item.ru, a.NameRU)
					}
					for _, o := range a.Options {
						if o.NameTG == "" {
							t.Errorf("%s: %s: option %q is not translated", name, a.NameRU, o.NameRU)
						}
					}
					a.CategoryID = id
					attributes = append(attributes, a)
				}
				add(id, item.children)
			}
		}
		add(pgtype.UUID{}, template)
		if err := checkSchemas(categories, attributes); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if len(categories) == 0 || len(categories) > MaxCategories/10 || len(attributes) == 0 {
			t.Errorf("%s: %d categories, %d attributes", name, len(categories), len(attributes))
		}
	}
}

// Магазин одежды сразу заводит размеры и цвета вариантами одного товара.
func TestClothingSizesDistinguishVariants(t *testing.T) {
	var walk func(items []templateCategory, inherited []string)
	walk = func(items []templateCategory, inherited []string) {
		for _, item := range items {
			names := slices.Clone(inherited)
			for _, a := range item.attributes {
				if a.DistinguishesVariants {
					names = append(names, a.NameRU)
				}
			}
			if len(item.children) == 0 && item.ru != "Сумки и аксессуары" && !slices.Equal(names, []string{"Размер", "Цвет"}) {
				t.Errorf("clothing: %s: variant attributes %v", item.ru, names)
			}
			walk(item.children, names)
		}
	}
	walk(templates["clothing"], nil)
}
