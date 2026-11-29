package report

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/thomas-vilte/baqueano/internal/apierr"
)

func TestNormalizeQuoteText(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		text string
		want string
	}{
		{name: "plain text", text: "State locks block teams.", want: "State locks block teams."},
		{name: "unicode NFC", text: "cafe\u0301", want: "café"},
		{name: "encoded combining mark", text: "caf&#101;&#x301;", want: "café"},
		{name: "unicode whitespace", text: " \tstate\r\n\u00a0\u2003locks\u202f ", want: "state locks"},
		{name: "HTML entities", text: "state&nbsp;&amp;&nbsp;locks", want: "state & locks"},
		{name: "single quotes", text: "‘’‚‛‹›", want: "''''''"},
		{name: "double quotes", text: "“”„‟«»", want: "\"\"\"\"\"\""},
		{name: "encoded quotes", text: "&ldquo;state&rdquo;", want: "\"state\""},
		{name: "decode once", text: "&amp;quot;state&amp;quot;", want: "&quot;state&quot;"},
		{name: "preserve case and accents", text: "CAFÉ", want: "CAFÉ"},
		{name: "preserve punctuation", text: "state—locks...fail", want: "state—locks...fail"},
		{name: "preserve HTML tags", text: "<b>state</b>", want: "<b>state</b>"},
		{name: "preserve zero width space", text: "state\u200blocks", want: "state\u200blocks"},
		{name: "preserve primes and backticks", text: "5′ 10″ `state`", want: "5′ 10″ `state`"},
		{name: "preserve compatibility characters", text: "ﬀ Ａ", want: "ﬀ Ａ"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := normalizeQuoteText(tt.text); got != tt.want {
				t.Errorf("normalizeQuoteText(%q) = %q, want %q", tt.text, got, tt.want)
			}
		})
	}
}

func TestVerifyQuote(t *testing.T) {
	t.Parallel()

	thirtyWords := strings.Repeat("word ", 30)
	thirtyOneWords := strings.Repeat("word ", 31)

	tests := []struct {
		name    string
		text    string
		quote   string
		wantErr bool
	}{
		{name: "whole document", text: "State locks block teams.", quote: "State locks block teams."},
		{name: "document start", text: "State locks block teams.", quote: "State locks"},
		{name: "document end", text: "State locks block teams.", quote: "block teams."},
		{name: "normalized match", text: "El cafe\u0301 usa “state&nbsp;locks”.", quote: "café usa \"state locks\""},
		{name: "substring", text: "locking", quote: "lock"},
		{name: "thirty words", text: thirtyWords, quote: thirtyWords},
		{name: "thirty-one words", text: thirtyOneWords, quote: thirtyOneWords, wantErr: true},
		{
			name: "count decoded spaces",
			text: thirtyOneWords, quote: strings.Repeat("word&nbsp;", 31), wantErr: true,
		},
		{name: "empty quote", text: "State locks block teams.", wantErr: true},
		{name: "whitespace quote", text: "state", quote: " \t\n&nbsp; ", wantErr: true},
		{name: "empty document", quote: "state", wantErr: true},
		{name: "missing quote", text: "State locks block teams.", quote: "Secrets leak.", wantErr: true},
		{name: "case differs", text: "State locks", quote: "state locks", wantErr: true},
		{name: "accent removed", text: "café", quote: "cafe", wantErr: true},
		{name: "punctuation removed", text: "state, locks", quote: "state locks", wantErr: true},
		{name: "words reordered", text: "state locks", quote: "locks state", wantErr: true},
		{name: "fragments joined", text: "state ... locks", quote: "state locks", wantErr: true},
		{name: "tags removed", text: "<b>state</b> locks", quote: "state locks", wantErr: true},
		{name: "zero width space removed", text: "state\u200blocks", quote: "state locks", wantErr: true},
		{name: "entities decoded twice", text: "&amp;quot;state&amp;quot;", quote: "\"state\"", wantErr: true},
		{name: "compatibility folding", text: "ﬀ", quote: "ff", wantErr: true},
		{name: "invalid document UTF-8", text: "\xff", quote: "\ufffd", wantErr: true},
		{name: "invalid quote UTF-8", text: "\ufffd", quote: "\xff", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := verifyQuote(tt.text, tt.quote)
			if !tt.wantErr {
				if err != nil {
					t.Fatalf("verifyQuote() = %v, want nil", err)
				}
				return
			}

			if !errors.Is(err, apierr.ErrBadRequest) {
				t.Fatalf("verifyQuote() = %v, want ErrBadRequest", err)
			}
		})
	}
}

func FuzzVerifyQuote(f *testing.F) {
	f.Add("State locks block teams.", "State locks")
	f.Add("State locks block teams.", "teams.")
	f.Add("cafe\u0301 &amp; “state”", "café & \"state\"")
	f.Add("state\u00a0locks", "state locks")
	f.Add("&amp;quot;state&amp;quot;", "\"state\"")
	f.Add("state ... locks", "state locks")
	f.Add("state", "")
	f.Add("", strings.Repeat("word ", 31))
	f.Add("\xff", "\ufffd")

	f.Fuzz(func(t *testing.T, text, quote string) {
		err := verifyQuote(text, quote)
		normalizedQuote := normalizeQuoteText(quote)
		words := len(strings.Fields(normalizedQuote))
		validInput := utf8.ValidString(text) && utf8.ValidString(quote)
		validQuote := normalizedQuote != "" && words <= 30

		if err == nil {
			if !validInput || !validQuote {
				t.Fatal("accepted an invalid or oversized quote")
			}
			if !strings.Contains(normalizeQuoteText(text), normalizedQuote) {
				t.Fatal("accepted a quote absent from the normalized document")
			}
		} else if !errors.Is(err, apierr.ErrBadRequest) {
			t.Fatalf("verifyQuote() = %v, want ErrBadRequest", err)
		}

		if validInput && validQuote {
			// Newlines prevent Unicode composition across the inserted quote's edges.
			withQuote := text + "\n" + quote + "\n"
			if err := verifyQuote(withQuote, quote); err != nil {
				t.Fatalf("rejected a quote inserted verbatim in the document: %v", err)
			}
		}
	})
}
