package report

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/thomas-vilte/baqueano/internal/apierr"
	"github.com/thomas-vilte/baqueano/internal/tools"
)

// Count replaces Mentions and orders problems by authors, threads and documents.
// Ties keep their input order. An error leaves the report unchanged.
// Call Verify first to validate report content and quotes.
func Count(r *Report, seen map[string]tools.Document) error {
	if r == nil {
		return fmt.Errorf("report: nil report: %w", apierr.ErrBadRequest)
	}
	if r.Problems == nil {
		return fmt.Errorf("report: problems must be an array: %w", apierr.ErrBadRequest)
	}

	problems := slices.Clone(r.Problems)
	for i := range problems {
		mentions, err := countEvidence(problems[i].Evidence, seen)
		if err != nil {
			return fmt.Errorf("report: problems[%d]: %w", i, err)
		}
		problems[i].Mentions = &mentions
	}

	slices.SortStableFunc(problems, func(a, b Problem) int {
		if order := cmp.Compare(b.Mentions.Authors, a.Mentions.Authors); order != 0 {
			return order
		}
		if order := cmp.Compare(b.Mentions.Threads, a.Mentions.Threads); order != 0 {
			return order
		}
		return cmp.Compare(b.Mentions.Documents, a.Mentions.Documents)
	})

	r.Problems = problems
	return nil
}

type authorIdentity struct {
	source string
	name   string
}

func countEvidence(evidence []Evidence, seen map[string]tools.Document) (Mentions, error) {
	if len(evidence) == 0 {
		return Mentions{}, fmt.Errorf("evidence must not be empty: %w", apierr.ErrBadRequest)
	}

	documents := make(map[string]struct{}, len(evidence))
	authors := make(map[authorIdentity]struct{}, len(evidence))
	threads := make(map[string]struct{}, len(evidence))
	var mentions Mentions

	for i, item := range evidence {
		document, err := receivedDocument(item.Ref, seen)
		if err != nil {
			return Mentions{}, fmt.Errorf("evidence[%d].ref: %w", i, err)
		}
		for _, field := range []struct{ name, value string }{
			{"ref", document.Ref},
			{"source", document.Source},
			{"thread", document.Thread},
		} {
			if !utf8.ValidString(field.value) || strings.TrimSpace(field.value) == "" {
				return Mentions{}, fmt.Errorf(
					"evidence[%d]: document %s must contain valid nonblank text: %w",
					i, field.name, apierr.ErrBadRequest)
			}
		}

		// Aliases resolve to the same canonical document.
		if _, counted := documents[document.Ref]; counted {
			continue
		}
		documents[document.Ref] = struct{}{}
		threads[document.Thread] = struct{}{}

		if strings.TrimSpace(document.Author) != "" {
			authors[authorIdentity{
				source: document.Source,
				name:   document.Author,
			}] = struct{}{}
		}
		if slices.Contains(document.Flags, tools.FlagThreadAuthor) {
			mentions.FromThreadAuthor++
		}
	}

	mentions.Documents = len(documents)
	mentions.Authors = len(authors)
	mentions.Threads = len(threads)

	return mentions, nil
}
