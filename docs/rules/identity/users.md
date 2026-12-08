# Logic IDs: IAM-USER-005, IAM-USER-006, IAM-USER-007, IDENTITY-ADMIN-001, IDENTITY-ADMIN-002, IDENTITY-ADMIN-003

Title: Administering accounts: create, update, deactivate, list, history, activity

Status: Approved (IAM-USER-005 to 007 moved from arv-next, `documentation/business-rules/iam/users.md`, their generic parts; IDENTITY-ADMIN-001 is the module's; IDENTITY-ADMIN-002 is arv-next's "Radnje" made generic, owner decision 2026-10-03)
Last updated: 2026-10-03
Module: `identity` (`identity/account` `Admin`, `identity/http` routes under `/v1/iam/users`, `identity/gormstore`, go-core `audit`)

## Summary

`identity.WithoutUserAdmin()` mounts none of these routes (no `Admin`, no `Searcher`), for an application with its own
users module; the rules below then are that module's. The locale of a created or edited account must be one of
`identity.Config.Locales` when given (`422 identity.locale.unsupported`, `fields.locale`). `identity.WithAuditRecord`
keeps the changes under the host's audit record type and verbs. `identity.Config.Limits` (`account.Limits{Login, Name,
Email, Phone})` narrows the widths for a store with narrower columns (zero is go-core's 100, 150, 255 and 30, which stay
the ceiling; a larger limit stops Install). A longer name, phone or e-mail address is refused `422` with the same
validation error as the input's `max` tag, on create, update, profile and e-mail change; a longer login cannot exist, so
signing in with one fails like a wrong sign-in (`identity.signin.failed`). Calling `Admin` from code is not checked
against the host limits: the store refuses it.

An administrator creates, edits, deactivates and finds people, unlocks them, reads their sign-in history and the
changes made to them, and ends their sessions. Who may is the routes' permission (`iam.user:view` reads,
`iam.user:manage` writes); the services trust their caller. What stays an application's: the records a person owns
(handed over before a deactivation: `DeactivationHook`), dealers and locations, "copy access from a colleague",
the names of the areas a person's activity is grouped in.

## IDENTITY-ADMIN-001 — Create, update and a new password

1. **Create** (`POST /v1/iam/users`, `iam.user:manage`) makes an **active** account. The login (at most 100
   characters, no white space, stored lower-case) and the address (one address, no display name, at most 255,
   stored lower-case) are normalised; the name is required (150), the phone optional (30), the locale a BCP-47 tag (and one of `Config.Locales`, when set).
   A login in use is `409 identity.login.taken`, an address in use `409 identity.email.taken` (compared without
   case): **one account per address**, backed by a unique index (`uq_accounts_email`; an account without an address is NULL, so any number may have none), so a race past the check is also `identity.email.taken`, not a 500. The password must satisfy the `PasswordPolicy` (default: 8 characters, at most 72
   bytes, bcrypt's limit; `identity.WithPasswordPolicy` replaces it) or the answer is `identity.password.weak` with
   `params.rules`. Every refused field is also in `fields`, named as the input names it. The new person can sign in
   at once.
2. **Update** (`PUT /v1/iam/users/:id`) writes the fields that differ (login, name, e-mail, phone, locale) and nothing
   else: never the password hash, never the status. Nothing differing writes nothing and records nothing.
3. **A new password** (`PUT /v1/iam/users/:id/password`) is given to an account by an administrator: the policy
   applies, the lock is lifted (IAM-USER-002 item 7) and **every session of the person ends** (IAM-USER-004);
   **except the session the request came with when the administrator sets their own password**, which stays.
4. Creation, updates and the new password are on the person's change history (IAM-USER-007), the password by name
   only, **never by value**.
5. The facts are published to `Notices` after they are written: `AccountCreated`, `PasswordChanged`,
   `EmailChanged`.

Code: `identity/account/admin.go` (`Admin.Create`, `Update`, `SetPassword`), `identity/account/rules.go`.

## IAM-USER-005 — Deactivation (the generic part)

1. A person is deactivated by `POST /v1/iam/users/:id/deactivate` and made active again by `POST /v1/iam/users/:id/activate`
   (`iam.user:manage`); `active` is not part of the update. Nobody deactivates themselves
   (`400 identity.account.self_deactivation`); an inactive account is not deactivated again
   (`409 identity.account.already_inactive`), nor an active one activated (`409 identity.account.already_active`).
2. **The application takes part through `DeactivationHook`.** The hooks are asked, in order, with the account and
   the actor, **before anything is written, in the transaction of the deactivation**: one returning an error
   refuses the deactivation, that error reaches the caller as it is (give it a reason the client can explain), and
   nothing changes: the account stays active, its sessions stay, nothing is on its history. What a hook writes with
   the context it is given is in the same transaction, so a hand-over of records either happens together with the
   deactivation or not at all. arv-next's hand-over (leads, offers, contracts, appraisals; IAM-USER-005 items 2
   to 6 there) is such a hook and stays arv-next's.
3. In the same transaction the account is made inactive, **every session ends** (IAM-USER-004 item 6, with
   `signed_out_everywhere` on the history) and the deactivation is on the change history (IAM-USER-007).
4. `AccountDeactivated` and `AccountActivated` are published to `Notices` after commit.
5. The answer to a deactivation is `200` with `{ext}` (what the application's `UserExtension` answered; absent without one;
   IDENTITY-ADMIN-003), not `204`.

Code: `identity/account/admin.go` (`Admin.Deactivate`, `Activate`, `DeactivationHook`).

## IAM-USER-006 — The list

1. `GET /v1/iam/users` answers go-core's datatable page (`data`, `meta?`, `total`, `per_page`, `current_page`,
   `last_page`, `from`, `to`; TypeScript `ListResult<UserRow>`). The views `view=active` (the default: active and
   not locked), `locked` (active and locked), `inactive` and `all`, each counted under the same search. `search`
   matches the login, the name and the address, without case, a `%` or `_` in it being itself. Sorting by
   `order_col` = `login` (default), `name`, `email`, `created_at` and `order_dir` = `asc` or `desc`; `per_page`
   at most 100 (default 20); an unknown view or column is a validation error.
   **The tabs' counts** are the page's `meta.views`, `[{key, count}]` for `active`, `locked`, `inactive` and `all`
   (TypeScript `ViewCount`, the one shape every list with tab counts uses, `datatable.ViewCount`), under the same
   `search` and whatever `view` is shown. They come from **one** query (`Accounts.Counts`: the accounts that match
   the search summed by status with `CASE`, the locked ones being the ids the lock history names), not one per view.
2. Each row carries the person's details, **last sign-in** (the latest `signed_in`, empty: never), the **lock**
   (`locked_until`, derived from the history as IAM-USER-002 says) and its status. The lock is asked only about
   people who had a wrong password within the lock's length, so a list costs one query per such person, not one per row.
3. **`last_sign_in=never`** lists the people who never signed in (no `signed_in` row), **`last_sign_in=idle`** the
   people who did but not within the idle time (`identity.WithIdleAfter`, default 60 days: no `signed_in` row at or
   after now minus that); anything else is `422 identity.list.last_sign_in_invalid`. The tabs' counts follow the
   filter. The store answers it (`Query.LastSignIn`, `Query.IdleBefore`; `storetest` checks it).
4. **Every other query key** is the application's own filter (a dealer, a role): it reaches the `Searcher` as
   `Query.Filters` (`url.Values`, in `Search` and `Counts`), which reads the ones it knows. identity's default
   store knows none and ignores them. Who the list shows to *this* caller is the `Searcher`'s too: it scopes by the
   request's context. "Access copied from a colleague" is the application's (IDENTITY-ADMIN-003).

Code: `identity/account/admin.go` (`Admin.List`), `identity/gormstore/store.go` (`Accounts.Search`, `SignIns.LastSignIns`,
`SignIns.WrongPasswordsSince`).

## IAM-USER-007 — The change history

1. `GET /v1/iam/users/:id/changes` (`iam.user:view`) lists the changes made to the person, newest first, with how
   many there are: created, updated (the names of the changed fields with their before and after values),
   deactivated, activated, a new password, a changed e-mail address and a changed profile, each with who did it
   (`actor`, `{id, name}`, `null`: the person) and when.
   **Views** (`?view=`, ARV's Sve / Pristup / Podaci): `all` (also the empty one), `access` (what decides whether and
   how the person can get in: `password`, `deactivated`, `activated`) and `details` (every other action: `created`,
   `updated`, `email`, `profile` and any action another writer put on the account's rows). `meta.views` counts all
   three, whatever view is shown, from one `GROUP BY action`; a view that does not exist is
   `422 identity.history.view_invalid`. ARV's `access` also holds role bindings, impersonation and ended sessions: those
   are not on an account's change history in go-core (bindings are access's, sessions are on the sign-in history), so
   an application that wants them there writes them as audit rows of the account.
2. It is go-core's audit trail: a row of `audit_logs` of entity `account`, written in the transaction of the
   change. The table is `audit/migrations`', which `identity.Install` registers; its columns are what
   `audit.Migrate` creates, so a database that has the table adopts the file with `MarkApplied`.
3. **Only names and non-secret values are recorded**: a password change lists `password` as a changed field and no
   value; the audit package also masks keys that look secret.
4. A person's **sign-in history** (`GET /v1/iam/users/:id/signins`, IAM-USER-003) and **sessions** (`GET
   /v1/iam/users/:id/sessions`, `DELETE` one or all; IAM-USER-004) are read and ended by the same permissions
   (the sign-in history's views are IAM-USER-003 item 4). Wherever a row names a person by id (a change's `actor`, a
   session's `opened_by`, a sign-in row's `actor`, an activity row's `signed_in_as`) it is `{id, name}` (`PersonRef`),
   `null` when nobody: the names of a page come from one `Store.FindMany`, never one query per row, the name being the
   account's name or its login when it has none, and **empty when the account no longer exists** (the row keeps its
   id). What
   the person *did* (arv-next's "Radnje") is IDENTITY-ADMIN-002.

Code: `identity/account/admin.go` (`Admin.Changes`, `SignIns`, `Sessions`), `identity/gormstore/changelog.go`,
`audit/migrations`.

## IDENTITY-ADMIN-002 — A person's activity

arv-next's "Radnje" (IAM-USER-007 item 2 there), generic: what a person did, read from the audit trail.

1. `GET /v1/iam/users/:id/activity?area=&from=&to=&group=&page=&per_page=` lists the audit rows **whose actor is the
   person**, newest first (then by id), as go-core's datatable page (`ListResult<ActivityRow>`; `per_page` at most
   100, default 20). A row says what (`record_type`, the audit trail's name for it, and `record_id`), what was
   done (`action`, as written, and `kind`), in which `area`, and when (`created_at`, UTC). A row's stored states
   are returned only as `values` (rule 10), by a list the application gives, and never for a secret-looking field.
2. **The permission is `iam.user.activity:view`**, defined `System` (as in arv-next: only the people running the
   system hold it; the computed administrator role does). It is not part of `iam.user:view`.
   `identity.DefinePermissions` and `access.Install` define it in the catalogue when it lacks it; an application
   with its own catalogue defines it itself, since start-up checks every route's permission.
3. **`action` is the audit action as written** (`update`, `advance_phase`, `photo.upload`), a free string;
   **`kind` is one of `created`, `changed`, `deleted`**: the audit trail's verbs differ by writer (`create`,
   `created`, `delete`, `password`, `deactivated`), and `create`/`created` are `created`, `delete`/`deleted`
   `deleted`, everything else `changed` (`account.ActivityActionOf`).
4. **Areas are the application's.** `identity.WithActivityAreas(identity.Area("crm").Types("customers").Prefix("contracts."))`
   maps record types, exactly or by prefix, to an area key; go-core ships none of an application's own. The keys are
   i18n keys of the application (lower case words, digits, `_`, `.`, at most 32, unique). The first area covering a
   type is its area (a filter by area shows exactly the rows that carry it); a type no area covers is in
   **`other`** (the key is reserved); the changes to accounts (`account`) are in **`identity`** unless the
   application names an area `identity` itself. A declaration that breaks these stops start-up and names the fix.
5. **Filters.** `area` is an area key, `other` or `identity`, empty for every one; an unknown key is
   `422 identity.activity.area_unknown` (`fields.area`). `from` and `to` are days, `YYYY-MM-DD`, **inclusive and
   UTC**; a day that is not one, or a range that ends before it starts, is `422 identity.activity.range_invalid`.
6. **Somebody signed in as the person (`signed_in_as`).** When the row was made while another person was signed in
   as them (IAM-USER-008: a session opened by `login-as`), `signed_in_as` is that person (`{id, name}`), else `null`: the row
   may be theirs, not the person's. It is derived, with no column of its own: a session opened by signing in as
   somebody is named `login-as:<actor>|<device>` in `tokens`, and it covers the time **from its opening to its last use
   (plus the minute a use is recorded at most once in)**, or to its expiry if that is sooner; where windows overlap
   the session opened last decides. A session ends on record only by being last used, so what the person did in a
   session of their own while one opened as them was still in use is marked too: the mark says "somebody was signed
   in as them", not "it was them".
7. **Counts per area** (ARV's tabs): the page's `meta.views` is `[{key, count}]`: `all` first, then each area the
   application named in order, `identity` (unless named) and `other`, counting the person's entries **within the
   same days** and **whatever `area` is shown**, so the tabs keep their numbers. They come from one `GROUP BY` of the
   record type over the actor and time index, folded into areas in the application's order. The datatable's `meta` is
   untyped, so the shape is documented here and the TypeScript declares `ViewCount` for the client to read it
   with; `all` and `other` are reserved keys.
8. **For arv-next's adoption:** the days are UTC (arv-next's Radnje read them in the server's local time), and
   `authz.binding` / `authz.role` rows are in `other` unless the application maps them to an area.
9. Not every module writes audit rows yet; what writes none is not in anybody's activity.
10. **Fields, values, titles.** A single row names its `fields` (the row's `changed_fields`). `identity.WithActivityValues(func(recordType string) []string)`
    lists, per record type, the fields whose old and new text (`values: [{field, before, after}]`, read from the
    before and after states, in the order of `fields`) may be shown; without it, or for a type it gives nothing, `values`
    is empty. A key `audit.Sensitive` knows (password, token, secret, api_key and the like) is never returned, whatever
    the list says. A value is text: a string as it is, `null` empty, anything else compact JSON, cut at 200 characters.
    `identity.WithActivityTitles(ActivityTitles)` names the records (`title`): `Titles(ctx, recordType, ids)` is called
    once per record type of the page, for its single rows; an error is logged and leaves the titles empty, it never fails the page.
11. **Groups.** Rows of the same actor, record type, audit action and **minute (UTC)** are one entry with `count`,
    `first_at` and `created_at` (the newest row's time); `id` is the newest row's, `record_id` is 0 and `fields`, `values`
    and `title` are empty (a group is of several records). A group of one is a normal entry (`count` 1, no `group`).
    The page and `meta`'s total count **groups**; `meta.views` keeps counting **rows** (rule 7). `group` on an entry
    with `count` above 1 is a key to send back as `?group=`: that lists the group's rows one by one (newest first, paged,
    every filter still applying; a key nobody gave is `422 identity.activity.group_invalid`). A group is `signed_in_as`
    somebody when **any of its rows** was done in that somebody's session (rule 6). One `GROUP BY` over the actor's
    rows of the days (type, action and the minute: `DATE_FORMAT` or SQLite's `strftime`, the one thing spelled per
    database; no window function), then one read of the single rows by id; the group's rows are a range of
    `created_at` of the actor and time index. Counting the groups costs the same `GROUP BY` as a subquery.

Code: `identity/account/activity.go` (`Admin.Activity`, `ActivityAreas`), `identity/gormstore/activity.go`
(`ActivityLog`, served by the index `idx_audit_logs_actor_created`), `identity/http/users.go` (`UserActivity`),
`identity/identity.go` (`WithActivityAreas`, `WithActivityValues`, `WithActivityTitles`).

## IDENTITY-ADMIN-003 — The application's hooks on the users routes

What stays an application's (dealers, who it may see, hand-overs) plugs in; identity knows none of it.

1. **Reach** (`identity.WithUserReach(func(ctx, permission, id) (bool, error))`). Every route that names a
   person (show, update, password, deactivate, activate, unlock, sessions and revoking one or all, sign-ins,
   changes, activity) asks it first, with **that route's permission** (`iam.user:view`, `iam.user:manage`,
   `iam.user.activity:view`). A person out of reach is `404 identity.account.not_found`, the very answer for an id
   that does not exist (revoking a session of a missing account is that answer too, not a missing session), so an
   answer never tells who exists; nothing is written. An error from it is the answer. The list and create name no
   person and do not ask; the list's scope is the `Searcher`'s. Without the option every person is in reach of
   whoever holds the permission. `Admin`'s methods used from code do not ask it, as they check no permission.
2. **A change log of the application's** (`identity.WithChangeLog(account.ChangeLog)`) replaces go-core's audit
   trail for the history of people (the changes and the profile's writes); `ChangeEntry.Ext` reaches the change
   row as `ext`. The activity (IDENTITY-ADMIN-002) is still read from the audit trail.
3. **An extension** (`identity.WithUserExtension(account.UserExtension)`) adds the application's data to the
   people. `Ext(ctx, ids)` is read once per page (and once for a record) and is the `ext` of the row, the record and
   the answer to an update. The body of create and update takes `ext`, and of deactivate `details`; they are JSON
   identity passes on unread (`json.RawMessage`). `Create`, `Update` and `Deactivate` run **in the transaction of
   go-core's own write** (create: after the account and its history; update: also when no account field differs;
   deactivate: after the hooks, before the account is made inactive and the sessions end): an error rolls everything
   back and is the answer (give it a reason the client can explain). What `Create` and `Deactivate` return is the
   `ext` of the answer. `Admin.CreateWithExt` and `DeactivateWithExt` return it to code; `Create` and `Deactivate` are
   unchanged.

Code: `identity/http/users.go` (`UserReach`, `Handler.reach`), `identity/account/extension.go`, `identity/account/admin.go`,
`identity/identity.go` (`WithUserReach`, `WithChangeLog`, `WithUserExtension`, `WithIdleAfter`).
