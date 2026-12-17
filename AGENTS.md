- Go module: `github.com/juanmarin-co/swa`.
- Use [Sobek](https://github.com/grafana/sobek)’s Go API to expose Web APIs to JavaScript.
- See [k6’s `internal/js`](https://github.com/grafana/k6/tree/master/internal/js) for examples of APIs already implemented on top of Sobek.
- Use [Web Platform Tests (WPT)](https://github.com/web-platform-tests/wpt) as the reference for Web API conformance.
- Consult [Go Project Layout](https://github.com/golang-standards/project-layout) for repository layout guidance.
- Add tests alongside new APIs. Run `go test ./...` once Go packages exist.

## Agent skills

- **Issue tracker:** GitHub Issues. See `docs/agents/issue-tracker.md`.
- **Triage labels:** Default Matt Pocock labels. See `docs/agents/triage-labels.md`.
- **Domain docs:** Single-context layout. See `docs/agents/domain.md`.
