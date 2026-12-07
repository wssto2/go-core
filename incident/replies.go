package incident

import (
	"context"
	"fmt"
	"strconv"

	"github.com/wssto2/go-core/event"
	"github.com/wssto2/go-core/incident/core"
	"github.com/wssto2/go-core/incident/mailtext"
	"github.com/wssto2/go-core/notification"
)

// ReplyCategory is the notification category of a reply: a public comment on an incident is sent to the people who
// watch it (its reporters and the people who commented on it), its author left out, in their inbox and, unless they
// turned it off, by e-mail and web push. Install registers it with the notices it is given.
//
//nolint:gochecknoglobals // a category is declared once, as a value
var ReplyCategory = notification.Category("incident.reply").EmailByDefault().PushByDefault()

// Commented is published when a public comment is added to an incident that somebody besides its author watches, in
// the transaction that adds it. An internal comment, which only the staff read, is not announced.
//
//nolint:gochecknoglobals // an event is declared once, as a value
var Commented = event.Define[NewComment]("incident.commented")

// NewComment is the payload of Commented.
//
//nolint:tagliatelle // snake_case wire
type NewComment struct {
	IncidentID   int    `json:"incident_id"`
	PublicCode   string `json:"public_code"`
	Title        string `json:"title"`
	AuthorUserID int    `json:"author_user_id"`
	Body         string `json:"body"`
	// Watchers are the people to tell: the incident's watchers without the author.
	Watchers []int `json:"watchers"`
}

// publishCommented is the hook of the service: it queues Commented in the transaction that added the comment.
func publishCommented(ctx context.Context, c core.Commented) error {
	err := Commented.Publish(ctx, NewComment{
		IncidentID: c.IncidentID, PublicCode: c.PublicCode, Title: c.Title, AuthorUserID: c.AuthorUserID,
		Body: c.Body, Watchers: c.Watchers,
	})
	if err != nil {
		return fmt.Errorf("incident: queue the reply: %w", err)
	}

	return nil
}

// replier sends the reply notifications: the consumer of Commented.
type replier struct {
	notices *notification.Notices
	people  directory
	link    func(incidentID int) string
}

func (r replier) consumer() event.Consumer { return Commented.To("incident.reply", r.onCommented) }

// onCommented tells the watchers of the incident, the author left out, that somebody replied.
func (r replier) onCommented(ctx context.Context, reply NewComment) error {
	author := ""

	people, err := r.people.Find(ctx, []int{reply.AuthorUserID})
	if err != nil {
		return fmt.Errorf("incident: name the author of the reply: %w", err)
	}

	if len(people) == 1 {
		author = people[0].Name
	}

	words := mailtext.Reply{PublicCode: reply.PublicCode, Title: reply.Title, Author: author, Body: reply.Body}
	data := map[string]string{"incident_id": strconv.Itoa(reply.IncidentID), "public_code": reply.PublicCode}
	render := func(who notification.Recipient) notification.Message {
		title, body := mailtext.Replied(who.Locale, words)

		return notification.Message{Title: title, Body: body, Link: r.link(reply.IncidentID), Data: data}
	}

	err = r.notices.Send(ctx, ReplyCategory, notification.To(reply.Watchers...).Except(reply.AuthorUserID), render)
	if err != nil {
		return fmt.Errorf("incident: send the reply: %w", err)
	}

	return nil
}
