package report

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/thomas-vilte/baqueano/internal/apierr"
	"github.com/thomas-vilte/baqueano/internal/tools"
)

func renderSources(r *Report) (map[string]tools.Document, error) {
	if r == nil {
		return nil, fmt.Errorf("report: nil report: %w", apierr.ErrBadRequest)
	}

	sources := make(map[string]tools.Document, len(r.Sources))
	for i := range r.Sources {
		document := r.Sources[i]
		if strings.TrimSpace(document.Ref) == "" {
			return nil, fmt.Errorf(
				"report: sources[%d].ref is blank: %w",
				i, apierr.ErrBadRequest,
			)
		}
		for _, text := range []string{
			document.Ref, document.Thread, document.Source, string(document.Provenance),
			document.Title, document.Author, document.URL, document.Snippet,
		} {
			if !utf8.ValidString(text) {
				return nil, fmt.Errorf(
					"report: sources[%d] contains invalid UTF-8: %w",
					i, apierr.ErrBadRequest,
				)
			}
		}
		for _, flag := range document.Flags {
			if !utf8.ValidString(string(flag)) {
				return nil, fmt.Errorf(
					"report: sources[%d].flags contains invalid UTF-8: %w",
					i, apierr.ErrBadRequest,
				)
			}
		}
		if _, exists := sources[document.Ref]; exists {
			return nil, fmt.Errorf(
				"report: sources[%d].ref is duplicated: %w",
				i, apierr.ErrBadRequest,
			)
		}
		sources[document.Ref] = document
	}

	if err := Verify(r, sources); err != nil {
		return nil, fmt.Errorf("report: render: %w", err)
	}

	// Sources keeps alias labels, so it cannot replace the canonical index for Count.
	for i, problem := range r.Problems {
		m := problem.Mentions
		if m == nil {
			return nil, fmt.Errorf(
				"report: problems[%d].mentions was not computed: %w",
				i, apierr.ErrBadRequest,
			)
		}
		if m.Documents < 1 || m.Documents > len(problem.Evidence) ||
			m.Authors < 0 || m.Authors > m.Documents ||
			m.Threads < 1 || m.Threads > m.Documents ||
			m.FromThreadAuthor < 0 || m.FromThreadAuthor > m.Documents {
			return nil, fmt.Errorf(
				"report: problems[%d].mentions is inconsistent: %w",
				i, apierr.ErrBadRequest,
			)
		}
	}

	return sources, nil
}
