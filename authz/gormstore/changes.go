package gormstore

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/wssto2/go-core/apperr"
	"github.com/wssto2/go-core/audit"
	"github.com/wssto2/go-core/authz"
	"gorm.io/gorm"
)

var _ authz.RoleChangeStore = (*Store)(nil)

// RoleChanges implements authz.RoleChangeStore: the audit rows of the role (EntityRole), newest first.
// A store built without WithAudit writes none, so the history is empty.
func (s *Store) RoleChanges(ctx context.Context, id, offset, limit int) (authz.RoleHistory, error) {
	db := s.reader(ctx)

	var row roleModel
	if err := db.Table(s.names.roles).Where("id = ?", id).Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return authz.RoleHistory{}, authz.ErrRoleNotFound
		}

		return authz.RoleHistory{}, apperr.Wrap(err, "load role", apperr.CodeInternal)
	}

	out := authz.RoleHistory{CreatedBy: row.CreatedBy, CreatedAt: row.CreatedAt.UTC()}

	if s.audit == nil { // nothing is written, the table may not exist
		return out, nil
	}

	rows := func() *gorm.DB {
		return db.Model(new(audit.AuditLog)).Where("entity_type = ? AND entity_id = ?", EntityRole, id)
	}
	var total, creates int64
	if err := rows().Count(&total).Error; err != nil {
		return out, apperr.Wrap(err, "count role changes", apperr.CodeInternal)
	}

	if err := rows().Where("action = ?", "create").Count(&creates).Error; err != nil {
		return out, apperr.Wrap(err, "count role creations", apperr.CodeInternal)
	}

	var page, oldest []audit.AuditLog
	if err := rows().Order("id DESC").Offset(offset).Limit(limit).Find(&page).Error; err != nil {
		return out, apperr.Wrap(err, "list role changes", apperr.CodeInternal)
	}

	if err := rows().Order("id").Limit(1).Find(&oldest).Error; err != nil {
		return out, apperr.Wrap(err, "read the first role change", apperr.CodeInternal)
	}

	out.Total, out.Created = int(total), creates > 0
	if len(oldest) > 0 {
		out.Earliest = stateOf(oldest[0].BeforeState)
	}

	out.Changes = make([]authz.RoleChange, len(page))
	for i, r := range page {
		out.Changes[i] = roleChangeOf(r)
	}

	return out, nil
}

func roleChangeOf(r audit.AuditLog) authz.RoleChange {
	var meta struct {
		ActorKind string   `json:"actor_kind"`
		Affected  []string `json:"affected"`
	}

	_ = json.Unmarshal(r.Metadata, &meta) // a row this store did not write may hold anything: then no actor kind, no holders

	change := authz.RoleChange{
		ID: int(r.ID), Action: r.Action, Before: stateOf(r.BeforeState), After: stateOf(r.AfterState),
		Holders: len(meta.Affected), At: r.CreatedAt.UTC(),
	}

	if r.ActorID > 0 {
		kind := authz.Kind(meta.ActorKind)
		if !kind.Valid() {
			kind = authz.KindUser
		}

		change.Actor = authz.Subject{Kind: kind, ID: r.ActorID}
	}

	return change
}

// stateOf reads a roleSnapshot; nil for none (a create's before, a delete's after) or one that cannot be read.
func stateOf(raw json.RawMessage) *authz.RoleState {
	var snap *roleSnapshot
	if len(raw) == 0 || json.Unmarshal(raw, &snap) != nil || snap == nil {
		return nil
	}

	state := &authz.RoleState{Name: snap.Name, Attrs: snap.Attrs}

	for _, g := range snap.Grants {
		permission, qualifier, ok := strings.Cut(g, "=")
		if !ok {
			continue
		}

		if q, err := authz.ParseQualifier(qualifier); err == nil {
			state.Grants = append(state.Grants, authz.Grant{Permission: permission, Qualifier: q})
		}
	}

	return state
}
