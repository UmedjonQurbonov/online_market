package store

import (
	"maps"
	"slices"
)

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
	// EditCatalog - менять каталог. Смотреть его можно с ViewStore.
	EditCatalog Permission = "catalog.edit"
	// ManageOrders - смотреть заказы и менять их статус. Отдельно от ViewStore:
	// в заказах телефоны и адреса покупателей.
	ManageOrders Permission = "orders.manage"
	// ViewStats - смотреть показатели магазина. Данных покупателей в них нет.
	ViewStats Permission = "stats.view"
)

// permissions перечисляет роли, которым разрешено действие. Чего здесь нет,
// то запрещено.
var permissions = map[Permission][]Role{
	ViewStore:    {Owner, Admin, Manager, CatalogManager, Analyst},
	EditSettings: {Owner, Admin},
	EditCatalog:  {Owner, Admin, CatalogManager},
	ManageOrders: {Owner, Admin, Manager},
	ViewStats:    {Owner, Admin, Manager, Analyst},
}

// Permissions возвращает все разрешения роли по алфавиту.
func (r Role) Permissions() []Permission {
	allowed := []Permission{}
	for _, p := range slices.Sorted(maps.Keys(permissions)) {
		if r.Can(p) {
			allowed = append(allowed, p)
		}
	}
	return allowed
}

// Can сообщает, разрешено ли роли действие.
func (r Role) Can(p Permission) bool { return slices.Contains(permissions[p], r) }
