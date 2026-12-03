# ADR-0030: The assumptions document in the app, as a printed page

- Status: Accepted
- Date: 2026-12-03
- Amends: ADR-0021 (the assumptions document), ADR-0022 (title block), ADR-0028 (guided tour)
- Requirement: R4, "a short doc listing your assumptions and the code rules you modeled"; R3, documents for the code official.

## Context

`docs/ASSUMPTIONS.md` is the short document of assumptions and modelled code rules that answer 5 asks for (ADR-0021). It lived only in the repository. An engineer who opens the app, or a code official who receives the report, never saw it, though the report's numbers and checklist rest on it. Every other document the app prints (report, comparison) has the drawing-sheet title block and the "not a compliance certification" stamp (ADR-0022); the assumptions, which carry the unverified clause references, had neither.

## Options considered

1. **Render the Markdown in Go, server-side (chosen).** The `docs` package embeds the file; `report/markdown.go` renders the small subset the document uses (headings, paragraphs, lists one level deep with continuation paragraphs, pipe tables, bold, italic and code; HTML comments are dropped, everything else escaped) into the report's page template with its title block. `GET /api/assumptions` serves it. About 170 lines, standard library, the same print path as every other document, and the rules table is the one the test locks.
2. **goldmark (a full CommonMark library).** Correct for any Markdown, but a third direct dependency for one document we write ourselves, whose subset we control.
3. **Render in the browser (a JS Markdown library or our own).** Keeps the server out of it, but the page would not share the report's title block and print style, it would be a second renderer to keep in step, and the app's rule is that documents are built in Go.

In the UI:

1. **A document switch in the Report tab (chosen):** Architect report | Assumptions & code rules, in the same printable frame; Print / PDF prints the one shown. The Export menu also opens it in a new tab.
2. **Links only (new tab).** Simplest, but the document leaves the app, and the Report tab, where the reader looks for documents, wouldn't show it.
3. **A drawer over the page.** A third rendering path, styled unlike the printed documents.

## Decisions

- `docs.Assumptions` embeds `docs/ASSUMPTIONS.md`, so the binary still works offline and the page is exactly the file the rules test checks.
- `report.AssumptionsHTML` writes it with the title block: the code families, the number of rules modelled per family, and "unverified until checked against the adopted editions". The renderer handles only the subset the document uses; `TestAssumptionsHTML` fails if a section, a rule row or any Markdown syntax is left unrendered, and `TestMarkdownLists` checks nested lists.
- The Report tab's switch is the panel's `data-doc`; CSS picks the frame, status and downloads shown. The assumptions frame loads on first use and is fitted to its content like the report.
- The guided tour ends on the assumptions (step 14 of 14); its caption reads the rule counts from the page's title block.
- The Safety card's report row was tried with an Assumptions button and left without it: the button wrapped onto a line of its own. The Report tab and the Export menu are where documents are.

## Consequences

- The code official can get the assumptions with the report, printed with the same title block and stamp.
- Answer 5's document is one click from the report, and the tour shows it.
- The renderer is not general Markdown: a construct outside the subset in ASSUMPTIONS.md is caught by `TestAssumptionsHTML`, and the renderer must then learn it.
- The rules table is wide: its clauses wrap (`docs/FIXES.md`), and on phones long words may break.
