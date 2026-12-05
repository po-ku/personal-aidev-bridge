# Shared Libraries

This directory contains reusable libraries shared across features.

Place language-specific library packages here:

```
libs/
  go/         # Shared Go packages
  python/     # Shared Python modules
```

Go packages:

- `go/codingagent/cursor`: Cursor Headless CLI adapter for arctic-tern (registers `cursor` via `init()`; skipped when the CLI is not on PATH).
