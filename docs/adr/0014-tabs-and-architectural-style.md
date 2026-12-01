# ADR-0014: Tabs and the architectural presentation style

- Status: Accepted
- Date: 2026-12-01
- Follows: ADR-0008 (web UI), ADR-0013 (workspaces and Compare)
- Step 1 of the UI plan in `docs/IDEAS.md`

## Context

The brief asks for tabs (Simulate, Compare A/B, Report, Inspector). Compare was an overlay on the one-screen layout, and the report existed only as a download. The audience is mainly the NovoPath review and the demo video, and the user chose an *architectural presentation* style: warm neutrals, large type, soft shadows, a plan-drawing feel.

## Decisions

- **A tab bar under the header** holds the tabs (Simulate, Compare A·B, Report) and the workspace switch, which applies to every tab.
  - The header keeps the brand and the global actions. The download menu is renamed Export, so it isn't confused with the Report tab.
  - The two bars read as one title block (no line between them). Only the tab bar sticks on tablets and phones; on desktop the page is the window and each panel scrolls inside itself.
- **Inspector is not shown until it has content** (step 3): an empty tab would be the first thing a reviewer clicks.
- **The tab is in the URL hash** (`#compare`, `#report`): reload and Back keep it. The tabs follow the ARIA tabs pattern, with arrow keys, Home and End. The live run keeps going on other tabs, and its keyboard shortcuts only act on Simulate.
- **Compare is a tab**, not an overlay. Without B it shows an invitation ("Start B as a copy of A"). It fetches again only when either project changed (the live run's what-ifs don't count), and the units re-render without a fetch.
- **The Report tab shows the printable report** (`/api/report?format=html`) in a frame sized to its content, for the active workspace, fetched again when the project or the units change.
  - Print / PDF prints the frame directly (no pop-up), and the report's own floating print button is hidden in the frame.
  - The dashboard above it is step 3.
- **The style is in the tokens.** Light and dark are both warm: paper `#f2eee7` with charcoal ink, and a dark charcoal theme. The accent is a muted drawing-ink blue; status colors keep their meaning.
  - The page has a faint drafting grid (24 px, with a stronger line every 120 px). Cards and the Compare sheet are opaque paper on it.
  - Card heads are title blocks: the title over a hairline. Titles and numbers are larger and tighter.
  - The brand mark is an ink stamp, matching the favicon.
  - The shaft canvas reads the same tokens, so it follows.

## Findings during the build

- The comparison table placed directly on the grid looked busy (rows crossing grid lines); it now sits on a paper sheet.
- The report overflowed a phone screen (389 px of content in a 343 px frame) because of its print padding and unbreakable numbers. The template now tightens below 520 px, which also helps when the HTML is opened on a phone.

## Consequences

- No engine or API change. The HTML report golden gains the narrow-screen rule.
- Verified in Chrome at 1500 px, 1100 px and 390 px, in both themes, with real clicks:
  - tabs, arrow keys, Back, and reload on `#report`;
  - Start B, then Compare;
  - the report sized to fit and refitted after a resize;
  - the shaft canvas redrawn after a tab switch;
  - no console errors.
