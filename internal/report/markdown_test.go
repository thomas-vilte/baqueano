package report_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/thomas-vilte/baqueano/internal/apierr"
	"github.com/thomas-vilte/baqueano/internal/report"
	"github.com/thomas-vilte/baqueano/internal/tools"
)

//nolint:misspell // These expectations include Spanish labels.
func TestMarkdown(t *testing.T) {
	t.Parallel()

	tests := []struct {
		locale string
		want   []string
	}{
		{
			locale: "en",
			want: []string{
				"## Summary\n", "## Problems\n", "## What already exists\n",
				"## What I didn't find\n", "## Sources\n",
				"Cited references: 2", "**About:** Terraform",
				"1 document · 1 known author · 1 thread · 1 from the thread's author",
				"**How they deal with it today:** Not mentioned.",
				"2026-10-31 · hackernews · fetched · launch post · thread author",
				"Unknown author", "Unknown date",
			},
		},
		{
			locale: "es",
			want: []string{
				"## Resumen\n", "## Problemas\n", "## Qué existe hoy\n",
				"## Qué no encontré\n", "## Fuentes\n",
				"Referencias citadas: 2", "**Acerca de:** Terraform",
				"1 documento · 1 autor conocido · 1 hilo · 1 del autor del hilo",
				"**Cómo lo resuelven hoy:** No se menciona.",
				"2026-10-31 · hackernews · obtenido · publicación de lanzamiento · autor del hilo",
				"Autor desconocido", "Fecha desconocida",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.locale, func(t *testing.T) {
			t.Parallel()

			r, seen := verificationFixture()
			r.Problems[0].About = "Terraform"
			if tt.locale == "es" {
				r.Question = "Qué retrasa los despliegues"
				r.Summary = "Los equipos esperan el bloqueo compartido."
			}

			document := seen["hn:1"]
			document.Author = "alex"
			document.URL = "https://example.test/comments/1"
			document.CreatedAt = time.Date(
				2026, time.November, 1, 0, 30, 0, 0,
				time.FixedZone("UTC+3", 3*60*60),
			)
			document.Flags = []tools.Flag{tools.FlagLaunch, tools.FlagThreadAuthor}
			seen["hn:1"] = document
			prepareRendering(t, r, seen)

			got, err := report.Markdown(r, tt.locale)
			if err != nil {
				t.Fatalf("Markdown() = %v", err)
			}
			for _, want := range tt.want {
				if !strings.Contains(got, want) {
					t.Errorf("Markdown missing %q:\n%s", want, got)
				}
			}

			const evidence = "[hn\\:1](<https://example.test/comments/1>) — \"The shared lock blocks our deployments\\.\""
			if !strings.Contains(got, evidence) {
				t.Errorf("Markdown missing the original quote and citation:\n%s", got)
			}
			if !strings.HasSuffix(got, "\n") {
				t.Error("Markdown must end with a newline")
			}
			if tt.locale == "es" && !strings.Contains(got, "# Qué retrasa los despliegues\n") {
				t.Error("Markdown changed the question's language")
			}

			again, err := report.Markdown(r, tt.locale)
			if err != nil || again != got {
				t.Fatalf("repeated Markdown differs: err=%v", err)
			}
		})
	}
}

func TestMarkdownEscapesText(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		text string
		want string
	}{
		{
			name: "HTML and entity",
			text: "<b> &copy;",
			want: "\\<b\\> \\&copy\\;",
		},
		{
			name: "Markdown syntax",
			text: "*bold* _value_ [label] ![image](https://example.test)",
			want: "\\*bold\\* \\_value\\_ \\[label\\] \\!\\[image\\]\\(https\\:\\/\\/example\\.test\\)",
		},
		{
			name: "block syntax",
			text: "one\n# injected\n\n- item\tend",
			want: "one \\# injected \\- item end",
		},
		{
			name: "terminal controls",
			text: "before\x1b[31mred\x00end\x7f",
			want: "before\\x1b\\[31mred\\x00end\\x7f",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r, seen := verificationFixture()
			r.Question = tt.text
			r.Summary = tt.text
			r.Problems[0].Title = tt.text
			r.Problems[0].Evidence[0].Quote = tt.text

			document := seen["hn:1"]
			document.Snippet = tt.text
			seen["hn:1"] = document
			prepareRendering(t, r, seen)

			got, err := report.Markdown(r, "en")
			if err != nil {
				t.Fatalf("Markdown() = %v", err)
			}
			if count := strings.Count(got, tt.want); count != 4 {
				t.Fatalf("escaped text appears %d times, want 4:\n%s", count, got)
			}
			for _, unsafe := range []string{"<b>", "\x1b", "\x00", "\x7f", "\n# injected"} {
				if strings.Contains(got, unsafe) {
					t.Errorf("Markdown contains unescaped %q", unsafe)
				}
			}
		})
	}
}

func TestMarkdownLinks(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		url       string
		want      string
		clickable bool
	}{
		{
			name: "query", url: "https://example.test/path?q=a&next=b",
			want: "(<https://example.test/path?q=a&amp;next=b>)", clickable: true,
		},
		{
			name: "raw query angle brackets", url: "https://example.test/path?q=><script>&next=1",
			want: "(<https://example.test/path?q=%3E%3Cscript%3E&amp;next=1>)", clickable: true,
		},
		{
			name: "raw query Markdown", url: "https://example.test/path?q=\\)![x](javascript:alert(1))",
			want: "(<https://example.test/path?q=%5C%29!%5Bx%5D%28javascript:alert%281%29%29>)", clickable: true,
		},
		{
			name: "query entity", url: "https://example.test/path?literal=&copy;&x=1",
			want: "(<https://example.test/path?literal=&amp;copy;&amp;x=1>)", clickable: true,
		},
		{
			name: "Unicode query", url: "https://example.test?q=ñ",
			want: "(<https://example.test?q=%C3%B1>)", clickable: true,
		},
		{
			name: "unsupported scheme", url: "javascript:alert(1)",
			want: "javascript\\:alert\\(1\\)",
		},
		{name: "relative URL", url: "/posts/1", want: "\\/posts\\/1"},
		{name: "empty hostname", url: "https://:443/x", want: "https\\:\\/\\/\\:443\\/x"},
		{name: "invalid escape", url: "https://example.test?q=%zz", want: "q\\=\\%zz"},
		{name: "control character", url: "https://example.test?q=\x1b", want: "q\\=\\x1b"},
		{name: "missing URL", want: "[hn\\:1] —"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r, seen := verificationFixture()
			document := seen["hn:1"]
			document.URL = tt.url
			seen["hn:1"] = document
			prepareRendering(t, r, seen)

			got, err := report.Markdown(r, "en")
			if err != nil {
				t.Fatalf("Markdown() = %v", err)
			}
			if !strings.Contains(got, tt.want) {
				t.Fatalf("Markdown missing %q:\n%s", tt.want, got)
			}
			if linked := strings.Contains(got, "[hn\\:1](<"); linked != tt.clickable {
				t.Errorf("clickable = %t, want %t", linked, tt.clickable)
			}
			if strings.Contains(got, "<script>") || strings.ContainsRune(got, '\x1b') {
				t.Error("Markdown contains a raw injected tag or terminal control")
			}
		})
	}
}

func TestMarkdownEmptyReport(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		locale string
		empty  string
	}{
		{locale: "en", empty: "None found."},
		{locale: "es", empty: "No se encontraron resultados."},
	} {
		t.Run(tt.locale, func(t *testing.T) {
			t.Parallel()

			r := &report.Report{
				Question: "What fails?",
				Summary:  "No relevant documents were found.",
				Problems: []report.Problem{},
				Existing: []report.Existing{},
				Gaps:     "Only one source was searched.",
			}
			prepareRendering(t, r, nil)

			got, err := report.Markdown(r, tt.locale)
			if err != nil {
				t.Fatalf("Markdown() = %v", err)
			}
			if count := strings.Count(got, tt.empty); count != 3 {
				t.Fatalf("empty sections = %d, want 3:\n%s", count, got)
			}
		})
	}
}

func TestMarkdownRejectsUnsupportedLocale(t *testing.T) {
	t.Parallel()

	for _, locale := range []string{"", "fr", "EN", "es-AR"} {
		t.Run(locale, func(t *testing.T) {
			t.Parallel()

			r, seen := verificationFixture()
			prepareRendering(t, r, seen)

			got, err := report.Markdown(r, locale)
			if !errors.Is(err, apierr.ErrBadRequest) || got != "" {
				t.Fatalf(
					"Markdown(%q) = %q, %v; want empty output and ErrBadRequest",
					locale, got, err,
				)
			}
		})
	}
}
