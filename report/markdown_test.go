package report

import (
	"bytes"
	"os"
	"regexp"
	"strings"
	"testing"
)

// TestAssumptionsHTML renders the real assumptions document (ADR-0030):
// every section and every rule row is on the page, and no Markdown is left.
func TestAssumptionsHTML(t *testing.T) {
	md, err := os.ReadFile("../docs/ASSUMPTIONS.md")
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := AssumptionsHTML(&b, string(md)); err != nil {
		t.Fatal(err)
	}
	page := b.String()
	for _, h := range regexp.MustCompile(`(?m)^## (.+)$`).FindAllStringSubmatch(string(md), -1) {
		if want := "<h2>" + inline(strings.TrimSpace(h[1])) + "</h2>"; !strings.Contains(page, want) {
			t.Errorf("missing section %s", want)
		}
	}
	rows := 0
	for _, l := range strings.Split(string(md), "\n") {
		if strings.HasPrefix(l, "| ") && !strings.HasPrefix(l, "| Topic |") {
			rows++
		}
	}
	if got := strings.Count(page, "<tr><td>"); got != rows || rows < 30 {
		t.Errorf("%d rule rows on the page, %d in the document", got, rows)
	}
	for _, left := range []string{"**", "<!--", "| ---", "`"} {
		if strings.Contains(page, left) {
			t.Errorf("Markdown left on the page: %q", left)
		}
	}
	if !strings.Contains(page, "Not a compliance certification") || strings.Count(page, "<h1>") != 1 {
		t.Error("the page needs the title block, and only its title as the heading")
	}
}

// TestMarkdownLists: a nested list closes before the paragraph that
// follows it in the top-level item, and text is escaped.
func TestMarkdownLists(t *testing.T) {
	got := string(markdown("# T\n\n- **A:** one\n  - x <y>\n  - `a*b` *c*\n\n  More about A.\n- B\n\nEnd."))
	want := "<ul><li><b>A:</b> one<ul><li>x &lt;y&gt;</li><li><code>a*b</code> <i>c</i></li></ul>\n<p>More about A.</p>\n</li><li>B</li></ul>\n<p>End.</p>\n"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}
