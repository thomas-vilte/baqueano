package report

import (
	"fmt"
	"maps"
	"slices"

	"github.com/thomas-vilte/baqueano/internal/apierr"
	"github.com/thomas-vilte/baqueano/internal/tools"
)

// ResolveSources replaces Sources with documents from the run's index.
// It keeps one entry per cited reference, including aliases, ordered by ref.
// Call Verify first. An error leaves the report unchanged.
func ResolveSources(r *Report, seen map[string]tools.Document) error {
	if r == nil {
		return fmt.Errorf("report: nil report: %w", apierr.ErrBadRequest)
	}

	refs := make(map[string]struct{})
	for _, problem := range r.Problems {
		for _, evidence := range problem.Evidence {
			refs[evidence.Ref] = struct{}{}
		}
	}
	for _, existing := range r.Existing {
		for _, ref := range existing.Refs {
			refs[ref] = struct{}{}
		}
	}
	for _, field := range reportTextFields(r) {
		for _, ref := range textReferences(field.value) {
			refs[ref] = struct{}{}
		}
	}

	sources := make([]tools.Document, 0, len(refs))
	for i, ref := range slices.Sorted(maps.Keys(refs)) {
		document, err := receivedDocument(ref, seen)
		if err != nil {
			return fmt.Errorf("report: sources[%d]: %w", i, err)
		}

		// Keep the citation's label so aliases also resolve in JSON output.
		document.Ref = ref
		document.Flags = slices.Clone(document.Flags)
		sources = append(sources, document)
	}

	r.Sources = sources

	return nil
}
