package cli

func helpMarkdown(topic string) string {
	switch topic {
	case "lookup":
		return `# policy lookup

## Purpose

Look up a policy by category.

## When to use

Before deciding whether to copy or skip a local asset.

## When not to use

Do not use to mutate policies; use upsert.

## Preconditions

None. Works with an empty store.

## Input and output

Flags: --category (required), --root (optional).
Success JSON: {"ok":true,"found":bool,"category":"...","policy":{...}}.

## Exit codes

0 success
1 business error
2 usage error

## Read next

policy help upsert
`
	case "upsert":
		return `# policy upsert

## Purpose

Insert or update a policy for a category.

## When to use

After the user confirms next-time action (ask/auto_copy/skip).

## When not to use

Do not use for append-only history; use the audit CLI.

## Preconditions

--category and --action are required. action is ask|auto_copy|skip.

## Input and output

Flags: --category, --path-glob, --action, --reason, --root.
Success JSON: {"ok":true,"policy":{...}}.

## Exit codes

0 success
1 business error
2 usage error

## Read next

policy help lookup
`
	default:
		return `# policy

## Purpose

Gate for the policy knowledge DB (next-time rules).

## When to use

When looking up or updating ask/auto_copy/skip policies by category.

## When not to use

Do not run close orchestration (pull, cp, restart, tt close).

## Preconditions

None for help. Domain commands may use --root.

## Input and output

Commands: help, lookup, upsert, list, status, distill, dump, merge, pack.
Success is one JSON object on stdout. Help is Markdown.

## Exit codes

0 success
1 business error
2 usage error

## Read next

policy help lookup
policy help upsert
`
	}
}
