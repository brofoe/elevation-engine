package compliance

import (
	"fmt"
	"io"
	"strconv"
	"strings"
)

// RulesMarkdown writes every rule the checklist models as Markdown tables,
// one per code family and one for the design guidance applied under every
// code, in the rules files' order. docs/ASSUMPTIONS.md embeds this output
// between markers, and a test keeps the two identical, so the documented
// rules can't drift from the rules the checklist runs.
func RulesMarkdown(w io.Writer) error {
	var b strings.Builder
	sets := make([]RuleSet, 0, len(Codes)+1)
	for _, name := range append(append([]string(nil), Codes...), guidanceFile) {
		set, err := readRules(name)
		if err != nil {
			return err
		}
		sets = append(sets, set)
	}
	counts := make([]string, len(sets))
	for i, set := range sets {
		name := setTitle(set)
		if set.Code == guidanceFile {
			name = "design guidance"
		}
		counts[i] = fmt.Sprintf("%d %s", len(set.Rules), name)
	}
	fmt.Fprintf(&b, "%s rules. Every clause is **unverified** until checked against the adopted edition; %s\n",
		strings.Join(counts, ", "), "*declared* marks a fact the architect answers in the Code & fire strategy card; the rest are measured from the design or the simulations.")
	for _, set := range sets {
		fmt.Fprintf(&b, "\n### %s (`%s`)\n\n", setTitle(set), set.Code)
		if set.Code != guidanceFile {
			fmt.Fprintf(&b, "Editions: %s.\n\n", strings.TrimSuffix(set.Name, "."))
		} else {
			b.WriteString("Applied under every code family. Advisory rules show as warnings and never make a design \"not ready\" (ADR-0010).\n\n")
		}
		b.WriteString("| Topic | Rule | Clause (unverified) | Applies when | Checked as |\n|---|---|---|---|---|\n")
		for _, r := range set.Rules {
			when := "always"
			if len(r.When) > 0 {
				when = condsText(r.When, " and ")
			}
			join := " and "
			if r.Any {
				join = " or "
			}
			check := condsText(r.Require, join)
			for _, alt := range r.Or {
				check += "; or " + condsText(alt, " and ")
			}
			topic := r.Topic
			if r.Advisory {
				topic += " (advisory)"
			}
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n", cell(topic), cell(r.Requirement), cell(r.Clause), cell(when), cell(check))
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func setTitle(set RuleSet) string {
	switch set.Code {
	case ASME:
		return "ASME A17.1 / IBC"
	case EN:
		return "EN 81 / ISO 8100"
	case guidanceFile:
		return "Design guidance"
	}
	return set.Code
}

// condsText describes conditions in words, with the facts' labels.
func condsText(cs []Cond, join string) string {
	parts := make([]string, len(cs))
	for i, c := range cs {
		parts[i] = condText(c)
	}
	return strings.Join(parts, join)
}

func condText(c Cond) string {
	info := Catalog[c.Fact]
	label := info.Label
	if info.Declared {
		label += " *(declared)*"
	}
	if info.YesNo && c.ValueFact == "" && (c.Value == 0 || c.Value == 1) && (c.Op == "==" || c.Op == "!=") {
		yes := (c.Value == 1) == (c.Op == "==")
		return label + map[bool]string{true: ": yes", false: ": no"}[yes]
	}
	op := map[string]string{">": "more than", ">=": "at least", "<": "less than", "<=": "at most", "==": "equal to", "!=": "not"}[c.Op]
	if c.ValueFact != "" {
		return label + " " + op + " the " + Catalog[c.ValueFact].Label
	}
	v := strconv.FormatFloat(c.Value, 'f', -1, 64)
	switch info.Unit {
	case "", "cars":
	case "%":
		v += "%"
	default:
		v += " " + info.Unit
	}
	return label + " " + op + " " + v
}

// cell escapes text for a Markdown table cell.
func cell(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "|", `\|`), "\n", " ")
}
