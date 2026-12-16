package content

import (
	"strings"
	"testing"
)

func TestRewriteMarkdownForExport(t *testing.T) {
	maps := ExportMaps{
		MediaFiles: map[int64]string{
			1: "1-my photo.png",
			2: "2-中文附件.pdf",
		},
		PostFiles: map[string]string{
			"other-post": "2-other-post.md",
		},
		PageFiles: map[string]string{
			"about": "1-about.md",
		},
	}

	src := `![封面](/media/1 "title")

[中文附件](/media/2) 与 [外部链接](https://example.com)

[引用图片][pic1] 以及 [内链文章](/posts/other-post#sec) 和 [关于](/pages/about)

行内代码 ` + "`![kept](/media/1)`" + ` 不变。

` + "```markdown\n![围栏内](/media/1)\n[围栏文章](/posts/other-post)\n```" + `

[pic1]: /media/1
`

	got := RewriteMarkdownForExport(src, "posts", maps)
	if !strings.Contains(got, `![封面](../media/1-my%20photo.png "title")`) {
		t.Fatalf("spaced media link not escaped/rewritten: %s", got)
	}
	if !strings.Contains(got, `[中文附件](../media/2-%E4%B8%AD%E6%96%87%E9%99%84%E4%BB%B6.pdf)`) {
		t.Fatalf("chinese media link not rewritten: %s", got)
	}
	if !strings.Contains(got, `[pic1]: ../media/1-my%20photo.png`) {
		t.Fatalf("reference-style image not rewritten: %s", got)
	}
	if !strings.Contains(got, `[内链文章](./2-other-post.md#sec)`) || !strings.Contains(got, `[关于](../pages/1-about.md)`) {
		t.Fatalf("internal links not rewritten: %s", got)
	}
	if !strings.Contains(got, "`![kept](/media/1)`") || !strings.Contains(got, "![围栏内](/media/1)") {
		t.Fatalf("code span/fence modified unexpectedly: %s", got)
	}
	if !strings.Contains(got, `https://example.com`) {
		t.Fatalf("external link lost: %s", got)
	}
}
