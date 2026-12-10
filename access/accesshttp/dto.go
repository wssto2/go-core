package accesshttp

import (
	"maps"
	"slices"
	"time"

	"github.com/wssto2/go-core/access/admin"
	"github.com/wssto2/go-core/authz"
	"github.com/wssto2/go-core/datatable"
)

// Constraint limits an attribute-aware permission to some values of an
// attribute, for example the vehicle kind to used. An attribute without a
// constraint is unrestricted.
type Constraint struct {
	Attribute string   `json:"attribute" validation:"trim|required|max:64"`
	Values    []string `json:"values"`
}

// Scope is a place a role applies at. ID and Name are null for the root.
type Scope struct {
	Level string  `json:"level"`
	ID    *int    `json:"id"`
	Name  *string `json:"name"`
}

// Grant is one permission of a role and whose records it reaches
// (own, own_location or all).
type Grant struct {
	Permission string `json:"permission"`
	Qualifier  string `json:"qualifier"`
}

// RoleSummary is a role in a list. Key is set for a predefined role, ID for a
// custom one.
type RoleSummary struct {
	Ref             string       `json:"ref"`
	ID              *int         `json:"id"`
	Key             *string      `json:"key"`
	Name            string       `json:"name"`
	Description     string       `json:"description"`
	Predefined      bool         `json:"predefined"`
	Computed        bool         `json:"computed"`
	Attrs           []Constraint `json:"attrs"`
	Holders         int          `json:"holders"`
	PermissionCount int          `json:"permission_count"`
}

// Role is one role with its grants.
type Role struct {
	Ref             string       `json:"ref"`
	ID              *int         `json:"id"`
	Key             *string      `json:"key"`
	Name            string       `json:"name"`
	Description     string       `json:"description"`
	Predefined      bool         `json:"predefined"`
	Computed        bool         `json:"computed"`
	Attrs           []Constraint `json:"attrs"`
	Holders         int          `json:"holders"`
	PermissionCount int          `json:"permission_count"`
	Grants          []Grant      `json:"grants"`
}

// RoleList is GET /iam/roles.
type RoleList struct {
	Roles []RoleSummary `json:"roles"`
}

// BindableRoles is GET /iam/bindable-roles: the roles the signed-in subject may
// give at a place, with their grants.
type BindableRoles struct {
	Roles []Role `json:"roles"`
}

// SubjectRef names a person or a service account.
type SubjectRef struct {
	Kind authz.Kind `json:"kind"`
	ID   int        `json:"id"`
}

// RoleHolder is one binding of a role: who holds it, and where.
type RoleHolder struct {
	Subject SubjectRef `json:"subject"`
	Name    string     `json:"name"`
	Scope   Scope      `json:"scope"`
}

// RoleHolders is GET /iam/roles/:ref/holders.
type RoleHolders struct {
	Holders []RoleHolder `json:"holders"`
}

// RoleChangeActor is who changed a role. Name is empty when the directory no longer knows them.
type RoleChangeActor struct {
	Kind authz.Kind `json:"kind"`
	ID   int        `json:"id"`
	Name string     `json:"name"`
}

// RoleNameChange is a rename.
type RoleNameChange struct {
	Before string `json:"before"`
	After  string `json:"after"`
}

// RoleAttrsChange is a change of the attribute constraints.
type RoleAttrsChange struct {
	Before map[string][]string `json:"before"`
	After  map[string][]string `json:"after"`
}

// RoleRequalified is a permission that stayed granted at another qualifier.
type RoleRequalified struct {
	Permission string `json:"permission"`
	Before     string `json:"before"`
	After      string `json:"after"`
}

// RoleChange is one entry of GET /iam/roles/:ref/changes. ID is 0 for the derived entry of a role created
// outside the application; Actor is null when no one made the change; Name and Attrs are null unless they changed.
type RoleChange struct {
	ID          int               `json:"id"`
	Action      string            `json:"action"`
	Actor       *RoleChangeActor  `json:"actor"`
	Name        *RoleNameChange   `json:"name"`
	Attrs       *RoleAttrsChange  `json:"attrs"`
	Added       []Grant           `json:"added"`
	Removed     []Grant           `json:"removed"`
	Requalified []RoleRequalified `json:"requalified"`
	Holders     int               `json:"holders"`
	CreatedAt   time.Time         `json:"created_at"`
}

// GrantDifference is a permission both roles grant, at different qualifiers.
type GrantDifference struct {
	Permission string `json:"permission"`
	Role       string `json:"role"`
	Other      string `json:"other"`
}

// RoleComparison is GET /iam/roles/:ref/compare?with=: how a custom role differs
// from a predefined one.
type RoleComparison struct {
	OnlyInRole  []Grant           `json:"only_in_role"`
	OnlyInOther []Grant           `json:"only_in_other"`
	Different   []GrantDifference `json:"different"`
}

// Replaced is the result of POST /iam/roles/:ref/replace.
type Replaced struct {
	Rebound int `json:"rebound"`
}

// PersonRef is who gave a role.
type PersonRef struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// Binding is one role a subject holds, and where.
type Binding struct {
	ID        int         `json:"id"`
	Role      RoleSummary `json:"role"`
	Scope     Scope       `json:"scope"`
	CreatedBy *PersonRef  `json:"created_by"`
	CreatedAt time.Time   `json:"created_at"`
}

// EffectiveGrant is one way a permission is held: through which binding and
// role, at which place, for whose records.
type EffectiveGrant struct {
	Qualifier string       `json:"qualifier"`
	Scope     Scope        `json:"scope"`
	Attrs     []Constraint `json:"attrs"`
	BindingID int          `json:"binding_id"`
	RoleKey   string       `json:"role_key"`
	RoleName  string       `json:"role_name"`
}

// EffectivePermission is a permission a subject holds and why. Unavailable is
// set when a feature switch turns a held permission off.
type EffectivePermission struct {
	Permission  string           `json:"permission"`
	Grants      []EffectiveGrant `json:"grants"`
	Unavailable bool             `json:"unavailable"`
}

// SubjectAccess is GET /iam/users/:id/access: bindings, effective permissions
// and whether the signed-in subject may change them.
type SubjectAccess struct {
	Subject   SubjectRef            `json:"subject"`
	Bindings  []Binding             `json:"bindings"`
	Effective []EffectivePermission `json:"effective"`
	CanManage bool                  `json:"can_manage"`
}

// ScopeOption is a place a role can be given at. The parent is null for a place
// directly below the root.
type ScopeOption struct {
	Level       string `json:"level"`
	ID          int    `json:"id"`
	Name        string `json:"name"`
	ParentLevel string `json:"parent_level"`
	ParentID    *int   `json:"parent_id"`
}

// ScopeOptions is GET /iam/users/:id/scopes: whether roles may be given at the
// root, and at which places below it, parents first.
type ScopeOptions struct {
	RootLevel string        `json:"root_level"`
	Root      bool          `json:"root"`
	Places    []ScopeOption `json:"places"`
}

// ScopeOf is where a binding or grant applies, in the access wire.
// An app that serves its own subject kind answers in the same wire with these.
func ScopeOf(place admin.Place) Scope {
	out := Scope{Level: place.Scope.Level, ID: nil, Name: nil}
	if place.Scope.ID > 0 {
		out.ID = &place.Scope.ID
	}

	if place.Name != "" {
		out.Name = &place.Name
	}

	return out
}

func present[T comparable](v T) *T {
	var zero T
	if v == zero {
		return nil
	}

	return &v
}

func attrsOf(a map[string][]string) []Constraint {
	out := make([]Constraint, 0, len(a))
	for _, key := range slices.Sorted(maps.Keys(a)) {
		out = append(out, Constraint{Attribute: key, Values: a[key]})
	}

	return out
}

// RoleSummaryOf is a role as the roles list shows it.
// An app that serves its own subject kind answers in the same wire with these.
func RoleSummaryOf(view admin.RoleView) RoleSummary {
	return RoleSummary{
		Ref: view.Ref, ID: idOf(view), Key: present(view.Key), Name: view.Name, Description: view.Description,
		Predefined: view.Predefined, Computed: view.Computed, Attrs: attrsOf(view.Attrs),
		Holders: view.Holders, PermissionCount: view.PermissionCount,
	}
}

// RoleOf is a role with its grants.
// An app that serves its own subject kind answers in the same wire with these.
func RoleOf(view admin.RoleView) Role {
	s := RoleSummaryOf(view)

	return Role{
		Ref: s.Ref, ID: s.ID, Key: s.Key, Name: s.Name, Description: s.Description, Predefined: s.Predefined,
		Computed: s.Computed, Attrs: s.Attrs, Holders: s.Holders, PermissionCount: s.PermissionCount,
		Grants: grantsOf(view.Grants),
	}
}

func idOf(v admin.RoleView) *int {
	if v.Predefined {
		return nil
	}

	return &v.ID
}

func grantsOf(grants []authz.Grant) []Grant {
	out := make([]Grant, len(grants))
	for i, g := range grants {
		out[i] = Grant{Permission: g.Permission, Qualifier: g.Qualifier.String()}
	}

	return out
}

func subjectOf(s authz.Subject) SubjectRef { return SubjectRef{Kind: s.Kind, ID: s.ID} }

// BindingOf is one role a person holds, where, and who gave it.
// An app that serves its own subject kind answers in the same wire with these.
func BindingOf(b admin.Binding) Binding {
	out := Binding{ID: b.ID, Role: RoleSummaryOf(b.Role), Scope: ScopeOf(b.Place), CreatedAt: b.CreatedAt, CreatedBy: nil}
	if b.CreatedBy > 0 {
		out.CreatedBy = &PersonRef{ID: b.CreatedBy, Name: b.CreatedByName}
	}

	return out
}

// SubjectAccessOf is everything a subject holds and what it adds up to.
// An app that serves its own subject kind answers in the same wire with these.
func SubjectAccessOf(access admin.SubjectAccess) SubjectAccess {
	out := SubjectAccess{
		Subject: subjectOf(access.Subject), CanManage: access.CanManage,
		Bindings: make([]Binding, len(access.Bindings)), Effective: make([]EffectivePermission, len(access.Effective)),
	}

	for i, b := range access.Bindings {
		out.Bindings[i] = BindingOf(b)
	}

	for idx, p := range access.Effective {
		perm := EffectivePermission{Permission: p.Permission, Unavailable: p.Unavailable, Grants: make([]EffectiveGrant, len(p.Grants))}
		for j, g := range p.Grants {
			perm.Grants[j] = EffectiveGrant{
				Qualifier: g.Qualifier.String(), Scope: ScopeOf(g.Place), Attrs: attrsOf(g.Attrs),
				BindingID: g.BindingID, RoleKey: g.RoleKey, RoleName: g.RoleName,
			}
		}

		out.Effective[idx] = perm
	}

	return out
}

func holdersOf(holders []admin.Holder) RoleHolders {
	out := RoleHolders{Holders: make([]RoleHolder, len(holders))}
	for i, h := range holders {
		out.Holders[i] = RoleHolder{Subject: subjectOf(h.Subject), Name: h.Name, Scope: ScopeOf(h.Place)}
	}

	return out
}

func roleChangesPage(c admin.RoleChanges) datatable.DatatableResult[RoleChange] {
	rows := make([]RoleChange, len(c.Changes))

	for i, ch := range c.Changes {
		row := RoleChange{
			ID: ch.ID, Action: ch.Action, Added: grantsOf(ch.Added), Removed: grantsOf(ch.Removed),
			Requalified: make([]RoleRequalified, len(ch.Requalified)), Holders: ch.Holders, CreatedAt: ch.At.UTC(),
		}

		if ch.Actor != nil {
			row.Actor = &RoleChangeActor{Kind: ch.Actor.Subject.Kind, ID: ch.Actor.Subject.ID, Name: ch.Actor.Name}
		}

		if ch.Name != nil {
			row.Name = &RoleNameChange{Before: ch.Name.Before, After: ch.Name.After}
		}

		if ch.Attrs != nil {
			row.Attrs = &RoleAttrsChange{Before: ch.Attrs.Before, After: ch.Attrs.After}
		}

		for j, q := range ch.Requalified {
			row.Requalified[j] = RoleRequalified{Permission: q.Permission, Before: q.Before.String(), After: q.After.String()}
		}

		rows[i] = row
	}

	out := datatable.DatatableResult[RoleChange]{
		Data: rows, Total: int64(c.Total), PerPage: c.PerPage, Page: c.Page, LastPage: max((c.Total+c.PerPage-1)/c.PerPage, 1),
	}

	if len(rows) > 0 {
		out.From = (c.Page-1)*c.PerPage + 1
		out.To = out.From + len(rows) - 1
	}

	return out
}

func comparisonOf(c admin.Comparison) RoleComparison {
	out := RoleComparison{
		OnlyInRole: grantsOf(c.OnlyInRole), OnlyInOther: grantsOf(c.OnlyInOther),
		Different: make([]GrantDifference, len(c.Different)),
	}

	for i, d := range c.Different {
		out.Different[i] = GrantDifference{Permission: d.Permission, Role: d.Role.String(), Other: d.Other.String()}
	}

	return out
}

func scopesOf(o admin.ScopeOptions) ScopeOptions {
	out := ScopeOptions{RootLevel: o.RootLevel, Root: o.Root, Places: make([]ScopeOption, len(o.Places))}
	for i, p := range o.Places {
		out.Places[i] = ScopeOption{
			Level: p.Scope.Level, ID: p.Scope.ID, Name: p.Name,
			ParentLevel: p.Parent.Level, ParentID: present(p.Parent.ID),
		}
	}

	return out
}
