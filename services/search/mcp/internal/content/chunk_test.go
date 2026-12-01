package content_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"search-mcp/internal/content"
)

func TestChunkPlainParagraphs(t *testing.T) {
	var input strings.Builder
	for i := 1; i <= 6; i++ {
		fmt.Fprintf(&input, "Paragraph %d talks about search quality and ranking signals at some length.\n\n", i)
	}
	const size = 200
	passages := content.Chunk(input.String(), size, 0)
	if len(passages) == 0 {
		t.Fatal("Chunk returned no passages")
	}
	for i, passage := range passages {
		if strings.TrimSpace(passage) == "" {
			t.Errorf("passage %d is empty", i)
		}
		if len(passage) > size {
			t.Errorf("passage %d length = %d, want <= %d", i, len(passage), size)
		}
		if passage != strings.TrimSpace(passage) {
			t.Errorf("passage %d has surrounding whitespace: %q", i, passage)
		}
	}
}

func TestChunkOverlap(t *testing.T) {
	var input strings.Builder
	for i := 1; i <= 6; i++ {
		words := make([]string, 0, 10)
		for j := 1; j <= 10; j++ {
			words = append(words, fmt.Sprintf("p%dw%d", i, j))
		}
		fmt.Fprintf(&input, "%s\n\n", strings.Join(words, " "))
	}

	const size = 150
	tests := []struct {
		name        string
		overlap     int
		wantOverlap bool
	}{
		{"overlap repeats trailing words", 40, true},
		{"no overlap does not repeat", 0, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			passages := content.Chunk(input.String(), size, test.overlap)
			if len(passages) < 3 {
				t.Fatalf("Chunk returned %d passages, want at least 3", len(passages))
			}
			for i := 1; i < len(passages); i++ {
				shared := sharedWords(passages[i-1], passages[i])
				switch {
				case test.wantOverlap && shared < 2:
					t.Errorf("passage %d shares %d words with previous, want >= 2:\nprev: %q\nnext: %q",
						i, shared, passages[i-1], passages[i])
				case !test.wantOverlap && shared != 0:
					t.Errorf("passage %d shares %d words with previous, want 0:\nprev: %q\nnext: %q",
						i, shared, passages[i-1], passages[i])
				}
			}
		})
	}
}

func TestChunkKeepsFenceIntact(t *testing.T) {
	markdown := "# Setup\n\nIntro paragraph.\n\n```go\ncode line one\ncode line two\n```\n"
	const size = 60
	passages := content.Chunk(markdown, size, 0)

	var fenced []string
	for _, passage := range passages {
		if strings.Contains(passage, "```") {
			fenced = append(fenced, passage)
		}
	}
	if len(fenced) != 1 {
		t.Fatalf("passages containing a fence = %d, want 1: %q", len(fenced), passages)
	}
	fence := fenced[0]
	if count := strings.Count(fence, "```"); count%2 != 0 {
		t.Errorf("fence markers unbalanced (%d) in %q", count, fence)
	}
	if !strings.Contains(fence, "```go") || !strings.HasSuffix(fence, "```") {
		t.Errorf("fence was split: %q", fence)
	}
	if !strings.Contains(fence, "code line one") || !strings.Contains(fence, "code line two") {
		t.Errorf("fence body was split: %q", fence)
	}
}

func TestChunkKeepsTableIntact(t *testing.T) {
	markdown := "Intro.\n\n| Name | Value |\n| --- | --- |\n| alpha | 1 |\n| beta | 2 |\n"
	const size = 200
	passages := content.Chunk(markdown, size, 0)

	var table []string
	for _, passage := range passages {
		if strings.Contains(passage, "| Name |") {
			table = append(table, passage)
		}
	}
	if len(table) != 1 {
		t.Fatalf("passages containing the table = %d, want 1: %q", len(table), passages)
	}
	for _, want := range []string{"| --- | --- |", "| alpha | 1 |", "| beta | 2 |"} {
		if !strings.Contains(table[0], want) {
			t.Errorf("table row %q missing from %q", want, table[0])
		}
	}
}

func TestChunkHeadingBreadcrumb(t *testing.T) {
	t.Run("mid-section chunk gets breadcrumb", func(t *testing.T) {
		markdown := "# Title\n\nFirst paragraph here.\n\nSecond paragraph here.\n\nThird paragraph here.\n"
		passages := content.Chunk(markdown, 50, 0)
		if len(passages) < 2 {
			t.Fatalf("Chunk returned %d passages, want at least 2: %q", len(passages), passages)
		}
		if !strings.HasPrefix(passages[1], "## Title") {
			t.Errorf("passage 1 = %q, want prefix %q", passages[1], "## Title")
		}
		if !strings.Contains(passages[1], "Second paragraph here.") {
			t.Errorf("passage 1 = %q, want it to start with the second paragraph", passages[1])
		}
	})

	t.Run("chunk starting with its own heading is not double-prefixed", func(t *testing.T) {
		passages := content.Chunk("# Only\n\nBody text.\n", 1000, 0)
		if len(passages) != 1 {
			t.Fatalf("Chunk returned %d passages, want 1: %q", len(passages), passages)
		}
		if passages[0] != "# Only\n\nBody text." {
			t.Errorf("passage = %q, want %q", passages[0], "# Only\n\nBody text.")
		}
	})
}

func TestChunkHardSplitsLongLine(t *testing.T) {
	line := strings.Repeat("日本語", 500)
	const size = 100
	passages := content.Chunk(line, size, 0)
	if len(passages) < 2 {
		t.Fatalf("Chunk returned %d passages, want at least 2", len(passages))
	}

	var joined strings.Builder
	for i, passage := range passages {
		if !utf8.ValidString(passage) {
			t.Errorf("passage %d is not valid UTF-8: %q", i, passage)
		}
		if len(passage) > size {
			t.Errorf("passage %d length = %d, want <= %d", i, len(passage), size)
		}
		joined.WriteString(passage)
	}
	if joined.String() != line {
		t.Errorf("content not preserved: got %d bytes, want %d", joined.Len(), len(line))
	}
}

func TestChunkEmptyInput(t *testing.T) {
	for _, markdown := range []string{"", "   ", "\n\n\t\n  "} {
		t.Run(fmt.Sprintf("%q", markdown), func(t *testing.T) {
			if passages := content.Chunk(markdown, 100, 0); passages != nil {
				t.Errorf("Chunk(%q) = %q, want nil", markdown, passages)
			}
		})
	}
}

func TestChunkStripsLeadingMetadata(t *testing.T) {
	markdown := "{\"title\":\"Page\",\"url\":\"https://a.test\"}\n\n# Heading\n\nBody text.\n"
	passages := content.Chunk(markdown, 1000, 0)
	if len(passages) != 1 {
		t.Fatalf("Chunk returned %d passages, want 1: %q", len(passages), passages)
	}
	if strings.Contains(passages[0], "{\"title\"") {
		t.Errorf("metadata line survived: %q", passages[0])
	}
	if !strings.Contains(passages[0], "# Heading") || !strings.Contains(passages[0], "Body text.") {
		t.Errorf("passage lost content: %q", passages[0])
	}
}

func TestTargetedChunks(t *testing.T) {
	t.Run("section window precedes ordinary chunks", func(t *testing.T) {
		markdown := strings.Repeat("Filler paragraph that pads the head of the page.\n\n", 20) +
			"## Article 6\n\nArticle 6 requires evidence of compliance.\n"
		passages := content.TargetedChunks(markdown, []string{"what does Article 6 require"}, 200, 0, 0)
		if len(passages) < 2 {
			t.Fatalf("TargetedChunks returned %d passages, want at least 2", len(passages))
		}
		if !strings.Contains(passages[0], "Article 6") {
			t.Errorf("first passage = %q, want a window containing %q", passages[0], "Article 6")
		}
	})

	t.Run("duplicate windows are removed", func(t *testing.T) {
		markdown := "Article 6: short summary.\n"
		passages := content.TargetedChunks(markdown, []string{"Article 6", "Article 6 summary"}, 1000, 0, 0)
		if len(passages) != 1 {
			t.Fatalf("TargetedChunks returned %d passages, want 1: %q", len(passages), passages)
		}
	})

	t.Run("maxChars truncates input", func(t *testing.T) {
		markdown := "Article 6 intro.\n\n" + strings.Repeat("filler text that continues. ", 50) + "\n\nTAILMARKER\n"
		passages := content.TargetedChunks(markdown, []string{"Article 6"}, 200, 0, 200)
		if len(passages) == 0 {
			t.Fatal("TargetedChunks returned no passages")
		}
		for _, passage := range passages {
			if strings.Contains(passage, "TAILMARKER") {
				t.Errorf("passage contains text beyond maxChars: %q", passage)
			}
		}
	})
}

// sharedWords counts the longest suffix of previous that equals a prefix of next.
func sharedWords(previous, next string) int {
	prev := strings.Fields(previous)
	nxt := strings.Fields(next)
	for size := min(len(prev), len(nxt)); size > 0; size-- {
		if slices.Equal(prev[len(prev)-size:], nxt[:size]) {
			return size
		}
	}
	return 0
}
