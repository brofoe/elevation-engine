# ADR-0017: Captured runs as slides: a tile pyramid, a slide store and the Inspector

- Status: Accepted; the image and its legend amended by ADR-0020 (three panels on one time axis, a key strip)
- Date: 2026-12-01
- Follows: ADR-0008 (live view, scenario replay), ADR-0014 (tabs; the Inspector waits for content)
- Replaces step 3's Inspector in the UI plan of 2026-12-01

## Context

The brief asks for an Inspector tab: one car's log, one passenger's trip, floors at a glance. The review is by an engineer who works on a pathology laboratory information system (LIS) and its image management (IMS). The user chose to build the Inspector the way an IMS handles a whole-slide image: an immutable record with an accession number, served as a Deep Zoom tile pyramid, opened in a standard viewer, probed and annotated. The elevator wording stays in the UI; the parallel is in this ADR.

A live run is a long, wide record: a one-hour run of a 60-floor tower is 36 000 ticks × 60 floors, and the interesting events (a door held 23 s, a queue that never clears after a recall) are seconds wide. That is the whole-slide problem: gigapixel detail, viewed from the whole down to one cell.

## Decisions

### The slide: an immutable scan (`slide` package, no I/O)

- **Capture.** Simulate's **Capture slide** asks the live session for its project as it runs, with the what-ifs applied so far, and the current tick (`capture` WebSocket message). `POST /api/slides` replays that project to that tick (deterministic, so it is exactly what was on screen) and records:
  - every car at every tick: height (cm), state flags (moving, doors, out of service, stuck, recalled, up) and load, 4 bytes per car per tick;
  - every passenger's trip (arrive, board, alight, car);
  - the what-ifs, the cars and zones, and the live metrics at the last tick.
- **Stored, not recomputed.** The scan is the record; the project file is kept for provenance and for **Replay in Simulate**. A slide therefore looks the same after the engine changes, as a scanned slide does after the scanner is upgraded.
- **Integrity.** The encoding is documented in `slide/scan.go`: gzip of a magic line, a JSON header and the track car by car. The SHA-256 of the uncompressed bytes is stored with the slide and checked whenever a scan is loaded; a mismatch is reported as a damaged slide, never drawn.

### The image: a Deep Zoom pyramid rendered from the scan

- At full resolution, one pixel is one tick (0.1 s) across and a floor is 40 px down. Time runs left to right; floors go up. Each level halves both sides, down to 1 × 1 (the standard DZI layout; 256 px tiles, no overlap).
- **Tiles are drawn on request** from the scan, never from a full-size image:
  - per tile column, the span of each car's height over the column's ticks, joined to the previous column;
  - line thickness shows the load (2.5–6 px whatever the zoom);
  - a halo shows the doors open;
  - the state colors match the live view (stuck red, recalled orange, out of service grey), with zone colors as in 3D;
  - an ochre shade (one hue, alpha by count, darkest at 20) shows people waiting per floor;
  - floor and minute grid lines appear once they are far enough apart.
- **Transparent tiles** so one pyramid serves the light and dark themes.
- **Caching like an image server.**
  - Rendered tiles are cached in the store.
  - Tiles, the descriptor and the thumbnail are served `immutable` with ETags: slides never change and accession numbers are never reused (`AUTOINCREMENT`).
  - `slide.RenderVersion` is in the image URL (`/api/slides/{acc}/image/r2/slide.dzi`) and in the tile cache key, so a renderer change gets new URLs instead of stale tiles. Older versions answer 404, and their cached tiles are dropped when the slide is next drawn.
  - The descriptor is standard DZI, so any Deep Zoom viewer can open a slide.

### The store: SQLite (`store` package)

- One file (`serve -data`, default `<config dir>/Elevation Engine/slides.db`; `-data ""` turns slides off and the app works as before). Tables:
  - `slides`: the accession `RUN-<year>-<id>`, the metadata, the hash, the project and the scan;
  - `tiles`: a cache, rebuildable from the scan;
  - `notes`: pinned to image coordinates; deleting a slide deletes its tiles and notes.
- Schema migrations are numbered steps recorded in `PRAGMA user_version`; a newer schema is refused rather than misread.
- **modernc.org/sqlite v1.62.0**, a pure-Go SQLite (no cgo), so the app stays one binary that cross-compiles.
  - Alternatives:
    - `mattn/go-sqlite3` needs cgo and a C toolchain on Windows;
    - BoltDB/bbolt is a key-value store, with no queries, migrations or joins;
    - files on disk give no atomic writes or index.
  - Pinned at a release more than two weeks old. It raises the module's Go version to 1.26.
- WAL journal, a busy timeout, foreign keys on, and one connection (SQLite has one writer).

### The viewer: OpenSeadragon, vendored (`server/static/vendor/openseadragon/`)

- **OpenSeadragon 5.0.1** (BSD-3), the Deep Zoom viewer used widely in digital pathology.
  - It provides smooth pan and zoom, the tile loading and caching, touch and keyboard support, and a navigator.
  - Vendored unmodified from the npm package with its license, like three.js (ADR-0015).
  - SHA-256: `cd6e4856…7bdb63` (openseadragon.min.js), `634a1392…bb1b1` (LICENSE.txt).
  - It is loaded only when the Inspector opens.
- **The canvas drawer.** OSD 5's default WebGL drawer brightened translucent pixels: low-count ochre turned lemon yellow, and grid lines vanished on white (`docs/FIXES.md`).
- **The navigator is a full-width strip under the slide**: the whole run at a glance, like the macro image of a slide. The default corner box is tiny for a 25:1 image.
- **An overlay canvas** draws the axes (floors, time with steps chosen for about 80 px spacing), dashed what-if markers, the probed point and a passenger's trip. Notes are buttons positioned over the slide, so they can be focused.
- **Probe.** A click (not a drag) asks `GET /api/slides/{acc}/probe?x&y` what happened there. The answer, computed in Go from the scan (`slide.View.At`), covers:
  - the floor's queue then;
  - its peak over the run and its average wait;
  - who was waiting (click one for their trip, `…/passengers/{id}`);
  - the nearest car, with its state, its load and the door cycles before and after, with people in and out.

  JS computes no engine numbers.

## How this maps to a pathology LIS/IMS

| Pathology LIS / IMS | Elevation Engine |
|---|---|
| Accessioned case or slide, immutable once scanned | `RUN-2026-000042`: a scan that never changes, with a content hash checked on load |
| Whole-slide image as a DZI/tiled pyramid | the run rendered as a Deep Zoom pyramid, tiles drawn on demand from the scan and cached |
| Image store plus metadata database | SQLite: slides, a tile cache and notes; numbered schema migrations |
| Vendor-neutral viewer (OpenSeadragon and others) | standard DZI served, opened in vendored OpenSeadragon |
| Macro/label image, slide navigator | thumbnail in the slide list, full-width overview strip |
| Annotations on regions of interest | notes pinned to a moment and floor, kept with the slide |
| Re-scanning must not alter a signed case | the scan is stored, not recomputed; the renderer is versioned in the URL |
| Case → specimen → slide | project → workspace A/B → captured runs |

## Known limitations

- **Annotations:** notes are points, not regions, and there are no users (no author on a note).
- **Rendering:** a slide is up to four hours, the live run's cap. Lines are not anti-aliased (crisp at full resolution, slightly stepped when steep).
- **Probing:** the nearest-car search covers all cars, so at the lobby, where every car is parked, it picks one of them.
- **Not built** (the user chose the viewer and storage over these): case sign-off with amendments, an audit trail, and a FHIR-style export.

## Consequences

- New packages:
  - `slide` (pure);
  - `store` (I/O, like `server` and `main`).
- New dependency: `modernc.org/sqlite` and its runtime modules. The binary grows from 16 to 23 MB (OpenSeadragon is 0.3 MB of that).
- The Inspector tab is shown (it now has content), with a count of slides.
- Tests:
  - `slide`: capture equals the live run, the same run gives the same hash, damaged scans are refused, pyramid geometry and edge tiles, probe counts, labels;
  - `store`: slides, versioned tiles, notes, reopen, cascade delete;
  - `server`: capture over WebSocket, then DZI, tiles with ETag revalidation, an old renderer version, probe, notes, replay to the same hash, and delete; slides off without a store.
- Verified in Chrome at 1500 px and 390 px (iframe), light and dark, with real clicks and no console errors:
  - capture with a stuck car and a fire recall;
  - zoom, the overview strip, a probe on a car and on the lobby, a passenger's trip;
  - a pinned note and jumping to it;
  - Replay in Simulate.
