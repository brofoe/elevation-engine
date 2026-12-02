# Adding a code family

A code family, such as ASME A17.1 / IBC or EN 81 / ISO 8100, is one JSON file in `compliance/rules/`. Everything about a family lives in that file: the rules, and the few settings the simulations and the UI need. Adding a family needs no Go change, as long as its rules use facts the checklist already knows (step 3). ADR-0023 records why.

The checklist is a screening aid, not a compliance certification. A new family follows the same rules as the existing ones:

- Every clause is marked unverified until someone checks it against the adopted edition.
- No text may claim that a design is certified or compliant.

## 1. Copy a rules file

Copy `compliance/rules/asme-ibc.json` (or `en81.json`, whichever is closer) to `compliance/rules/<id>.json`. The file name is the family's id. Project files and `check -code <id>` use it, so keep it short and lower case, e.g. `nfpa-cn`.

## 2. Fill in the header

```json
{
  "code": "nfpa-cn",
  "name": "Editions the rules were written against, e.g. NBC 2020 / CSA B44-19 (editions assumed)",
  "short": "NBC / CSA B44",
  "fireService": {"cars": 1, "ratedLoadKg": 1600, "basis": "one under NBC 3.2.6"},
  "carArea": "asme-a17.1",
  "rules": [ ... ]
}
```

| Key | What it does |
|---|---|
| `code` | The id. It must match the file name. |
| `name` | The editions, as shown in the report, the checklist and the title block. |
| `short` | The name on the UI's code switch and in the documents. |
| `fireService.cars` | How many of the group's cars firefighters take in a fire, when the group's cars are the fire service cars. The evacuation scenario runs without them. It is also how many separate fire service cars the one-click code minimum proposes. |
| `fireService.ratedLoadKg` | The proposed minimum separate fire service car. A stretcher-shaped car of this load must pass the family's own size rules; the test checks this. |
| `fireService.basis` | A few words on where the numbers come from, shown in the UI, e.g. "two under IBC §3007". |
| `carArea` | How the code limits a car's floor area for its rated load: `asme-a17.1` (the A17.1 formula) or `en81-20` (EN 81-20 Table 6). |

The design guidance (`guidance.json`: capacity, redundancy, evacuation targets) is added to every family automatically. Don't copy it.

## 3. Write the rules

Each rule compares named facts with limits.

| Key | Meaning |
|---|---|
| `id` | Unique across all files, e.g. `nbc-fire-elevator`. |
| `topic` | The checklist group, e.g. "Fire service access elevators". Reuse the existing topics where they fit. |
| `requirement` | The rule in plain language, as the architect reads it. |
| `clause` | The code reference. It is always shown as unverified. |
| `when` | Conditions that must all hold for the rule to apply. Otherwise it is "not applicable". |
| `require` | Conditions that must all hold to pass, or any of them with `"any": true`. |
| `or` | Alternative groups of conditions, any of which also passes, e.g. the accessible car sizes. |
| `fix` | What to change when it fails, in plain language. |
| `remedies` | Optional one-click changes for the UI: `stretcherCar`, `fireCar` or `typicalCar`. |
| `advisory` | Good practice the owner may accept. A failure shows as a warning and never makes a design "not ready". |

A condition is `{"fact": "ratedLoadKg", "op": ">=", "value": 1600}`. The operators are `>`, `>=`, `<`, `<=`, `==` and `!=`. A condition can compare two facts: `{"fact": "carAreaM2", "op": "<=", "valueFact": "carAreaMaxM2"}`.

Facts come from `compliance.Catalog` in `compliance/facts.go`:

- facts measured from the design and the simulations, e.g. car size, travel time to the top floor, one-car-out interval;
- facts the architect declares, e.g. standby power or an enclosed fire service lobby. A declared fact the family names shows up in the UI's Declarations list by itself.

The generated table in `docs/ASSUMPTIONS.md` shows how the existing rules use them.

A fact the catalog lacks needs Go:

- A declared fact is one line in `Catalog`.
- A measured fact also needs code in `compliance/facts.go` that computes it.
- A new car-area method or remedy needs code too.

## 4. Check it

```
go test ./compliance           # loads every rules file and checks it
go test ./compliance -update   # regenerates the code rules section of docs/ASSUMPTIONS.md
go test ./...
```

`TestRuleFilesAreWellFormed` rejects:

- unknown keys, e.g. a misspelt `requre` that would drop a condition without warning;
- unknown facts or operators;
- duplicate rule ids;
- a rule without a topic, requirement, clause, fix or condition;
- wording that claims certification;
- an incomplete header;
- a minimum fire service car that fails the family's own size rules.

`TestAssumptionsDocListsTheRules` fails until `docs/ASSUMPTIONS.md` is regenerated. The assumptions document always lists the rules the checklist runs.

## 5. What you get without further work

- The family on the UI's code switch, with its declarations, car options, fire service car minimum and remedies.
- `check -code <id>` and the `-code` flag's help.
- The checklist, the verdict and the actions in the report, the CSV, the workbook and the comparison. The title block shows the family's editions.
- The evacuation scenario with `fireService.cars` of the group taken by firefighters.

`compliance.DefaultCode` (ASME / IBC) is the family new projects start with. It is listed first in the UI and the CLI.

This was tried on 2026-12-01. A third family, a copy of the ASME file under another id, appeared on the UI's code switch, ran through `check` and the API, and showed its own fire service basis, all with no Go change. The test caught its first fire service minimum, which was too small for a stretcher.
