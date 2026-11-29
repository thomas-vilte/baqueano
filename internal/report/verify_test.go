package report_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/thomas-vilte/baqueano/internal/apierr"
	"github.com/thomas-vilte/baqueano/internal/report"
	"github.com/thomas-vilte/baqueano/internal/tools"
)

func TestVerify(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		change  func(*report.Report, map[string]tools.Document)
		wantErr bool
	}{
		{name: "valid report"},
		{
			name: "no findings",
			change: func(r *report.Report, _ map[string]tools.Document) {
				r.Problems = []report.Problem{}
				r.Existing = []report.Existing{}
			},
		},
		{
			name: "alias",
			change: func(r *report.Report, seen map[string]tools.Document) {
				seen["manual:1"] = seen["hn:1"]
				r.Problems[0].Evidence[0].Ref = "manual:1"
			},
		},
		{
			name: "unknown evidence ref", wantErr: true,
			change: func(r *report.Report, _ map[string]tools.Document) {
				r.Problems[0].Evidence[0].Ref = "hn:999"
			},
		},
		{
			name: "empty evidence ref", wantErr: true,
			change: func(r *report.Report, _ map[string]tools.Document) {
				r.Problems[0].Evidence[0].Ref = ""
			},
		},
		{
			name: "refs are not trimmed", wantErr: true,
			change: func(r *report.Report, _ map[string]tools.Document) {
				r.Problems[0].Evidence[0].Ref = " hn:1 "
			},
		},
		{
			name: "missing evidence", wantErr: true,
			change: func(r *report.Report, _ map[string]tools.Document) {
				r.Problems[0].Evidence = nil
			},
		},
		{
			name: "existing without refs", wantErr: true,
			change: func(r *report.Report, _ map[string]tools.Document) {
				r.Existing[0].Refs = nil
			},
		},
		{
			name: "unknown existing ref", wantErr: true,
			change: func(r *report.Report, _ map[string]tools.Document) {
				r.Existing[0].Refs = []string{"hn:999"}
			},
		},
		{
			name: "quote absent from snippet", wantErr: true,
			change: func(r *report.Report, _ map[string]tools.Document) {
				r.Problems[0].Evidence[0].Quote = "State encryption is available."
			},
		},
		{
			name: "quote belongs to another document", wantErr: true,
			change: func(r *report.Report, _ map[string]tools.Document) {
				r.Problems[0].Evidence[0].Ref = "hn:2"
			},
		},
		{
			name: "quote only in title", wantErr: true,
			change: func(r *report.Report, seen map[string]tools.Document) {
				doc := seen["hn:1"]
				doc.Title = r.Problems[0].Evidence[0].Quote
				doc.Snippet = "A different excerpt."
				seen["hn:1"] = doc
			},
		},
		{
			name: "sources cannot supply evidence", wantErr: true,
			change: func(r *report.Report, seen map[string]tools.Document) {
				r.Sources = []tools.Document{seen["hn:1"]}
				delete(seen, "hn:1")
			},
		},
		{
			name: "nil problems", wantErr: true,
			change: func(r *report.Report, _ map[string]tools.Document) { r.Problems = nil },
		},
		{
			name: "nil existing", wantErr: true,
			change: func(r *report.Report, _ map[string]tools.Document) { r.Existing = nil },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r, seen := verificationFixture()
			if tt.change != nil {
				tt.change(r, seen)
			}
			assertVerification(t, r, seen, tt.wantErr)
		})
	}

	t.Run("nil report", func(t *testing.T) {
		t.Parallel()
		assertVerification(t, nil, nil, true)
	})
}

func TestVerifyTextFields(t *testing.T) {
	t.Parallel()

	fields := []struct {
		name     string
		optional bool
		set      func(*report.Report, string)
	}{
		{name: "question", set: func(r *report.Report, s string) { r.Question = s }},
		{name: "summary", set: func(r *report.Report, s string) { r.Summary = s }},
		{name: "gaps", set: func(r *report.Report, s string) { r.Gaps = s }},
		{name: "title", set: func(r *report.Report, s string) { r.Problems[0].Title = s }},
		{name: "description", set: func(r *report.Report, s string) { r.Problems[0].Description = s }},
		{name: "about", optional: true, set: func(r *report.Report, s string) { r.Problems[0].About = s }},
		{name: "workarounds", optional: true, set: func(r *report.Report, s string) { r.Problems[0].Workarounds = s }},
		{name: "quote", set: func(r *report.Report, s string) { r.Problems[0].Evidence[0].Quote = s }},
		{name: "existing text", set: func(r *report.Report, s string) { r.Existing[0].Text = s }},
	}

	for _, field := range fields {
		for _, value := range []struct {
			name    string
			text    string
			wantErr bool
		}{
			{name: "known ref", text: "See [hn:2]."},
			{name: "unknown ref", text: "See [hn:999].", wantErr: true},
			{name: "empty", wantErr: !field.optional},
			{name: "whitespace", text: " \t\u00a0", wantErr: true},
			{name: "invalid UTF-8", text: "\xff", wantErr: true},
		} {
			t.Run(field.name+"/"+value.name, func(t *testing.T) {
				t.Parallel()

				r, seen := verificationFixture()
				field.set(r, value.text)
				if field.name == "quote" {
					doc := seen["hn:1"]
					doc.Snippet = value.text
					seen["hn:1"] = doc
				}
				assertVerification(t, r, seen, value.wantErr)
			})
		}
	}
}

func TestVerifyInlineReferences(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		text    string
		ref     string
		wantErr bool
	}{
		{name: "external", text: "[ext:forum:post/1#reply]", ref: "ext:forum:post/1#reply"},
		{name: "web", text: "[brave:example.test/thread?id=1#author]", ref: "brave:example.test/thread?id=1#author"},
		{name: "namespace characters", text: "[Source_2-x:1]", ref: "Source_2-x:1"},
		{name: "unknown namespace", text: "[invented:1]", wantErr: true},
		{name: "nested unknown ref", text: "[see [hn:999]]", wantErr: true},
		{name: "second ref unknown", text: "[hn:1][hn:999]", wantErr: true},
		{name: "HTTP URL", text: "[HTTPS://example.test/page]"},
		{name: "IPv6 URL", text: "https://[fe80::1]/status"},
		{name: "bracketed IPv6 URL", text: "[https://[fe80::1]/status]"},
		{name: "IPv6 literal", text: "Host [dead:beef::1] failed."},
		{name: "URL inside ref", text: "[brave:https://example.test/thread#author]", ref: "brave:https://example.test/thread#author"},
		{name: "bracketed prose", text: "[note: more searches are needed]"},
		{name: "ordinary brackets", text: "array[index]"},
		{name: "incomplete token", text: "[hn:999"},
		{name: "spaced token", text: "[hn: 999]"},
		{name: "empty identifier", text: "[hn:]"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r, seen := verificationFixture()
			r.Gaps = tt.text
			if tt.ref != "" {
				seen[tt.ref] = tools.Document{Ref: tt.ref}
			}
			assertVerification(t, r, seen, tt.wantErr)
		})
	}
}

func TestVerifyLeavesInputsUnchanged(t *testing.T) {
	t.Parallel()

	for _, invalid := range []bool{false, true} {
		name := "valid report"
		if invalid {
			name = "invalid report"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			r, seen := verificationFixture()
			before, beforeSeen := verificationFixture()
			for _, input := range []*report.Report{r, before} {
				input.Problems[0].Mentions = &report.Mentions{Documents: 7}
				input.Sources = []tools.Document{{
					Ref: "provided:metadata", Flags: []tools.Flag{tools.FlagLaunch},
				}}
				if invalid {
					input.Problems[0].Evidence[0].Ref = "hn:999"
				}
			}
			for _, index := range []map[string]tools.Document{seen, beforeSeen} {
				doc := index["hn:1"]
				doc.Flags = []tools.Flag{tools.FlagThreadAuthor}
				index["hn:1"] = doc
			}

			assertVerification(t, r, seen, invalid)
			if !reflect.DeepEqual(r, before) || !reflect.DeepEqual(seen, beforeSeen) {
				t.Fatal("Verify modified the report or document index")
			}
		})
	}
}

func verificationFixture() (r *report.Report, seen map[string]tools.Document) {
	r = &report.Report{
		Question: "What problems do teams have with shared state?",
		Summary:  "A shared lock delays deployments.",
		Problems: []report.Problem{{
			Title:       "Teams wait for a shared lock",
			Description: "Several teams cannot apply changes at the same time.",
			Evidence:    []report.Evidence{{Ref: "hn:1", Quote: "The shared lock blocks our deployments."}},
		}},
		Existing: []report.Existing{{Text: "One team splits its state.", Refs: []string{"hn:2"}}},
		Gaps:     "Only two synthetic documents were considered.",
	}
	seen = map[string]tools.Document{
		"hn:1": {
			Ref: "hn:1", Thread: "hn:1", Source: "hackernews",
			Provenance: tools.ProvenanceFetched,
			Snippet:    "The shared lock blocks our deployments.",
		},
		"hn:2": {
			Ref: "hn:2", Thread: "hn:2", Source: "hackernews",
			Provenance: tools.ProvenanceFetched,
			Snippet:    "We split the state by team.",
		},
	}
	return r, seen
}

func assertVerification(t *testing.T, r *report.Report, seen map[string]tools.Document, wantErr bool) {
	t.Helper()

	err := report.Verify(r, seen)
	if wantErr {
		if !errors.Is(err, apierr.ErrBadRequest) {
			t.Fatalf("Verify() = %v, want ErrBadRequest", err)
		}
	} else if err != nil {
		t.Fatalf("Verify() = %v, want nil", err)
	}
}
