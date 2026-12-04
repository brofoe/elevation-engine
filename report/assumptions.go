package report

import (
	"fmt"
	"html/template"
	"io"
	"strings"

	"github.com/brofoe/elevation-engine/compliance"
)

// AssumptionsHTML writes the assumptions document (docs/ASSUMPTIONS.md, in
// Markdown) as a printable page with the title block of every printed
// document, so it can go to the code official with the report (ADR-0030).
func AssumptionsHTML(w io.Writer, md string) error {
	const title = "Assumptions and the code rules modelled"
	var codes, counts []string
	for _, code := range compliance.Codes {
		set, err := compliance.Family(code)
		if err != nil {
			return err
		}
		codes = append(codes, set.Short)
		counts = append(counts, fmt.Sprintf("%d %s", len(set.Rules), set.Short))
	}
	page := struct {
		TB   titleBlock
		Body template.HTML
	}{
		TB: titleBlock{Kind: "ASSUMPTIONS", Title: title, Footer: footer(title, ""), Cells: []kv{
			{"Code families", strings.Join(codes, "; ")},
			{"Rules modelled", strings.Join(counts, ", ") + ", plus design guidance"},
			{"Clauses", "Unverified until checked against the adopted editions"},
		}},
		Body: markdown(md),
	}
	return templates.ExecuteTemplate(w, "assumptions.html.tmpl", page)
}
