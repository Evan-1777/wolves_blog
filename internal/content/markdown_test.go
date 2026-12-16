package content

import (
	"strings"
	"testing"
)

func TestMarkdownRenderSecurityTOCAndMediaRefs(t *testing.T) {
	md := `## 概述！

这是一段包含 [正常链接](https://example.com) 和 [危险脚本](javascript:alert(1)) 以及 ![封面](/media/12) 的正文。

<script>alert('xss')</script>

## 概述！

### 深入细节

` + "```markdown\n## 围栏内的假标题\n<script>no</script>\n```" + `

| 列1 | 列2 |
| --- | --- |
| A | [附件](/media/15) |
`

	res, err := Render(md)
	if err != nil {
		t.Fatalf("render failed: %v", err)
	}
	htmlStr := string(res.HTML)

	if strings.Contains(htmlStr, "<script>") || strings.Contains(htmlStr, "javascript:") {
		t.Fatalf("unsafe HTML or scheme leaked: %s", htmlStr)
	}
	if !strings.Contains(htmlStr, "## 围栏内的假标题") {
		t.Fatalf("fenced code block text altered: %s", htmlStr)
	}
	if len(res.TOC) != 3 {
		t.Fatalf("expected 3 TOC headings (code fence excluded), got %d: %+v", len(res.TOC), res.TOC)
	}
	if res.TOC[0].ID == res.TOC[1].ID {
		t.Fatalf("duplicate heading IDs collided: %+v", res.TOC)
	}
	for _, item := range res.TOC {
		if !strings.Contains(htmlStr, `id="`+item.ID+`"`) {
			t.Fatalf("TOC id %q missing in HTML: %s", item.ID, htmlStr)
		}
	}
	if len(res.MediaIDs) != 2 || res.MediaIDs[0] != 12 || res.MediaIDs[1] != 15 {
		t.Fatalf("unexpected media refs: %+v", res.MediaIDs)
	}
	if !strings.Contains(res.PlainText, "概述") || strings.Contains(res.PlainText, "alert('xss')") {
		t.Fatalf("unexpected plain text: %q", res.PlainText)
	}

	emptyTOC, err := Render("只有一段普通文字，没有二级标题。")
	if err != nil {
		t.Fatalf("render plain failed: %v", err)
	}
	if len(emptyTOC.TOC) != 0 {
		t.Fatalf("expected empty TOC, got %+v", emptyTOC.TOC)
	}
}
