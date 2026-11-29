package report_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/thomas-vilte/baqueano/internal/apierr"
	"github.com/thomas-vilte/baqueano/internal/report"
	"github.com/thomas-vilte/baqueano/internal/tools"
)

func TestJSON(t *testing.T) {
	t.Parallel()

	r, seen := verificationFixture()
	r.Summary = "A shared lock: <tag> & \"quoted\" text.\nA second line."
	seen["manual:1"] = seen["hn:1"]
	r.Problems[0].Evidence = append(r.Problems[0].Evidence, report.Evidence{
		Ref: "manual:1", Quote: r.Problems[0].Evidence[0].Quote,
	})
	prepareRendering(t, r, seen)

	encoded, err := report.JSON(r)
	if err != nil {
		t.Fatalf("JSON() = %v", err)
	}
	if !bytes.HasPrefix(encoded, []byte("{\n  \"question\":")) ||
		!bytes.HasSuffix(encoded, []byte("\n")) {
		t.Fatalf("JSON is not indented with a final newline: %q", encoded)
	}

	var decoded report.Report
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("decode JSON: %v", err)
	}
	if decoded.Question != r.Question ||
		decoded.Summary != r.Summary ||
		decoded.Gaps != r.Gaps {
		t.Fatal("JSON changed report text")
	}
	if len(decoded.Problems) != 1 ||
		!slices.Equal(decoded.Problems[0].Evidence, r.Problems[0].Evidence) ||
		decoded.Problems[0].Mentions == nil ||
		*decoded.Problems[0].Mentions != *r.Problems[0].Mentions {
		t.Fatalf("JSON changed evidence or computed counts: %+v", decoded.Problems)
	}
	assertResolvedSources(t, decoded.Sources, seen, []string{"hn:1", "hn:2", "manual:1"})

	again, err := report.JSON(r)
	if err != nil || !bytes.Equal(encoded, again) {
		t.Fatalf("repeated JSON output differs: err=%v", err)
	}
}

func TestRenderRejectsInvalidReports(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		change func(*report.Report)
	}{
		{name: "nil problems", change: func(r *report.Report) { r.Problems = nil }},
		{name: "nil existing", change: func(r *report.Report) { r.Existing = nil }},
		{name: "empty gaps", change: func(r *report.Report) { r.Gaps = "" }},
		{name: "missing evidence", change: func(r *report.Report) { r.Problems[0].Evidence = nil }},
		{name: "missing counts", change: func(r *report.Report) { r.Problems[0].Mentions = nil }},
		{name: "missing sources", change: func(r *report.Report) { r.Sources = nil }},
		{name: "unknown inline ref", change: func(r *report.Report) { r.Gaps = "See [hn:missing]." }},
		{name: "unknown evidence ref", change: func(r *report.Report) { r.Problems[0].Evidence[0].Ref = "hn:missing" }},
		{name: "missing existing refs", change: func(r *report.Report) { r.Existing[0].Refs = nil }},
		{name: "invented quote", change: func(r *report.Report) { r.Problems[0].Evidence[0].Quote = "An invented statement." }},
		{name: "duplicate source", change: func(r *report.Report) { r.Sources = append(r.Sources, r.Sources[0]) }},
		{name: "blank source ref", change: func(r *report.Report) { r.Sources[0].Ref = " \t" }},
		{name: "invalid metadata UTF-8", change: func(r *report.Report) { r.Sources[0].Title = "\xff" }},
		{name: "invalid flag UTF-8", change: func(r *report.Report) { r.Sources[0].Flags = []tools.Flag{"\xff"} }},
		{name: "zero documents", change: func(r *report.Report) { r.Problems[0].Mentions.Documents = 0 }},
		{name: "too many documents", change: func(r *report.Report) { r.Problems[0].Mentions.Documents = 2 }},
		{name: "negative authors", change: func(r *report.Report) { r.Problems[0].Mentions.Authors = -1 }},
		{name: "too many authors", change: func(r *report.Report) { r.Problems[0].Mentions.Authors = 2 }},
		{name: "zero threads", change: func(r *report.Report) { r.Problems[0].Mentions.Threads = 0 }},
		{name: "too many threads", change: func(r *report.Report) { r.Problems[0].Mentions.Threads = 2 }},
		{name: "negative thread author count", change: func(r *report.Report) { r.Problems[0].Mentions.FromThreadAuthor = -1 }},
		{name: "too many thread author documents", change: func(r *report.Report) { r.Problems[0].Mentions.FromThreadAuthor = 2 }},
	}

	renderers := []struct {
		name string
		run  func(*report.Report) (string, error)
	}{
		{
			name: "Markdown",
			run: func(r *report.Report) (string, error) {
				return report.Markdown(r, "en")
			},
		},
		{
			name: "JSON",
			run: func(r *report.Report) (string, error) {
				data, err := report.JSON(r)
				return string(data), err
			},
		},
	}

	for _, renderer := range renderers {
		t.Run(renderer.name+"/nil", func(t *testing.T) {
			t.Parallel()

			output, err := renderer.run(nil)
			if !errors.Is(err, apierr.ErrBadRequest) || output != "" {
				t.Fatalf("render(nil) = %q, %v; want empty output and ErrBadRequest", output, err)
			}
		})

		for _, tt := range tests {
			t.Run(renderer.name+"/"+tt.name, func(t *testing.T) {
				t.Parallel()

				r, seen := verificationFixture()
				prepareRendering(t, r, seen)
				tt.change(r)

				output, err := renderer.run(r)
				if !errors.Is(err, apierr.ErrBadRequest) || output != "" {
					t.Fatalf("render() = %q, %v; want empty output and ErrBadRequest", output, err)
				}
			})
		}
	}
}

func TestJSONPreservesEncodingError(t *testing.T) {
	t.Parallel()

	r, seen := verificationFixture()
	prepareRendering(t, r, seen)
	r.Sources[0].CreatedAt = time.Date(10000, time.January, 1, 0, 0, 0, 0, time.UTC)

	output, err := report.JSON(r)
	var marshalerError *json.MarshalerError
	if !errors.Is(err, apierr.ErrBadRequest) || !errors.As(err, &marshalerError) {
		t.Fatalf("JSON() = %v, want ErrBadRequest wrapping a MarshalerError", err)
	}
	if len(output) != 0 {
		t.Fatalf("JSON returned partial output: %q", output)
	}
}

func TestRenderPreservesPreparedCountsAndInputs(t *testing.T) {
	t.Parallel()

	r, seen := verificationFixture()
	seen["manual:1"] = seen["hn:1"]
	r.Problems[0].Evidence = append(r.Problems[0].Evidence, report.Evidence{
		Ref: "manual:1", Quote: r.Problems[0].Evidence[0].Quote,
	})
	prepareRendering(t, r, seen)

	beforeCount := r.Problems[0].Mentions
	beforeProblem := &r.Problems[0]
	beforeSource := &r.Sources[0]

	encoded, err := report.JSON(r)
	if err != nil {
		t.Fatal(err)
	}
	markdown, err := report.Markdown(r, "en")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(markdown, "1 document") {
		t.Fatalf("Markdown did not keep canonical document count: %s", markdown)
	}

	after, err := report.JSON(r)
	if err != nil || !bytes.Equal(encoded, after) {
		t.Fatalf("rendering changed report JSON: err=%v", err)
	}
	if &r.Problems[0] != beforeProblem || r.Problems[0].Mentions != beforeCount ||
		beforeCount.Documents != 1 || &r.Sources[0] != beforeSource {
		t.Fatal("rendering changed prepared report storage or counts")
	}
}

func prepareRendering(t *testing.T, r *report.Report, seen map[string]tools.Document) {
	t.Helper()

	if err := report.Verify(r, seen); err != nil {
		t.Fatalf("Verify() = %v", err)
	}
	if err := report.Count(r, seen); err != nil {
		t.Fatalf("Count() = %v", err)
	}
	if err := report.ResolveSources(r, seen); err != nil {
		t.Fatalf("ResolveSources() = %v", err)
	}
}
