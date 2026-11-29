package report_test

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"testing"
	"time"

	"github.com/thomas-vilte/baqueano/internal/report"
	"github.com/thomas-vilte/baqueano/internal/tools"
)

func TestMain(m *testing.M) {
	flag.Bool("update", false, "update report golden files")
	flag.Parse()
	os.Exit(m.Run())
}

func TestMarkdownGolden(t *testing.T) {
	t.Parallel()

	const inputPath = "testdata/report.input.json"
	input, err := os.ReadFile(inputPath)
	if err != nil {
		t.Fatalf("read report input: %v", err)
	}

	var raw any
	if err := json.Unmarshal(input, &raw); err != nil {
		t.Fatalf("decode schema input: %v", err)
	}
	if err := compileSubmitSchema(t).Validate(raw); err != nil {
		t.Fatalf("golden input does not match submit_report: %v", err)
	}

	var r report.Report
	if err := json.Unmarshal(input, &r); err != nil {
		t.Fatalf("decode report input: %v", err)
	}
	prepareRendering(t, &r, goldenDocuments())

	got, err := report.Markdown(&r, "en")
	if err != nil {
		t.Fatalf("Markdown() = %v", err)
	}

	const goldenPath = "testdata/report.md.golden"
	if flag.Lookup("update").Value.String() == "true" {
		if err := os.WriteFile(goldenPath, []byte(got), 0o600); err != nil {
			t.Fatalf("update Markdown golden: %v", err)
		}
	}

	want, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("read Markdown golden: %v", err)
	}
	// Editors on Windows may save copied fixtures with CRLF line endings.
	want = bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n"))
	if got != string(want) {
		t.Fatalf("Markdown differs from %s\nwant:\n%s\ngot:\n%s", goldenPath, want, got)
	}
}

func goldenDocuments() map[string]tools.Document {
	seen := map[string]tools.Document{
		"hn:1": {
			Ref: "hn:1", Thread: "hn:10", Source: "hackernews",
			Provenance: tools.ProvenanceFetched,
			Title:      "Waiting for a lock", Author: "alex",
			URL:       "https://example.test/comments/1",
			CreatedAt: time.Date(2026, time.November, 1, 12, 0, 0, 0, time.UTC),
			Snippet:   "The shared lock blocks our deployments.",
			Flags:     []tools.Flag{tools.FlagThreadAuthor},
		},
		"manual:1": {
			Ref: "manual:1", Thread: "manual:1", Source: "manual",
			Provenance: tools.ProvenanceProvided,
			Title:      "Deployment notes", Author: "blair",
			CreatedAt: time.Date(2026, time.November, 2, 12, 0, 0, 0, time.UTC),
			Snippet:   "We wait for the same lock. We split state by service.",
		},
		"ext:forum:1": {
			Ref: "ext:forum:1", Thread: "ext:forum:10", Source: "forum",
			Provenance: tools.ProvenanceExternal,
			Title:      "Slow state reads",
			URL:        "https://example.test/forum/1",
			Snippet:    "Reading a large state takes ten minutes.",
		},
		"hn:2": {
			Ref: "hn:2", Thread: "hn:2", Source: "hackernews",
			Provenance: tools.ProvenanceFetched,
			Title:      "A backend with per-team locks", Author: "casey",
			URL:       "https://example.test/posts/2",
			CreatedAt: time.Date(2026, time.November, 3, 12, 0, 0, 0, time.UTC),
			Snippet:   "We built a backend with per-team locks.",
			Flags:     []tools.Flag{tools.FlagLaunch},
		},
	}
	seen["alias:1"] = seen["hn:1"]
	return seen
}
