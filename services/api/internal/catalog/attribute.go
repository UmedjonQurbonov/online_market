package catalog

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/audit"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/decimal"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/store"
)

const (
	// MaxSchema - сколько атрибутов может быть у товара вместе с унаследованными.
	MaxSchema = 50
	// MaxAttributes - лимит на магазин: при изменениях они загружаются целиком.
	MaxAttributes = 1000
	// MaxOptions - сколько вариантов может быть у атрибута.
	MaxOptions = 200

	maxUnitLength = 20
	maxPosition   = 999
)

var (
	// ErrInvalidType - неизвестный тип атрибута.
	ErrInvalidType = errors.New("catalog: invalid attribute type")
	// ErrInvalidUnit - единица длиннее 20 символов, без русской записи или не у числа.
	ErrInvalidUnit = errors.New("catalog: invalid unit")
	// ErrInvalidDecimals - знаков после запятой не от 0 до 3 или это не число.
	ErrInvalidDecimals = errors.New("catalog: invalid decimals")
	// ErrInvalidRange - минимум больше максимума, лишние знаки или это не число.
	ErrInvalidRange = errors.New("catalog: invalid range")
	// ErrInvalidFilter - по тексту фильтровать нельзя.
	ErrInvalidFilter = errors.New("catalog: text attribute cannot be a filter")
	// ErrInvalidPosition - порядок не от 0 до 999.
	ErrInvalidPosition = errors.New("catalog: invalid position")
	// ErrInvalidOptions - вариантов нет или слишком много, есть одинаковые,
	// неверно названные или чужие.
	ErrInvalidOptions = errors.New("catalog: invalid options")
	// ErrAttributeExists - атрибут с таким названием уже есть на одном пути от
	// корня. Возможна и при переносе категории.
	ErrAttributeExists = errors.New("catalog: attribute exists")
	// ErrAttributeLimit - превышен MaxSchema или MaxAttributes.
	ErrAttributeLimit = errors.New("catalog: attribute limit reached")
	// ErrHasAttributes - категорию с атрибутами удалить нельзя.
	ErrHasAttributes = errors.New("catalog: category has attributes")
)

// AttributeType - вид значения. Изменить его у созданного атрибута нельзя.
type AttributeType string

const (
	Text        AttributeType = "text"
	Number      AttributeType = "number"
	Boolean     AttributeType = "boolean"
	Select      AttributeType = "select"
	Multiselect AttributeType = "multiselect"
)

func (t AttributeType) valid() bool {
	switch t {
	case Text, Number, Boolean, Select, Multiselect:
		return true
	}
	return false
}

func (t AttributeType) hasOptions() bool { return t == Select || t == Multiselect }

// Option - вариант выбора. У нового ID пуст.
type Option struct {
	ID     pgtype.UUID `json:"id"`
	NameRU string      `json:"name_ru"`
	NameTG string      `json:"name_tg"`
}

// AttributeInput - то, что сотрудник может изменить.
type AttributeInput struct {
	NameRU, NameTG string
	// Единица, знаки после запятой и границы есть только у Number.
	UnitRU, UnitTG string
	Decimals       int
	Min, Max       *decimal.Decimal
	Required       bool // проверяется при сохранении товара
	Filterable     bool
	OnCard         bool
	Position       int
	Options        []Option // только у Select и Multiselect, в порядке показа
	// DistinguishesVariants - значение задаётся у каждого варианта товара, а не у
	// товара целиком. Только у Select.
	DistinguishesVariants bool
}

// Attribute - характеристика товаров категории и её подкатегорий.
type Attribute struct {
	ID, CategoryID pgtype.UUID
	Type           AttributeType
	AttributeInput
	Products int // у скольких товаров заполнен, только в Schema
}

// Schema возвращает атрибуты товаров категории вместе с унаследованными:
// сначала атрибуты верхних категорий.
func (s *Service) Schema(ctx context.Context, storeID, categoryID pgtype.UUID) ([]Attribute, error) {
	var schema []Attribute
	err := s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error {
		q := queries.New(tx)
		categories, err := load(ctx, q)
		if err != nil {
			return err
		}
		if _, ok := categories.find(categoryID); !ok {
			return ErrNotFound
		}
		attributes, err := loadAttributes(ctx, q)
		if err != nil {
			return err
		}
		schema = schemaOf(categories, attributes, categoryID)
		if err := loadOptions(ctx, q, schema); err != nil {
			return err
		}
		ids := make([]pgtype.UUID, len(schema))
		for i, a := range schema {
			ids[i] = a.ID
		}
		counts, err := q.CountAttributeProducts(ctx, ids)
		if err != nil {
			return fmt.Errorf("count attribute products: %w", err)
		}
		for _, row := range counts {
			i := slices.IndexFunc(schema, func(a Attribute) bool { return a.ID == row.AttributeID })
			schema[i].Products = int(row.Products)
		}
		return nil
	})
	return schema, err
}

// CreateAttribute добавляет атрибут категории от имени userID.
func (s *Service) CreateAttribute(ctx context.Context, userID, storeID, categoryID pgtype.UUID, kind AttributeType, input AttributeInput) (Attribute, error) {
	input, err := cleanAttribute(kind, input)
	if err != nil {
		return Attribute{}, err
	}
	created := Attribute{CategoryID: categoryID, Type: kind, AttributeInput: input}
	err = s.change(ctx, storeID, func(q *queries.Queries, categories tree) error {
		if _, ok := categories.find(categoryID); !ok {
			return ErrNotFound
		}
		if !ownOptions(input.Options, nil) {
			return ErrInvalidOptions
		}
		attributes, err := loadAttributes(ctx, q)
		if err != nil {
			return err
		}
		if len(attributes) >= MaxAttributes {
			return ErrAttributeLimit
		}
		if err := checkSchemas(categories, append(attributes, created)); err != nil {
			return err
		}
		return insertAttribute(ctx, q, userID, &created)
	})
	if err != nil {
		return Attribute{}, err
	}
	return created, nil
}

// insertAttribute записывает проверенный атрибут и заполняет его ID и ID вариантов.
func insertAttribute(ctx context.Context, q *queries.Queries, userID pgtype.UUID, a *Attribute) (err error) {
	a.ID, err = q.CreateAttribute(ctx, queries.CreateAttributeParams{
		CategoryID: a.CategoryID, Type: string(a.Type),
		NameRu: a.NameRU, NameTg: a.NameTG, UnitRu: a.UnitRU, UnitTg: a.UnitTG,
		Decimals: int16(a.Decimals), MinValue: decimal.ToNumeric(a.Min), MaxValue: decimal.ToNumeric(a.Max),
		Required: a.Required, Filterable: a.Filterable, OnCard: a.OnCard, Position: int32(a.Position),
		DistinguishesVariants: a.DistinguishesVariants,
	})
	if err != nil {
		return fmt.Errorf("create attribute: %w", err)
	}
	if err := saveOptions(ctx, q, a); err != nil {
		return err
	}
	changes := map[string]audit.Change{}
	for name, value := range a.fields() {
		changes[name] = audit.Change{New: value}
	}
	return audit.Record(ctx, q, audit.Entry{UserID: userID, Action: audit.AttributeCreate, ObjectID: a.ID, Changes: changes})
}

// UpdateAttribute заменяет всё, кроме типа и категории. Варианты, которых нет в
// input, удаляются.
func (s *Service) UpdateAttribute(ctx context.Context, userID, storeID, id pgtype.UUID, input AttributeInput) (Attribute, error) {
	var updated Attribute
	err := s.change(ctx, storeID, func(q *queries.Queries, categories tree) error {
		attributes, i, err := findAttribute(ctx, q, id)
		if err != nil {
			return err
		}
		old := attributes[i]
		updated = old
		if updated.AttributeInput, err = cleanAttribute(old.Type, input); err != nil {
			return err
		}
		if !ownOptions(updated.Options, old.Options) {
			return ErrInvalidOptions
		}
		attributes[i] = updated
		if err := checkSchemas(categories, attributes); err != nil {
			return err
		}
		if old.DistinguishesVariants != updated.DistinguishesVariants {
			used, err := q.CountAttributeProducts(ctx, []pgtype.UUID{id})
			if err != nil {
				return fmt.Errorf("count attribute products: %w", err)
			}
			if len(used) > 0 {
				return ErrAttributeInUse
			}
		}
		if reflect.DeepEqual(old.fields(), updated.fields()) {
			return nil
		}
		input := updated.AttributeInput
		err = q.UpdateAttribute(ctx, queries.UpdateAttributeParams{
			ID: id, NameRu: input.NameRU, NameTg: input.NameTG, UnitRu: input.UnitRU, UnitTg: input.UnitTG,
			Decimals: int16(input.Decimals), MinValue: decimal.ToNumeric(input.Min), MaxValue: decimal.ToNumeric(input.Max),
			Required: input.Required, Filterable: input.Filterable, OnCard: input.OnCard, Position: int32(input.Position),
			DistinguishesVariants: input.DistinguishesVariants,
		})
		if err != nil {
			return fmt.Errorf("update attribute: %w", err)
		}
		if err := saveOptions(ctx, q, &updated); err != nil {
			return err
		}
		changes := map[string]audit.Change{}
		before := old.fields()
		for name, value := range updated.fields() {
			if !reflect.DeepEqual(before[name], value) {
				changes[name] = audit.Change{Old: before[name], New: value}
			}
		}
		return audit.Record(ctx, q, audit.Entry{UserID: userID, Action: audit.AttributeUpdate, ObjectID: id, Changes: changes})
	})
	if err != nil {
		return Attribute{}, err
	}
	return updated, nil
}

// DeleteAttribute удаляет атрибут вместе с вариантами выбора и значениями у
// товаров. Отличие нельзя удалить, если варианты товара станут одинаковыми.
func (s *Service) DeleteAttribute(ctx context.Context, userID, storeID, id pgtype.UUID) error {
	return s.change(ctx, storeID, func(q *queries.Queries, categories tree) error {
		attributes, i, err := findAttribute(ctx, q, id)
		if err != nil {
			return err
		}
		if a := attributes[i]; a.DistinguishesVariants {
			rest := slices.Delete(slices.Clone(attributes), i, i+1)
			if err := checkDistinct(ctx, q, categories, rest, categories.branch(a.CategoryID)); err != nil {
				return err
			}
		}
		if err := q.DeleteAttribute(ctx, id); err != nil {
			return fmt.Errorf("delete attribute: %w", err)
		}
		changes := map[string]audit.Change{}
		for name, value := range attributes[i].fields() {
			changes[name] = audit.Change{Old: value}
		}
		return audit.Record(ctx, q, audit.Entry{UserID: userID, Action: audit.AttributeDelete, ObjectID: id, Changes: changes})
	})
}

// fields - содержимое атрибута для сравнения и аудит-лога.
func (a Attribute) fields() map[string]any {
	fields := map[string]any{
		"category_id": a.CategoryID, "type": a.Type, "name_ru": a.NameRU, "name_tg": a.NameTG,
		"required": a.Required, "filterable": a.Filterable, "on_card": a.OnCard, "position": a.Position,
		"distinguishes_variants": a.DistinguishesVariants,
	}
	if a.Type == Number {
		fields["unit_ru"], fields["unit_tg"], fields["decimals"] = a.UnitRU, a.UnitTG, a.Decimals
		fields["min"], fields["max"] = a.Min, a.Max
	}
	if a.Type.hasOptions() {
		fields["options"] = a.Options
	}
	return fields
}

// loadAttributes возвращает все атрибуты магазина без вариантов, в порядке показа.
func loadAttributes(ctx context.Context, q *queries.Queries) ([]Attribute, error) {
	rows, err := q.ListAttributes(ctx)
	if err != nil {
		return nil, fmt.Errorf("list attributes: %w", err)
	}
	attributes := make([]Attribute, len(rows))
	for i, row := range rows {
		attributes[i] = Attribute{
			ID: row.ID, CategoryID: row.CategoryID, Type: AttributeType(row.Type),
			AttributeInput: AttributeInput{
				NameRU: row.NameRu, NameTG: row.NameTg, UnitRU: row.UnitRu, UnitTG: row.UnitTg,
				Decimals: int(row.Decimals), Min: decimal.FromNumeric(row.MinValue), Max: decimal.FromNumeric(row.MaxValue),
				Required: row.Required, Filterable: row.Filterable, OnCard: row.OnCard, Position: int(row.Position),
				DistinguishesVariants: row.DistinguishesVariants,
			},
		}
	}
	return attributes, nil
}

// findAttribute возвращает все атрибуты и номер искомого, с его вариантами.
func findAttribute(ctx context.Context, q *queries.Queries, id pgtype.UUID) ([]Attribute, int, error) {
	attributes, err := loadAttributes(ctx, q)
	if err != nil {
		return nil, 0, err
	}
	for i := range attributes {
		if attributes[i].ID == id {
			return attributes, i, loadOptions(ctx, q, attributes[i:i+1])
		}
	}
	return nil, 0, ErrNotFound
}

// loadOptions заполняет варианты атрибутов.
func loadOptions(ctx context.Context, q *queries.Queries, attributes []Attribute) error {
	index := map[pgtype.UUID]int{}
	ids := []pgtype.UUID{}
	for i, a := range attributes {
		if a.Type.hasOptions() {
			index[a.ID] = i
			ids = append(ids, a.ID)
			attributes[i].Options = nil
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := q.ListAttributeOptions(ctx, ids)
	if err != nil {
		return fmt.Errorf("list attribute options: %w", err)
	}
	for _, row := range rows {
		a := &attributes[index[row.AttributeID]]
		a.Options = append(a.Options, Option{ID: row.ID, NameRU: row.NameRu, NameTG: row.NameTg})
	}
	return nil
}

// saveOptions записывает варианты и читает их обратно: у новых появились ID.
func saveOptions(ctx context.Context, q *queries.Queries, a *Attribute) error {
	if !a.Type.hasOptions() {
		return nil
	}
	params := queries.SaveOptionsParams{AttributeID: a.ID}
	keep := []pgtype.UUID{}
	for _, o := range a.Options {
		params.Ids = append(params.Ids, o.ID)
		params.NamesRu = append(params.NamesRu, o.NameRU)
		params.NamesTg = append(params.NamesTg, o.NameTG)
		if o.ID.Valid {
			keep = append(keep, o.ID)
		}
	}
	if err := q.DeleteOtherOptions(ctx, queries.DeleteOtherOptionsParams{AttributeID: a.ID, Keep: keep}); err != nil {
		return fmt.Errorf("delete options: %w", err)
	}
	if err := q.SaveOptions(ctx, params); err != nil {
		return fmt.Errorf("save options: %w", err)
	}
	one := []Attribute{*a}
	if err := loadOptions(ctx, q, one); err != nil {
		return err
	}
	*a = one[0]
	return nil
}

// ownOptions сообщает, что ID вариантов взяты у этого атрибута и не повторяются.
func ownOptions(options, existing []Option) bool {
	unused := map[pgtype.UUID]bool{}
	for _, o := range existing {
		unused[o.ID] = true
	}
	for _, o := range options {
		if o.ID.Valid && !unused[o.ID] {
			return false
		}
		delete(unused, o.ID)
	}
	return true
}

// schemaOf собирает атрибуты на пути от корня до категории.
func schemaOf(categories tree, attributes []Attribute, categoryID pgtype.UUID) []Attribute {
	schema := []Attribute{}
	if category, ok := categories.find(categoryID); ok && category.ParentID.Valid {
		schema = schemaOf(categories, attributes, category.ParentID)
	}
	for _, a := range attributes {
		if a.CategoryID == categoryID {
			schema = append(schema, a)
		}
	}
	return schema
}

// checkSchemas проверяет правила наследования во всём дереве после изменения.
// До него дерево было верным, поэтому ошибка относится именно к изменению.
func checkSchemas(categories tree, attributes []Attribute) error {
	own := map[pgtype.UUID][]string{}
	variants := map[pgtype.UUID]int{} // атрибутов-отличий у категории
	for _, a := range attributes {
		own[a.CategoryID] = append(own[a.CategoryID], strings.ToLower(a.NameRU))
		if a.DistinguishesVariants {
			variants[a.CategoryID]++
		}
	}
	children := map[pgtype.UUID][]pgtype.UUID{}
	for _, c := range categories {
		children[c.ParentID] = append(children[c.ParentID], c.ID)
	}
	names := map[string]bool{} // атрибуты на пути от корня
	onPath := 0                // из них отличий
	var visit func(parent pgtype.UUID) error
	visit = func(parent pgtype.UUID) error {
		for _, id := range children[parent] {
			if onPath += variants[id]; onPath > MaxVariantAttributes {
				return ErrVariantAttributeLimit
			}
			for _, name := range own[id] {
				if names[name] {
					return ErrAttributeExists
				}
				names[name] = true
			}
			if len(names) > MaxSchema {
				return ErrAttributeLimit
			}
			if err := visit(id); err != nil {
				return err
			}
			for _, name := range own[id] {
				delete(names, name)
			}
			onPath -= variants[id]
		}
		return nil
	}
	return visit(pgtype.UUID{})
}

func cleanAttribute(kind AttributeType, input AttributeInput) (AttributeInput, error) {
	if !kind.valid() {
		return input, ErrInvalidType
	}
	var err error
	if input.NameRU, input.NameTG, err = cleanNames(input.NameRU, input.NameTG); err != nil {
		return input, err
	}
	if input.UnitRU, input.UnitTG, err = cleanUnit(input.UnitRU, input.UnitTG); err != nil {
		return input, err
	}
	if input.Decimals < 0 || input.Decimals > decimal.Digits {
		return input, ErrInvalidDecimals
	}
	for _, limit := range []*decimal.Decimal{input.Min, input.Max} {
		if limit != nil && !limit.Fits(input.Decimals) {
			return input, ErrInvalidRange
		}
	}
	if input.Min != nil && input.Max != nil && *input.Min > *input.Max {
		return input, ErrInvalidRange
	}
	if kind != Number {
		switch {
		case input.UnitRU != "":
			return input, ErrInvalidUnit
		case input.Decimals != 0:
			return input, ErrInvalidDecimals
		case input.Min != nil || input.Max != nil:
			return input, ErrInvalidRange
		}
	}
	if kind == Text && input.Filterable {
		return input, ErrInvalidFilter
	}
	if kind != Select && input.DistinguishesVariants {
		return input, ErrInvalidVariantAttribute
	}
	if input.Position < 0 || input.Position > maxPosition {
		return input, ErrInvalidPosition
	}
	input.Options, err = cleanOptions(kind, input.Options)
	return input, err
}

// cleanUnit проверяет единицу измерения. Русская запись обязательна, если есть
// таджикская.
func cleanUnit(ru, tg string) (string, string, error) {
	ru, tg = strings.TrimSpace(ru), strings.TrimSpace(tg)
	if ru == "" && tg == "" {
		return "", "", nil
	}
	ru, tg, err := cleanNames(ru, tg)
	if err != nil || utf8.RuneCountInString(ru) > maxUnitLength || utf8.RuneCountInString(tg) > maxUnitLength {
		return "", "", ErrInvalidUnit
	}
	return ru, tg, nil
}

func cleanOptions(kind AttributeType, options []Option) ([]Option, error) {
	if !kind.hasOptions() {
		if len(options) > 0 {
			return nil, ErrInvalidOptions
		}
		return nil, nil
	}
	if len(options) == 0 || len(options) > MaxOptions {
		return nil, ErrInvalidOptions
	}
	cleaned := make([]Option, len(options))
	names := map[string]bool{}
	for i, o := range options {
		var err error
		if o.NameRU, o.NameTG, err = cleanNames(o.NameRU, o.NameTG); err != nil || names[strings.ToLower(o.NameRU)] {
			return nil, ErrInvalidOptions
		}
		names[strings.ToLower(o.NameRU)] = true
		cleaned[i] = o
	}
	return cleaned, nil
}

// cleanNames проверяет пару названий: русское обязательно, таджикское - нет.
func cleanNames(ru, tg string) (string, string, error) {
	ru, err := store.CleanName(ru)
	if err != nil {
		return "", "", ErrInvalidNameRU
	}
	if tg = strings.TrimSpace(tg); tg != "" {
		if tg, err = store.CleanName(tg); err != nil {
			return "", "", ErrInvalidNameTG
		}
	}
	return ru, tg, nil
}
