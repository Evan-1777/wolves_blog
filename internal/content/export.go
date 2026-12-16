package content

import (
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

type byteSpan struct {
	start int
	end   int
}

var (
	inlineTargetRe = regexp.MustCompile(`(\]\()([^)\r\n]+)(\))`)
	refDefRe       = regexp.MustCompile(`(?m)^([ \t]*\[[^\]]+\]:[ \t]*)(<?)(/(?:media|posts|pages)/[^\s>\r\n]+)(>?)`)
)

// ExportMaps defines target relative path mappings per source folder ("posts", "memos", "pages").
type ExportMaps struct {
	MediaFiles map[int64]string  // mediaID -> filename under media/ (already escaped if needed)
	PostFiles  map[string]string // slug -> filename under posts/
	PageFiles  map[string]string // slug -> filename under pages/
}

// RewriteMarkdownForExport rewrites local /media/{id}, /posts/{slug}, and /pages/{slug} links
// outside code blocks/spans into offline relative paths while preserving code fences untouched.
func RewriteMarkdownForExport(srcMD, sourceFolder string, maps ExportMaps) string {
	src := []byte(srcMD)
	doc := mdEngine.Parser().Parse(text.NewReader(src))

	var excluded []byteSpan
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch node := n.(type) {
		case *ast.FencedCodeBlock:
			lines := node.Lines()
			if lines.Len() > 0 {
				first := lines.At(0).Start
				last := lines.At(lines.Len() - 1).Stop
				// Expand conservatively to enclosing fence lines.
				s := expandToLineStart(src, max(0, first-4))
				e := expandToLineEnd(src, min(len(src), last+4))
				excluded = append(excluded, byteSpan{s, e})
			}
			return ast.WalkSkipChildren, nil
		case *ast.CodeBlock:
			lines := node.Lines()
			if lines.Len() > 0 {
				excluded = append(excluded, byteSpan{lines.At(0).Start, lines.At(lines.Len() - 1).Stop})
			}
			return ast.WalkSkipChildren, nil
		case *ast.CodeSpan:
			if node.FirstChild() != nil {
				var minS, maxE int
				first := true
				for c := node.FirstChild(); c != nil; c = c.NextSibling() {
					if t, ok := c.(*ast.Text); ok {
						if first || t.Segment.Start < minS {
							minS = t.Segment.Start
						}
						if first || t.Segment.Stop > maxE {
							maxE = t.Segment.Stop
						}
						first = false
					}
				}
				if !first {
					excluded = append(excluded, byteSpan{max(0, minS-1), min(len(src), maxE+1)})
				}
			}
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})

	// Rewrite each non-code segment independently so code spans/fences remain byte-for-byte intact.
	var out strings.Builder
	cursor := 0
	for _, sp := range mergeSpans(excluded) {
		if sp.start > cursor {
			out.WriteString(rewriteSegment(string(src[cursor:sp.start]), sourceFolder, maps))
		}
		out.Write(src[sp.start:sp.end])
		cursor = sp.end
	}
	if cursor < len(src) {
		out.WriteString(rewriteSegment(string(src[cursor:]), sourceFolder, maps))
	}
	return out.String()
}

// ExportMediaFilename produces a collision-free, path-safe filename inside media/.
func ExportMediaFilename(id int64, originalName string) string {
	base := filepath.Base(strings.ReplaceAll(strings.TrimSpace(originalName), "\\", "/"))
	base = strings.Map(func(r rune) rune {
		if r < 0x20 || r == '/' || r == '\\' || r == 0x7f {
			return '_'
		}
		return r
	}, base)
	if base == "" || base == "." || base == ".." {
		base = "file.bin"
	}
	return strconv.FormatInt(id, 10) + "-" + base
}

func rewriteSegment(seg, sourceFolder string, maps ExportMaps) string {
	seg = refDefRe.ReplaceAllStringFunc(seg, func(match string) string {
		m := refDefRe.FindStringSubmatch(match)
		if len(m) != 5 {
			return match
		}
		rewritten, ok := resolveExportTarget(m[3], sourceFolder, maps)
		if !ok {
			return match
		}
		return m[1] + rewritten
	})

	return inlineTargetRe.ReplaceAllStringFunc(seg, func(match string) string {
		m := inlineTargetRe.FindStringSubmatch(match)
		if len(m) != 4 {
			return match
		}
		inner := strings.TrimSpace(m[2])
		dest := inner
		rest := ""
		if strings.HasPrefix(inner, "<") {
			if end := strings.Index(inner, ">"); end > 1 {
				dest = inner[1:end]
				rest = inner[end+1:]
			}
		} else if sp := strings.IndexAny(inner, " \t"); sp > 0 {
			dest = inner[:sp]
			rest = inner[sp:]
		}
		rewritten, ok := resolveExportTarget(dest, sourceFolder, maps)
		if !ok {
			return match
		}
		return m[1] + rewritten + rest + m[3]
	})
}

func resolveExportTarget(dest, sourceFolder string, maps ExportMaps) (string, bool) {
	cleanDest := strings.TrimSpace(dest)
	pathOnly, suffix, _ := strings.Cut(cleanDest, "#")
	pathOnly, query, hasQ := strings.Cut(pathOnly, "?")
	_ = query
	_ = hasQ

	if id, ok := extractMediaID(pathOnly); ok {
		fname, exists := maps.MediaFiles[id]
		if !exists {
			return "", false
		}
		rel := "../media/" + encodePathSegment(fname)
		if suffix != "" {
			rel += "#" + suffix
		}
		return rel, true
	}
	if strings.HasPrefix(pathOnly, "/posts/") {
		slug := strings.TrimPrefix(pathOnly, "/posts/")
		if fname, exists := maps.PostFiles[slug]; exists {
			prefix := "../posts/"
			if sourceFolder == "posts" {
				prefix = "./"
			}
			rel := prefix + encodePathSegment(fname)
			if suffix != "" {
				rel += "#" + suffix
			}
			return rel, true
		}
	}
	if strings.HasPrefix(pathOnly, "/pages/") {
		slug := strings.TrimPrefix(pathOnly, "/pages/")
		if fname, exists := maps.PageFiles[slug]; exists {
			prefix := "../pages/"
			if sourceFolder == "pages" {
				prefix = "./"
			}
			rel := prefix + encodePathSegment(fname)
			if suffix != "" {
				rel += "#" + suffix
			}
			return rel, true
		}
	}
	return "", false
}

func encodePathSegment(name string) string {
	return url.PathEscape(name)
}

func expandToLineStart(b []byte, pos int) int {
	for pos > 0 && b[pos-1] != '\n' {
		pos--
	}
	return pos
}

func expandToLineEnd(b []byte, pos int) int {
	for pos < len(b) && b[pos] != '\n' {
		pos++
	}
	if pos < len(b) {
		pos++
	}
	return pos
}

func mergeSpans(spans []byteSpan) []byteSpan {
	if len(spans) == 0 {
		return nil
	}
	// Already monotonic from AST walk, normalize defensively.
	out := []byteSpan{spans[0]}
	for _, s := range spans[1:] {
		last := &out[len(out)-1]
		if s.start <= last.end {
			if s.end > last.end {
				last.end = s.end
			}
		} else {
			out = append(out, s)
		}
	}
	return out
}
