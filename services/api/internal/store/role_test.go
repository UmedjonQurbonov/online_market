package store

import "testing"

// Таблица прав записана отдельно от кода: изменить права случайно нельзя.
func TestPermissions(t *testing.T) {
	everyone := []Role{Owner, Admin, Manager, CatalogManager, Analyst}
	want := map[Permission]map[Role]bool{
		ViewStore:    {Owner: true, Admin: true, Manager: true, CatalogManager: true, Analyst: true},
		EditSettings: {Owner: true, Admin: true},
		EditCatalog:  {Owner: true, Admin: true, CatalogManager: true},
		ManageOrders: {Owner: true, Admin: true, Manager: true},
		ViewStats:    {Owner: true, Admin: true, Manager: true, Analyst: true},
	}
	for permission := range permissions {
		if want[permission] == nil {
			t.Errorf("permission %q is not covered by this test", permission)
		}
	}
	for permission, allowed := range want {
		for _, role := range append(everyone, "", "superuser") {
			if got := role.Can(permission); got != allowed[role] {
				t.Errorf("%q.Can(%q) = %v, want %v", role, permission, got, allowed[role])
			}
		}
	}
	if Owner.Can("unknown") {
		t.Error("unknown permission is allowed")
	}
}
