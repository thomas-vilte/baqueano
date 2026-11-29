package report_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/thomas-vilte/baqueano/internal/apierr"
	"github.com/thomas-vilte/baqueano/internal/report"
	"github.com/thomas-vilte/baqueano/internal/tools"
)

func TestResolveSources(t *testing.T) {
	t.Parallel()

	r, seen := verificationFixture()
	document := seen["hn:1"]
	document.Title = "A shared lock"
	document.Author = "alex"
	document.URL = "https://example.test/comments/1"
	document.CreatedAt = time.Date(2026, time.November, 1, 12, 0, 0, 0, time.UTC)
	document.Score = 7
	document.Flags = []tools.Flag{tools.FlagThreadAuthor}
	seen["hn:1"] = document
	seen["manual:1"] = document
	seen["uncited:1"] = tools.Document{Ref: "uncited:1"}

	r.Problems[0].Evidence = append(r.Problems[0].Evidence,
		r.Problems[0].Evidence[0],
		report.Evidence{Ref: "manual:1", Quote: document.Snippet},
	)
	r.Existing[0].Refs = append(r.Existing[0].Refs, "hn:2")
	r.Summary += " See [hn:1]."
	r.Sources = []tools.Document{{Ref: "invented:1"}}

	if err := report.Verify(r, seen); err != nil {
		t.Fatalf("Verify() = %v", err)
	}
	if err := report.Count(r, seen); err != nil {
		t.Fatalf("Count() = %v", err)
	}

	for range 2 {
		if err := report.ResolveSources(r, seen); err != nil {
			t.Fatalf("ResolveSources() = %v", err)
		}
		assertResolvedSources(t, r.Sources, seen, []string{"hn:1", "hn:2", "manual:1"})
		if got := r.Problems[0].Mentions.Documents; got != 1 {
			t.Fatalf("Documents = %d, want 1 despite aliases", got)
		}
		if r.Problems[0].Evidence[2].Ref != "manual:1" {
			t.Fatal("ResolveSources rewrote an evidence reference")
		}
	}

	r.Sources[0].Flags[0] = tools.FlagLaunch
	if seen["hn:1"].Flags[0] != tools.FlagThreadAuthor {
		t.Fatal("output flags share storage with the document index")
	}
	if r.Sources[2].Flags[0] != tools.FlagThreadAuthor {
		t.Fatal("aliases share output flag storage")
	}

	seen["hn:1"].Flags[0] = tools.FlagLaunch
	if r.Sources[2].Flags[0] != tools.FlagThreadAuthor {
		t.Fatal("changing index flags modified the resolved alias")
	}
}

func TestResolveSourcesTextFields(t *testing.T) {
	t.Parallel()

	fields := []struct {
		name string
		set  func(*report.Report, string)
	}{
		{name: "question", set: func(r *report.Report, s string) { r.Question = s }},
		{name: "summary", set: func(r *report.Report, s string) { r.Summary = s }},
		{name: "gaps", set: func(r *report.Report, s string) { r.Gaps = s }},
		{name: "title", set: func(r *report.Report, s string) { r.Problems[0].Title = s }},
		{name: "about", set: func(r *report.Report, s string) { r.Problems[0].About = s }},
		{name: "description", set: func(r *report.Report, s string) { r.Problems[0].Description = s }},
		{name: "workarounds", set: func(r *report.Report, s string) { r.Problems[0].Workarounds = s }},
		{name: "quote", set: func(r *report.Report, s string) { r.Problems[0].Evidence[0].Quote = s }},
		{name: "existing", set: func(r *report.Report, s string) { r.Existing[0].Text = s }},
	}

	for _, field := range fields {
		t.Run(field.name, func(t *testing.T) {
			t.Parallel()

			r, seen := verificationFixture()
			const text = "See [aa:3] and [aa:3]."
			field.set(r, text)

			document := seen["hn:2"]
			document.Ref = "aa:3"
			seen["aa:3"] = document

			if field.name == "quote" {
				document := seen["hn:1"]
				document.Snippet = text
				seen["hn:1"] = document
			}
			if err := report.Verify(r, seen); err != nil {
				t.Fatalf("Verify() = %v", err)
			}
			if err := report.ResolveSources(r, seen); err != nil {
				t.Fatalf("ResolveSources() = %v", err)
			}
			assertResolvedSources(t, r.Sources, seen, []string{"aa:3", "hn:1", "hn:2"})
		})
	}
}

func TestResolveSourcesRejectsUnknownReferences(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		change func(*report.Report)
	}{
		{
			name: "evidence",
			change: func(r *report.Report) {
				r.Problems[0].Evidence[0].Ref = "zz:missing"
			},
		},
		{
			name: "existing",
			change: func(r *report.Report) {
				r.Existing[0].Refs[0] = "zz:missing"
			},
		},
		{
			name: "text",
			change: func(r *report.Report) {
				r.Gaps = "See [zz:missing]."
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r, seen := verificationFixture()
			r.Sources = []tools.Document{{
				Ref:   "previous:1",
				Flags: []tools.Flag{tools.FlagLaunch},
			}}
			before := &r.Sources[0]
			tt.change(r)

			if err := report.ResolveSources(r, seen); !errors.Is(err, apierr.ErrBadRequest) {
				t.Fatalf("ResolveSources() = %v, want ErrBadRequest", err)
			}
			if len(r.Sources) != 1 || &r.Sources[0] != before ||
				r.Sources[0].Ref != "previous:1" ||
				!slices.Equal(r.Sources[0].Flags, []tools.Flag{tools.FlagLaunch}) {
				t.Fatal("ResolveSources changed existing sources on error")
			}
		})
	}
}

func TestResolveSourcesEmptyReport(t *testing.T) {
	t.Parallel()

	if err := report.ResolveSources(nil, nil); !errors.Is(err, apierr.ErrBadRequest) {
		t.Fatalf("ResolveSources(nil) = %v, want ErrBadRequest", err)
	}

	r := &report.Report{
		Question: "What failed?",
		Summary:  "No evidence was found.",
		Problems: []report.Problem{},
		Existing: []report.Existing{},
		Gaps:     "The search found no relevant documents.",
		Sources:  []tools.Document{{Ref: "previous:1"}},
	}
	if err := report.Verify(r, nil); err != nil {
		t.Fatalf("Verify() = %v", err)
	}
	if err := report.ResolveSources(r, nil); err != nil {
		t.Fatalf("ResolveSources() = %v", err)
	}
	if r.Sources == nil || len(r.Sources) != 0 {
		t.Fatalf("Sources = %+v, want a non-nil empty slice", r.Sources)
	}
}

func assertResolvedSources(
	t *testing.T,
	got []tools.Document,
	seen map[string]tools.Document,
	wantRefs []string,
) {
	t.Helper()

	refs := make([]string, 0, len(got))
	for i := range got {
		source := got[i]
		refs = append(refs, source.Ref)
		want, ok := seen[source.Ref]
		if !ok {
			t.Fatalf("source %q was not in the index", source.Ref)
		}
		if source.Thread != want.Thread || source.Source != want.Source ||
			source.Provenance != want.Provenance || source.Title != want.Title ||
			source.Author != want.Author || source.URL != want.URL ||
			source.CreatedAt != want.CreatedAt || source.Score != want.Score ||
			source.Snippet != want.Snippet ||
			(source.Flags == nil) != (want.Flags == nil) ||
			!slices.Equal(source.Flags, want.Flags) {
			t.Fatalf("source %q metadata = %+v, want %+v", source.Ref, source, want)
		}
	}
	if !slices.Equal(refs, wantRefs) {
		t.Fatalf("source refs = %v, want %v", refs, wantRefs)
	}
}
