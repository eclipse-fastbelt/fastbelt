# Step 8 – Documentation and wrap-up

Read `TASK.md` (section "Summary") first.

## Work

1. `pluginapi/doc.go`:
   - code snippets use getters and `collections.List` (`artifacts.TokenTypes().Values()`, `OutputDir()`, …);
   - section "Read-only, shared artifacts": read-only is now enforced by the types (interfaces, sealed,
     `collections.List`), no longer only by contract; still shared between plugins;
   - identity section: same element ⇒ same interface value, comparable and usable as map keys;
     `TokenTypes().At(i).Index() == i`;
   - sealing: all interfaces are sealed, type switches are safe in any order, seal types are not for plugins;
   - testing plugins with `pluginapi/plugintest`;
   - remove the `astinit` paragraph from "Package layering"; layering diagram unchanged.
2. Package docs of `pluginapi/tokens`, `pluginapi/ast` (union getters, type switches on interfaces),
   `pluginapi/types`, `plugins`.
3. Update the runnable `Example` in `pluginapi/example_test.go`.
4. Add `pluginapi/plugintest/doc.go` to the list in `AGENTS.md` (if a separate doc file is created).
5. Final check: `go vet ./...`, `go test ./...`, linter per `CONTRIBUTING.md`.
6. Delete `TASK.md` and `tasks/` in a final commit (as done for the previous plugin-system tasks).
