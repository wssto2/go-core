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
