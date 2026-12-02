# ADR-0022: A title block on printed documents, and an Excel workbook of the numbers

- Status: Accepted
- Date: 2026-12-01
- Follows: ADR-0009 (the report), ADR-0018 (comparison documents and the shared style)
- Requirement: R3, "a PDF report for the code official and a spreadsheet with the underlying numbers"; R1, "don't claim certification"

## Context

The printed report opened with a plain heading. A code official holding page 3 alone couldn't tell which design it described, or that it is a screening aid. The CSV is one flat table of text. A spreadsheet user had to split it up and convert text to numbers, and it held the statistics but not the runs they came from.

## Options considered

The title block:
1. **A shared title-block template, with a page footer from CSS margin boxes (chosen).** It is drawn like a drawing sheet's title block: what the document is, which design, the code, the units, the date and a design reference, plus a "Screening aid. Not a compliance certification." stamp. The report and the comparison share it. `@page` margin boxes put the title, the reference, "Screening aid, not a compliance certification" and "Page n of N" on every printed page.
2. A server-side PDF. Rejected: it needs a PDF library, and it is on the deferred list.
3. A heading in the report only. Rejected: the comparison is printed too, and a heading doesn't repeat on each page.

The workbook:
1. **A minimal Office Open XML writer on the standard library (chosen).** It uses `archive/zip` and XML, takes the same rows as the CSV, and splits them into sheets.
2. excelize. Rejected: a large dependency for writing tables, and the plan asks for the standard library.
3. Several CSVs in a zip. Rejected: that is not a workbook, numbers stay text, and Excel's locale settings misread decimals.

## Decisions

- **Design reference**: the first 12 hex digits of the SHA-256 of the project file (without its live run), grouped as `xxxx-xxxx-xxxx`. It is in the report JSON, the title block, the page footer, the CSV and the workbook, and the comparison shows both designs' references. The same design always gets the same reference, so a printed page and a workbook row can be matched.
- `Report.Prepared` / `Comparison.Prepared` hold the date. The server sets it; tests leave it empty, so the documents stay reproducible.
- **One row model** (`report.rows`) feeds the CSV and the workbook. The CSV's bytes didn't change (its golden files only gained the reference row).
- **The workbook** (`report.XLSX`, `?format=xlsx`) has these sheets: Summary, Design, Simulation, Runs, Safety, Checklist, and Actions and notes. Each sheet has:
  - a title and the disclaimer;
  - a frozen header row with a filter;
  - wrapped text;
  - numbers stored as numbers, in the units shown, at full precision, with a 0, 0.0 or 0.00 display format.

  **Runs** lists every simulated run of every zone, both at the target demand and at the design's capacity, so the means and confidence intervals in the report can be recomputed. The bytes are reproducible: a fixed zip time, and no timestamps inside.
- The UI offers Excel on the Report tab and in the Export menu.

## Known limitations

- The page footer needs a browser with CSS page margin boxes (Chrome and Edge 131+). Others print without it; the title block is on page 1 either way.
- No spreadsheet application was available on the development machine. The workbook was checked with Windows' OPC package reader (`System.IO.Packaging`: parts, content types, relationships) and by the tests (well-formed XML, numeric cells, runs matching the report). Open it in Excel before the handoff.
- The comparison has no workbook; its CSV holds the same measures.

## Consequences

- Tests:
  - `report.TestWorkbook` checks:
    - the package parts and well-formed XML;
    - the sheet names;
    - a number cell in imperial units;
    - that the mean interval of the Runs sheet equals the report's;
    - reproducible bytes;
    - a golden dump of the cells (`report/testdata/office20_asme_imperial.xlsx.golden`).
  - `server.TestAPI` downloads the workbook.
  - The report and comparison HTML goldens lock the title block.
- Checked in Chrome:
  - the report printed to PDF by headless Chrome: title block, then the footer with "Page 1 of 4" on every page;
  - the Report tab at 1500 px and 390 px, in both themes;
  - the Excel button and menu item, with real clicks;
  - no console errors.
