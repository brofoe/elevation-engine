package report

import (
	"html"
	"html/template"
	"regexp"
	"strings"
)

// markdown renders the small Markdown subset our documents use (the
// assumptions document, ADR-0030): headings, paragraphs, bulleted lists
// one level deep with indented continuation paragraphs, pipe tables,
// **bold**, *italic* and `code`. HTML comments are dropped and everything
// else is escaped, so the output is safe to embed. The first level-1
// heading is left out: the printed page's title block carries the title.
func markdown(md string) template.HTML {
	var b strings.Builder
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	var para []string
	list := 0      // open list depth: 0, 1 or 2
	inItem := 0    // open list items, by depth
	skipH1 := true // the title block has the title
	flush := func() {
		if len(para) > 0 {
			b.WriteString("<p>" + inline(strings.Join(para, " ")) + "</p>\n")
			para = nil
		}
	}
	closeTo := func(depth int) {
		flush()
		for list > depth {
			if inItem >= list {
				b.WriteString("</li>")
				inItem = list - 1
			}
			b.WriteString("</ul>\n")
			list--
		}
	}
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "<!--"):
			for !strings.Contains(lines[i], "-->") && i+1 < len(lines) {
				i++
			}
		case trimmed == "":
			flush()
		case strings.HasPrefix(line, "#"):
			closeTo(0)
			level := len(line) - len(strings.TrimLeft(line, "#"))
			text := strings.TrimSpace(line[level:])
			if level == 1 && skipH1 {
				skipH1 = false
				continue
			}
			tag := "h" + string(rune('0'+min(max(level, 2), 4)))
			b.WriteString("<" + tag + ">" + inline(text) + "</" + tag + ">\n")
		case strings.HasPrefix(trimmed, "|"):
			closeTo(0)
			var rows []string
			for ; i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), "|"); i++ {
				rows = append(rows, strings.TrimSpace(lines[i]))
			}
			i--
			b.WriteString(`<table class="md">` + "\n")
			for k, r := range rows {
				if k == 1 && strings.Trim(r, "|-: ") == "" {
					continue
				}
				cell := "td"
				if k == 0 {
					cell = "th"
				}
				b.WriteString("<tr>")
				for _, c := range splitRow(r) {
					b.WriteString("<" + cell + ">" + inline(c) + "</" + cell + ">")
				}
				b.WriteString("</tr>\n")
			}
			b.WriteString("</table>\n")
		case strings.HasPrefix(trimmed, "- "):
			depth := 1
			if strings.HasPrefix(line, "  ") {
				depth = 2
			}
			flush()
			switch {
			case depth > list:
				for list < depth {
					b.WriteString("<ul>")
					list++
				}
			case depth < list:
				closeTo(depth)
				fallthrough
			default:
				if inItem >= depth {
					b.WriteString("</li>")
				}
			}
			b.WriteString("<li>")
			inItem = depth
			para = append(para, strings.TrimSpace(trimmed[2:]))
			// The item's text runs until a blank line or another block.
			for i+1 < len(lines) && continues(lines[i+1]) {
				i++
				para = append(para, strings.TrimSpace(lines[i]))
			}
			b.WriteString(inline(strings.Join(para, " ")))
			para = nil
		case list > 0 && strings.HasPrefix(line, "  "):
			// An indented paragraph belongs to the top-level item.
			if list > 1 && len(para) == 0 {
				closeTo(1)
			}
			para = append(para, trimmed)
		default:
			closeTo(0)
			para = append(para, trimmed)
		}
	}
	closeTo(0)
	return template.HTML(b.String())
}

// continues reports whether a line carries on the list item above it.
func continues(line string) bool {
	t := strings.TrimSpace(line)
	return t != "" && !strings.HasPrefix(t, "- ") && !strings.HasPrefix(t, "#") && !strings.HasPrefix(t, "|") &&
		!strings.HasPrefix(t, "<!--") && !strings.HasPrefix(line, "  ")
}

// splitRow splits a pipe table row into its cells.
func splitRow(r string) []string {
	r = strings.TrimSuffix(strings.TrimPrefix(r, "|"), "|")
	cells := strings.Split(r, "|")
	for i, c := range cells {
		cells[i] = strings.TrimSpace(c)
	}
	return cells
}

var (
	mdBold   = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	mdItalic = regexp.MustCompile(`\*([^*\s][^*]*)\*`)
)

// inline escapes a span of text and renders `code`, then **bold** and
// *italic* outside the code.
func inline(s string) string {
	parts := strings.Split(s, "`")
	for i, p := range parts {
		p = html.EscapeString(p)
		if i%2 == 1 && i < len(parts)-1 {
			parts[i] = "<code>" + p + "</code>"
			continue
		}
		if i%2 == 1 { // an unpaired backtick
			p = "`" + p
		}
		p = mdBold.ReplaceAllString(p, "<b>$1</b>")
		parts[i] = mdItalic.ReplaceAllString(p, "<i>$1</i>")
	}
	return strings.Join(parts, "")
}
