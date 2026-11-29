package report

import (
	"fmt"
	"html"
	"strings"
	"unicode/utf8"

	"github.com/thomas-vilte/baqueano/internal/apierr"
	"golang.org/x/text/unicode/norm"
)

func verifyQuote(text, quote string) error {
	const maxWords = 30

	if !utf8.ValidString(text) || !utf8.ValidString(quote) {
		return fmt.Errorf("quote: invalid UTF-8: %w", apierr.ErrBadRequest)
	}

	normalizedQuote := normalizeQuoteText(quote)
	if normalizedQuote == "" {
		return fmt.Errorf("quote: empty after normalization: %w", apierr.ErrBadRequest)
	}
	if len(strings.Fields(normalizedQuote)) > maxWords {
		return fmt.Errorf("quote: exceeds %d words: %w", maxWords, apierr.ErrBadRequest)
	}
	if !strings.Contains(normalizeQuoteText(text), normalizedQuote) {
		return fmt.Errorf("quote: not found in document: %w", apierr.ErrBadRequest)
	}

	return nil
}

func normalizeQuoteText(text string) string {
	// Decode once before NFC so encoded combining marks can compose.
	text = norm.NFC.String(html.UnescapeString(text))
	text = strings.Map(func(r rune) rune {
		switch r {
		case '‘', '’', '‚', '‛', '‹', '›':
			return '\''
		case '“', '”', '„', '‟', '«', '»':
			return '"'
		default:
			return r
		}
	}, text)

	return strings.Join(strings.Fields(text), " ")
}
