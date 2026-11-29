package report

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/thomas-vilte/baqueano/internal/apierr"
	"github.com/thomas-vilte/baqueano/internal/tools"
)

// Markdown renders a report prepared with Verify, Count and ResolveSources.
// Locale selects English ("en") or Spanish ("es") labels; text and quotes are not translated.
// It checks consistency against Sources, not whether those sources were received.
func Markdown(r *Report, locale string) (string, error) {
	labels, ok := markdownLabelsFor(locale)
	if !ok {
		return "", fmt.Errorf(
			"report: unsupported Markdown locale: %w",
			apierr.ErrBadRequest,
		)
	}
	sources, err := renderSources(r)
	if err != nil {
		return "", err
	}

	var out strings.Builder
	out.WriteString("# " + markdownText(r.Question) + "\n\n")
	out.WriteString(labels.references + ": " + strconv.Itoa(len(r.Sources)) + "\n\n")
	writeMarkdownSection(&out, labels.summary, r.Summary)

	out.WriteString("## " + labels.problems + "\n\n")
	if len(r.Problems) == 0 {
		out.WriteString(labels.none + "\n\n")
	}
	for i, problem := range r.Problems {
		out.WriteString(
			"### " + strconv.Itoa(i+1) + ". " + markdownText(problem.Title) + "\n\n",
		)
		if problem.About != "" {
			out.WriteString("**" + labels.about + ":** " + markdownText(problem.About) + "\n\n")
		}

		mentions := problem.Mentions
		out.WriteString(markdownCount(mentions.Documents, labels.document, labels.documents))
		out.WriteString(" · " + markdownCount(mentions.Authors, labels.author, labels.authors))
		out.WriteString(" · " + markdownCount(mentions.Threads, labels.thread, labels.threads))
		if mentions.FromThreadAuthor > 0 {
			out.WriteString(" · " + strconv.Itoa(mentions.FromThreadAuthor) + " " + labels.fromAuthor)
		}
		out.WriteString("\n\n" + markdownText(problem.Description) + "\n\n")

		workarounds := labels.notMentioned
		if problem.Workarounds != "" {
			workarounds = markdownText(problem.Workarounds)
		}
		out.WriteString("**" + labels.workarounds + ":** " + workarounds + "\n\n")
		out.WriteString("**" + labels.evidence + ":**\n\n")

		for _, evidence := range problem.Evidence {
			document := sources[evidence.Ref]
			out.WriteString("- " + markdownCitation(evidence.Ref, document.URL) +
				" — \"" + markdownText(evidence.Quote) + "\" — " +
				markdownSourceDetails(&document, &labels) + "\n")
		}
		out.WriteString("\n")
	}

	out.WriteString("## " + labels.existing + "\n\n")
	if len(r.Existing) == 0 {
		out.WriteString(labels.none + "\n")
	}
	for _, existing := range r.Existing {
		out.WriteString("- " + markdownText(existing.Text))
		for _, ref := range existing.Refs {
			out.WriteString(" " + markdownCitation(ref, sources[ref].URL))
		}
		out.WriteString("\n")
	}
	out.WriteString("\n")

	writeMarkdownSection(&out, labels.gaps, r.Gaps)
	out.WriteString("## " + labels.sources + "\n\n")
	if len(r.Sources) == 0 {
		out.WriteString(labels.none + "\n")
	}
	for i := range r.Sources {
		document := r.Sources[i]
		author := labels.unknownAuthor
		if strings.TrimSpace(document.Author) != "" {
			author = markdownText(document.Author)
		}

		out.WriteString("- " + markdownCitation(document.Ref, document.URL) + " — " + author)
		if document.Title != "" {
			out.WriteString(" — " + markdownText(document.Title))
		}
		out.WriteString(" — " + markdownSourceDetails(&document, &labels))
		if document.URL != "" && markdownDestination(document.URL) == "" {
			out.WriteString(" — " + markdownText(document.URL))
		}
		out.WriteString("\n")
	}

	return out.String(), nil
}

type markdownLabels struct {
	summary, problems, existing, gaps, sources, references string
	about, workarounds, evidence, none, notMentioned       string
	document, documents, author, authors, thread, threads  string
	fromAuthor, unknownAuthor, unknownDate, unknownSource  string
	fetched, provided, external, launch, threadAuthor      string
}

//nolint:misspell // This table includes Spanish labels.
func markdownLabelsFor(locale string) (markdownLabels, bool) {
	switch locale {
	case "en":
		return markdownLabels{
			summary: "Summary", problems: "Problems", existing: "What already exists",
			gaps: "What I didn't find", sources: "Sources", references: "Cited references",
			about: "About", workarounds: "How they deal with it today", evidence: "Evidence",
			none: "None found.", notMentioned: "Not mentioned.",
			document: "document", documents: "documents", author: "known author", authors: "known authors",
			thread: "thread", threads: "threads", fromAuthor: "from the thread's author",
			unknownAuthor: "Unknown author", unknownDate: "Unknown date", unknownSource: "Unknown source",
			fetched: "fetched", provided: "provided", external: "external",
			launch: "launch post", threadAuthor: "thread author",
		}, true
	case "es":
		return markdownLabels{
			summary: "Resumen", problems: "Problemas", existing: "Qué existe hoy",
			gaps: "Qué no encontré", sources: "Fuentes", references: "Referencias citadas",
			about: "Acerca de", workarounds: "Cómo lo resuelven hoy", evidence: "Evidencia",
			none: "No se encontraron resultados.", notMentioned: "No se menciona.",
			document: "documento", documents: "documentos", author: "autor conocido", authors: "autores conocidos",
			thread: "hilo", threads: "hilos", fromAuthor: "del autor del hilo",
			unknownAuthor: "Autor desconocido", unknownDate: "Fecha desconocida", unknownSource: "Fuente desconocida",
			fetched: "obtenido", provided: "aportado", external: "externo",
			launch: "publicación de lanzamiento", threadAuthor: "autor del hilo",
		}, true
	default:
		return markdownLabels{}, false
	}
}

func writeMarkdownSection(out *strings.Builder, title, text string) {
	out.WriteString("## " + title + "\n\n" + markdownText(text) + "\n\n")
}

func markdownCount(count int, singular, plural string) string {
	word := plural
	if count == 1 {
		word = singular
	}
	return strconv.Itoa(count) + " " + word
}

func markdownSourceDetails(document *tools.Document, labels *markdownLabels) string {
	date := labels.unknownDate
	if !document.CreatedAt.IsZero() {
		date = document.CreatedAt.UTC().Format(time.DateOnly)
	}
	source := labels.unknownSource
	if document.Source != "" {
		source = markdownText(document.Source)
	}

	parts := []string{date, source}
	switch document.Provenance {
	case tools.ProvenanceFetched:
		parts = append(parts, labels.fetched)
	case tools.ProvenanceProvided:
		parts = append(parts, labels.provided)
	case tools.ProvenanceExternal:
		parts = append(parts, labels.external)
	default:
		if document.Provenance != "" {
			parts = append(parts, markdownText(string(document.Provenance)))
		}
	}

	flags := make(map[tools.Flag]struct{}, len(document.Flags))
	for _, flag := range document.Flags {
		if _, exists := flags[flag]; exists {
			continue
		}
		flags[flag] = struct{}{}

		switch flag {
		case tools.FlagLaunch:
			parts = append(parts, labels.launch)
		case tools.FlagThreadAuthor:
			parts = append(parts, labels.threadAuthor)
		default:
			parts = append(parts, markdownText(string(flag)))
		}
	}

	return strings.Join(parts, " · ")
}

func markdownCitation(ref, rawURL string) string {
	label := "[" + markdownText(ref) + "]"
	if destination := markdownDestination(rawURL); destination != "" {
		return label + "(<" + destination + ">)"
	}
	return label
}

func markdownDestination(raw string) string {
	address, err := url.Parse(raw)
	if err != nil || address.Hostname() == "" ||
		(!strings.EqualFold(address.Scheme, "http") && !strings.EqualFold(address.Scheme, "https")) {
		return ""
	}
	if _, err := url.QueryUnescape(address.RawQuery); err != nil {
		return ""
	}

	var out strings.Builder
	for _, b := range []byte(address.String()) {
		switch {
		case b == '&':
			// Markdown resolves entities in destinations; preserve the literal ampersand.
			out.WriteString("&amp;")
		case b <= ' ' || b >= 0x7f || strings.ContainsRune("\\<>()[]\"'`", rune(b)):
			const hex = "0123456789ABCDEF"
			out.WriteByte('%')
			out.WriteByte(hex[b>>4])
			out.WriteByte(hex[b&15])
		default:
			out.WriteByte(b)
		}
	}

	return out.String()
}

func markdownText(text string) string {
	var out strings.Builder
	for _, r := range strings.Join(strings.Fields(text), " ") {
		if unicode.IsControl(r) {
			quoted := strconv.QuoteRuneToASCII(r)
			out.WriteString(quoted[1 : len(quoted)-1])
			continue
		}
		if r >= '!' && r <= '/' || r >= ':' && r <= '@' ||
			r >= '[' && r <= '`' || r >= '{' && r <= '~' {
			out.WriteByte('\\')
		}
		out.WriteRune(r)
	}

	return out.String()
}
