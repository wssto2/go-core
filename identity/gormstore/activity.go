package gormstore

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/wssto2/go-core/audit"
	"github.com/wssto2/go-core/auth"
	"github.com/wssto2/go-core/identity/account"
	"gorm.io/gorm"
)

// ActivityLog implements account.ActivityLog (IDENTITY-ADMIN-002) over go-core's audit trail: what a
// person did is the audit_logs rows whose actor they are, newest first (served
// by the index on actor and time). Who was signed in as them at the time is read
// off their sessions: one opened by signing in as somebody covers the time from
// its opening to its last use.
type ActivityLog struct {
	db *gorm.DB
}

var _ account.ActivityLog = (*ActivityLog)(nil)

// NewActivityLog returns the activity log over db. The audit_logs and tokens
// tables are audit/migrations' and identity/migrations'.
func NewActivityLog(db *gorm.DB) *ActivityLog { return &ActivityLog{db: db} }

// likeEscaper escapes what LIKE reads as a pattern, for ESCAPE '!': the one form
// MySQL, MariaDB and SQLite all read the same.
var likeEscaper = strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")

// match is the SQL condition for a record set and its arguments, false for none.
func match(s account.RecordSet) (string, []any) {
	var (
		parts []string
		args  []any
	)

	if len(s.Types) > 0 {
		parts, args = append(parts, "entity_type IN ?"), append(args, s.Types)
	}

	for _, p := range s.Prefixes {
		parts, args = append(parts, "entity_type LIKE ? ESCAPE '!'"), append(args, likeEscaper.Replace(p)+"%")
	}

	return strings.Join(parts, " OR "), args
}

// where is the rows the query selects: the actor's, within the record sets and days, and the group's.
func (l *ActivityLog) where(ctx context.Context, q account.ActivityQuery) *gorm.DB {
	db := dbOf(l.db, ctx).Model(&audit.AuditLog{}).Where("actor_id = ?", q.ActorID)

	if in, args := match(q.Within); in != "" {
		db = db.Where("("+in+")", args...)
	}

	if out, args := match(q.Outside); out != "" {
		// entity_type may be NULL: such a row is outside every set, and NOT NULL would drop it.
		db = db.Where("COALESCE(("+out+"), 0) = 0", args...)
	}

	if !q.From.IsZero() {
		db = db.Where("created_at >= ?", millis(q.From))
	}

	if !q.To.IsZero() {
		db = db.Where("created_at < ?", millis(q.To))
	}

	if g := q.Group; !g.IsZero() {
		// the minute is a range of created_at, so the actor and time index still serves it
		db = db.Where("COALESCE(entity_type, '') = ? AND COALESCE(action, '') = ? AND created_at >= ? AND created_at < ?",
			g.RecordType, g.Action, millis(g.Minute), millis(g.Minute.Add(time.Minute)))
	}

	return db
}

// minuteSQL is the minute of created_at as text, "2006-01-02 15:04": the one thing the three databases spell differently.
func (l *ActivityLog) minuteSQL() string {
	if l.db.Dialector.Name() == "sqlite" {
		return "strftime('%Y-%m-%d %H:%M', created_at)"
	}

	return "DATE_FORMAT(created_at, '%Y-%m-%d %H:%i')"
}

// rowColumns are what a single row's entry is read from; the states only when values are asked for.
func rowColumns(q account.ActivityQuery) []string {
	cols := []string{"id", "entity_type", "entity_id", "action", "changed_fields", "created_at"}
	if q.ValuesOf != nil {
		cols = append(cols, "before_state", "after_state")
	}

	return cols
}

// Activity implements account.ActivityLog. Rows are grouped by one GROUP BY over the actor's rows
// (type, action and minute): the count, the first and last time and the newest id of each group,
// newest group first, then one query reads the single rows' details by id. It reads the actor's
// rows of the days asked for, through the actor and time index, and sorts the groups of them.
func (l *ActivityLog) Activity(ctx context.Context, q account.ActivityQuery) ([]account.ActivityEntry, int, error) {
	windows, err := l.signedInAs(ctx, q.ActorID)
	if err != nil {
		return nil, 0, err
	}

	if !q.Group.IsZero() {
		return l.rows(ctx, q, windows)
	}

	typ, act, minute := "COALESCE(entity_type, '')", "COALESCE(action, '')", l.minuteSQL()
	groupBy := typ + ", " + act + ", " + minute

	var total int64
	if err := dbOf(l.db, ctx).Table("(?) AS g", l.where(ctx, q).Select("1").Group(groupBy)).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var groups []struct {
		RecordType string
		Action     string
		Minute     string
		N          int
		LastID     uint
		FirstAt    stamp
		LastAt     stamp
	}

	err = l.where(ctx, q).Select(typ+" AS record_type", act+" AS action", minute+" AS minute", "COUNT(*) AS n",
		"MAX(id) AS last_id", "MIN(created_at) AS first_at", "MAX(created_at) AS last_at").
		Group(groupBy).Order("MAX(created_at) DESC, MAX(id) DESC").Offset(q.Offset).Limit(q.Limit).Scan(&groups).Error
	if err != nil || len(groups) == 0 {
		return nil, int(total), err
	}

	var single []uint

	for _, g := range groups {
		if g.N == 1 {
			single = append(single, g.LastID)
		}
	}

	detail := map[uint]audit.AuditLog{}

	if len(single) > 0 {
		var rows []audit.AuditLog
		if err := dbOf(l.db, ctx).Select(rowColumns(q)).Where("id IN ?", single).Find(&rows).Error; err != nil {
			return nil, 0, err
		}

		for _, r := range rows {
			detail[r.ID] = r
		}
	}

	out := make([]account.ActivityEntry, len(groups))

	for i, g := range groups {
		if r, ok := detail[g.LastID]; ok && g.N == 1 {
			out[i] = entryOf(r, q, windows)

			continue
		}

		first, last := time.Time(g.FirstAt), time.Time(g.LastAt)
		out[i] = account.ActivityEntry{
			ID: int(g.LastID), RecordType: g.RecordType, Action: g.Action, Kind: account.ActivityActionOf(g.Action),
			Count: g.N, First: first, At: last,
		}

		if windows.overlap(first, last) { // only then does it take the group's own times to say who was signed in
			minute, _ := time.Parse("2006-01-02 15:04", g.Minute)

			who, err := l.signedInGroup(ctx, q, account.ActivityGroup{RecordType: g.RecordType, Action: g.Action, Minute: minute}, windows)
			if err != nil {
				return nil, 0, err
			}

			out[i].SignedInAs = who
		}
	}

	return out, int(total), nil
}

// signedInGroup is who was signed in as the actor when any row of the group was done, zero for nobody.
func (l *ActivityLog) signedInGroup(ctx context.Context, q account.ActivityQuery, g account.ActivityGroup, w windows) (int, error) {
	q.Group = g

	var times []time.Time
	if err := l.where(ctx, q).Pluck("created_at", &times).Error; err != nil {
		return 0, err
	}

	for _, t := range times {
		if who := w.at(t.UTC()); who != 0 {
			return who, nil
		}
	}

	return 0, nil
}

// rows lists the rows of the query one by one, newest first: the rows of a group.
func (l *ActivityLog) rows(ctx context.Context, q account.ActivityQuery, windows windows) ([]account.ActivityEntry, int, error) {
	var total int64
	if err := l.where(ctx, q).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []audit.AuditLog

	err := l.where(ctx, q).Select(rowColumns(q)).Order("created_at DESC, id DESC").Offset(q.Offset).Limit(q.Limit).Find(&rows).Error
	if err != nil {
		return nil, 0, err
	}

	out := make([]account.ActivityEntry, len(rows))
	for i, r := range rows {
		out[i] = entryOf(r, q, windows)
	}

	return out, int(total), nil
}

// entryOf is the entry of one row.
func entryOf(r audit.AuditLog, q account.ActivityQuery, w windows) account.ActivityEntry {
	at := r.CreatedAt.UTC()
	e := account.ActivityEntry{
		ID: int(r.ID), RecordType: r.EntityType, RecordID: r.EntityID, Action: r.Action, Kind: account.ActivityActionOf(r.Action),
		Count: 1, Fields: fieldsOf(r.ChangedFields), First: at, At: at, SignedInAs: w.at(at),
	}

	if q.ValuesOf != nil {
		e.Values = activityValues(e.Fields, q.ValuesOf(r.EntityType), r.BeforeState, r.AfterState)
	}

	return e
}

// ActivityByType implements account.ActivityLog: one GROUP BY over the actor and time index.
func (l *ActivityLog) ActivityByType(ctx context.Context, q account.ActivityQuery) (map[string]int, error) {
	db := dbOf(l.db, ctx).Model(&audit.AuditLog{}).Where("actor_id = ?", q.ActorID)

	if !q.From.IsZero() {
		db = db.Where("created_at >= ?", millis(q.From))
	}

	if !q.To.IsZero() {
		db = db.Where("created_at < ?", millis(q.To))
	}

	var rows []struct {
		RecordType string
		N          int
	}

	if err := db.Select("COALESCE(entity_type, '') AS record_type", "COUNT(*) AS n").Group("COALESCE(entity_type, '')").Scan(&rows).Error; err != nil {
		return nil, err
	}

	out := make(map[string]int, len(rows))
	for _, r := range rows {
		out[r.RecordType] = r.N
	}

	return out, nil
}

// window is a time somebody was signed in as the person.
type window struct {
	actor      int
	start, end time.Time
}

type windows []window

// overlap says whether some window touches the times from a to b.
func (w windows) overlap(a, b time.Time) bool {
	return slices.ContainsFunc(w, func(one window) bool { return !one.end.Before(a) && !one.start.After(b) })
}

// at is who was signed in at t, the session opened last first; zero for nobody.
func (w windows) at(t time.Time) int {
	for _, one := range slices.Backward(w) {
		if !t.Before(one.start) && !t.After(one.end) {
			return one.actor
		}
	}

	return 0
}

// lastUseSlack is how long after its last recorded use a session still counts: a
// session's use is written once a minute at most.
const lastUseSlack = time.Minute

// signedInAs lists the sessions opened by signing in as the person, oldest first.
// A session ends where it was last used (a revoked one has no other end on record),
// or where it expires.
func (l *ActivityLog) signedInAs(ctx context.Context, accountID int) (windows, error) {
	var tokens []auth.Token

	err := dbOf(l.db, ctx).Where("user_id = ? AND name LIKE ? ESCAPE '!'", accountID, likeEscaper.Replace(impersonationPrefix)+"%").
		Order("created_at, id").Find(&tokens).Error
	if err != nil {
		return nil, err
	}

	var out windows

	for _, t := range tokens {
		actor, _ := partsOf(t.Name)
		if actor == 0 {
			continue
		}

		start := t.CreatedAt.UTC()
		end := t.LastUsedAt.UTC()

		if end.Before(start) {
			end = start
		}

		out = append(out, window{actor: actor, start: start, end: minTime(t.ExpiresAt.UTC(), end.Add(lastUseSlack))})
	}

	return out, nil
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}

	return b
}

// stamp reads a time an aggregate returns: SQLite hands MIN and MAX of a datetime back as text.
type stamp time.Time

// Scan implements sql.Scanner.
func (s *stamp) Scan(v any) error {
	var text string

	switch v := v.(type) {
	case time.Time:
		*s = stamp(v.UTC())

		return nil
	case string:
		text = v
	case []byte:
		text = string(v)
	default:
		return fmt.Errorf("gormstore: cannot read a time from %T", v)
	}

	for _, layout := range []string{"2006-01-02 15:04:05.999999999-07:00", "2006-01-02 15:04:05.999999999", time.RFC3339Nano} {
		if t, err := time.Parse(layout, text); err == nil {
			*s = stamp(t.UTC())

			return nil
		}
	}

	return fmt.Errorf("gormstore: cannot read %q as a time", text)
}

// maxValue is how many characters of a value the activity keeps.
const maxValue = 200

// activityValues pairs the changed fields that may be shown (allowed, minus anything audit.Sensitive)
// with their values before and after, read from the JSON states of an audit row, as short text:
// a string as it is, null as empty, anything else as compact JSON, cut at maxValue characters.
func activityValues(fields, allowed []string, before, after json.RawMessage) []account.ActivityValue {
	var b, a map[string]json.RawMessage

	_ = json.Unmarshal(before, &b) // a state this module did not write may hold anything: then no values
	_ = json.Unmarshal(after, &a)

	var out []account.ActivityValue

	for _, f := range fields {
		if slices.Contains(allowed, f) && !audit.Sensitive(f) {
			out = append(out, account.ActivityValue{Field: f, Before: short(b[f]), After: short(a[f])})
		}
	}

	return out
}

func short(raw json.RawMessage) string {
	var s string

	switch {
	case len(raw) == 0 || string(raw) == "null":
		return ""
	case json.Unmarshal(raw, &s) == nil:
	default:
		var buf bytes.Buffer
		if json.Compact(&buf, raw) != nil {
			return ""
		}

		s = buf.String()
	}

	if r := []rune(s); len(r) > maxValue {
		return string(r[:maxValue]) + "…"
	}

	return s
}
