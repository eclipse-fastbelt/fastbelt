# Step 7 – `pluginapi/plugintest`

Read `TASK.md` (section "Summary") first.

## Goal

Plugin authors can obtain real `BuildArtifacts` in unit tests (artifacts cannot be built by hand any more).

## Work

1. New package `pluginapi/plugintest` with
   ```go
   func Build(t testing.TB, files map[string]string, languages ...cmd.Language) pluginapi.BuildArtifacts
   ```
   - writes `files` (file name → grammar text) into `t.TempDir()`;
   - runs a full `cmd.BuildContext` build (generated Go files included, output into a temp dir) with a recording
     plugin and returns the artifacts it received;
   - fails the test via `t.Fatal` on any error.
   Decide and document the package name used for the generated code and the default language if `languages` is
   empty (if a default is sensible at all).
2. Package doc with a short usage example.

## Tests

- Builds a small inline grammar; asserts languages, a token type and a rule are present.
- `OutputDir()` contains the generated Go files.
- An invalid grammar makes the helper fail the test (use a fake `testing.TB` to observe it).
