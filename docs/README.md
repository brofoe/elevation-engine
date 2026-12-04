# Documentation

| Document | What it holds |
|---|---|
| [DESIGN.md](DESIGN.md) | The design doc: requirements traced to features, architecture, tool choices, testing, how the plan adapted. Start here. |
| [ASSUMPTIONS.md](ASSUMPTIONS.md) | What the simulator assumes and every code rule it checks, cited and marked unverified. Also served by the app as a printable page. |
| [adr/](adr/) | 33 architecture decision records, one per decision, each with the options considered. |
| [ROADMAP.md](ROADMAP.md) | Status against the brief and what would come next, ranked. |
| [FIXES.md](FIXES.md) | Fix log, newest first: symptom, cause, fix and the guard that keeps it fixed. |
| [ADDING-A-CODE.md](ADDING-A-CODE.md) | How to add a code family (another country's elevator code) as one rules file. |
| [DEMO.md](DEMO.md) | Shot list and narration for the demo video. |

`docs.go` embeds ASSUMPTIONS.md in the binary, so the app serves it offline.

## Decision records

| # | Decision |
|---|---|
| [0001](adr/0001-build-order-thin-end-to-end.md) | Build order: thin end to end first |
| [0002](adr/0002-ui-delivery-go-server-websocket.md) | UI delivery: one Go server, WebSocket |
| [0003](adr/0003-architect-product-first.md) | The architect's product first |
| [0004](adr/0004-analytical-sizing-method.md) | Analytical sizing method |
| [0005](adr/0005-passengers-dispatch-and-validation.md) | Passengers, dispatch and validation by simulation |
| [0006](adr/0006-focus-on-safety-and-compliance.md) | Focus on safety and compliance |
| [0007](adr/0007-safety-and-compliance-core.md) | Safety and compliance core |
| [0008](adr/0008-web-ui-sandbox.md) | Web UI sandbox |
| [0009](adr/0009-decisive-ui-report-and-evacuation-dispatch.md) | One verdict, the report and evacuation dispatch |
| [0010](adr/0010-checklist-audit-advisories-and-firefighter-evacuation.md) | Checklist audit, advisories and firefighter evacuation |
| [0011](adr/0011-zoned-buildings.md) | Zoned buildings |
| [0012](adr/0012-one-click-car-choices.md) | One-click car choices |
| [0013](adr/0013-workspaces-and-compare.md) | Workspaces and Compare |
| [0014](adr/0014-tabs-and-architectural-style.md) | Tabs and an architectural style |
| [0015](adr/0015-threejs-for-the-3d-view.md) | three.js for the 3D view |
| [0016](adr/0016-3d-view-of-the-live-run.md) | 3D view of the live run |
| [0017](adr/0017-runs-as-slides.md) | Runs as slides |
| [0018](adr/0018-quick-comparison-and-comparison-documents.md) | Quick comparison and comparison documents |
| [0019](adr/0019-blueprint-style.md) | Blueprint style |
| [0020](adr/0020-slide-panels-and-key.md) | Slide panels and key |
| [0021](adr/0021-assumptions-doc-and-generated-rules.md) | Assumptions doc and generated rules table |
| [0022](adr/0022-title-block-and-workbook.md) | Title block and workbook |
| [0023](adr/0023-code-families-as-data.md) | Code families as data |
| [0024](adr/0024-lunch-and-two-way-traffic.md) | Lunch and two-way traffic |
| [0025](adr/0025-energy-and-operating-cost.md) | Energy use and operating cost |
| [0026](adr/0026-phase-ii-and-power-loss.md) | Phase II and power loss |
| [0027](adr/0027-the-safety-scenarios-as-promised.md) | The safety scenarios as promised |
| [0028](adr/0028-guided-tour.md) | Guided tour |
| [0029](adr/0029-two-ways-to-get-fire-service-cars.md) | Two ways to get fire service cars |
| [0030](adr/0030-the-assumptions-in-the-app.md) | The assumptions in the app |
| [0031](adr/0031-a-compact-workspace.md) | A compact workspace |
| [0032](adr/0032-ending-an-emergency.md) | Ending an emergency in the live run |
| [0033](adr/0033-car-type-and-chosen-fire-service-cars.md) | Car type and chosen fire service cars |
