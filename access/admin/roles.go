package admin

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/wssto2/go-core/apperr"
	"github.com/wssto2/go-core/authz"
)

// RoleDraft is what building a custom role takes.
type RoleDraft struct {
	Name        string
	Description string
	Grants      []authz.Grant
	Attrs       map[string][]string
}

func (d RoleDraft) role(id int) authz.Role {
	return authz.Role{ID: id, Name: d.Name, Description: d.Description, Grants: d.Grants, Attrs: d.Attrs}
}

// IAM-AUTHZ-005 items 1 to 4 and 8: predefined roles are read-only, custom roles are built through
// the delegation rules, deleting is its own permission, compare, replace, holders.

// Roles reads roles and their holders and builds custom ones. Predefined roles
// live in code and are read-only.
type Roles struct {
	base
}

// errPredefined is the refusal to change or delete a role that is defined in code.
var errPredefined = errors.New("access: a predefined role is defined in code and cannot be changed")

// List returns every role: the predefined ones (computed first, then by key),
// then the custom ones by name.
func (r *Roles) List(ctx context.Context) ([]RoleView, error) {
	if err := r.cfg.Engine.Require(ctx, ViewRoles); err != nil {
		return nil, err
	}

	counts, err := r.holderCounts(ctx)
	if err != nil {
		return nil, err
	}

	custom, err := r.cfg.Store.ListRoles(ctx)
	if err != nil {
		return nil, apperr.Internal(fmt.Errorf("access: list roles: %w", err))
	}

	cat := r.cfg.Engine.Catalogue()
	predefined := r.cfg.Engine.PredefinedRoles()
	sort.SliceStable(predefined, func(i, j int) bool {
		return predefined[i].Computed != nil && predefined[j].Computed == nil
	})
	sort.SliceStable(custom, func(i, j int) bool { return custom[i].Name < custom[j].Name })

	out := make([]RoleView, 0, len(predefined)+len(custom))

	for _, role := range append(predefined, custom...) {
		out = append(out, viewOf(role, cat, counts.Of(role.Ref()), false))
	}

	return out, nil
}

// Show returns one role with its grants; a computed role's are the ones the
// catalogue gives it.
func (r *Roles) Show(ctx context.Context, ref string) (RoleView, error) {
	if err := r.cfg.Engine.Require(ctx, ViewRoles); err != nil {
		return RoleView{}, err
	}

	role, err := r.role(ctx, ref)
	if err != nil {
		return RoleView{}, err
	}

	return r.describe(ctx, role)
}

// Holders lists who holds the role and where, by name.
func (r *Roles) Holders(ctx context.Context, ref string) ([]Holder, error) {
	if err := r.cfg.Engine.Require(ctx, ViewRoles); err != nil {
		return nil, err
	}

	role, err := r.role(ctx, ref)
	if err != nil {
		return nil, err
	}

	bindings, err := r.cfg.Store.HoldersOf(ctx, role.Ref())
	if err != nil {
		return nil, apperr.Internal(fmt.Errorf("access: holders of %s: %w", ref, err))
	}

	scopes := make([]authz.Scope, len(bindings))
	subjects := make([]authz.Subject, len(bindings))

	for i, b := range bindings {
		scopes[i], subjects[i] = b.Scope, b.Subject
	}

	placeOf, err := r.places(ctx, scopes)
	if err != nil {
		return nil, err
	}

	names, err := r.subjectNames(ctx, subjects)
	if err != nil {
		return nil, err
	}

	out := make([]Holder, len(bindings))
	for i, b := range bindings {
		out[i] = Holder{Subject: b.Subject, Name: names[b.Subject], Place: placeOf(b.Scope)}
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}

		return out[i].Subject.ID < out[j].Subject.ID
	})

	return out, nil
}

// Create builds a custom role. Delegation decides whether the actor may: they
// hold ManageRoles and every grant of the role is one they hold at least as
// widely (no escalation through a custom role).
func (r *Roles) Create(ctx context.Context, draft RoleDraft) (RoleView, error) {
	return r.save(ctx, draft.role(0))
}

// Update replaces a custom role; a predefined role is refused.
func (r *Roles) Update(ctx context.Context, ref string, draft RoleDraft) (RoleView, error) {
	current, err := r.custom(ctx, ref)
	if err != nil {
		return RoleView{}, err
	}

	return r.save(ctx, draft.role(current.ID))
}

func (r *Roles) save(ctx context.Context, role authz.Role) (RoleView, error) {
	err := r.cfg.Engine.Require(ctx, ManageRoles)
	if err != nil {
		return RoleView{}, fmt.Errorf("access: save role: %w", err)
	}

	err = role.Validate(r.cfg.Engine.Catalogue())
	if err != nil {
		return RoleView{}, apperr.BadRequestFrom(err)
	}

	if problems := r.cfg.RoleCheck(ctx, role); len(problems) > 0 {
		return RoleView{}, apperr.BadRequestFrom(&authz.ValidationError{Problems: problems})
	}

	saved, err := r.delegation.SaveRole(ctx, role)
	if err != nil {
		return RoleView{}, err
	}

	return r.describe(ctx, saved)
}

// Delete removes a custom role nobody holds (authz.role_in_use otherwise). It
// is its own permission, DeleteRoles, so it does not go through the delegation
// admin, which asks for ManageRoles.
func (r *Roles) Delete(ctx context.Context, ref string) error {
	role, err := r.custom(ctx, ref)
	if err != nil {
		return err
	}

	if err := r.cfg.Engine.Require(ctx, DeleteRoles); err != nil {
		return err
	}

	actor, err := r.actor(ctx)
	if err != nil {
		return err
	}

	bound, err := r.cfg.Store.BindingsForRole(ctx, role.ID)
	if err != nil {
		return apperr.Internal(fmt.Errorf("access: bindings of role %d: %w", role.ID, err))
	}

	if len(bound) > 0 {
		return apperr.Wrap(authz.ErrRoleInUse, "the role is still bound", apperr.CodeAlreadyExists).
			WithReason(authz.ReasonRoleInUse, map[string]any{"bindings": len(bound)})
	}

	if err := r.cfg.Store.DeleteRole(ctx, actor.Subject, role.ID); err != nil {
		switch {
		case errors.Is(err, authz.ErrRoleNotFound):
			return apperr.NotFoundFrom(err)
		case errors.Is(err, authz.ErrRoleInUse):
			return apperr.Wrap(err, "the role is still bound", apperr.CodeAlreadyExists).WithReason(authz.ReasonRoleInUse)
		}

		return apperr.Internal(fmt.Errorf("access: delete role %d: %w", role.ID, err))
	}

	r.cfg.Engine.EvictRole(role.ID)

	return nil
}

// Compare says how a role differs from another, by permission and qualifier.
// Any two roles the actor may view are compared, predefined or custom.
func (r *Roles) Compare(ctx context.Context, ref, with string) (Comparison, error) {
	if err := r.cfg.Engine.Require(ctx, ViewRoles); err != nil {
		return Comparison{}, err
	}

	role, err := r.role(ctx, ref)
	if err != nil {
		return Comparison{}, err
	}

	other, err := r.role(ctx, with)
	if err != nil {
		return Comparison{}, err
	}

	cat := r.cfg.Engine.Catalogue()

	return compare(role.Resolve(cat), other.Resolve(cat)), nil
}

func compare(role, other []authz.Grant) Comparison {
	have := map[string]authz.Qualifier{}
	for _, g := range role {
		have[g.Permission] = g.Qualifier
	}

	want := map[string]authz.Qualifier{}
	for _, g := range other {
		want[g.Permission] = g.Qualifier
	}

	var out Comparison

	for _, g := range role {
		q, both := want[g.Permission]

		switch {
		case !both:
			out.OnlyInRole = append(out.OnlyInRole, g)
		case q != g.Qualifier:
			out.Different = append(out.Different, Difference{Permission: g.Permission, Role: g.Qualifier, Other: q})
		}
	}

	for _, g := range other {
		if _, both := have[g.Permission]; !both {
			out.OnlyInOther = append(out.OnlyInOther, g)
		}
	}

	byPermission := func(grants []authz.Grant) {
		sort.SliceStable(grants, func(i, j int) bool { return grants[i].Permission < grants[j].Permission })
	}

	byPermission(out.OnlyInRole)
	byPermission(out.OnlyInOther)
	sort.SliceStable(out.Different, func(i, j int) bool { return out.Different[i].Permission < out.Different[j].Permission })

	return out
}

// Replace gives every holder of a custom role the predefined role at the same
// scope instead, through the delegation rules: a holder the actor may not give
// the predefined role to refuses the whole replacement. It is one transaction,
// so either every holder is re-bound or none is. The custom role stays, unbound,
// and can then be deleted. It returns how many bindings were re-bound.
func (r *Roles) Replace(ctx context.Context, ref, with string) (int, error) {
	custom, err := r.custom(ctx, ref)
	if err != nil {
		return 0, err
	}

	other, err := r.predefined(with)
	if err != nil {
		return 0, err
	}

	if err := r.cfg.Engine.Require(ctx, ManageRoles); err != nil {
		return 0, err
	}

	bindings, err := r.cfg.Store.BindingsForRole(ctx, custom.ID)
	if err != nil {
		return 0, apperr.Internal(fmt.Errorf("access: bindings of role %d: %w", custom.ID, err))
	}

	rebound := 0

	err = r.cfg.Transactor.WithinTransaction(ctx, func(ctx context.Context) error {
		for _, b := range bindings {
			err := r.checkRebind(ctx, b, other.Ref())
			if err != nil {
				return err
			}

			_, err = r.delegation.Bind(ctx, authz.Binding{
				ID: 0, Subject: b.Subject, Role: other.Ref(), Scope: b.Scope, CreatedBy: 0, CreatedAt: time.Time{},
			})
			if err != nil && !errors.Is(err, authz.ErrDuplicateBinding) {
				return err
			}

			if err := r.delegation.Unbind(ctx, b.ID); err != nil {
				return err
			}

			rebound++
		}

		return nil
	})
	if err != nil {
		return 0, err
	}

	// what was read while the transaction ran may predate its commit
	r.cfg.Engine.EvictRole(custom.ID)

	for _, b := range bindings {
		r.cfg.Engine.Evict(b.Subject)
	}

	return rebound, nil
}

// checkRebind asks the application's binding rule about both halves of a re-binding.
func (r *Roles) checkRebind(ctx context.Context, old authz.Binding, to authz.RoleRef) error {
	moved := authz.Binding{ID: 0, Subject: old.Subject, Role: to, Scope: old.Scope, CreatedBy: 0, CreatedAt: time.Time{}}

	err := r.cfg.BindingCheck(ctx, old.Subject, moved)
	if err != nil {
		return err
	}

	return r.cfg.BindingCheck(ctx, old.Subject, old)
}

func (r *Roles) describe(ctx context.Context, role authz.Role) (RoleView, error) {
	counts, err := r.holderCounts(ctx)
	if err != nil {
		return RoleView{}, err
	}

	return viewOf(role, r.cfg.Engine.Catalogue(), counts.Of(role.Ref()), true), nil
}

// custom is a role that can be changed: a predefined role is refused, an
// unknown one not found.
func (r *Roles) custom(ctx context.Context, ref string) (authz.Role, error) {
	role, err := r.role(ctx, ref)
	if err != nil {
		return authz.Role{}, err
	}

	if role.Predefined() {
		return authz.Role{}, apperr.ForbiddenFrom(errPredefined).
			WithReason(authz.ReasonForbidden, map[string]any{"why": "predefined"})
	}

	return role, nil
}

// MaxPerPage is the most changes a page of Changes may have.
const MaxPerPage = 100

// Changes lists what was done to a custom role, newest first, from the audit trail the store keeps. A
// predefined role has none. A role created outside the application (no "create" change) ends with one derived
// entry, dated by the role's own row, so its list never starts in the middle of its story.
func (r *Roles) Changes(ctx context.Context, ref string, page, perPage int) (RoleChanges, error) {
	if err := r.cfg.Engine.Require(ctx, ViewRoles); err != nil {
		return RoleChanges{}, err
	}

	role, err := r.role(ctx, ref)
	if err != nil {
		return RoleChanges{}, err
	}

	page = max(page, 1)
	if perPage < 1 {
		perPage = 20
	}

	perPage = min(perPage, MaxPerPage)
	out := RoleChanges{Changes: []RoleChange{}, Page: page, PerPage: perPage}

	if role.Predefined() {
		return out, nil
	}

	offset := (page - 1) * perPage

	history, err := r.cfg.Store.RoleChanges(ctx, role.ID, offset, perPage)
	if err != nil {
		if errors.Is(err, authz.ErrRoleNotFound) {
			return RoleChanges{}, apperr.NotFoundFrom(err)
		}

		return RoleChanges{}, apperr.Internal(fmt.Errorf("access: changes of %s: %w", ref, err))
	}

	out.Total = history.Total
	for _, c := range history.Changes {
		out.Changes = append(out.Changes, changeOf(c))
	}

	if !history.Created {
		out.Total++

		if offset <= history.Total && history.Total < offset+perPage {
			out.Changes = append(out.Changes, changeOf(originOf(role, history)))
		}
	}

	return out, r.nameActors(ctx, out.Changes)
}

// originOf is the create of a role the audit trail never saw made: by the role row's creator, with the earliest
// grants known.
func originOf(role authz.Role, history authz.RoleHistory) authz.RoleChange {
	first := history.Earliest
	if first == nil {
		first = &authz.RoleState{Name: role.Name, Grants: role.Grants, Attrs: role.Attrs}
	}

	origin := authz.RoleChange{Action: "create", After: first, At: history.CreatedAt}
	if history.CreatedBy > 0 {
		origin.Actor = authz.Subject{Kind: authz.KindUser, ID: history.CreatedBy}
	}

	return origin
}

// nameActors fills the name of each actor from the directory, one lookup for the page.
func (r *Roles) nameActors(ctx context.Context, changes []RoleChange) error {
	var subjects []authz.Subject

	for _, c := range changes {
		if c.Actor != nil {
			subjects = append(subjects, c.Actor.Subject)
		}
	}

	if len(subjects) == 0 {
		return nil
	}

	names, err := r.subjectNames(ctx, subjects)
	if err != nil {
		return err
	}

	for _, c := range changes {
		if c.Actor != nil {
			c.Actor.Name = names[c.Actor.Subject]
		}
	}

	return nil
}

func changeOf(c authz.RoleChange) RoleChange {
	out := RoleChange{
		ID: c.ID, Action: c.Action, Holders: c.Holders, At: c.At,
	}

	if c.Actor.Valid() {
		out.Actor = &RoleActor{Subject: c.Actor}
	}

	before, after := c.Before, c.After
	if before == nil {
		before = &authz.RoleState{}
	}

	if after == nil {
		after = &authz.RoleState{}
	}

	if c.Before != nil && c.After != nil {
		if before.Name != after.Name {
			out.Name = &NameChange{Before: before.Name, After: after.Name}
		}

		if !maps.EqualFunc(before.Attrs, after.Attrs, slices.Equal) {
			out.Attrs = &AttrsChange{Before: nonNilAttrs(before.Attrs), After: nonNilAttrs(after.Attrs)}
		}
	}

	out.Added, out.Removed, out.Requalified = diffGrants(before.Grants, after.Grants)

	return out
}

func nonNilAttrs(a map[string][]string) map[string][]string {
	if a == nil {
		return map[string][]string{}
	}

	return a
}

// diffGrants says which permissions were added, removed or kept at another qualifier, each sorted by permission.
func diffGrants(before, after []authz.Grant) ([]authz.Grant, []authz.Grant, []Requalified) {
	added, removed, requalified := []authz.Grant{}, []authz.Grant{}, []Requalified{}
	was := map[string]authz.Qualifier{}
	for _, g := range before {
		was[g.Permission] = g.Qualifier
	}

	now := map[string]authz.Qualifier{}
	for _, g := range after {
		now[g.Permission] = g.Qualifier
	}

	for _, g := range after {
		switch q, had := was[g.Permission]; {
		case !had:
			added = append(added, g)
		case q != g.Qualifier:
			requalified = append(requalified, Requalified{Permission: g.Permission, Before: q, After: g.Qualifier})
		}
	}

	for _, g := range before {
		if _, kept := now[g.Permission]; !kept {
			removed = append(removed, g)
		}
	}

	byPermission := func(a, b authz.Grant) int { return strings.Compare(a.Permission, b.Permission) }
	slices.SortStableFunc(added, byPermission)
	slices.SortStableFunc(removed, byPermission)
	slices.SortStableFunc(requalified, func(a, b Requalified) int { return strings.Compare(a.Permission, b.Permission) })

	return added, removed, requalified
}
