package content

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// Source is one scraped page.
type Source struct {
	URL      string
	Title    string
	Markdown string
}

// UniqueSources drops duplicate pages after normalization, keeping first order.
func UniqueSources(sources []Source) []Source {
	seen := make(map[string]bool, len(sources))
	unique := make([]Source, 0, len(sources))
	for _, source := range sources {
		key := source.URL
		if normalized, err := NormalizeURL(source.URL); err == nil {
			key = normalized
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		source.URL = key
		unique = append(unique, source)
	}
	return unique
}

// Chunk splits Markdown into overlapping passages of roughly size bytes
// (heading breadcrumbs included; a repeated overlap tail can add up to overlap
// bytes). Fenced code blocks and tables stay whole unless they alone exceed
// size.
func Chunk(markdown string, size, overlap int) []string {
	if size <= 0 {
		return nil
	}
	if overlap < 0 || overlap >= size {
		overlap = 0
	}
	units := markdownUnits(stripLeadingMetadata(markdown))
	if len(units) == 0 {
		return nil
	}

	var passages []string
	var current strings.Builder
	currentLength := 0
	// pending repeats the tail of the previous passage so a sentence split by
	// the size limit is still readable in both passages.
	pending := ""

	emit := func() {
		body := strings.TrimSpace(current.String())
		current.Reset()
		currentLength = 0
		if body == "" {
			return
		}
		if pending != "" {
			body = pending + "\n\n" + body
		}
		passages = append(passages, body)
		pending = ""
		if overlap > 0 {
			pending = tailOverlap(body, overlap)
		}
	}

	for _, unit := range units {
		for _, piece := range splitOversized(unit.text, size) {
			if currentLength > 0 && currentLength+len(piece)+2 > size {
				emit()
			}
			if currentLength == 0 {
				if prefix := breadcrumbPrefix(unit.breadcrumb, piece); prefix != "" {
					current.WriteString(prefix)
					currentLength = len(prefix)
				}
			}
			current.WriteString(piece)
			current.WriteString("\n\n")
			currentLength += len(piece) + 2
		}
	}
	emit()
	return passages
}

func breadcrumbPrefix(breadcrumb, piece string) string {
	if breadcrumb == "" || strings.HasPrefix(strings.TrimSpace(piece), "#") {
		return ""
	}
	return "## " + breadcrumb + "\n\n"
}

// TargetedChunks adds the windows around sections named in the search queries
// before the ordinary head-of-page chunks, so a "Article 6" query can surface
// text far below the 50k character cap.
func TargetedChunks(markdown string, queries []string, size, overlap, maxChars int) []string {
	markdown = truncateUTF8(markdown, maxChars)
	passages := make([]string, 0, len(queries)+1)
	seen := make(map[string]bool)
	add := func(value string) {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			return
		}
		seen[value] = true
		passages = append(passages, value)
	}
	for _, section := range referencedSections(queries) {
		if index := strings.LastIndex(strings.ToLower(markdown), strings.ToLower(section)); index >= 0 {
			start := max(0, index-900)
			add(markdown[start:min(len(markdown), index+2_700)])
		}
	}
	for _, passage := range Chunk(markdown, size, overlap) {
		add(passage)
	}
	return passages
}

var sectionPattern = regexp.MustCompile(`(?i)\b(?:article|section|chapter)\s+\d+[a-z]?\b`)

func referencedSections(queries []string) []string {
	var sections []string
	seen := make(map[string]bool)
	for _, query := range queries {
		for _, match := range sectionPattern.FindAllString(query, -1) {
			key := strings.ToLower(match)
			if seen[key] {
				continue
			}
			seen[key] = true
			sections = append(sections, match)
		}
	}
	return sections
}

type markdownUnit struct {
	text       string
	breadcrumb string
}

// markdownUnits breaks Markdown into atomic blocks: paragraphs, headings, whole
// fenced code blocks and whole tables. Each block records the heading path that
// was active when it started.
func markdownUnits(markdown string) []markdownUnit {
	lines := strings.Split(markdown, "\n")
	var units []markdownUnit
	var buffer []string
	var headings []string
	inFence := false
	fence := ""

	breadcrumb := func() string { return strings.Join(headings, " > ") }
	flush := func() {
		if len(buffer) == 0 {
			return
		}
		text := strings.TrimRight(strings.Join(buffer, "\n"), " \t\n")
		buffer = buffer[:0]
		if strings.TrimSpace(text) == "" {
			return
		}
		units = append(units, markdownUnit{text: text, breadcrumb: breadcrumb()})
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if inFence {
			buffer = append(buffer, line)
			if strings.HasPrefix(trimmed, fence) {
				inFence = false
				flush()
			}
			continue
		}
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			flush()
			inFence = true
			fence = trimmed[:3]
			buffer = append(buffer, line)
			continue
		}
		if level, title := heading(line); level > 0 {
			flush()
			if level-1 < len(headings) {
				headings = headings[:level-1]
			}
			if title != "" {
				headings = append(headings, title)
			}
			buffer = append(buffer, line)
			flush()
			continue
		}
		if trimmed == "" {
			flush()
			continue
		}
		buffer = append(buffer, line)
	}
	flush()
	return units
}

func heading(line string) (int, string) {
	level := 0
	for level < len(line) && line[level] == '#' {
		level++
	}
	if level == 0 || level > 6 {
		return 0, ""
	}
	if len(line) == level {
		return level, ""
	}
	if line[level] != ' ' {
		return 0, ""
	}
	return level, strings.TrimSpace(line[level:])
}

// splitOversized keeps blocks intact when they fit, and otherwise splits on
// line boundaries, hard-splitting a single over-long line.
func splitOversized(text string, size int) []string {
	if len(text) <= size {
		return []string{text}
	}
	var pieces []string
	var current strings.Builder
	for _, line := range strings.Split(text, "\n") {
		if current.Len() > 0 && current.Len()+len(line)+1 > size {
			pieces = append(pieces, strings.TrimRight(current.String(), "\n"))
			current.Reset()
		}
		for len(line) > size {
			cut := size
			for cut > 0 && !utf8.RuneStart(line[cut]) {
				cut--
			}
			if cut == 0 {
				cut = size
			}
			if current.Len() > 0 {
				pieces = append(pieces, strings.TrimRight(current.String(), "\n"))
				current.Reset()
			}
			pieces = append(pieces, line[:cut])
			line = line[cut:]
		}
		current.WriteString(line)
		current.WriteString("\n")
	}
	if strings.TrimSpace(current.String()) != "" {
		pieces = append(pieces, strings.TrimRight(current.String(), "\n"))
	}
	return pieces
}

// tailOverlap returns the trailing overlap bytes of a passage, without starting
// mid-word or mid-line.
func tailOverlap(passage string, overlap int) string {
	if overlap <= 0 || len(passage) <= overlap {
		return ""
	}
	tail := passage[len(passage)-overlap:]
	if index := strings.IndexByte(tail, '\n'); index >= 0 {
		tail = tail[index+1:]
	}
	cut := strings.IndexAny(tail, " \t")
	if cut < 0 {
		return ""
	}
	return strings.TrimSpace(tail[cut+1:])
}

func stripLeadingMetadata(markdown string) string {
	markdown = strings.TrimPrefix(markdown, "\ufeff")
	line := markdown
	if index := strings.IndexByte(markdown, '\n'); index >= 0 {
		line = markdown[:index]
	}
	trimmed := strings.TrimSpace(line)
	if strings.HasPrefix(trimmed, "{") && strings.HasSuffix(trimmed, "}") {
		rest := markdown[len(line):]
		return strings.TrimLeft(rest, "\n")
	}
	return markdown
}

func truncateUTF8(value string, maxBytes int) string {
	if maxBytes <= 0 || len(value) <= maxBytes {
		return value
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(value[cut]) {
		cut--
	}
	return value[:cut]
}
