package report

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/brofoe/elevation-engine/metrics"
)

// XLSX writes the report as an Excel workbook (Office Open XML,
// SpreadsheetML) built with the standard library: the same results as the
// CSV, one sheet per part of the report, numbers stored as numbers in the
// units of system, plus a Runs sheet with every simulated run, the
// numbers the simulated means and confidence intervals come from.
//
// The file is reproducible: the same report gives the same bytes.
func XLSX(w io.Writer, r Report, system string) error {
	if system != Imperial {
		system = Metric
	}
	all := rows(r, system)
	var sheets []sheet
	for _, part := range []struct {
		name     string
		sections []string
	}{
		{"Summary", []string{"Project", "Verdict"}},
		{"Design", []string{"Building", "Design", "Design (formula)"}},
		{"Simulation", []string{"Simulation", "Traffic"}},
		{"Safety", []string{"Safety"}},
		{"Energy and cost", []string{"Energy"}},
		{"Checklist", []string{"Checklist"}},
		{"Actions and notes", []string{"Actions", "Notes"}},
	} {
		sh := sheet{name: part.name, title: r.Title + ": " + strings.ToLower(part.name),
			cols: []column{{"Section", 16}, {"Item", 46}, {"Value", 12}, {"± 95% CI", 10}, {"Unit", 9}, {"Target", 18}, {"Status", 13}, {"Reference", 30}, {"Note", 70}}}
		for _, x := range all {
			if !contains(part.sections, x.Section) {
				continue
			}
			sh.rows = append(sh.rows, []xcell{text(x.Section), text(x.Item), value(x.Value), value(x.CI), text(x.Unit), text(x.Target), text(x.Status), text(x.Ref), text(x.Note)})
		}
		sheets = append(sheets, sh)
		switch part.name {
		case "Simulation":
			sheets = append(sheets, runsSheet(r))
		case "Safety":
			sheets = append(sheets, evacSheet(r))
		}
	}
	return writeWorkbook(w, sheets, r.Title, r.DesignRef)
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// runsSheet lists every simulated run of every zone: the target demand
// the verdict is judged on, then the design's calculated capacity.
// Times stay in seconds in either unit system.
func runsSheet(r Report) sheet {
	sh := sheet{name: "Runs", title: r.Title + ": every simulated run",
		cols: []column{{"Zone", 14}, {"Traffic", 34}, {"Seed", 7}, {"Arrived", 9}, {"Delivered", 10}, {"Still waiting or riding", 12},
			{"Average wait (s)", 11}, {"95th percentile wait (s)", 13}, {"Longest wait (s)", 11}, {"Average ride (s)", 11}, {"Average travel (s)", 11},
			{"Lobby departures", 11}, {"Interval (s)", 10}, {"Round trip (s)", 10}, {"Average load (persons)", 12}, {"Carried per 5 min", 11},
			{"Drive energy (Wh)", 11}, {"Energy per passenger (Wh)", 12}, {"Regenerable per passenger (Wh)", 13}}}
	for _, z := range r.Simulation.Zones {
		name := z.Name
		if name == "" {
			name = "Whole group"
		}
		parts := []struct {
			label string
			runs  []metrics.Metrics
		}{{"up-peak at the target demand", z.RequirementRuns}, {"up-peak at the design's calculated capacity", z.CapacityRuns}}
		for _, t := range z.Traffic {
			parts = append(parts, struct {
				label string
				runs  []metrics.Metrics
			}{strings.ToLower(t.Profile.Name[:1]) + t.Profile.Name[1:], t.Runs})
		}
		for _, part := range parts {
			for i, m := range part.runs {
				seed := r.Options.FirstSeed + uint64(i)
				sh.rows = append(sh.rows, []xcell{text(name), text(part.label), num(float64(seed), 0),
					num(float64(m.Arrived), 0), num(float64(m.Served), 0), num(float64(m.Unserved), 0),
					num(m.AvgWait, 1), num(m.P95Wait, 1), num(m.MaxWait, 1), num(m.AvgRide, 1), num(m.AvgTravel, 1),
					num(float64(m.Departures), 0), num(m.Interval, 1), num(m.RTT, 1), num(m.AvgLoad, 1), num(m.HC5, 1),
					num(m.EnergyWh, 0), num(m.WhPerPassenger, 2), num(m.ReturnWhPerPassenger, 2)})
			}
		}
	}
	if len(sh.rows) == 0 {
		sh.rows = append(sh.rows, []xcell{text("No runs: this report was built without the per-run results.")})
	}
	return sh
}

// evacSheet holds the evacuation curves behind the report's chart: the
// minutes until each further 5% of the occupants is at the lobby, for each
// curve the chart draws, so they can be plotted or checked.
func evacSheet(r Report) sheet {
	sh := sheet{name: "Evacuation", title: r.Title + ": evacuation by elevator, share of occupants out over time",
		cols: []column{{"Share of occupants at the lobby (%)", 16}}}
	lines := evacLines(r.Safety)
	for _, l := range lines {
		sh.cols = append(sh.cols, column{l.name + " (min)", 24})
	}
	if len(lines) == 0 {
		sh.rows = append(sh.rows, []xcell{text("No evacuation curve: this report was built without it.")})
		return sh
	}
	for k := 0; k <= 20; k++ {
		row := []xcell{num(float64(5*k), 0)}
		for _, l := range lines {
			switch {
			case l.ev.Cars == 0:
				row = append(row, text("no car for occupants"))
			case k == 0:
				row = append(row, num(0, 1))
			case !l.ev.Complete && l.ev.Curve[k-1] >= l.ev.Minutes100:
				row = append(row, text(fmt.Sprintf("not within %.0f min", l.ev.Minutes100)))
			default:
				row = append(row, num(l.ev.Curve[k-1], 1))
			}
		}
		sh.rows = append(sh.rows, row)
	}
	return sh
}

// sheet is one worksheet: a title line, the disclaimer, then a table.
type sheet struct {
	name  string // tab name, at most 31 characters
	title string
	cols  []column
	rows  [][]xcell
}

type column struct {
	head  string
	width float64 // in characters
}

// xcell is one cell: a number with a display precision, or text.
type xcell struct {
	text   string
	num    float64
	digits int
	isNum  bool
}

func text(s string) xcell             { return xcell{text: s} }
func num(v float64, digits int) xcell { return xcell{num: v, digits: digits, isNum: true} }
func value(c cell) xcell              { return xcell{text: c.Text, num: c.Num, digits: c.Digits, isNum: c.IsNum} }

// colName is a column's letters: 0 → A, 26 → AA.
func colName(i int) string {
	if i < 26 {
		return string(rune('A' + i))
	}
	return string(rune('A'+i/26-1)) + string(rune('A'+i%26))
}

func ref(col, row int) string { return colName(col) + strconv.Itoa(row) }

// esc escapes text for XML content and attribute values.
func esc(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// numStyle is the cell style showing digits decimals (0 to 2).
func numStyle(digits int) int {
	return [...]int{styleNum0, styleNum1, styleNum2}[min(max(digits, 0), 2)]
}

func header(cols []column) []xcell {
	out := make([]xcell, len(cols))
	for i, c := range cols {
		out[i] = text(c.head)
	}
	return out
}

// Cell styles, by index into styles.xml's cellXfs.
const (
	styleText = iota
	styleTitle
	styleHead
	styleNum0
	styleNum1
	styleNum2
	styleNote
)

// The workbook's fixed parts. Styles: fonts (normal, bold title, bold,
// grey italic), the number formats 0, 0.0 and 0.00, and wrapped text.
const (
	contentTypes = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/><Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/>%s</Types>`
	rootRels = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/></Relationships>`
	coreProps = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>%s</dc:title><dc:subject>Elevator design report: screening aid, not a compliance certification</dc:subject><dc:creator>Elevation Engine</dc:creator><cp:keywords>%s</cp:keywords></cp:coreProperties>`
	styles = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><numFmts count="1"><numFmt numFmtId="164" formatCode="0.0"/></numFmts><fonts count="4"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="14"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font><font><i/><sz val="10"/><color rgb="FF595959"/><name val="Calibri"/></font></fonts><fills count="3"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill><fill><patternFill patternType="solid"><fgColor rgb="FFE5ECFA"/></patternFill></fill></fills><borders count="2"><border/><border><bottom style="thin"><color rgb="FF142033"/></bottom></border></borders><cellStyleXfs count="1"><xf/></cellStyleXfs><cellXfs count="7"><xf applyAlignment="1"><alignment vertical="top" wrapText="1"/></xf><xf fontId="1"/><xf fontId="2" fillId="2" borderId="1" applyFont="1" applyFill="1" applyBorder="1" applyAlignment="1"><alignment vertical="top" wrapText="1"/></xf><xf numFmtId="1" applyNumberFormat="1" applyAlignment="1"><alignment vertical="top"/></xf><xf numFmtId="164" applyNumberFormat="1" applyAlignment="1"><alignment vertical="top"/></xf><xf numFmtId="2" applyNumberFormat="1" applyAlignment="1"><alignment vertical="top"/></xf><xf fontId="3" applyFont="1"/></cellXfs></styleSheet>`
)

// writeWorkbook packs the sheets into an .xlsx. Every part has the same
// fixed time, so the bytes depend only on the content.
func writeWorkbook(w io.Writer, sheets []sheet, title, designRef string) error {
	zw := zip.NewWriter(w)
	stamp := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	put := func(name, body string) error {
		f, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: stamp})
		if err != nil {
			return err
		}
		_, err = io.WriteString(f, body)
		return err
	}
	var overrides, wbSheets, wbRels, names strings.Builder
	for i, sh := range sheets {
		fmt.Fprintf(&names, `<definedName name="_xlnm._FilterDatabase" localSheetId="%d" hidden="1">'%s'!$A$%d:$%s$%d</definedName>`,
			i, esc(strings.ReplaceAll(sh.name, "'", "''")), headRow, colName(len(sh.cols)-1), headRow+max(1, len(sh.rows)))
	}
	for i := range sheets {
		n := i + 1
		fmt.Fprintf(&overrides, `<Override PartName="/xl/worksheets/sheet%d.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`, n)
		fmt.Fprintf(&wbSheets, `<sheet name="%s" sheetId="%d" r:id="rId%d"/>`, esc(sheets[i].name), n, n)
		fmt.Fprintf(&wbRels, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet%d.xml"/>`, n, n)
	}
	fmt.Fprintf(&wbRels, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>`, len(sheets)+1)
	parts := []struct{ name, body string }{
		{"[Content_Types].xml", fmt.Sprintf(contentTypes, overrides.String())},
		{"_rels/.rels", rootRels},
		{"docProps/core.xml", fmt.Sprintf(coreProps, esc(title), esc("design reference "+designRef))},
		{"xl/workbook.xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets>` + wbSheets.String() + `</sheets><definedNames>` + names.String() + `</definedNames></workbook>`},
		{"xl/_rels/workbook.xml.rels", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` + wbRels.String() + `</Relationships>`},
		{"xl/styles.xml", styles},
	}
	for _, p := range parts {
		if err := put(p.name, p.body); err != nil {
			return err
		}
	}
	for i, sh := range sheets {
		if err := put(fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1), sheetXML(sh)); err != nil {
			return err
		}
	}
	return zw.Close()
}

// headRow is the table's header row: under the title (row 1) and the
// disclaimer (row 2), after a blank row.
const headRow = 4

// sheetXML is one worksheet: title, disclaimer, a frozen header row with
// a filter, then the rows.
func sheetXML(sh sheet) string {
	var b bytes.Buffer
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`)
	fmt.Fprintf(&b, `<sheetViews><sheetView workbookViewId="0"><pane ySplit="%d" topLeftCell="A%d" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews>`, headRow, headRow+1)
	b.WriteString(`<cols>`)
	for i, c := range sh.cols {
		fmt.Fprintf(&b, `<col min="%d" max="%d" width="%g" customWidth="1"/>`, i+1, i+1, c.width)
	}
	b.WriteString(`</cols><sheetData>`)
	writeRow := func(n int, cells []xcell, style func(i int, c xcell) int) {
		fmt.Fprintf(&b, `<row r="%d">`, n)
		for i, c := range cells {
			if c.isNum && (math.IsNaN(c.num) || math.IsInf(c.num, 0)) {
				c = text("n/a") // a spreadsheet number can't be NaN or infinite
			}
			if !c.isNum && c.text == "" {
				continue
			}
			s := style(i, c)
			if c.isNum {
				fmt.Fprintf(&b, `<c r="%s" s="%d"><v>%s</v></c>`, ref(i, n), s, strconv.FormatFloat(c.num, 'g', -1, 64))
			} else {
				fmt.Fprintf(&b, `<c r="%s" s="%d" t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`, ref(i, n), s, esc(c.text))
			}
		}
		b.WriteString(`</row>`)
	}
	fixed := func(s int) func(int, xcell) int { return func(int, xcell) int { return s } }
	writeRow(1, []xcell{text(sh.title)}, fixed(styleTitle))
	writeRow(2, []xcell{text("Screening aid, not a compliance certification. Clause references and limits are unverified until checked against the adopted code editions.")}, fixed(styleNote))
	writeRow(headRow, header(sh.cols), fixed(styleHead))
	for k, cells := range sh.rows {
		writeRow(headRow+1+k, cells, func(_ int, c xcell) int {
			if c.isNum {
				return numStyle(c.digits)
			}
			return styleText
		})
	}
	b.WriteString(`</sheetData>`)
	last := headRow + max(1, len(sh.rows))
	fmt.Fprintf(&b, `<autoFilter ref="A%d:%s"/>`, headRow, ref(len(sh.cols)-1, last))
	b.WriteString(`<pageSetup orientation="landscape"/></worksheet>`)
	return b.String()
}
