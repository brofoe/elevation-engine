# ADR-0021: An assumptions document with a rules table generated from the rule files

- Status: Accepted
- Date: 2026-12-01
- Requirement: R4, "a short doc listing your assumptions and the code rules you model"; R1, "keep it configurable", "don't claim certification"

## Context

The customer wants one short document an architect or a code official can read: what the numbers rest on, and which code rules the checklist models. The rules already live as data (`compliance/rules/*.json`, ADR-0007). A table copied into a document would drift the first time a rule changes.

## Options considered

1. **A hand-written document with one generated section (chosen).** `docs/ASSUMPTIONS.md` is prose. The rules section between two markers is written by `compliance.RulesMarkdown`, and a test fails when the file differs.
2. **The whole document generated from Go.** Rejected: the assumptions would be Go strings, awkward to write and to review.
3. **Two files:** hand-written assumptions, plus a fully generated rules file. Rejected: the customer asked for one short document, and the reader would have to follow a link for the half the code official needs.

## Decisions

- `docs/ASSUMPTIONS.md` covers:
  - the building and units;
  - traffic;
  - motion and doors;
  - sizing and the recommendation;
  - the simulation check;
  - the safety scenarios;
  - what the checklist can and can't say;
  - what isn't modelled yet.

  It opens with "a screening aid, not a compliance certification".
- `compliance.RulesMarkdown` writes one table per code family and one for the design guidance. Each row has:
  - the topic, marked advisory where it is;
  - the plain-language rule;
  - the clause, marked unverified;
  - when the rule applies;
  - how it is checked, in words with the facts' labels. Declared facts are marked as such.
- `compliance.TestAssumptionsDocListsTheRules` compares the section with the generator and checks that every rule appears. `go test ./compliance -update` rewrites the section.

## Consequences

- Changing a rule file means running `go test ./compliance -update`, and the documentation change shows up in the same diff.
- The prose half can still go stale: each step that changes an assumption (traffic profiles, energy, power loss) updates it in the same change.
