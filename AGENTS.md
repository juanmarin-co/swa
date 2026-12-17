SWA (`github.com/juanmarin-co/swa`) brings Web APIs to Go applications that embed [Sobek](https://github.com/grafana/sobek). Each API should be independently installable in an existing runtime and usable from both Go and JavaScript.

## Implementing Web APIs

Give each public API its own package under `pkg/` and keep shared implementation details under `internal/`. Consult [Go Project Layout](https://github.com/golang-standards/project-layout) when extending the repository structure.

Prefer Sobek’s Go API for both Web APIs and the test harness. See [k6’s `internal/js`](https://github.com/grafana/k6/tree/master/internal/js) for examples. When JavaScript is necessary, embed a separate `.js` file with `go:embed`. Reserve inline JavaScript for Go unit tests.

## Code style

Apply all of the following conventions to new code and to existing code you touch, even when surrounding code follows older patterns.

Organize each file from overview to detail. Start with shared constants and types, then show the public API and how it coordinates the work. Put private helpers last.

Keep related statements together and use blank lines to separate independent steps, including after control-flow blocks and before returns or errors that follow other work.

Use `if` and `else` instead of ternary operators, and always use braces around control-flow bodies, even for a single statement.

## Testing and conformance

Add tests alongside each API and run `go test ./...`. Use [Web Platform Tests (WPT)](https://github.com/web-platform-tests/wpt) as the reference for browser behavior. Run the pinned tests through `internal/wpt` and refresh them with `scripts/update-wpt.sh`. Never edit upstream sources.

Record known conformance gaps in the package’s Go tests using `wpt.Expectation`. Explain why each case fails and keep it running so unexpected passes and regressions surface during testing.

## Documentation and workflow

Keep `README.md` focused on what users can do with SWA and how to get started. Put technical guidance in `AGENTS.md`. Write both from the top down, using concise, connected paragraphs and concrete examples rather than lists.

Before making changes, read the [glossary](GLOSSARY.md) and any relevant decisions in `docs/adr/`. Follow the [domain documentation guide](docs/agents/domain.md) when recording new terms or decisions.

Use `gh` to manage [GitHub Issues](docs/agents/issue-tracker.md) and follow the project’s [triage labels](docs/agents/triage-labels.md).
