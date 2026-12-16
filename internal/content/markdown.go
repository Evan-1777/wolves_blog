package content

import (
	"bytes"
	"html/template"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

// TOCItem represents a generated heading anchor in a rendered Markdown document.
type TOCItem struct {
	ID    string `json:"id"`
	Text  string `json:"text"`
	Level int    `json:"level"`
}

// Result contains sanitized HTML, plain text, TOC items, and referenced media IDs.
type Result struct {
	HTML      template.HTML
	PlainText string
	TOC       []TOCItem
	MediaIDs  []int64
}

var mediaPathPattern = regexp.MustCompile(`^/media/([1-9][0-9]*)(?:[/?#].*)?$`)

var mdEngine = goldmark.New(
	goldmark.WithExtensions(
		extension.Table,
		extension.Strikethrough,
		extension.TaskList,
	),
	goldmark.WithParserOptions(
		parser.WithAttribute(),
	),
)

// Render parses Markdown with a single Goldmark AST to produce sanitized HTML, plain text, TOC, and media refs.
func Render(markdownSrc string) (Result, error) {
	src := []byte(markdownSrc)
	doc := mdEngine.Parser().Parse(text.NewReader(src))

	usedIDs := make(map[string]int)
	mediaSet := make(map[int64]struct{})
	var toc []TOCItem
	var nodesToRemove []ast.Node

	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch node := n.(type) {
		case *ast.HTMLBlock, *ast.RawHTML:
			nodesToRemove = append(nodesToRemove, node)
			return ast.WalkSkipChildren, nil
		case *ast.Heading:
			headingText := strings.TrimSpace(extractNodeText(node, src))
			id := uniqueAnchor(headingText, usedIDs)
			node.SetAttributeString("id", []byte(id))
			if node.Level == 2 || node.Level == 3 {
				toc = append(toc, TOCItem{
					ID:    id,
					Text:  headingText,
					Level: node.Level,
				})
			}
		case *ast.Link:
			dest := string(node.Destination)
			if !isSafeURL(dest, true) {
				node.Destination = []byte("#")
			} else if id, ok := extractMediaID(dest); ok {
				mediaSet[id] = struct{}{}
			}
		case *ast.AutoLink:
			dest := string(node.URL(src))
			if !isSafeURL(dest, true) {
				nodesToRemove = append(nodesToRemove, node)
			}
		case *ast.Image:
			dest := string(node.Destination)
			if !isSafeURL(dest, false) {
				node.Destination = []byte("")
			} else if id, ok := extractMediaID(dest); ok {
				mediaSet[id] = struct{}{}
			}
		}
		return ast.WalkContinue, nil
	})

	for _, n := range nodesToRemove {
		if p := n.Parent(); p != nil {
			p.RemoveChild(p, n)
		}
	}

	var buf bytes.Buffer
	if err := mdEngine.Renderer().Render(&buf, src, doc); err != nil {
		return Result{}, err
	}

	plain := normalizeWhitespace(extractNodeText(doc, src))
	mediaIDs := make([]int64, 0, len(mediaSet))
	for id := range mediaSet {
		mediaIDs = append(mediaIDs, id)
	}
	sort.Slice(mediaIDs, func(i, j int) bool { return mediaIDs[i] < mediaIDs[j] })

	return Result{
		HTML:      template.HTML(buf.String()),
		PlainText: plain,
		TOC:       toc,
		MediaIDs:  mediaIDs,
	}, nil
}

// Summarize returns customSummary if non-empty, otherwise truncates plainText safely on rune boundaries.
func Summarize(customSummary, plainText string, maxRunes int) string {
	s := strings.TrimSpace(customSummary)
	if s != "" {
		return s
	}
	if maxRunes <= 0 {
		maxRunes = 140
	}
	clean := normalizeWhitespace(plainText)
	runes := []rune(clean)
	if len(runes) <= maxRunes {
		return clean
	}
	return strings.TrimSpace(string(runes[:maxRunes])) + "..."
}

func extractNodeText(root ast.Node, src []byte) string {
	var b strings.Builder
	_ = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			if n.Type() == ast.TypeBlock {
				b.WriteByte(' ')
			}
			return ast.WalkContinue, nil
		}
		switch v := n.(type) {
		case *ast.Text:
			b.Write(v.Segment.Value(src))
			if v.SoftLineBreak() || v.HardLineBreak() {
				b.WriteByte(' ')
			}
		case *ast.String:
			b.Write(v.Value)
		case *ast.CodeSpan:
			// Children hold the code text; add space padding around spans.
			b.WriteByte(' ')
		case *ast.FencedCodeBlock:
			for i := 0; i < v.Lines().Len(); i++ {
				seg := v.Lines().At(i)
				b.Write(seg.Value(src))
				b.WriteByte(' ')
			}
			return ast.WalkSkipChildren, nil
		case *ast.CodeBlock:
			for i := 0; i < v.Lines().Len(); i++ {
				seg := v.Lines().At(i)
				b.Write(seg.Value(src))
				b.WriteByte(' ')
			}
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	return b.String()
}

func uniqueAnchor(text string, used map[string]int) string {
	base := slugifyHeading(text)
	count := used[base]
	used[base] = count + 1
	if count == 0 {
		return base
	}
	return base + "-" + strconv.Itoa(count+1)
}

func slugifyHeading(text string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(text)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			lastDash = false
		} else if !lastDash && b.Len() > 0 {
			b.WriteByte('-')
			lastDash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "section"
	}
	return out
}

func isSafeURL(raw string, allowMailto bool) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false
	}
	// Strip whitespace/control chars often used to smuggle javascript:
	for _, r := range trimmed {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	if strings.HasPrefix(trimmed, "#") || (strings.HasPrefix(trimmed, "/") && !strings.HasPrefix(trimmed, "//")) {
		return true
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return false
	}
	if u.Scheme == "" {
		return !strings.HasPrefix(trimmed, "//")
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		return u.Host != ""
	case "mailto":
		return allowMailto && u.Opaque != ""
	default:
		return false
	}
}

func extractMediaID(raw string) (int64, bool) {
	m := mediaPathPattern.FindStringSubmatch(strings.TrimSpace(raw))
	if len(m) != 2 {
		return 0, false
	}
	id, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

func normalizeWhitespace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
