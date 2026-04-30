---
name: naming
description: >-
  How to choose idiomatic Go names for outer shadowed variables and build the renames map for the ScopeGuard shadow
  tool.
---

# Naming shadowed variables

The `shadow` tool renames the **outer** (first-declared) variable; the one with wider scope that is still used after the
shadow. The inner declaration keeps its short name.

## Choosing names

**Ask: why is this value still in scope?** Name the outer variable after the answer: after the role it plays across the
shadow, not after the call that first produced it (the inner variable already owns that).

- **Errors**: Disambiguate with `Err`-suffixed camelCase describing the context or purpose (`setupErr`, `encodeErr`,
  `cleanupErr`). Avoid source-based names like `marshalErr`.

- **Other variables**: name by role: `result`, `total`, `prev`, `first`.

Always pass `renames`. The fallback numeric suffixes (`err_1`, `err_2`) are not idiomatic Go.

## How `renames` works

Every function receives an individual rename list. `{"B.process": {"err": ["setupErr", "encodeErr"]}}` renames the first
outer `err` in each function to `setupErr` and the second to `encodeErr` in method "process" of struct "B".

## Recommended workflow

1. **Preview first.** Call `shadow` without `write` (preview is the default) and without `renames` on the function to
   see which variables will be renamed and in what order.
2. **Read the function** to understand why the outer variable is still in scope.
3. **Write.** Call `shadow` with `functions`, `renames`, and `write: true`:

   ```json
   { "dir": "...", "functions": ["B.process"], "renames": { "B.process": { "err": ["encodeErr"] } }, "write": true }
   ```

4. Repeat for each function with shadow issues.
