# Rules for agents

- `docs/GLOSSARY.md` is the vocabulary of this project: `pm:` keys, generated from comments with `go generate ./...`. The chapters are in `glossary.json`.
- Use a key in issues, pull requests and discussions if there is one for what you mean, and point at it with `ref:<key>` in comments.
- New term? Define it once, next to what implements it, and use `ref:` everywhere else. `go test ./internal/...` fails if the glossary is out of date or a reference is broken.
- In Markdown, put the `ref:` in an invisible comment: `<!-- ref:<key> -->`.
- `internal/glossary` is a copy. Do not change it here.
