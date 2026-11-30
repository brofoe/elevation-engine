# ADR-0002: UI delivery — Go server streaming over WebSocket

- Status: Accepted
- Date: 2026-11-30

## Context

The UI must be Go-heavy where it doesn't hurt functionality and needs live animation, a metrics dashboard, an inspector, and live what-if injection. Monte Carlo runs for the recommender should be parallel.

## Options considered

- **Go server + WebSocket.** One binary embeds the static UI, runs the engine, and streams state. A thin JS canvas layer draws it.
- **Engine compiled to WASM.** Runs as a static page with no server; WASM in the browser is effectively single-threaded, so parallel Monte Carlo is lost there.
- **Server now, WASM as a stretch goal.**

## Decision

Go server + WebSocket. WASM is out of scope unless revisited.

## Consequences

- Single binary to build and hand off; the engine stays pure and is shared by CLI, server, and tests.
- Monte Carlo uses goroutines on the server.
- A WebSocket library may be needed (the standard library has no WebSocket server); the choice will be recorded when made.
- Running the tool requires starting the binary rather than opening a static file.
