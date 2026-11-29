package report

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/thomas-vilte/baqueano/internal/apierr"
	"github.com/thomas-vilte/baqueano/internal/tools"
)

// Verify checks report content against documents received during the run.
// The keys in seen are accepted references, including aliases.
// It leaves both inputs unchanged and does not certify the computed Sources or Mentions.
func Verify(r *Report, seen map[string]tools.Document) error {
	if r == nil {
		return fmt.Errorf("report: nil report: %w", apierr.ErrBadRequest)
	}
	if r.Problems == nil {
		return fmt.Errorf("report: problems must be an array: %w", apierr.ErrBadRequest)
	}
	if r.Existing == nil {
		return fmt.Errorf("report: existing must be an array: %w", apierr.ErrBadRequest)
	}

	for _, field := range reportTextFields(r) {
		if field.optional && field.value == "" {
			continue
		}
		if !utf8.ValidString(field.value) || strings.TrimSpace(field.value) == "" {
			return fmt.Errorf("report: %s must contain valid nonblank text: %w",
				field.path, apierr.ErrBadRequest)
		}
		for _, ref := range textReferences(field.value) {
			if _, err := receivedDocument(ref, seen); err != nil {
				return fmt.Errorf("report: %s: %w", field.path, err)
			}
		}
	}

	for i, problem := range r.Problems {
		if len(problem.Evidence) == 0 {
			return fmt.Errorf("report: problems[%d].evidence must not be empty: %w", i, apierr.ErrBadRequest)
		}
		for j, evidence := range problem.Evidence {
			document, err := receivedDocument(evidence.Ref, seen)
			if err != nil {
				return fmt.Errorf("report: problems[%d].evidence[%d].ref: %w", i, j, err)
			}
			if err := verifyQuote(document.Snippet, evidence.Quote); err != nil {
				return fmt.Errorf("report: problems[%d].evidence[%d].quote: %w", i, j, err)
			}
		}
	}

	for i, existing := range r.Existing {
		if len(existing.Refs) == 0 {
			return fmt.Errorf("report: existing[%d].refs must not be empty: %w", i, apierr.ErrBadRequest)
		}
		for j, ref := range existing.Refs {
			if _, err := receivedDocument(ref, seen); err != nil {
				return fmt.Errorf("report: existing[%d].refs[%d]: %w", i, j, err)
			}
		}
	}

	return nil
}

type reportTextField struct {
	path     string
	value    string
	optional bool
}

func reportTextFields(r *Report) []reportTextField {
	fields := []reportTextField{
		{
			path: "question", value: r.Question,
		},
		{
			path: "summary", value: r.Summary,
		},
		{
			path: "gaps", value: r.Gaps,
		},
	}

	for i, problem := range r.Problems {
		prefix := fmt.Sprintf("problems[%d]", i)
		fields = append(fields,
			reportTextField{path: prefix + ".title", value: problem.Title},
			reportTextField{path: prefix + ".about", value: problem.About, optional: true},
			reportTextField{path: prefix + ".description", value: problem.Description},
			reportTextField{path: prefix + ".workarounds", value: problem.Workarounds, optional: true},
		)
		for j, evidence := range problem.Evidence {
			fields = append(fields, reportTextField{
				path:  fmt.Sprintf("%s.evidence[%d].quote", prefix, j),
				value: evidence.Quote,
			})
		}
	}
	for i, existing := range r.Existing {
		fields = append(fields, reportTextField{
			path:  fmt.Sprintf("existing[%d].text", i),
			value: existing.Text,
		})
	}

	return fields
}

func receivedDocument(ref string, seen map[string]tools.Document) (tools.Document, error) {
	if !utf8.ValidString(ref) || strings.TrimSpace(ref) == "" {
		return tools.Document{}, fmt.Errorf("invalid reference: %w", apierr.ErrBadRequest)
	}
	document, ok := seen[ref]
	if !ok {
		return tools.Document{}, fmt.Errorf("reference was not received: %w", apierr.ErrBadRequest)
	}

	return document, nil
}
