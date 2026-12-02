# ADR-0019: The blueprint style

- Status: Accepted
- Date: 2026-12-01
- Supersedes: the palette and type of ADR-0014 (its tabs and layout stand)

## Context

The user found the UI could be cleaner and asked for a more professional but creative look, starting with fonts, backgrounds and colors. The warm cream paper with a line grid (ADR-0014) read as busy, and the system font gave the app no character of its own.

## Options considered

1. **Blueprint (chosen).**
   - Light: cool white paper with a faint dot grid, graphite ink and an ultramarine drafting accent.
   - Dark: an actual blueprint, deep navy with a faint line grid.
   - Lettering: DIN-style for titles, tabs, labels and the numbers an architect reads.
2. **Swiss editorial:** white, black, one vermilion accent, oversized grotesk headings, no grid. It is the cleanest, but generic, and a red accent competes with the red fail and stuck states.
3. **Refined warm paper:** keep the cream, add serif display headings and a terracotta accent. It changes too little to read as cleaner.

## Decisions

- **Tokens only.** The palette lives in the CSS tokens, so the 2D shafts and the 3D view follow, as before. The page texture (`--page-image`, `--page-size`) is a token too: dots in light, a 24/120 px blueprint grid in dark. Status colors keep their meaning.
- **No font files.**
  - Titles, tabs, section labels, metric values and the clock use `--font-display`: Bahnschrift (Windows 10+) or DIN Alternate (macOS), falling back to the system UI face.
  - Running text and inputs stay in the UI face.
  - Accession numbers and hashes use `--font-mono`.
  - Both display faces ship with the operating system, so nothing is downloaded and the app still works offline.
- **The brand mark** is a drafting-blue stamp. The selected tab has a 3 px accent bar.
- **The 3D scene's materials** (ground, grid, slabs, walls, rails) and the lights moved from warm to cool tones to match. Zone colors, the alarm red, skin tones and the car light are unchanged.

## Known limitations

- On Linux without DIN-like fonts, titles fall back to the system UI face. The layout is the same; only the character is lost.
- The printed report and comparison keep their neutral print style (black on white).

## Consequences

- No engine, API or golden change.
- Verified in Chrome at 1500 px and 390 px, in both themes, with real clicks: Simulate in 2D and 3D, Compare with the quick comparison, and the Inspector. No console errors.
