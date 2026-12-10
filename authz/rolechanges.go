package authz

import (
	"context"
	"time"
)

// RoleState is a custom role as one change of it saw it: what the audit row keeps of it.
type RoleState struct {
	Name   string
	Grants []Grant
	Attrs  map[string][]string
}

// RoleChange is one create, update or delete of a custom role, from the audit trail.
type RoleChange struct {
	ID     int
	Action string // "create", "update" or "delete"
	// Actor is who made the change; the zero Subject when it was made by no one (a migration).
	Actor Subject
	// Before is nil for a create, After nil for a delete.
	Before, After *RoleState
	// Holders is how many subjects held the role when it changed.
	Holders int
	At      time.Time
}

// RoleHistory is a page of a role's changes, newest first, and what a reader needs to tell
// where the role came from when the audit trail does not say.
type RoleHistory struct {
	Changes []RoleChange
	// Total counts every change of the role.
	Total int
	// Created says a "create" change exists. A role inserted outside the application has none.
	Created bool
	// Earliest is the state before the oldest change; nil when there is no change or it was a create.
	Earliest *RoleState
	// CreatedBy and CreatedAt are the role row's own.
	CreatedBy int
	CreatedAt time.Time
}

// RoleChangeStore is the part of a Store that answers a custom role's history. gormstore reads it from
// the audit rows it writes; authztest.MemoryStore keeps a log.
type RoleChangeStore interface {
	// RoleChanges returns the changes of the role from offset, newest first, at most limit.
	// A role that does not exist is ErrRoleNotFound.
	RoleChanges(ctx context.Context, id, offset, limit int) (RoleHistory, error)
}
