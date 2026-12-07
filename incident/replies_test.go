package incident_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wssto2/go-core/incident"
	"github.com/wssto2/go-core/incident/core"
)

// A person (nobodyMgr) reports a bug, the staff (managerHr) answer it: the reporter is told, the writer is not; an
// internal comment tells nobody; the reporter's answer reaches the staff member, who now watches.
func TestAReplyIsSentToTheWatchersButItsAuthor(t *testing.T) {
	w := newAlertWorld(t, incident.Alerts{}) // the alerts are off: the replies do not depend on them
	ctx := t.Context()
	reporter := core.Viewer{UserID: nobodyMgr}
	staff := core.Viewer{UserID: managerHr, Staff: true}

	detail, err := w.inc.Service.Report(ctx, reporter, core.ReportInput{Title: "Offer list is empty", Description: "x"})
	require.NoError(t, err)

	id := detail.Incident.ID

	_, err = w.inc.Service.Comment(ctx, id, staff, core.CommentInput{Body: "Fixed, please check again."})
	require.NoError(t, err)
	w.drain()

	items := w.inbox(nobodyMgr)
	require.Len(t, items, 1)
	assert.Equal(t, "incident.reply", items[0].Category)
	assert.Equal(t, "New reply on incident: Offer list is empty", items[0].Title)
	// the module's people do not know managerHr: the reply is quoted without a name
	assert.Equal(t, "Fixed, please check again.\nCode: "+detail.Incident.PublicCode, items[0].Body)
	assert.Equal(t, "/incidents/"+items[0].Data["incident_id"], items[0].Link)
	assert.Empty(t, w.inbox(managerHr), "nobody is told of their own reply")

	_, err = w.inc.Service.Comment(ctx, id, staff, core.CommentInput{Body: "note to self", Visibility: "internal"})
	require.NoError(t, err)
	w.drain()
	assert.Len(t, w.inbox(nobodyMgr), 1, "an internal comment is not announced")

	_, err = w.inc.Service.Comment(ctx, id, reporter, core.CommentInput{Body: "Works now, thanks"})
	require.NoError(t, err)
	w.drain()

	items = w.inbox(managerHr)
	require.Len(t, items, 1, "the staff member watches since their comment")
	assert.Equal(t, "Novi odgovor na incident: Offer list is empty", items[0].Title, "in the person's language")
	assert.Contains(t, items[0].Body, "Šifra: ")
	assert.Len(t, w.inbox(nobodyMgr), 1)

	_, err = w.inc.Service.Update(ctx, id, staff, core.UpdateInput{Visibility: core.VisibilityInternal})
	require.NoError(t, err)
	_, err = w.inc.Service.Comment(ctx, id, staff, core.CommentInput{Body: "the reporter no longer reads this"})
	require.NoError(t, err)
	w.drain()
	assert.Len(t, w.inbox(nobodyMgr), 1, "a staff-only incident tells nobody")
}

func TestInstallRegistersTheReplyCategory(t *testing.T) {
	w := newAlertWorld(t, incident.Alerts{})

	prefs, err := w.notices.Settings.Get(t.Context(), managerHr)
	require.NoError(t, err)

	found := false

	for _, c := range prefs.Categories {
		if c.Category == "incident.reply" {
			found = true
		}
	}

	assert.True(t, found)
}
