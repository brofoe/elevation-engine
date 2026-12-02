# ADR-0023: Code families as data

- Status: Accepted
- Date: 2026-12-01
- Amends: ADR-0007 (the rule engine)
- Requirement: R1, "ASME A17.1 and IBC. Keep it configurable so another code can be swapped in. Don't claim certification."

## Context

The rules were already data: one JSON file per code family (ADR-0007). But some code-specific settings were still Go branches on the two ids:

- the number of fire service cars firefighters take (two under IBC, one under EN);
- the minimum separate fire service car;
- the method that limits car area;
- the names on the code switch and in the generated rules table;
- the list of codes;
- the project validation.

A third family would have needed edits in five Go files and app.js.

## Options considered

1. **Move every code-specific value into the rules file's header (chosen).** The header gains `short`, `fireService {cars, ratedLoadKg, basis}` and `carArea`. Go reads them, `Codes` is read from the files, and the UI reads `short` and `fireService` from `/api/catalog`.
2. **A Go interface per family, in a registry.** It is type-safe, but every new code is Go code plus a rules file, so it isn't swappable.
3. **Keep the branches and document them.** It is the cheapest, but adding a code still means a Go change in several places, and it is easy to miss one.

## Decisions

- **A family is one file.** `Codes` lists the files in `compliance/rules/` except the design guidance, with `DefaultCode` (ASME / IBC) first.
- **Strict loading.** Rules files are parsed once with unknown keys refused, since a misspelt key would drop a condition without warning. `LoadRules` returns a copy.
- **Two car-area methods.** `carArea` names one of the two encoded methods (`asme-a17.1`, `en81-20`). A third method is still Go, because it is a formula, not a table of limits.
- **No certification wording.** `TestRuleFilesAreWellFormed` covers every rules file, the guidance included. It checks:
  - the header;
  - that the minimum fire service car fits a stretcher under the family's own rules;
  - that no rule text claims certification or compliance ("certif", "compliant", "complies").
- **A how-to.** `docs/ADDING-A-CODE.md` explains how to add a family.

## Consequences

- Adding a family needs no Go change if its rules use known facts. This was tried with a scratch third family on the CLI, the API and the UI's code switch, then removed. A new fact or car-area method still needs Go, as the how-to says.
- The reports didn't change, except one EN fix text: "EN 81-70 compliant fixtures" now reads "fixtures meeting EN 81-70".
- A help tooltip said a car is "certified to carry" its rated load; it now says "rated to carry".
