package catalog

import "github.com/UmedjonQurbonov/online_market/services/api/internal/decimal"

// templateCategory - категория шаблона с атрибутами и подкатегориями.
type templateCategory struct {
	ru, tg     string
	attributes []Attribute
	children   []templateCategory
}

// templates - стартовые каталоги по видам бизнеса. Обязательных атрибутов в них
// нет, чтобы не мешать заполнять первые товары.
//
// Размера и цвета у одежды нет намеренно: это варианты товара (ADDENDUM 5.3).
// TODO(stage-5): решить, нужны ли им атрибуты, вместе с вариантами товара.
// TODO(stage-4): таджикские названия должен проверить носитель языка.
var templates = map[string][]templateCategory{
	"building": {
		{ru: "Сухие смеси", tg: "Омехтаҳои хушк",
			attributes: []Attribute{number("Вес", "Вазн", "кг", "кг", 1)},
			children: []templateCategory{
				{ru: "Цемент", tg: "Семент", attributes: []Attribute{
					choice(Select, "Марка", "Тамға", "М400", "М400", "М500", "М500"),
				}},
				{ru: "Штукатурка и шпаклёвка", tg: "Андова ва шпаклёвка", attributes: []Attribute{
					choice(Select, "Основа", "Асос", "Гипсовая", "Гаҷӣ", "Цементная", "Сементӣ"),
				}},
				{ru: "Клей для плитки", tg: "Ширеши кошин"},
			}},
		{ru: "Краски и лаки", tg: "Рангҳо ва лакҳо", attributes: []Attribute{
			number("Объём", "Ҳаҷм", "л", "л", 2),
			choice(Multiselect, "Для каких работ", "Барои кадом корҳо", "Внутренние", "Дохилӣ", "Наружные", "Берунӣ"),
		}},
		{ru: "Кирпич и блоки", tg: "Хишт ва блокҳо", attributes: []Attribute{
			choice(Select, "Материал", "Мавод", "Керамика", "Сафол", "Силикат", "Силикат", "Газобетон", "Газобетон", "Бетон", "Бетон"),
			text("Размеры", "Андозаҳо"),
		}},
		{ru: "Металлопрокат", tg: "Маҳсулоти металлӣ",
			attributes: []Attribute{number("Длина", "Дарозӣ", "м", "м", 2), number("Диаметр", "Диаметр", "мм", "мм", 1)},
			children: []templateCategory{
				{ru: "Арматура", tg: "Арматура"},
				{ru: "Трубы", tg: "Қубурҳо", attributes: []Attribute{number("Толщина стенки", "Ғафсии девора", "мм", "мм", 1)}},
			}},
		{ru: "Сантехника", tg: "Сантехника"},
		{ru: "Электротовары", tg: "Молҳои барқӣ"},
		{ru: "Инструменты", tg: "Асбобҳо", attributes: []Attribute{
			choice(Select, "Вид инструмента", "Намуди асбоб", "Ручной", "Дастӣ", "Электрический", "Барқӣ"),
		}},
	},
	"electronics": {
		{ru: "Телефоны и планшеты", tg: "Телефонҳо ва планшетҳо",
			attributes: []Attribute{
				text("Бренд", "Бренд"),
				number("Диагональ", "Диагонал", "дюйм", "дюйм", 2),
				number("Встроенная память", "Хотираи дарунӣ", "ГБ", "ГБ", 0),
			},
			children: []templateCategory{
				{ru: "Смартфоны", tg: "Смартфонҳо"},
				{ru: "Планшеты", tg: "Планшетҳо"},
			}},
		{ru: "Ноутбуки", tg: "Ноутбукҳо", attributes: []Attribute{
			text("Бренд", "Бренд"),
			number("Диагональ", "Диагонал", "дюйм", "дюйм", 1),
			text("Процессор", "Протсессор"),
			number("Оперативная память", "Хотираи фаврӣ", "ГБ", "ГБ", 0),
			number("Накопитель", "Захирагоҳ", "ГБ", "ГБ", 0),
		}},
		{ru: "Телевизоры", tg: "Телевизорҳо", attributes: []Attribute{
			text("Бренд", "Бренд"),
			number("Диагональ", "Диагонал", "дюйм", "дюйм", 1),
			boolean("Smart TV", "Smart TV"),
		}},
		{ru: "Бытовая техника", tg: "Техникаи рӯзгор",
			attributes: []Attribute{text("Бренд", "Бренд"), number("Мощность", "Иқтидор", "Вт", "Вт", 0)},
			children: []templateCategory{
				{ru: "Холодильники", tg: "Яхдонҳо", attributes: []Attribute{number("Объём", "Ҳаҷм", "л", "л", 0)}},
				{ru: "Стиральные машины", tg: "Мошинҳои ҷомашӯӣ", attributes: []Attribute{number("Загрузка", "Гунҷоиш", "кг", "кг", 1)}},
			}},
		{ru: "Аксессуары", tg: "Лавозимот", attributes: []Attribute{
			text("Бренд", "Бренд"), text("Совместимость", "Мувофиқат"),
		}},
	},
	"clothing": {
		clothes("Женская одежда", "Либоси занона",
			templateCategory{ru: "Платья", tg: "Куртаҳо"}, templateCategory{ru: "Верхняя одежда", tg: "Либоси болопӯш"}),
		clothes("Мужская одежда", "Либоси мардона",
			templateCategory{ru: "Рубашки и футболки", tg: "Куртаҳо ва футболкаҳо"}, templateCategory{ru: "Брюки и джинсы", tg: "Шимҳо ва ҷинсҳо"},
			templateCategory{ru: "Верхняя одежда", tg: "Либоси болопӯш"}),
		clothes("Детская одежда", "Либоси кӯдакона"),
		{ru: "Обувь", tg: "Пойафзол", attributes: []Attribute{
			choice(Select, "Для кого", "Барои кӣ", "Женская", "Занона", "Мужская", "Мардона", "Детская", "Кӯдакона"),
			choice(Multiselect, "Материал верха", "Маводи рӯй", "Кожа", "Чарм", "Искусственная кожа", "Чарми сунъӣ", "Текстиль", "Матоъ"),
			season(),
		}},
		{ru: "Сумки и аксессуары", tg: "Сумкаҳо ва лавозимот"},
	},
}

func clothes(ru, tg string, children ...templateCategory) templateCategory {
	return templateCategory{ru: ru, tg: tg, children: children, attributes: []Attribute{
		choice(Multiselect, "Материал", "Матоъ", "Хлопок", "Пахта", "Шёлк", "Абрешим", "Шерсть", "Пашм", "Синтетика", "Синтетика"),
		season(),
	}}
}

func season() Attribute {
	return choice(Multiselect, "Сезон", "Мавсим", "Зима", "Зимистон", "Весна", "Баҳор", "Лето", "Тобистон", "Осень", "Тирамоҳ")
}

func text(ru, tg string) Attribute {
	return Attribute{Type: Text, AttributeInput: AttributeInput{NameRU: ru, NameTG: tg, OnCard: true}}
}

func boolean(ru, tg string) Attribute {
	return Attribute{Type: Boolean, AttributeInput: AttributeInput{NameRU: ru, NameTG: tg, OnCard: true, Filterable: true}}
}

// number - неотрицательное число с единицей.
func number(ru, tg, unitRU, unitTG string, decimals int) Attribute {
	return Attribute{Type: Number, AttributeInput: AttributeInput{
		NameRU: ru, NameTG: tg, UnitRU: unitRU, UnitTG: unitTG, Decimals: decimals, Min: new(decimal.Decimal), OnCard: true, Filterable: true,
	}}
}

// choice - атрибут с вариантами, names - пары русских и таджикских названий.
func choice(kind AttributeType, ru, tg string, names ...string) Attribute {
	a := Attribute{Type: kind, AttributeInput: AttributeInput{NameRU: ru, NameTG: tg, OnCard: true, Filterable: true}}
	for i := 0; i < len(names); i += 2 {
		a.Options = append(a.Options, Option{NameRU: names[i], NameTG: names[i+1]})
	}
	return a
}
