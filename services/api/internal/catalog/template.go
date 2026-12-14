package catalog

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/audit"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
)

var (
	// ErrInvalidTemplate - такого шаблона нет.
	ErrInvalidTemplate = errors.New("catalog: invalid template")
	// ErrCatalogNotEmpty - шаблон применяется только к пустому каталогу.
	ErrCatalogNotEmpty = errors.New("catalog: catalog is not empty")
)

// ApplyTemplate создаёт стартовые категории и атрибуты от имени userID. Дальше
// это обычные категории: связи с шаблоном у них нет.
func (s *Service) ApplyTemplate(ctx context.Context, userID, storeID pgtype.UUID, name string) error {
	template, ok := templates[name]
	if !ok {
		return ErrInvalidTemplate
	}
	return s.change(ctx, storeID, func(q *queries.Queries, categories tree) error {
		if len(categories) > 0 {
			return ErrCatalogNotEmpty
		}
		err := audit.Record(ctx, q, audit.Entry{
			UserID: userID, Action: audit.TemplateApply,
			Changes: map[string]audit.Change{"template": {New: name}},
		})
		if err != nil {
			return err
		}
		return createTemplate(ctx, q, userID, pgtype.UUID{}, template)
	})
}

func createTemplate(ctx context.Context, q *queries.Queries, userID, parentID pgtype.UUID, template []templateCategory) error {
	for _, item := range template {
		category := Category{CategoryInput: CategoryInput{ParentID: parentID, NameRU: item.ru, NameTG: item.tg}}
		if err := insertCategory(ctx, q, userID, &category); err != nil {
			return err
		}
		for i, a := range item.attributes {
			a.CategoryID, a.Position = category.ID, i
			if err := insertAttribute(ctx, q, userID, &a); err != nil {
				return err
			}
		}
		if err := createTemplate(ctx, q, userID, category.ID, item.children); err != nil {
			return err
		}
	}
	return nil
}
