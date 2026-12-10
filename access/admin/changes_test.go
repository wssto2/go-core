//nolint:exhaustruct,lll,paralleltest,thelper,varnamelen
package admin_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wssto2/go-core/access/admin"
	"github.com/wssto2/go-core/authz"
	"github.com/wssto2/go-core/authz/authztest"
)

type inline struct{}

func (inline) WithinTransaction(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

// outsideStore is a store whose roles were inserted outside the application: it has no "create" change and
// answers the role row's own creator and time.
type outsideStore struct {
	*authztest.MemoryStore
	history authz.RoleHistory
}

func (o outsideStore) RoleChanges(ctx context.Context, id, offset, limit int) (authz.RoleHistory, error) {
	if _, err := o.MemoryStore.Role(ctx, id); err != nil {
		return authz.RoleHistory{}, err
	}
	h := o.history
	if offset < len(h.Changes) {
		h.Changes = h.Changes[offset:min(len(h.Changes), offset+limit)]
	} else {
		h.Changes = nil
	}
	return h, nil
}

func changesRoles(t *testing.T, wrap func(*authztest.MemoryStore) admin.Store) (*admin.Roles, *authztest.MemoryStore) {
	t.Helper()
	mem := authztest.NewMemoryStore()
	var store admin.Store = mem
	if wrap != nil {
		store = wrap(mem)
	}
	dir := newDirectory()
	engine, err := authz.NewEngine(authz.Config{
		Catalogue: catalogue(), Hierarchy: authztest.Hierarchy(), Roles: predefined(), Store: store, Resolver: dir,
	})
	require.NoError(t, err)
	roles, _, err := admin.New(admin.Config{Engine: engine, Store: store, Scopes: dir, Subjects: dir, Transactor: inline{}})
	require.NoError(t, err)
	for _, id := range []int{1, 3} {
		_, err = mem.Bind(context.Background(), authz.Subject{}, authz.Binding{Subject: user(id), Role: authz.RoleRef{Key: "webmaster"}, Scope: authztest.Org()})
		require.NoError(t, err)
	}
	engine.EvictAll()
	_, err = mem.Bind(context.Background(), authz.Subject{}, authz.Binding{Subject: user(2), Role: authz.RoleRef{Key: "seller"}, Scope: authztest.Dealer(10)})
	require.NoError(t, err)
	engine.EvictAll()
	return roles, mem
}

func TestRoleChangesTellWhatChanged(t *testing.T) {
	roles, mem := changesRoles(t, nil)
	created, err := roles.Create(as(1), admin.RoleDraft{Name: "Clerk", Grants: []authz.Grant{
		{Permission: "crm.lead:view", Qualifier: authz.QualifierOwn}, {Permission: "crm.customer:view", Qualifier: authz.QualifierAll},
	}})
	require.NoError(t, err)
	id := created.ID
	_, err = mem.Bind(context.Background(), authz.Subject{}, authz.Binding{Subject: user(5), Role: authz.RoleRef{ID: id}, Scope: authztest.Dealer(10)})
	require.NoError(t, err)

	_, err = roles.Update(as(3), created.Ref, admin.RoleDraft{
		Name: "Clerk 2", Grants: []authz.Grant{{Permission: "crm.lead:view", Qualifier: authz.QualifierAll}, {Permission: "iam.role:view", Qualifier: authz.QualifierAll}},
		Attrs: map[string][]string{"vehiclekind": {"used"}},
	})
	require.NoError(t, err)

	page, err := roles.Changes(as(1), created.Ref, 1, 20)
	require.NoError(t, err)
	assert.Equal(t, 2, page.Total)
	require.Len(t, page.Changes, 2)

	update, create := page.Changes[0], page.Changes[1]
	assert.Equal(t, "update", update.Action)
	assert.Equal(t, &admin.RoleActor{Subject: user(3), Name: "Cvita"}, update.Actor)
	assert.Equal(t, &admin.NameChange{Before: "Clerk", After: "Clerk 2"}, update.Name)
	assert.Equal(t, &admin.AttrsChange{Before: map[string][]string{}, After: map[string][]string{"vehiclekind": {"used"}}}, update.Attrs)
	assert.Equal(t, []authz.Grant{{Permission: "iam.role:view", Qualifier: authz.QualifierAll}}, update.Added)
	assert.Equal(t, []authz.Grant{{Permission: "crm.customer:view", Qualifier: authz.QualifierAll}}, update.Removed)
	assert.Equal(t, []admin.Requalified{{Permission: "crm.lead:view", Before: authz.QualifierOwn, After: authz.QualifierAll}}, update.Requalified)
	assert.Equal(t, 1, update.Holders)

	assert.Equal(t, "create", create.Action)
	assert.Equal(t, &admin.RoleActor{Subject: user(1), Name: "Ana"}, create.Actor)
	assert.Nil(t, create.Name)
	assert.Nil(t, create.Attrs)
	assert.Len(t, create.Added, 2, "a create adds every grant")
	assert.Equal(t, "crm.customer:view", create.Added[0].Permission, "sorted by permission")
	assert.Empty(t, create.Removed)
	assert.NotNil(t, create.Removed)
	assert.NotNil(t, create.Requalified)
	assert.Zero(t, create.Holders)
	assert.NotZero(t, create.ID)
	assert.False(t, create.At.IsZero())

	t.Run("paging and total", func(t *testing.T) {
		p, err := roles.Changes(as(1), created.Ref, 2, 1)
		require.NoError(t, err)
		assert.Equal(t, 2, p.Total)
		require.Len(t, p.Changes, 1)
		assert.Equal(t, "create", p.Changes[0].Action)
		assert.Equal(t, 2, p.Page)
		assert.Equal(t, 1, p.PerPage)

		p, err = roles.Changes(as(1), created.Ref, 3, 1)
		require.NoError(t, err)
		assert.Empty(t, p.Changes)
		assert.NotNil(t, p.Changes)
	})

	t.Run("a delete removes every grant", func(t *testing.T) {
		gone, err := roles.Create(as(1), admin.RoleDraft{Name: "Gone", Grants: authz.Grants(authz.QualifierAll, "crm.customer:view")})
		require.NoError(t, err)
		require.NoError(t, mem.DeleteRole(context.Background(), user(2), gone.ID))
		_, err = roles.Changes(as(1), gone.Ref, 1, 20)
		assert.Error(t, err, "a deleted role is not found")
	})
}

func TestRoleChangesActors(t *testing.T) {
	roles, mem := changesRoles(t, nil)
	r, err := mem.SaveRole(context.Background(), authz.Subject{}, authz.Role{Name: "System made", Grants: authz.Grants(authz.QualifierAll, "crm.customer:view")})
	require.NoError(t, err)
	_, err = mem.SaveRole(context.Background(), user(99), authz.Role{ID: r.ID, Name: "Renamed", Grants: r.Grants})
	require.NoError(t, err)

	page, err := roles.Changes(as(1), "1", 1, 20)
	require.NoError(t, err)
	require.Len(t, page.Changes, 2)
	assert.Equal(t, &admin.RoleActor{Subject: user(99), Name: ""}, page.Changes[0].Actor, "unknown to the directory: empty name")
	assert.Nil(t, page.Changes[1].Actor, "actor 0: no one")
}

func TestRoleChangesGuards(t *testing.T) {
	roles, _ := changesRoles(t, nil)

	_, err := roles.Changes(as(2), "1", 1, 20)
	assert.ErrorIs(t, err, authz.ErrForbidden, "viewing roles is required")

	_, err = roles.Changes(as(1), "nobody", 1, 20)
	assert.Error(t, err, "an unknown key")

	_, err = roles.Changes(as(1), "77", 1, 20)
	assert.Error(t, err, "an unknown id")

	page, err := roles.Changes(as(1), "seller", 1, 20)
	require.NoError(t, err)
	assert.Empty(t, page.Changes, "a predefined role has no changes")
	assert.NotNil(t, page.Changes)
	assert.Zero(t, page.Total)
}

func TestRoleChangesOriginOfARoleCreatedOutside(t *testing.T) {
	made := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	grants := authz.Grants(authz.QualifierAll, "crm.customer:view")
	update := func(id int) authz.RoleChange {
		return authz.RoleChange{
			ID: id, Action: "update", Actor: user(1), At: made.Add(time.Hour), Holders: 3,
			Before: &authz.RoleState{Name: "Old", Grants: grants}, After: &authz.RoleState{Name: "New", Grants: grants},
		}
	}

	var outside outsideStore
	roles, mem := changesRoles(t, func(m *authztest.MemoryStore) admin.Store {
		outside = outsideStore{MemoryStore: m}
		return &outside
	})
	r, err := mem.SaveRole(context.Background(), authz.Subject{}, authz.Role{Name: "New", Grants: authz.Grants(authz.QualifierAll, "iam.role:view")})
	require.NoError(t, err)

	t.Run("the last page ends with the derived create", func(t *testing.T) {
		outside.history = authz.RoleHistory{
			Changes: []authz.RoleChange{update(2), update(1)}, Total: 2, Earliest: &authz.RoleState{Name: "Old", Grants: grants},
			CreatedBy: 126, CreatedAt: made,
		}
		first, err := roles.Changes(as(1), "1", 1, 2)
		require.NoError(t, err)
		assert.Equal(t, 3, first.Total, "the origin is counted")
		require.Len(t, first.Changes, 2, "not on a page that is full of changes")

		last, err := roles.Changes(as(1), "1", 2, 2)
		require.NoError(t, err)
		require.Len(t, last.Changes, 1)
		origin := last.Changes[0]
		assert.Zero(t, origin.ID)
		assert.Equal(t, "create", origin.Action)
		assert.Equal(t, &admin.RoleActor{Subject: user(126), Name: ""}, origin.Actor)
		assert.Equal(t, grants, origin.Added, "the earliest known grants")
		assert.Zero(t, origin.Holders)
		assert.Equal(t, made, origin.At)
	})

	t.Run("without changes it is the only entry, with the current grants and no actor for created_by 0", func(t *testing.T) {
		outside.history = authz.RoleHistory{CreatedAt: made}
		page, err := roles.Changes(as(1), "1", 1, 20)
		require.NoError(t, err)
		assert.Equal(t, 1, page.Total)
		require.Len(t, page.Changes, 1)
		assert.Nil(t, page.Changes[0].Actor)
		assert.Equal(t, r.Grants, page.Changes[0].Added)
	})

	t.Run("with a create row there is no derived entry", func(t *testing.T) {
		create := authz.RoleChange{ID: 1, Action: "create", Actor: user(1), After: &authz.RoleState{Name: "New", Grants: grants}, At: made}
		outside.history = authz.RoleHistory{Changes: []authz.RoleChange{create}, Total: 1, Created: true, CreatedAt: made}
		page, err := roles.Changes(as(1), "1", 1, 20)
		require.NoError(t, err)
		assert.Equal(t, 1, page.Total)
		require.Len(t, page.Changes, 1)
		assert.NotZero(t, page.Changes[0].ID)
	})
}
