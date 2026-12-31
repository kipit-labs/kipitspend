# kipitspend

Design doc: `docs/design.md` — read before architectural changes. Roadmap in "Build order". The UI as drawn:
`docs/mockups/features.html` (open in a browser; its emoji stand for lucide icons).

## Rules
- ONE process with one SQLite file, and the photos of receipts as files beside it or in an optional S3 bucket
  (`domain.PictureStore`): no Postgres/Redis/worker containers for its own state. No Node at runtime.
- Money is integers in minor units plus an ISO 4217 code, everywhere: Go, SQL, JSON, TypeScript. Never a float, never
  `parseFloat` or `Number(string)` on an amount. Parsing, formatting, converting and splitting happen only in
  `internal/money` and `web/src/lib/money`, which share test vectors (`internal/money/testdata/vectors.json`).
- Dates are calendar dates (`YYYY-MM-DD`) in the person's time zone; times (created, updated) are UTC.
- Privacy: money belongs to a space (`docs/design.md`, Spaces). A route of a space resolves the caller's
  `domain.Access` first (`spaces.Service.Access`, in `inSpace`); every use case takes it, and every repository method
  that reads or writes money takes the space's id (the person's id for their payment methods, mappings and rates).
  A space you aren't a member of is `404 not_found`, admins included; no admin route lists or reads money. In a
  shared space the use case checks the role (`Access.Can`: viewer reads, editor writes money, owner runs the space)
  before it reads its input: `403 forbidden_role`. A personal space's own writes (plain entries, import) are
  `409 shared_space_entry` in a shared one. The one exception: a shared space's link (read-only, that space only,
  until it expires or is revoked).
- Small is the point: RAM budgets are in `docs/design.md` (Memory budgets). No dependency for a few lines, Go or web
  (the CSV parser and money formatting are our own code).
- Clean architecture, dependencies point inward: `internal/domain` (entities, ports, coded errors, rules several use
  cases share) has no framework imports; `internal/usecase/<area>` holds the logic, one `Service` per area; the
  accounts (sign-in, sessions, passkeys, second factors, invites, members, audit, the mailer, hashing and key sealing)
  come from `github.com/kipit-labs/kipitid/accounts`, mounted with `accountshttp`, and `usecase/users` holds only
  kipitspend's own profile rules; `internal/infrastructure` the adapters (SQLite, kipitid's people sync);
  `internal/delivery/http` the handlers, `internal/delivery/mcp` the agents' tools. Wiring only in
  `cmd/kipitspend/main.go` (`wire()`). Handlers never touch SQL. depguard in `.golangci.yml` enforces it: never
  `//nolint` it, fix the dependency.
- AI agents reach the app through `/mcp` alone (`internal/delivery/mcp`): thin tools over the use cases, resolving
  `domain.Access` first like a route. A tool that writes needs the `write` scope; none deletes or touches accounts,
  members or admin. Letting agents in is the accounts module's.
- Interfaces only where the code meets the outside (database, password hashing, mail, clock), declared as ports in
  `domain`. A use case that needs another takes its `*Service`: no interface for code with one implementation inside
  the app.
- Files stay under 500 lines (revive, oxlint); split by concern, not by size.
- Persistence only through the `domain` repositories, all implemented by `sqlite.Store`, which maps its own bun models
  (`models.go`) to the entities; keep SQL portable. STRICT tables, TEXT ULID ids (`internal/ids`), times as UTC TEXT,
  goose migrations in `internal/infrastructure/sqlite/migrations` (never edit a released one, add the next).
- User-facing errors are `domain.Error` values with a stable `code` (`domain.Coded(...)`, declared by the use case that
  returns them, or in `domain` when several do); the API adds its own in `apiCodes`
  (`internal/delivery/http/api.go`). Every code of kipitspend's needs `errors.<code>` in both
  `web/src/locales/en.json` and `fr.json` — a Go test fails otherwise; the accounts module's codes are translated by
  `@kipit-labs/accounts`.
- Every UI string goes through i18next, in both catalogs. French plurals need `_one`, `_many` and `_other`; the vitest
  catalog test fails on a missing key or a variable mismatch. Amounts and dates are formatted with `Intl` in the
  person's language.
- UI primitives come from `@kipit-labs/kipitidy`, imported per file (`@kipit-labs/kipitidy/button`). Kit first: a
  component any app could use goes into the kipitidy repo (change, release, bump here), not into `web/src`. Icons are
  `lucide-react`; categories pick from the app's lucide list. No emoji in the UI.
- Web pages and the logic only they use live in `web/src/features/<area>/`; `web/src/lib` holds what several features
  share (API client, errors, money, dates, CSV).
- PWA for phones and desktops alike: every screen is designed for both (phone 390×844, desktop from 1024 px: the
  layouts of `docs/design.md` Screens). Theme via kipitidy's `theme.css`; the only overrides are the lime `--primary`
  and `--sidebar-primary` (kipitspend's kipit-labs colour, slot 6) in `web/src/index.css`. Connected, kipitid's theme may
  replace them (`features/layout/Theme.tsx`): a colour comes from a token, never from a lime written in a component.
- Account pages (sign-in, sign-up, account, sessions, passkeys, second factors, members, invites, audit log) come from
  `@kipit-labs/accounts`. Don't rebuild one in `web/src`: change the package in the kipitid repo.
- Connected to kipitid, its sync is the only writer of what kipitid owns: a linked account's name and language, bans,
  sign-outs, deletions. Deleting an account deletes all its money data in the same transaction.
- Sign-up is invite-only unless the hoster sets `KIPITSPEND_REGISTRATION_ENABLED`. The first account always needs the
  setup token.

- The website's demo is this server built for WebAssembly (`cmd/kipitspend/demo_js.go`, `web/src/demo`): everything `wire()`
  reaches must build with `GOOS=js GOARCH=wasm` (`make demo`). Never fake a route for it: its made-up money goes in
  through the API (`web/src/demo/seed.ts`).

## Testing
The tests are the safety net that lets agents change code: a change is done when `make cover`, `make e2e` and
`make lint` pass, run, not assumed. Five layers, each one required for what it covers:

| Layer | Where | Covers |
|---|---|---|
| Unit | `internal/usecase/*/*_test.go`; `internal/domain`; `internal/money` (property tests) | business rules, money, edge cases |
| Adapter integration | `internal/infrastructure/sqlite/*_test.go` (real SQLite, `accountstest.Run`) | SQL |
| HTTP contract | `internal/delivery/http/*_test.go` (on the real SQLite store), `cmd/kipitspend/routes_test.go` (`routeAccess`) | status and error codes, cookies, who may call each route, owner-only data |
| API end to end | `cmd/kipitspend/journey*_test.go`: the real `wire()` over HTTP on SQLite | user journeys across every layer |
| UI end to end | `web/e2e/*.e2e.ts` (Playwright): the real binary on a fresh database, WebKit at iPhone size and desktop Chromium | user journeys in a browser, both layouts, uncaught page errors |

- A new route goes into `routeAccess`, a space's with the least role it needs (`TestSpaceRoutesByRole`), and its test
  checks that a second account gets `404` on the first one's data;
  a new user-facing flow adds or extends a journey in both end-to-end suites (API, and UI for what users tap).
- UI tests find elements by role and label, as users and screen readers do, never by CSS class or test id: an element
  a test cannot find by name is an accessibility bug. They wait on state or responses, never on timeouts. Any
  uncaught page error fails the test (`e2e/fixtures.ts`). Each test joins with its own account through an invite;
  each run starts on a fresh database.
- Write the test first and watch it fail for the right reason: a test that never failed proves nothing. For a bug,
  the failing test is the reproduction.
- Never weaken, skip or delete a test, add `//nolint`, or lower `COVERAGE_FLOOR` to get green. If a test is wrong,
  fix it in its own commit and say why in the PR.
- A refactor keeps the end-to-end, route and handler tests unchanged: editing one means behavior changed, and the
  PR says so.
- Tests are deterministic: no sleeps, no real network; dates through the `domain.Clock` port.
- `COVERAGE_FLOOR` only goes up: raise it when coverage does.
- Frontend logic gets vitest tests next to it.
- A new test runs repeated before it is trusted: `make e2e ARGS="--repeat-each 5"`. A flaky test is a bug, never
  retried away (`retries: 0`).

## Commands
`make dev-api` / `make dev-web` / `make demo` / `make e2e-demo` / `make test` / `make cover` / `make e2e` / `make lint` / `make build` / `make docker`.
`go:embed` needs `web/dist`; make targets stub it via `ui-stub`. Run oxlint with `--threads 1` if it runs out of
memory.
