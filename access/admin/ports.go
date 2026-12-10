package admin

import (
	"context"

	"github.com/wssto2/go-core/authz"
)

// Store is what role administration reads and writes: the authz store plus the
// holder queries. authz/gormstore.Store is one.
type Store interface {
	authz.Store
	authz.HolderStore
	authz.RoleChangeStore
}

// Transactor runs fn in one database transaction. database.Transactor is one;
// it is what makes replacing a role all-or-nothing.
type Transactor interface {
	WithinTransaction(ctx context.Context, fn func(ctx context.Context) error) error
}

// ScopeCatalog is what an application knows about the places a role can be
// given at, below the hierarchy's root. It is also the engine's ScopeResolver,
// so one value serves both.
//
// An application without tenancy has only the root and passes NoScopes.
type ScopeCatalog interface {
	authz.ScopeResolver

	// Names returns the display name of each given scope that exists. A scope
	// missing from the result does not exist.
	Names(ctx context.Context, scopes []authz.Scope) (map[authz.Scope]string, error)
	// Options lists every place below the root, parents before their children.
	Options(ctx context.Context) ([]ScopeOption, error)
}

// ScopeOption is one place a role can be given at.
type ScopeOption struct {
	Scope authz.Scope
	Name  string
	// Parent is the place one level up; the root scope for a first-level place.
	Parent authz.Scope
}

// SubjectDirectory is what an application knows about who can hold a role.
type SubjectDirectory interface {
	// SubjectNames returns the display name of each given subject that exists.
	// A subject missing from the result does not exist.
	SubjectNames(ctx context.Context, subjects []authz.Subject) (map[authz.Subject]string, error)
}

// NoScopes is the ScopeCatalog of an application without tenancy: the root is
// the only place.
func NoScopes() ScopeCatalog { return noScopes{} }

type noScopes struct{}

func (noScopes) Parent(context.Context, authz.Scope) (authz.Scope, error) {
	return authz.Scope{}, authz.ErrInvalidScope
}

func (noScopes) Names(context.Context, []authz.Scope) (map[authz.Scope]string, error) {
	return nil, nil
}

func (noScopes) Options(context.Context) ([]ScopeOption, error) { return nil, nil }

// The permissions administration is guarded by. The ids are fixed, so the
// generated TypeScript always matches; Install defines them in the catalogue
// when the application has not.
const (
	// ViewRoles reads roles, their holders and comparisons.
	ViewRoles = "iam.role:view"
	// ManageRoles creates and edits custom roles and replaces one by another.
	ManageRoles = "iam.role:manage"
	// DeleteRoles deletes a custom role nobody holds. It is its own permission:
	// managing roles does not include it.
	DeleteRoles = "iam.role:delete"
	// ViewAccess reads what a subject may do and why.
	ViewAccess = "iam.user:view"
	// ManageBindings gives and takes away roles, at the scope it is held at. It
	// is the permission delegation is keyed on and the one nobody may lose their
	// own last access to.
	ManageBindings = "iam.user:manage"
)

// The permissions that gate the access of a service account, in place of ViewAccess and ManageBindings, which are for
// people. identity.WithServiceAccounts defines them (identity/serviceaccount.View and Manage); the ids are fixed.
// A catalogue without them has no service accounts: their access answers not-found.
const (
	// ViewServiceAccountAccess reads what a service account may do and why.
	ViewServiceAccountAccess = "iam.serviceaccount:view"
	// ManageServiceAccountBindings gives and takes away the roles of a service account, at the scope it is held at.
	ManageServiceAccountBindings = "iam.serviceaccount:manage"
)

// PermissionIDs returns the five ids.
func PermissionIDs() []string {
	return []string{ViewRoles, ManageRoles, DeleteRoles, ViewAccess, ManageBindings}
}

// RoleCheck judges a custom role the application has rules for beyond the catalogue's
// (a role is for one kind of vehicle, never for both). It runs on create and update,
// after the actor's right to manage roles and the role's own validation, and before the
// role is stored. Any problem it returns refuses the save as authz.invalid with the
// problems' codes, the answer the catalogue's own validation gives.
type RoleCheck func(ctx context.Context, role authz.Role) []authz.Problem

// BindingCheck judges a binding the application has rules for beyond delegation (a
// dealer's person is bound within that dealer). It runs before every bind, unbind and
// the re-binding of a role replacement, after the actor's rights are known; the error it
// returns is the answer, so build it with apperr.
type BindingCheck func(ctx context.Context, subject authz.Subject, binding authz.Binding) error

// SubjectReach says whether the actor may see a subject at all (a dealer administrator
// sees the people of their dealer). A subject out of reach answers not-found, like one
// that does not exist, on every route that names a subject. An error is the answer.
type SubjectReach func(ctx context.Context, subject authz.Subject) (bool, error)
