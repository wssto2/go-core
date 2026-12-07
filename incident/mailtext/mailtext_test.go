package mailtext_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/wssto2/go-core/incident/mailtext"
)

func TestRepliedNamesTheAuthorAndCutsALongComment(t *testing.T) {
	title, body := mailtext.Replied("bs-BA", mailtext.Reply{
		PublicCode: "INC-1", Title: "Ponude", Author: "Sara", Body: strings.Repeat("a", 400),
	})

	assert.Equal(t, "Novi odgovor na incident: Ponude", title)
	assert.True(t, strings.HasPrefix(body, "Sara: aaa"))
	assert.True(t, strings.HasSuffix(body, "…\nŠifra: INC-1"))
	assert.Less(t, utf8.RuneCountInString(body), 500, "a notification cuts its body at 500")
}

func TestSerbianLatinIsSerbianNotEnglish(t *testing.T) {
	title, body := mailtext.Opened("sr-Latn", mailtext.Alert{PublicCode: "INC-1", Title: "Greška", Severity: "high", Source: "client_error"})
	assert.Equal(t, "Novi visok incident: Greška", title)
	assert.Equal(t, "Šifra: INC-1 · Izvor: greška pregledača", body)

	title, _ = mailtext.Replied("sr-Latn", mailtext.Reply{PublicCode: "INC-1", Title: "Ponude"})
	assert.Equal(t, "Novi odgovor na incident: Ponude", title)
}
