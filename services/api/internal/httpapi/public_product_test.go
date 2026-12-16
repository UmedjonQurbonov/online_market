package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

const publicProducts = "/public/stores/store-a/products/"

type publicProductJSON struct {
	Attributes []struct {
		NameRU  string `json:"name_ru"`
		Number  string
		Flag    *bool
		TextRU  string `json:"text_ru"`
		Options []struct {
			NameRU string `json:"name_ru"`
		}
	}
	Choices []struct {
		NameRU  string `json:"name_ru"`
		Options []struct {
			ID     string
			NameRU string `json:"name_ru"`
		}
	}
	Variants []struct {
		SKU       string
		InStock   bool      `json:"in_stock"`
		OptionIDs []*string `json:"option_ids"`
	}
}

func openProduct(t *testing.T, s *shop, number int) publicProductJSON {
	t.Helper()
	rec := request(t, s.router, "GET", fmt.Sprint(publicProducts, number))
	var p publicProductJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil || rec.Code != 200 {
		t.Fatalf("product %d = %d %s", number, rec.Code, rec.Body)
	}
	return p
}

func TestPublicProduct(t *testing.T) {
	s, token, category := openShop(t)
	p := sell(t, s, token, category, "10", fields{
		"name_ru": "Плитка", "name_tg": "Кошин", "description_ru": "Первая\nвторая", "description_tg": "Якум", "unit": "m2",
		"min_quantity": "2.88", "quantity_step": "1.44", "variants": []fields{{"sku": "PL-1", "price": "33.33", "old_price": "40"}},
	})
	const first, main = "00000000-0000-4000-8000-000000000001", "00000000-0000-4000-8000-000000000002"
	s.exec(t, `INSERT INTO product_images (tenant_id, id, product_id, position, width, height)
		VALUES ($1, $3, $2, 2, 10, 20), ($1, $4, $2, 1, 30, 40)`, s.a, p.ID, first, main)
	image := func(id string, width, height int) string {
		base := "/files/stores/" + s.a + "/products/" + p.ID + "/" + id
		return fmt.Sprintf(`{"id":"%s","width":%d,"height":%d,"urls":{"thumb":"%[4]s/thumb.webp","card":"%[4]s/card.webp","full":"%[4]s/full.webp","share":"%[4]s/share.jpg"}}`, id, width, height, base)
	}
	want := `{"number":1,"category":1,"name_ru":"Плитка","name_tg":"Кошин","description_ru":"Первая\nвторая","description_tg":"Якум",` +
		`"unit":"m2","min_quantity":"2.88","quantity_step":"1.44","currency":"TJS","images":[` + image(main, 30, 40) + "," + image(first, 10, 20) + `],` +
		`"attributes":[],"choices":[],"variants":[{"id":"` + p.Variants[0].ID + `","sku":"PL-1","price":"33.33","old_price":"40.00","in_stock":true,"option_ids":[]}]}`
	expect(t, request(t, s.router, "GET", publicProducts+"1"), 200, want)
}

// Номер чужого магазина, черновик, архив и закрытый магазин неотличимы.
func TestPublicProductNotFound(t *testing.T) {
	s, token, category := openShop(t)
	sell(t, s, token, category, "1", nil)
	for _, number := range []string{"0", "2", "-1", "+1", "x", "1x", "2147483648", "99999999999999999999"} {
		// Не все эти адреса подходят под контракт, поэтому ответ с ним не сверяется.
		rec := httptest.NewRecorder()
		s.router.ServeHTTP(rec, newRequest("GET", publicProducts+number, "", testInternalKey))
		expect(t, rec, 404, notFound)
	}
	expect(t, request(t, s.router, "GET", "/public/stores/store-b/products/1"), 404, notFound)
	for _, status := range []string{"draft", "archived"} {
		s.exec(t, "UPDATE products SET status = $1", status)
		expect(t, request(t, s.router, "GET", publicProducts+"1"), 404, notFound)
	}
	s.exec(t, "UPDATE products SET status = 'active'")
	openProduct(t, s, 1)
	s.exec(t, "UPDATE stores SET published_at = NULL")
	expect(t, request(t, s.router, "GET", publicProducts+"1"), 404, notFound)
}

// Покупатель видит характеристики только с признаком «в карточке товара», в
// порядке схемы и только выбранные значения.
func TestPublicProductAttributes(t *testing.T) {
	s, token, root := openShop(t)
	mixes := addCategory(t, s, token, s.a, "Смеси", root)
	category := addCategory(t, s, token, s.a, "Быстрые", mixes)
	use := addAttribute(t, s, token, s.a, category, `{"type":"multiselect","name_ru":"Применение","on_card":true,"options":[{"name_ru":"Стяжка"},{"name_ru":"Кладка"},{"name_ru":"Пол"}]}`)
	frost := addAttribute(t, s, token, s.a, category, `{"type":"boolean","name_ru":"Морозостойкий","on_card":true}`)
	weight := addAttribute(t, s, token, s.a, root, `{"type":"number","name_ru":"Вес","decimals":1,"on_card":true}`)
	maker := addAttribute(t, s, token, s.a, mixes, `{"type":"text","name_ru":"Завод","on_card":true}`)
	hidden := addAttribute(t, s, token, s.a, root, text("Поставщик"))
	addAttribute(t, s, token, s.a, root, `{"type":"text","name_ru":"Пустой","on_card":true}`)
	sell(t, s, token, category, "1", fields{"values": []fields{
		{"attribute_id": use.ID, "option_ids": []string{use.Options[2].ID, use.Options[0].ID}},
		{"attribute_id": frost.ID, "flag": false},
		{"attribute_id": weight.ID, "number": "2.5"},
		{"attribute_id": maker.ID, "text_ru": "Таджикцемент"},
		{"attribute_id": hidden.ID, "text_ru": "секрет"},
	}})
	describe := func() string {
		var lines []string
		for _, a := range openProduct(t, s, 1).Attributes {
			line := a.NameRU + "=" + a.Number + a.TextRU
			if a.Flag != nil {
				line += fmt.Sprint(*a.Flag)
			}
			for _, o := range a.Options {
				line += o.NameRU + "+"
			}
			lines = append(lines, line)
		}
		return strings.Join(lines, " ")
	}
	if got, want := describe(), "Вес=2.5 Завод=Таджикцемент Применение=Стяжка+Пол+ Морозостойкий=false"; got != want {
		t.Errorf("attributes = %q, want %q", got, want)
	}
	// После переноса категории значения прежних атрибутов хранятся, но не видны.
	expectStatus(t, s.call(t, token, "PUT", categoriesPath(s.a)+"/"+category, categoryBody("Быстрые", "", "")), 200)
	if got, want := describe(), "Применение=Стяжка+Пол+ Морозостойкий=false"; got != want {
		t.Errorf("after move = %q, want %q", got, want)
	}
}

func TestPublicProductVariants(t *testing.T) {
	s, token, clothes := openShop(t)
	size := addAttribute(t, s, token, s.a, clothes, choiceBody("Размер", "S", "M", "L"))
	color := addAttribute(t, s, token, s.a, clothes, choiceBody("Цвет", "Белый", "Чёрный"))
	addAttribute(t, s, token, s.a, clothes, `{"type":"text","name_ru":"Ткань","on_card":true}`)
	sell(t, s, token, clothes, "5", fields{"variants": []fields{
		{"sku": "M-W", "price": "20", "values": pick(size.ID, size.Options[1].ID, color.ID, color.Options[0].ID)},
		{"sku": "S-W", "price": "10", "values": pick(size.ID, size.Options[0].ID, color.ID, color.Options[0].ID)},
		{"sku": "W", "price": "30", "values": pick(color.ID, color.Options[0].ID)},
	}})
	p := openProduct(t, s, 1)
	var got strings.Builder
	names := map[string]string{}
	for _, c := range p.Choices {
		got.WriteString(c.NameRU + ":")
		for _, o := range c.Options {
			names[o.ID] = o.NameRU
			got.WriteString(" " + o.NameRU)
		}
		got.WriteString("; ")
	}
	for _, v := range p.Variants {
		fmt.Fprintf(&got, "%s %t", v.SKU, v.InStock)
		for _, id := range v.OptionIDs {
			if id == nil {
				got.WriteString(" -")
			} else {
				got.WriteString(" " + names[*id])
			}
		}
		got.WriteString("; ")
	}
	if want := "Размер: S M; Цвет: Белый; M-W true M Белый; S-W false S Белый; W false - Белый; "; got.String() != want {
		t.Errorf("variants = %q, want %q", got.String(), want)
	}
	if len(p.Attributes) != 0 {
		t.Errorf("attributes = %+v", p.Attributes)
	}
}

// Меньше наименьшего заказа купить нельзя, а просроченный резерв не мешает.
func TestPublicProductStock(t *testing.T) {
	s, token, category := openShop(t)
	sell(t, s, token, category, "5", fields{"min_quantity": "3"})
	for _, c := range []struct {
		change string
		want   bool
	}{
		{"UPDATE stock SET on_hand = 3", true},
		{"UPDATE stock SET on_hand = 2", false},
		{"UPDATE stock SET on_hand = 5, reserved = 3", false},
		{`INSERT INTO stock_reservations (tenant_id, product_id, variant_id, request_key, quantity, expires_at)
			SELECT tenant_id, product_id, id, 'k', 3, now() FROM product_variants`, true},
		{"DELETE FROM stock_reservations", false},
		{"DELETE FROM stock", false},
	} {
		s.exec(t, c.change)
		if got := openProduct(t, s, 1).Variants[0].InStock; got != c.want {
			t.Errorf("%s: in_stock = %t", c.change, got)
		}
	}
}
