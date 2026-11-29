package report_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/thomas-vilte/baqueano/internal/apierr"
	"github.com/thomas-vilte/baqueano/internal/report"
	"github.com/thomas-vilte/baqueano/internal/tools"
)

func TestCount(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		refs []string
		want report.Mentions
	}{
		{
			name: "one document", refs: []string{"hn:1"},
			want: report.Mentions{Documents: 1, Authors: 1, Threads: 1},
		},
		{
			name: "repeated document", refs: []string{"hn:1", "hn:1"},
			want: report.Mentions{Documents: 1, Authors: 1, Threads: 1},
		},
		{
			name: "alias", refs: []string{"hn:1", "manual:1"},
			want: report.Mentions{Documents: 1, Authors: 1, Threads: 1},
		},
		{
			name: "same author", refs: []string{"hn:1", "hn:2"},
			want: report.Mentions{Documents: 2, Authors: 1, Threads: 1, FromThreadAuthor: 1},
		},
		{
			name: "different authors", refs: []string{"hn:1", "hn:3"},
			want: report.Mentions{Documents: 2, Authors: 2, Threads: 1},
		},
		{
			name: "same username on different sources", refs: []string{"hn:1", "gh:1"},
			want: report.Mentions{Documents: 2, Authors: 2, Threads: 2},
		},
		{
			name: "different threads", refs: []string{"hn:1", "hn:4"},
			want: report.Mentions{Documents: 2, Authors: 1, Threads: 2},
		},
		{
			name: "unknown author", refs: []string{"hn:5"},
			want: report.Mentions{Documents: 1, Threads: 1},
		},
		{
			name: "blank author", refs: []string{"hn:6"},
			want: report.Mentions{Documents: 1, Threads: 1},
		},
		{
			name: "repeated flagged document", refs: []string{"hn:2", "hn:2"},
			want: report.Mentions{Documents: 1, Authors: 1, Threads: 1, FromThreadAuthor: 1},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := countingReport(tt.refs...)
			seen := countingDocuments()
			if err := report.Verify(r, seen); err != nil {
				t.Fatalf("Verify() = %v", err)
			}
			if err := report.Count(r, seen); err != nil {
				t.Fatalf("Count() = %v", err)
			}
			if got := r.Problems[0].Mentions; got == nil || *got != tt.want {
				t.Fatalf("Mentions = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestCountSortsAndReplacesMentions(t *testing.T) {
	t.Parallel()

	r := countingReport()
	var previous []*report.Mentions
	for _, item := range []struct {
		title string
		refs  []string
	}{
		{title: "first tie", refs: []string{"hn:1"}},
		{title: "more documents", refs: []string{"hn:1", "hn:2", "hn:7"}},
		{title: "more authors", refs: []string{"hn:1", "hn:3"}},
		{title: "second tie", refs: []string{"hn:2"}},
		{title: "more threads", refs: []string{"hn:1", "hn:4"}},
	} {
		problem := countingReport(item.refs...).Problems[0]
		problem.Title = item.title
		problem.Mentions = &report.Mentions{Documents: 99, Authors: 99, Threads: 99}
		previous = append(previous, problem.Mentions)
		r.Problems = append(r.Problems, problem)
	}

	seen := countingDocuments()
	wantTitles := []string{"more authors", "more threads", "more documents", "first tie", "second tie"}
	wantMentions := []report.Mentions{
		{Documents: 2, Authors: 2, Threads: 1},
		{Documents: 2, Authors: 1, Threads: 2},
		{Documents: 3, Authors: 1, Threads: 1, FromThreadAuthor: 1},
		{Documents: 1, Authors: 1, Threads: 1},
		{Documents: 1, Authors: 1, Threads: 1, FromThreadAuthor: 1},
	}

	for range 2 {
		if err := report.Count(r, seen); err != nil {
			t.Fatalf("Count() = %v", err)
		}
		if len(r.Problems) != len(wantTitles) {
			t.Fatalf("problem count = %d, want %d", len(r.Problems), len(wantTitles))
		}

		var titles []string
		pointers := make(map[*report.Mentions]struct{})
		for i, problem := range r.Problems {
			titles = append(titles, problem.Title)
			if problem.Mentions == nil || *problem.Mentions != wantMentions[i] {
				t.Fatalf("problem %d: Mentions = %+v, want %+v", i, problem.Mentions, wantMentions[i])
			}
			pointers[problem.Mentions] = struct{}{}
		}
		if !slices.Equal(titles, wantTitles) {
			t.Fatalf("problem order = %v, want %v", titles, wantTitles)
		}
		if len(pointers) != len(r.Problems) {
			t.Fatal("problems share a Mentions pointer")
		}
	}

	for _, mentions := range previous {
		if *mentions != (report.Mentions{Documents: 99, Authors: 99, Threads: 99}) {
			t.Fatalf("Count modified a previous Mentions value: %+v", mentions)
		}
	}
}

func TestCountRejectsInvalidEvidenceWithoutChanges(t *testing.T) {
	t.Parallel()

	type testCase struct {
		name   string
		change func(*report.Report, map[string]tools.Document)
	}
	tests := []testCase{
		{
			name: "unknown reference",
			change: func(r *report.Report, _ map[string]tools.Document) {
				r.Problems[1].Evidence[0].Ref = "hn:missing"
			},
		},
		{
			name: "missing evidence",
			change: func(r *report.Report, _ map[string]tools.Document) {
				r.Problems[1].Evidence = nil
			},
		},
	}

	for _, field := range []string{"ref", "source", "thread"} {
		for _, value := range []struct{ name, text string }{
			{name: "empty"},
			{name: "blank", text: " \t"},
			{name: "invalid UTF-8", text: "\xff"},
		} {
			tests = append(tests, testCase{
				name: field + "/" + value.name,
				change: func(_ *report.Report, seen map[string]tools.Document) {
					document := seen["hn:2"]
					switch field {
					case "ref":
						document.Ref = value.text
					case "source":
						document.Source = value.text
					case "thread":
						document.Thread = value.text
					}
					seen["hn:2"] = document
				},
			})
		}
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := countingReport("hn:1")
			second := countingReport("hn:2").Problems[0]
			r.Problems = append(r.Problems, second)
			r.Problems[0].Title = "first"
			r.Problems[1].Title = "second"

			firstCount := &report.Mentions{Documents: 17}
			secondCount := &report.Mentions{Documents: 23}
			r.Problems[0].Mentions = firstCount
			r.Problems[1].Mentions = secondCount

			seen := countingDocuments()
			tt.change(r, seen)
			firstProblem := &r.Problems[0]

			if err := report.Count(r, seen); !errors.Is(err, apierr.ErrBadRequest) {
				t.Fatalf("Count() = %v, want ErrBadRequest", err)
			}
			if len(r.Problems) != 2 || &r.Problems[0] != firstProblem {
				t.Fatal("Count replaced problems on error")
			}
			if r.Problems[0].Title != "first" || r.Problems[1].Title != "second" {
				t.Fatal("Count reordered problems on error")
			}
			if r.Problems[0].Mentions != firstCount || r.Problems[1].Mentions != secondCount ||
				*firstCount != (report.Mentions{Documents: 17}) ||
				*secondCount != (report.Mentions{Documents: 23}) {
				t.Fatal("Count changed mentions on error")
			}
		})
	}
}

func TestCountEmptyReport(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   *report.Report
		wantErr bool
	}{
		{name: "nil report", wantErr: true},
		{name: "nil problems", input: &report.Report{}, wantErr: true},
		{name: "no findings", input: countingReport()},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := report.Count(tt.input, nil)
			if tt.wantErr {
				if !errors.Is(err, apierr.ErrBadRequest) {
					t.Fatalf("Count() = %v, want ErrBadRequest", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Count() = %v", err)
			}
			if tt.input.Problems == nil || len(tt.input.Problems) != 0 {
				t.Fatalf("Problems = %+v, want a non-nil empty slice", tt.input.Problems)
			}
		})
	}
}

func countingReport(refs ...string) *report.Report {
	r := &report.Report{
		Question: "What delays deployments?",
		Summary:  "Teams wait for a shared lock. See [hn:extra].",
		Problems: []report.Problem{},
		Existing: []report.Existing{{Text: "A workaround.", Refs: []string{"hn:extra"}}},
		Gaps:     "The documents are synthetic.",
	}
	if len(refs) == 0 {
		return r
	}

	problem := report.Problem{
		Title: "A shared lock", Description: "Deployments wait for the lock.",
		Workarounds: "See [hn:extra].",
	}
	for _, ref := range refs {
		problem.Evidence = append(problem.Evidence, report.Evidence{
			Ref: ref, Quote: "The shared lock blocks deployments.",
		})
	}
	r.Problems = append(r.Problems, problem)
	return r
}

func countingDocuments() map[string]tools.Document {
	seen := make(map[string]tools.Document)
	documents := []tools.Document{
		{Ref: "hn:1", Source: "hackernews", Author: "alex", Thread: "hn:100", Flags: []tools.Flag{tools.FlagLaunch}},
		{Ref: "hn:2", Source: "hackernews", Author: "alex", Thread: "hn:100",
			Flags: []tools.Flag{tools.FlagThreadAuthor, tools.FlagThreadAuthor}},
		{Ref: "hn:3", Source: "hackernews", Author: "blair", Thread: "hn:100"},
		{Ref: "hn:4", Source: "hackernews", Author: "alex", Thread: "hn:200"},
		{Ref: "hn:5", Source: "hackernews", Thread: "hn:100"},
		{Ref: "hn:6", Source: "hackernews", Author: " \t", Thread: "hn:100"},
		{Ref: "hn:7", Source: "hackernews", Author: "alex", Thread: "hn:100"},
		{Ref: "gh:1", Source: "github", Author: "alex", Thread: "gh:100"},
		{Ref: "hn:extra", Source: "hackernews", Author: "casey", Thread: "hn:300"},
	}

	for i := range documents {
		document := documents[i]
		document.Snippet = "The shared lock blocks deployments."
		document.Provenance = tools.ProvenanceFetched
		seen[document.Ref] = document
	}
	seen["manual:1"] = seen["hn:1"]
	return seen
}
