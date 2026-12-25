# Plan: schema evolution flow with compatibility check and diff preview

Issue: [#77 Add schema evolution flow](https://github.com/jonas-grgt/ktea/issues/77) (the issue has no body or comments, so the
requirements below come from the maintainer's brief for this plan).

Status: proposal, for review. Nothing here is implemented.

## 1. Goal and requirements

Registering a new version of an **existing** subject must not be a blind submit. Before the registry stores it the user must:

1. get feedback on whether the new schema is **valid** and **compatible** (asked of the Schema Registry itself),
2. see the **diff** between the evolved schema and the current (latest registered) schema, as part of the preview step,
3. then explicitly OK (submit) or go back and edit.

Non-goals (this plan): evolving from an arbitrary older version, changing the subject compatibility level, a UI for editing schema
references.

## 2. What exists today (findings)

| Area | Where | Notes |
|---|---|---|
| Register page | `ui/pages/create_schema_page/create_schema_page.go` | `huh` form with Subject input + Schema text area. States `entering` / `creating`. On completion calls `SchemaCreator.CreateSchema(SubjectCreationDetails)`. After success **and after an error** it resets the form (`SchemaCreationErrMsg` -> `m.form = nil`, and `newForm` clears the values), so **the user loses the typed schema when the registry rejects it**. |
| Registration | `sradmin/srclient_sradmin.go` `CreateSchema` / `doCreateSchema` | Goroutine + channels, returns `SchemaCreationStartedMsg`; `AwaitCompletion` yields `SchemaCreatedMsg` / `SchemaCreationErrMsg`. Only AVRO and PROTOBUF are mapped (`details.Type == SchemaTypeProtobuf`, else Avro). No references passed. The new id/version is discarded. Unbuffered channels and no `recover`. |
| Registry client | `sradmin/srclient_sradmin.go` `DefaultSrClient` | Wraps `riferrei/srclient` v0.7.4 and keeps `httpClient` + `url` for endpoints srclient lacks (see `GetSchemaByGuid` in `sradmin/schema_fetcher.go`). `createHttpClient` sets **no `http.Client.Timeout`** (srclient's 5s default is replaced by `srclient.WithClient`). Basic auth via `roundTripperWithAuth`. |
| Interfaces | `sradmin/sradmin.go` | Small role interfaces (`SchemaCreator`, `VersionLister`, `GlobalCompatibilityLister`, ...) aggregated in `Client`. `sradmin/mock.go` has `MockSrAdmin` implementing them. |
| Latest schema | `sradmin/latest_schema_fetcher.go` `GetLatestSchemaBySubject` | Returns `sradmin.Schema{Id, Value, Version, Type, Imports}` (`sradmin/versions_lister.go`). |
| Compatibility | `sradmin/global_compatibility_lister.go` | Only the **global** level is read. No subject level, no check endpoint. srclient v0.7.4 has `IsSchemaCompatible(subject, schema, version, type, refs...) (bool, error)` and `GetCompatibilityLevel(subject, defaultToGlobal)`, but `IsSchemaCompatible` returns only a bool, so it cannot surface the reasons (`?verbose=true`). |
| Details page | `ui/pages/schema_details_page/` | Version chips and a `viewport` of `ui.PrettyPrintJson(schema.Value)`; no way to start an evolution. Pages are reached through `tabs.SrTabNavigator` (`ui/tabs/nav.go`, `ui/tabs/sr_tab/sr_tab.go`, `ui/tabs/mock.go`). |
| Async pattern | `async.Tracker` / `async.ReqID`, `sradmin.SchemaListingStarted` | Stale results are dropped by request id (see `schema_details_page.Update`). Reuse for check results. |
| Notifications | `ui/components/cmdbar` `NotifierCmdBar`, `cmdbar.BindNotificationHandler`, `notifier.Model` | Pages bind a handler per message type (spinner, success, error). |
| Confirm dialog | `ui/components/confirm` (delete in schema details) | Candidate for "discard changes?". |
| Layout | `kontext.ProgramKtx` (`WindowWidth`, `AvailableHeight`), viewport sizing in `schema_details_page.View`, `styles.TextViewPort`, `styles.Form` | Size is re-read on every `View`. |
| JSON formatting | `ui/json.go` (`FormatPayload`, `PrettyPrintJson`), chroma v2.27.0 already a dependency | `FormatPayload` indents with a tab, only when the text contains `{` and `}`, and falls back to the raw text on invalid JSON. |
| Tests | `ui/pages/create_schema_page/create_schema_page_test.go`, `tests/` helpers (`tests.Kontext`, `tests.UpdateKeys`, `tests.Submit`, `tests.Key`, `tests.ExecuteBatchCmd`), `sradmin/sradmin_test.go` (testcontainers compose using `sradmin/docker-compose.yml`), `sradmin/http_client_test.go` (httptest) | Page tests drive `Update`/`View` with a mock; sradmin tests run against a real registry. |
| Conventions | No `docs/plans` or ADR directory (`docs/` only holds `demo/`); user docs live in `README.md`. | This plan lives in `docs/plans/schema-evolution-preview.md`. |

## 3. User flow

Entry points:

* **A. Evolve from the details page**: on a subject's schema details page press a new key (proposal `e`, "Evolve") -> opens the
  evolve page prefilled with the latest version's schema (pretty printed), subject read-only.
* **B. Register page**: when the typed subject already exists the flow is the same as evolution (check + diff). When it does not
  exist the compatibility check is skipped (nothing to be compatible with) but the schema is still previewed (no diff, "new subject" banner).

Both entry points share one **preview model**; only the pre-fill and the subject field differ.

```
 EDIT --(ctrl+s)--> CHECKING --> PREVIEW --(enter/y)--> SUBMITTING --> DONE
   ^                   |            |                        |
   |                   v            | (e / esc)              v
   +------------- CHECK_FAILED <----+----------------- SUBMIT_FAILED
              (error shown, input always kept)
```

1. **EDIT**: schema text area (+ subject input for entry B). No network call per keystroke.
2. **CHECKING**: spinner in the cmdbar ("Checking compatibility"). One command in sradmin:
   1. fetch the latest version (`GET /subjects/{s}/versions/latest`) -> `Base`,
   2. fetch the effective compatibility level and the mode (in parallel with 1, best effort),
   3. ask the registry for compatibility (`POST /compatibility/subjects/{s}/versions/latest?verbose=true`),
   4. return one `EvolutionCheckedMsg`.
3. **PREVIEW** (the step requested in the issue): header with subject, `v<base> -> v<next>`, level, verdict badge; registry
   messages when incompatible; the **diff** latest vs candidate in a scrollable viewport; footer shortcuts.
4. **SUBMITTING**: spinner "Registering schema"; `esc` and `enter` ignored (double-submit guard, same as today's `creating` state).
5. **DONE**: success notification "Schema registered as v<N> (id <id>)".

### Keybindings (declared with `keymap.Define`, like the other pages)

| State | Key | Action |
|---|---|---|
| EDIT | `ctrl+s` | run the check |
| EDIT | `esc` | leave the page (confirm discard when the text differs from the initial value) |
| PREVIEW | `enter` or `y` | submit; only enabled when the verdict is compatible (or level NONE) and the diff is not empty |
| PREVIEW | `e` / `esc` | back to EDIT, input intact |
| PREVIEW | `j/k`, arrows, `pgup/pgdn`, `g/G` | scroll the diff |
| PREVIEW | `r` | re-run the check (after a "base changed" warning) |
| PREVIEW | `tab` | unified <-> side-by-side, stretch goal, only when wide enough |
| SUBMITTING | any | ignored |

`Shortcuts()` becomes state dependent (today it is a static list).

## 4. Schema Registry API

All new calls use `DefaultSrClient.httpClient` + `s.url` (so auth, TLS, proxy apply), in a new `sradmin/schema_evolution.go`, because
srclient cannot return `messages`.

| Purpose | Request | Notes |
|---|---|---|
| Latest registered | `GET /subjects/{subject}/versions/latest` | 404 `error_code` 40401 = subject not found, 40402 = version not found (e.g. all versions soft deleted). Gives `version`, `id`, `schemaType` (absent = AVRO), `schema`, `references`. |
| Effective level | `GET /config/{subject}?defaultToGlobal=true` | `compatibilityLevel`. Older registries ignore the param and 404 (40408) without a subject level: fall back to `GET /config` (`ListGlobalCompatibility` exists). |
| Mode | `GET /mode/{subject}?defaultToGlobal=true` | Best effort. `READONLY` / `READONLY_OVERRIDE` disables submit up front. Failure must not fail the check. |
| Compatibility | `POST /compatibility/subjects/{subject}/versions/latest?verbose=true`, body `{"schema": "<string>", "schemaType": "AVRO\|PROTOBUF\|JSON", "references": [...]}` | `{"is_compatible": bool, "messages": [...]}`. For `*_TRANSITIVE` levels the registry compares against all versions server side, no client loop. |
| Register | `POST /subjects/{subject}/versions` (today `doCreateSchema`) | Returns the id; resulting version is read with a follow-up `GET .../versions/latest`. `normalize` per open question 5. |

`?verbose=true` is Confluent SR 5.5+/6.x. Registries that ignore it (Redpanda, older, other vendors) return only `is_compatible`;
the UI then says "incompatible, the registry gave no details". If a server answers 400/422 to the parameter, retry once without it.

Schema types: AVRO (default when `schemaType` is absent), PROTOBUF, JSON. On evolution the type is **taken from the latest
version**, never guessed from the text, and is not editable (the registry rejects a type change). The base's `references` array
is sent with the candidate unchanged so existing imports keep resolving.

Timeouts: every call gets `context.WithTimeout` (default 15s), because `createHttpClient` has no client timeout.

## 5. Data model

In `sradmin` (no UI types leak into it):

```go
type EvolutionRequest struct {
    Subject string
    Schema  string  // candidate, as typed
    BaseVersion int // version the user started from (0 for new subject)
}

type EvolutionCheck struct {
    Subject            string
    Base               *Schema  // latest at check time, nil for a new subject
    Candidate          string
    Type               string
    Level, LevelSource string   // "NONE".. / "subject" | "global" | "unknown"
    Mode               string   // READWRITE | READONLY | "" if unknown
    Compatible         bool
    CompatibilityKnown bool     // false when skipped (new subject)
    Messages           []string // verbose reasons
    NewSubject         bool
    BaseMoved          bool     // Base.Version != request.BaseVersion
}

type SchemaEvolver interface {
    CheckEvolution(req EvolutionRequest) tea.Msg   // started msg, AwaitCompletion -> EvolutionCheckedMsg | EvolutionCheckErrMsg
    EvolveSchema(req EvolutionRequest) tea.Msg     // re-checks base inside, -> SchemaEvolvedMsg | SchemaEvolutionErrMsg
}
```

Messages follow the existing started/await/result pattern with `async.ReqID`. `SchemaEvolver` is added to `Client` and `MockSrAdmin`
(with injectable funcs like `WithHardDeleteSubjectCallbackFn`). `SchemaCreator` stays for the plain path.

Typed registry errors: new `sradmin.RegistryError{Status, Code int; Message string}` parsed from the registry's
`{"error_code":..,"message":..}` and a `Kind` (`ErrUnreachable`, `ErrAuth`, `ErrForbidden`, `ErrSubjectNotFound`, `ErrInvalidSchema`,
`ErrIncompatible`, `ErrReadOnly`, `ErrTimeout`, `ErrOther`) so the UI never string-matches. srclient errors
(`Error code: 42201, details: ...`) are mapped through the same parser until the register path uses the raw client.

## 6. Diff approach

**Line diff of normalised, pretty-printed schema text.**

* Normalise both sides identically. AVRO/JSON: re-indent with `json.Indent` (2 spaces), which **preserves key order**; do not
  round-trip through `map`, that would sort keys and hide semantically relevant reordering (Avro `fields`). CRLF -> LF, trailing
  whitespace trimmed, BOM stripped, one final newline. PROTOBUF: compared as text with only the whitespace/newline normalisation.
  Add `ui.FormatSchema(text, schemaType)` next to `ui/json.go`; leave `FormatPayload`'s tab output alone, other code uses it.
* Algorithm: Myers line diff producing hunks with 3 lines of context, as a pure function `diff.Lines(a, b string) []Hunk` in a new
  `ui/diff` package. Recommendation: hand-rolled (about 100 lines, no dependency); alternative `github.com/pmezard/go-difflib`
  (unified diffs) or `github.com/sergi/go-diff`.
* Rendering: unified view. `+` green, `-` red, hunk headers `@@ -a,b +c,d @@` and context dimmed. Colours as new `styles` entries
  (`DiffAdded`, `DiffRemoved`, `DiffContext`) next to `styles.TextViewPort`; the `+`/`-` marker is always present so meaning
  survives without colour. No chroma on diff lines (it fights the colours).
* Placement: header + messages take a computed number of lines; the diff gets the rest of `ktx.AvailableHeight` via a
  `bubbles/viewport` resized on every `View` (as `schema_details_page` does), so terminal resize works. Long lines are wrapped at
  `WindowWidth - gutter`, continuation lines keep a blank marker column. Diff is computed in the check command, not in `View`.
* Identical normalised text: "No changes compared to v<N>", submit disabled (scenario 11).
* Side-by-side is a stretch goal, only when `WindowWidth >= 120`.

## 7. Files and layers that change

| Layer | File(s) | Change |
|---|---|---|
| sradmin | new `sradmin/schema_evolution.go`, `sradmin/registry_error.go` | `CheckEvolution`, `EvolveSchema`, raw requests with context timeouts, error classification, `recover` in goroutines, buffered channels |
| sradmin | `sradmin/sradmin.go`, `sradmin/mock.go` | `SchemaEvolver` in `Client`; mock with injectable funcs |
| sradmin | `sradmin/srclient_sradmin.go` | `doCreateSchema` reuses the error classification |
| diff | new `ui/diff/` | pure diff + renderer |
| ui | `ui/json.go` | `FormatSchema` |
| ui | new `ui/pages/evolve_schema_page/` (page, preview, tests) | the state machine |
| ui | `ui/pages/create_schema_page/create_schema_page.go` | keep input on error (stop `m.form = nil` on `SchemaCreationErrMsg`), detect existing subject, hand over to the evolve flow |
| ui | `ui/pages/schema_details_page/schema_details_page.go` | `e` key -> `navigator.ToEvolveSchemaPage(subject)` |
| nav | `ui/tabs/nav.go`, `ui/tabs/mock.go`, `ui/tabs/sr_tab/sr_tab.go` | new navigation method + `ToEvolveSchemaPageCalledMsg` |
| styles | `styles/` | diff styles |
| docs | `README.md` | feature description + keybindings |

## 8. Failure scenarios

Rules: **a typed schema is never discarded by an error**; every failure returns to EDIT (or stays in PREVIEW) with input intact.
Errors show in the cmdbar notifier and, when long (compatibility reasons, parse errors), also in the preview body, not only as a
one-line toast. Detection is by `RegistryError.Kind`, never by string matching.

| # | Scenario | Detection | User-facing behaviour | Test |
|---|---|---|---|---|
| 1 | Registry unreachable (DNS, refused, TLS) during check | `net.Error` / `url.Error` -> `ErrUnreachable` | Back to EDIT, "Schema Registry unreachable at <url>: <reason>"; `ctrl+s` retries; nothing submitted | sradmin: closed httptest server -> `ErrUnreachable`; page: error msg -> EDIT, input unchanged |
| 2 | Timeout during check or submit | `context.DeadlineExceeded` (15s) -> `ErrTimeout` | Check: as 1 with "timed out". **Submit timeout is ambiguous** (the registry may have stored it): message "timed out, the schema may have been registered", then the page re-reads the latest version; if it equals the candidate report success, else a normal failure | httptest handler sleeping past the timeout; page test for the re-read |
| 3 | Hung registry, user wants out | commands carry a cancellable context | `esc` while CHECKING cancels and returns to EDIT; `esc` while SUBMITTING stays disabled (as today), the timeout bounds it | page: esc in CHECKING -> EDIT, late result dropped by `ReqID` |
| 4 | 401 Unauthorized | HTTP 401 -> `ErrAuth` | "Authentication failed, check username/password of the cluster's schema registry"; back to EDIT | httptest 401 |
| 5 | 403 Forbidden / no write permission | HTTP 403 / `error_code` 40301 -> `ErrForbidden` | The check may pass (read-only credentials) while submit is forbidden: submit failure shows "not authorised to register in <subject>", stays in PREVIEW | httptest: check 200, register 403 |
| 6 | Registry or subject in READONLY (or IMPORT) mode | `GET /mode/{s}?defaultToGlobal=true` = READONLY*; register error 42205 or 403 -> `ErrReadOnly` | Badge "READONLY", submit disabled up front with the reason; at submit time the error maps to the same message | integration: `PUT /mode` READONLY then check; page: enter is a no-op |
| 7 | Subject not found (40401) | latest fetch -> `ErrSubjectNotFound` | Entry B: **new subject**: compatibility skipped, preview without diff ("New subject, first version", "not verified by the registry yet"); syntax is validated locally (see 8) and finally by the register call. Entry A (subject deleted while editing): "subject <s> no longer exists", offer to continue as a new subject | httptest 40401 -> `NewSubject`; page: banner shown, no diff |
| 8 | Invalid schema syntax (Avro/JSON/Protobuf) | HTTP 422 `error_code` 42201 -> `ErrInvalidSchema`; the message carries the parser text | Verdict "invalid schema", registry message shown in full (wrapped, scrollable), back to EDIT; **no diff for an invalid schema**. Local pre-checks without a request: empty text, `utf8.ValidString`, and for AVRO/JSON `json.Valid` ("not valid JSON at offset N"). Protobuf has no local parser and relies on the registry | sradmin: bad Avro -> 42201 mapped; page: local JSON error never calls the mock |
| 9 | Incompatible | 200 `is_compatible:false` with `messages` | Preview opens with a red "INCOMPATIBLE with <level>" banner, the registry reasons, and the diff to help fixing it; submit disabled; `e` edits | integration: v1 `{id:string}`, candidate adds a field without default under BACKWARD |
| 10 | Registry ignores `verbose` | `is_compatible:false`, no `messages` | "incompatible, the registry gave no details"; 400/422 on the parameter -> retry once without it | httptest returning only `{"is_compatible":false}` |
| 11 | Candidate identical to latest | normalised texts equal | "No changes compared to v<N>", submit disabled (registering returns the existing id and would produce a misleading "created" toast) | diff unit test; page: enter no-op |
| 12 | Level NONE | level lookup = NONE | Check still runs; banner "level NONE: any valid schema is accepted, compatibility is not verified" | integration: set NONE, breaking change passes |
| 13 | Level lookup fails or unsupported | subject config 404 -> fall back to `/config`; both fail -> level "" | Level shown "unknown"; the verdict still comes from the check endpoint; never blocks the flow | httptest 404 for both |
| 14 | **TOCTOU**: someone registers a version between preview and submit | `EvolveSchema` re-fetches latest right before POST and compares `Version`/`Id` with the previewed base. Not atomic (SR has no compare-and-set): narrows the window, cannot close it | Abort submit, re-run the check, return to PREVIEW with "v<N+1> was registered by someone else; diff and compatibility refreshed"; **user must confirm again**. Never silently submit against a newer base | page+mock: `BaseMoved`; sradmin: second client registers between check and submit |
| 15 | Check passes, submit fails | register returns 409 (race as in 14, or level changed) or 5xx | Stay in PREVIEW, show the registry message; on 409 re-run the check automatically; other errors: `enter` retries | httptest: check 200 true, register 409 |
| 16 | Double submit | page state `SUBMITTING` ignores enter; the command is created once per transition | Second `enter`/`y` ignored. Registering the same schema twice returns the same id anyway | page: two enters -> one `EvolveSchema` call on the mock |
| 17 | References to missing subjects/versions | 422/404 naming the reference | Shown as invalid-schema error naming the missing reference. Base references pass through unchanged, so this only occurs if a reference was removed since | httptest 422 with reference message |
| 18 | Soft-deleted subject or versions | latest -> 40402 (version not found) when all versions are soft deleted | "all versions of <s> were soft deleted; this becomes the next version", compatibility skipped as for a new subject. No `?deleted=true` handling | integration: soft delete then check |
| 19 | Huge schema / diff vs terminal height | line count >> `AvailableHeight` | Diff always inside the viewport; header capped (messages truncated to 8 lines, "N more"); diff computed once in the command, `View` renders only the visible window; input over a cap (1 MiB) rejected up front | test with a 10k-line schema; viewport page-down |
| 20 | Narrow terminal / small height | width < 60 or `AvailableHeight` < 10 | Side-by-side off, lines wrapped, header collapses to one line; below the minimum "terminal too small" instead of a broken layout | page tests with `tests.WithWindowWidth` and a small `ktx.AvailableHeight` |
| 21 | Resize mid-preview | `View` re-reads `ktx` each call | Re-wrap, clamp the scroll offset, do not recompute the diff, only its wrapping | page: View at 120 then 60 columns: no panic, offset clamped |
| 22 | Cancel / back navigation, losing input | `esc` | In PREVIEW `esc` returns to EDIT, not out of the page. In EDIT, if the text differs from the initial value show "Discard changes?" (`ui/components/confirm`). Draft kept in memory for the page lifetime | page: esc in PREVIEW -> EDIT with input; dirty esc -> confirm |
| 23 | Normalisation noise | texts differ only in whitespace, indentation, CRLF | Same formatter both sides; trailing whitespace and CRLF normalised; key order preserved. Banner "differs only in formatting" when the normalised texts are equal but the raw ones are not; the **registered text is the user's text** (open question 5) | diff unit tests: CRLF, tabs vs spaces, trailing spaces |
| 24 | Non-UTF-8, BOM, NBSP, tabs | `utf8.ValidString`, BOM prefix | Invalid UTF-8 rejected locally; BOM stripped for display/comparison and noted; tabs expanded for display only | diff + page tests with BOM, NBSP, invalid bytes |
| 25 | Panic in a command goroutine | `recover` in `CheckEvolution`/`EvolveSchema` goroutines (today's `doCreateSchema` has none and would take the program down; compare 9fd70a5 for the lag fetch) | Converted to an error msg "internal error: ...", page returns to EDIT | sradmin test with a panicking hook |
| 26 | Context cancelled / page left mid-flight | results carry `async.ReqID`; stale ones ignored; `context.Canceled` is not shown as an error | No ghost notifications after leaving the page | page: late `EvolutionCheckedMsg` with an old `ReqID` ignored |
| 27 | Goroutine leaks | existing started/await pattern uses unbuffered channels; if nobody awaits, the sender blocks forever | New code uses buffered channels (cap 1) and a ctx so goroutines always exit | sradmin test comparing `runtime.NumGoroutine` before/after |
| 28 | Schema type mismatch | registry rejects a type change | Type fixed from the base and shown in the header; no type selector on evolution | page: type shown, no selector |
| 29 | Repeated `ctrl+s` | state CHECKING + `ReqID` | Further `ctrl+s` ignored; only the latest `ReqID` applied | page test |
| 30 | Proxy/HTML error bodies, 502/503/504 | non-JSON body | "Schema Registry returned 502 (bad gateway)", body truncated to 300 chars, never rendered raw | httptest returning HTML 502 |

## 9. Testing strategy

* **Unit (no I/O)**: `ui/diff` (hunks, context, equal inputs, CRLF, BOM, empty side, 10k lines), `ui.FormatSchema`, registry
  response parsing and `RegistryError` classification via `httptest` (style of `sradmin/http_client_test.go`) for every row of section 8.
* **TUI model tests** in `ui/pages/evolve_schema_page/*_test.go` with the repo helpers (`tests.Kontext`, `tests.UpdateKeys`,
  `tests.Key`, `tests.Submit`, `tests.ExecuteBatchCmd`, `tabs.NewMockSrTabNavigator`) and `sradmin.NewMock` with injected funcs: each
  state transition, keys and shortcut list per state, `View` containing verdict and `+`/`-` markers, resize. Extend
  `create_schema_page_test.go` for "input kept after error".
* **Integration** in `sradmin` against the registry `TestMain` already starts (`sradmin/docker-compose.yml`): compatible,
  incompatible (messages present), NONE, new subject, soft-deleted subject, READONLY, invalid Avro (42201), identical schema, TOCTOU
  (second client registers between check and submit), Protobuf evolution.
* **Snapshot-style** checks of the rendered preview at 80x24 and 140x40 with ANSI stripped (`ansi.Strip`).
* Everything except the integration tests runs without docker.

## 10. Documentation

* `README.md`: section "Evolving a schema" in the schema registry part: flow, preview, diff, keybindings, behaviour when
  incompatible, READONLY registries, new-subject case; state that the compatibility verdict comes from the registry and depends on the effective level.
* Verify new keys show up in the in-app help (`ui/components/help`).
* Remove this plan, or reduce it to a design note, when the feature ships.

## 11. Suggested breakdown into PRs

1. `fix/refactor`: typed registry errors, per-request timeout/context, `recover`, buffered channels in `sradmin`; stop wiping the
   register form on error. Independently valuable. Tests: httptest classification, page "input kept".
2. `feat`: `sradmin` evolution API (`CheckEvolution`, `EvolveSchema`, level, mode, latest) + mock + integration tests. No UI.
3. `feat`: `ui/diff` + `ui.FormatSchema` + styles; pure and fully unit tested.
4. `feat`: evolve page EDIT -> CHECKING -> PREVIEW -> SUBMIT with all failure states; `e` from the details page. Feature visible here.
5. `feat`: register page hands over to the evolve flow for existing subjects; new-subject preview.
6. `docs`: README, polish (side-by-side, message wrapping), remove this plan.

## 12. Open questions for the maintainer (with recommended default)

1. **Entry point**: evolve only from the details page, or also detect an existing subject in the Register form?
   Default: both, sharing one preview.
2. **Is the check mandatory?** If the compatibility endpoint is unavailable (404/405/501 on some compatible servers), may the user
   submit unchecked? Default: yes, with a "not verified" banner and an extra confirm.
3. **Force submit when incompatible?** The registry would reject it (409) anyway. Default: no force; show reasons and block.
4. **Diff implementation**: hand-rolled Myers vs `go-difflib`/`go-diff`. Default: hand-rolled, no new dependency.
5. **`normalize=true` at registration**, or send the user's exact text? Default: exact text, show the "formatting only" banner.
6. **After success**: stay with the new version as base, or go back to the details page? Default: back to the details page, refreshed.
7. **References**: pass the base's through unchanged only, or allow editing? Default: pass through only.
8. **Draft persistence** beyond the page lifetime? Default: in memory for the page lifetime only.
9. **JSON Schema**: the app maps only AVRO and PROTOBUF today (`doCreateSchema`). Support it on evolution (the type comes from the
   base)? Default: yes for evolution, with the local `json.Valid` pre-check.
10. **Base other than latest** (evolving from v3 while v5 exists)? Default: no, always latest.
11. **Timeouts**: 15s per request for all sradmin calls (PR 1)? Default: yes, as a constant.
12. **Keys**: `e` evolve, `ctrl+s` check, `enter`/`y` confirm. Any conflict with planned keymaps? Default: as proposed.

## 13. Risks

* **TOCTOU cannot be eliminated**: no compare-and-set in the registry. We re-check right before submit and rely on the registry's
  own enforcement at registration as the final authority; the preview is advisory.
* **Submit timeout ambiguity** (scenario 2) needs the re-read step, otherwise users may re-submit (harmless: same schema, same id, but confusing).
* **srclient limits**: `IsSchemaCompatible` has no messages and `WithClient` drops its default timeout. The new calls bypass srclient
  with raw HTTP that must track registry behaviour across vendors (Confluent, Redpanda, Karapace, Apicurio); mitigated by tolerant
  parsing and the "no details" fallback.
* **Protobuf**: no local parser, so syntax feedback depends on the registry; line diffs of protobuf can be noisy after reordering.
* **Diff quality**: semantically equal schemas written differently (`"string"` vs `{"type":"string"}`) still diff; the registry
  check is the authority.
* **Scope creep** into reference editing, mode management, level changes; deliberately excluded.
* **Empty issue**: #77 has no description, so the maintainer should confirm section 1 and the open questions before implementation.
