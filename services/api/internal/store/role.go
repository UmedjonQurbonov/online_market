package store

import "slices"

// Role - роль сотрудника в магазине.
type Role string

const (
	Owner          Role = "owner"
	Admin          Role = "admin"
	Manager        Role = "manager"
	CatalogManager Role = "catalog_manager"
	Analyst        Role = "analyst"
)

// Permission - действие в магазине. Новое разрешение добавляется вместе с
// первым маршрутом, который его проверяет.
type Permission string

const (
	// ViewStore - открыть магазин в админке.
	ViewStore Permission = "store.view"
	// EditSettings - менять настройки магазина.
	EditSettings Permission = "settings.edit"
)

// permissions перечисляет роли, которым разрешено действие. Чего здесь нет,
// то запрещено.
var permissions = map[Permission][]Role{
	ViewStore:    {Owner, Admin, Manager, CatalogManager, Analyst},
	EditSettings: {Owner, Admin},
}

// Can сообщает, разрешено ли роли действие.
func (r Role) Can(p Permission) bool { return slices.Contains(permissions[p], r) }
