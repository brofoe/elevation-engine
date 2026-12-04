# Demo video script

About 7 minutes. It follows an architect from opening the tool to a defensible design, covers each customer requirement (R1–R5) once, and ends with how it was built.

## The quick way

Press **Tour**, then **Play the tour** (ADR-0028): a captioned, self-playing run through shots 2–11, the report and the assumptions, about three minutes. Record it, then add the rule file of shot 12 and shots 13–15 (slides, replay and tests) by hand. The script below is the narrated version.

## Before recording

- Run `go run ./cmd/elevation-engine serve` and open http://localhost:8080 in a window about 1500 px wide, in the light theme.
- Choose the **20-floor office** preset and seed 1 (the seed is under the run settings button).
- Press **Run safety check** once and wait for it, so later runs are instant (results are cached by design).
- Then press **Restart**.
- Have a terminal open in the repository, and `compliance/rules/asme-ibc.json` ready in an editor.

## Shots

| # | Time | Do | Say |
|---|---|---|---|
| 1 | 0:00 | The Simulate tab, untouched. | "An architect designing a high-rise has to decide how many elevators it needs, how big and how fast, and whether that is safe and compliant. This is one screen that answers it, from a preset to a verdict and a report for the code official." |
| 2 | 0:20 | Building card: open the preset list, choose **20-floor office**. Point at floors, population and the targets. | "Start from a preset, never a blank form: six buildings from 12 to 60 floors, wide and slim. The targets are the interval and the 5-minute handling capacity." |
| 3 | 0:40 | Press **Recommend a design**. Point at the Design check updating. | "Recommend sweeps every car count, size and speed with the up-peak formulas and picks the smallest group that meets the targets: six cars of 1,250 kg at 3.5 m/s. I can override anything; the check updates as I type. Those cars are too small to be IBC fire service cars, so it shows both ways to get them: two separate cars, eight hoistways, or six 1,600 kg stretcher cars that serve as them, six hoistways." (R2, R5) |
| 4 | 1:05 | Live run: 10×, then **3D**, then back to 2D. Switch traffic to **Lunch**, then back to **Up-peak**. | "This is the simulation itself: S-curve motion, doors and passengers, deterministic from a seed. Sizing is for the morning up-peak, but lunch and two-way traffic are simulated too." (R2) |
| 5 | 1:35 | Code & fire: show **ASME A17.1 / IBC** selected, switch to **EN 81** and back. Open **Declarations**. | "ASME and IBC are the default. The code is configurable: EN 81 is a second rules file, and a new code is a file, not a code change. These questions are the ones the code asks and only the architect can answer." (R1) |
| 6 | 2:00 | Press **Run safety check**. Read the verdict. Press the one-click remedy **Add 2 fire service cars**. | "One verdict, with the actions. The fire service cars are too small for IBC; one click fixes it, and the checklist re-checks." (R1, R5) |
| 7 | 2:30 | Code & fire: type **14** in **Fire floor**; in Declarations set **Evacuation time target** to 30. Scroll to **Fire recall and firefighter service**, then **Evacuation by elevator**: hover the chart near 90%. | "The fire engineer's three scenarios, exactly as we described them to NovoPath, all three equal. Fire on floor 14: every car is recalled in about half a minute, a dozen people are left at landings for the stairs, and firefighters have crews on floor 13 under a minute after the alarm. Evacuation starts at the fire floor, with two cars held for firefighters: half out in 14 minutes, 90% in 23, everyone in 24, inside the 30-minute target." (R5) |
| 8 | 3:05 | **Power loss on standby power**: point at the three figures, then the table. Press **Use** on the row marked *fewest for target*. | "Power loss: everyone is out of the stopped cars in about two minutes, and the table answers how big the standby power must be. Assumed at two cars, it runs only the fire service cars, and firefighters hold both, so nobody leaves by elevator. Six cars, about 300 kW, meet the target with full limited service. One click declares it, and the verdict updates." (R5) |
| 9 | 3:35 | Live run, 100×: press **Fire recall**. Then traffic **Evacuation** (*Fire floor first*), 10×. | "Each scenario is also live. The cars come home, and firefighters take cars 1 and 2 to floor 13, below the fire marked on the shafts. In the evacuation the fire floor empties first while cars 1 and 2 wait for the crews; it ends at the same second the safety check reports." (R5) |
| 10 | 4:05 | Compare tab: **B is A with 8 cars** → **Compare**. Scroll through capacity, traffic, safety, energy and the checklist differences. | "Six cars against eight. A measure is marked better only when the difference is beyond simulation noise. Eight cars carry more and evacuate faster, but cost about 12,000 dollars a year more to run." (R4, R3) |
| 11 | 4:45 | Report tab: show the title block and stamp, scroll the sections. Press **Excel**; open the workbook and show the Runs sheet. Toggle **Metric / Imperial**. | "The report for the code official prints to PDF with a title block, a design reference and a 'not a certification' stamp. The workbook has the underlying numbers, every simulated run included, in either unit system." (R3) |
| 12 | 5:20 | Report tab: **Assumptions & code rules**. Point at the title block's rule counts, scroll to *Code rules modelled*. Then the editor: `compliance/rules/asme-ibc.json`. | "Beside the report, the short document of assumptions and the code rules modelled, printed with the same title block for the code official. The rules table is generated from these rule files, and a test fails if they drift apart. Every clause is cited and marked unverified." (R4, R1) |
| 13 | 5:45 | Simulate: **Capture slide**; Inspector tab: zoom in, click a point, pin a note. | "A run can be kept as an immutable slide, with an accession number and a SHA-256, zoomable from the whole run down to one door cycle." |
| 14 | 6:10 | **Save**, **Load** the file, show the run replaying with its what-ifs. Terminal: `go test ./...`; `ls docs/adr`. | "Projects save as files that replay exactly. A hundred and three tests, golden files for every architect-facing output, 33 decision records and a fix log. Go, two dependencies, one binary, works offline." |
| 15 | 6:40 | Back to the verdict. | "From a preset to a defensible design in a few minutes: sized, simulated, safety-checked against the code, compared, and reported. A screening aid for the architect; the authority having jurisdiction decides." |

## Checks after recording

- The numbers you say match the screen; they depend on the preset, the seed and the build.
- The video shows R1–R5 once each: code (5, 6, 12), traffic (3, 4), deliverables (10, 11), done means (10, 12), safety (6–9), each scenario as promised in our email.
