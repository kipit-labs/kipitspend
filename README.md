<p align="center"><img src="web/public/icon.svg" alt="" width="96"></p>

<h1 align="center">kipitspend</h1>

<p align="center">
  <b>Self-hosted money tracker that stays small.</b><br>
  What goes out, what comes in, where the month went: from a phone or a desktop.
</p>

<p align="center">
  <a href="https://kipit-labs.github.io/kipitspend/">Website</a> ·
  <a href="https://kipit-labs.github.io/kipitspend/demo/">Demo</a> ·
  <a href="#quick-start">Quick start</a> ·
  <a href="docs/design.md">Design</a>
</p>

One Go binary with SQLite and the React app embedded, installed as a PWA on phones and desktops. Each person's money
is theirs alone: no admin page lists or reads it. Invite-only unless you open registration, English and French.
Part of [kipit-labs](https://github.com/kipit-labs).

- **Entries**: expenses and income in any currency, converted to your home one at the [day's rate](#exchange-rates) or
  yours, which is kept. Categories, payment methods, and recurring entries made on their dates.
- **Category rules**: a note containing "market" goes to Groceries, as you type and on import; past entries move only when
  you pick them.
- **Receipts**: attach up to five photos to an entry, seen by those who see the entry. Where and when they were taken is removed
  before they are kept, on your disk or in [S3](#receipts).
  The app reads the total and date on it when you ask, on your own device: the photo is sent to no one for that. The
  text it read is kept with the photo, to see, copy and search; the articles in it are a list you can correct, checked against the total.
- **The month**: what came in, what went out and what is left, by category, against monthly budgets.
- **The year**: the same by month and by category, against the year before.
- **Shared spaces** for a couple, a flat or a trip: who paid, who owes whom, rules for how costs are shared, and
  read-only links for people without an account.
- **Offline**: add an entry with no signal; it waits on the phone and is sent when the connection is back.
- **CSV import and export**: columns remembered per bank, duplicates skipped, categories guessed from your rules, then your past notes.
- **AI agents** read and add entries over [MCP](#ai-agents), once you let them in.

[docs/design.md](docs/design.md) explains the choices and lists what is left for later.

## Screenshots

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/desktop-dark.png">
  <img alt="The overview on desktop: the month's income, spending, what is left and the budget left, six months of bars, spending by category against its budgets, what comes up and the latest entries" src="docs/screenshots/desktop-light.png">
</picture>

<table>
  <tr>
    <td width="25%"><picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/overview-dark.png">
  <img alt="The overview on a phone: income, spent with the change on the month before, left, and the budget left" src="docs/screenshots/overview-light.png">
</picture></td>
    <td width="25%"><picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/activity-dark.png">
  <img alt="The month's entries by day, with filters by kind and category and a search of the notes" src="docs/screenshots/activity-light.png">
</picture></td>
    <td width="25%"><picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/budgets-dark.png">
  <img alt="Budgets: all spending with what is left a day, Food over its limit, Groceries under" src="docs/screenshots/budgets-light.png">
</picture></td>
    <td width="25%"><picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/recurring-dark.png">
  <img alt="Recurring entries: rent and a subscription, each with its next date and a switch to pause it" src="docs/screenshots/recurring-light.png">
</picture></td>
  </tr>
  <tr>
    <td align="center"><sub>The month at a glance</sub></td>
    <td align="center"><sub>Every entry, by day</sub></td>
    <td align="center"><sub>Budgets, and what is left a day</sub></td>
    <td align="center"><sub>Rent and subscriptions, made on their dates</sub></td>
  </tr>
</table>

## Quick start

```sh
docker compose up --build
docker compose logs kipitspend | grep setup_token
```

Open http://localhost:8080, paste the setup token and create the admin account. Admin pages need a second factor:
set `KIPITSPEND_SECRET_KEY` for authenticator apps, or use a passkey. Invite people from **Admin › People**:
each invite is a link that works once, for 7 days. Set `KIPITSPEND_REGISTRATION_ENABLED=true` to let anyone sign up.

Signed out, `/` is a home page in English or French, prerendered at build time (`web/src/home`), with the links to sign
up only while registration is open; signed in, it is the app. `/robots.txt` and `/sitemap.xml` go by
`KIPITSPEND_APP_URL`.
The [website](https://kipit-labs.github.io/kipitspend/) is the same page without the ways to sign in, published from `main` (`web/scripts/pages.mjs`).
Its [demo](https://kipit-labs.github.io/kipitspend/demo/) is this same server built for WebAssembly (`make demo`), running in the visitor's
tab on an in-memory database with made-up money (`web/src/demo`): nothing leaves the browser, and a reload starts it over. `make e2e-demo` checks it.

For development, run `make dev-api` and `make dev-web` side by side, then open http://localhost:5173 (Vite proxies
`/api`, `/mcp` and `/.well-known` to the Go server on :8080; the home page is at `/home.html` there). The setup token is in the `make dev-api` output.

## AI agents

kipitspend is an [MCP](https://modelcontextprotocol.io) server at `<APP_URL>/mcp`: an AI agent can read your money and
add entries, once you let it in by signing in. No token to copy.

```sh
claude mcp add --transport http kipitspend https://spend.example.com/mcp
```

Then run `/mcp` in Claude Code and pick kipitspend: your browser opens, you sign in if you aren't, and choose whether
it may read, add, or both. Your account's page lists the agents connected and disconnects them; one not used for 30 days, or a new
password, disconnects them too. An agent reaches only what you can (your personal space, and shared ones in your role)
and can't delete anything, nor change more than the tools below say. The agent must describe itself by a client ID metadata document, as Claude Code
does.

| Tool | Needs | Does |
|---|---|---|
| `list_spaces` | read | Your spaces. |
| `get_space` | read | A space's categories, your payment methods, and a shared one's members and rules, with their ids. |
| `month_overview` | read | A month's income and spending, by category, with the budgets and the five months before. |
| `year_overview` | read | A year's income and spending, by month and by category, against the year before. |
| `search_entries` | read | Entries by month, kind, category or note, with their totals. |
| `get_balances` | read | A shared space's balances and what would settle it. |
| `list_recurring` | read | A space's recurring entries: how often, the next date, paused or not. |
| `add_entry` | write | Adds an expense or an income to your personal space. |
| `add_shared_entry` | write | Adds an expense, a put-in or a transfer to a shared space. |
| `add_recurring` | write | Adds a recurring entry to your personal space or a shared one, and makes those due by today. |
| `pause_recurring` | write | Pauses a recurring entry, or resumes it. |
| `set_budget` | write | Sets a monthly limit, on a category or on all spending. |
| `add_category` | write | Adds a category to a space. |
| `update_entry` | write | Changes an entry of your personal space. |
| `update_shared_entry` | write | Changes an entry of a shared space. |

## Other kipit apps

Connected to kipitid, a kipit app such as kipitogether can show a shared space's money and add an expense to it, once an
admin lets it at kipitid (Sign-in › Manage apps › "Use other apps": *See*, or *See and change*). It asks with a pass,
signed by kipitid for one person, kipitspend and 5 minutes, and gets no more than that person could see or do here: a space they
aren't in is `404`, a viewer adds nothing, someone banned is refused. The log says which app added an expense.

## Configuration

Environment variables, all optional:

| Variable | Default | What |
|---|---|---|
| `KIPITSPEND_ADDR` | `:8080` | Listen address for the app and API. |
| `KIPITSPEND_DATA_DIR` | `/data` | Holds `kipitspend.db` and `receipts/`, the photos of receipts. Local disk only, never NFS/SMB. [Back up](#backups) both. |
| `KIPITSPEND_S3_ENDPOINT` | none | An S3-compatible server (Garage, RustFS, MinIO, R2, AWS…), e.g. `http://garage:3900`: the photos of receipts are then kept there, not in the data directory. See [Receipts](#receipts). |
| `KIPITSPEND_S3_BUCKET`, `KIPITSPEND_S3_REGION` | `kipitspend`, `us-east-1` | The bucket, which kipitspend doesn't create: keep it private. The region must be the server's own (`garage` for a default Garage). |
| `KIPITSPEND_S3_ACCESS_KEY_ID`, `KIPITSPEND_S3_SECRET_ACCESS_KEY` | none | Required with an endpoint; they need to put, get and delete objects under `receipts/`, nothing else. |
| `KIPITSPEND_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error`. |
| `KIPITSPEND_APP_URL` | `http://localhost:<port>` | Public URL, used in invite links and the home page's link previews. Passkeys are bound to its host name: they need HTTPS (or localhost). |
| `KIPITSPEND_COOKIE_SECURE` | `true` with an `https://` app URL | Secure `__Host-` session cookie and HSTS. Set `false` only to test over plain HTTP. |
| `KIPITSPEND_REGISTRATION_ENABLED` | `false` | `true` lets anyone create an account once the admin exists; invites work either way. |
| `KIPITSPEND_SETUP_TOKEN` | random | Token required to create the first admin, instead of the one printed in the logs. |
| `KIPITSPEND_SECRET_KEY` | none | Any long random string, sealing the authenticator apps' keys in the database. Keep it: changing it breaks the authenticator apps turned on. |
| `KIPITSPEND_ADMIN_MFA` | `true` | `false` lets admins without a second factor use the admin pages; admins with one still pass it. Logged at start. Weaker: the password of an admin without one is then all an attacker needs. Signing in with kipitid, `KIPITID_ADMIN_MFA` there says whether an admin without one is an admin here at all, so the stricter of the two holds. |
| `KIPITSPEND_AUDIT_RETENTION_DAYS` | `365` | How many days the audit log is kept. Older events are deleted for good, once a day, but each account's last sign-in. `0` keeps it for ever. `leave-kipitid` follows it too: run it with the same setting. |
| `KIPITSPEND_REAL_IP_HEADER` | none | Header a reverse proxy puts the client IP in (`CF-Connecting-IP`, `X-Forwarded-For`). Needs `KIPITSPEND_TRUSTED_PROXIES`. |
| `KIPITSPEND_TRUSTED_PROXIES` | none | Comma-separated CIDRs or IPs allowed to set that header. |
| `KIPITSPEND_SMTP_HOST` | none | The SMTP server: invites are emailed, "Forgot password?" mails a reset link, and a new email address is confirmed by a link sent to it. Unset, no email at all: a new address is taken at once. |
| `KIPITSPEND_SMTP_PORT`, `KIPITSPEND_SMTP_SECURITY` | `587`, `starttls` | `starttls`, `tls` or `none` (a relay on the same network, never with a password). |
| `KIPITSPEND_SMTP_USERNAME`, `KIPITSPEND_SMTP_PASSWORD` | none | The sign-in, if the server wants one. |
| `KIPITSPEND_SMTP_FROM` | none | The sender, e.g. `kipitspend <spend@example.com>`; required with a host. |
| `KIPITSPEND_OIDC_ISSUER` | none | An OpenID Connect provider to sign in at, e.g. kipitid's `https://id.example.com`. |
| `KIPITSPEND_OIDC_CLIENT_ID`, `KIPITSPEND_OIDC_CLIENT_SECRET` | none | kipitspend's client at the provider. Register `<APP_URL>/api/auth/oidc/callback` as its redirect URI, `<APP_URL>/` as its post-logout one and, at kipitid, `<APP_URL>/api/kipitid/poke` as its poke URL. |
| `KIPITSPEND_RATES_URL` | `https://api.frankfurter.dev/v2` | Where the [daily exchange rates](#exchange-rates) come from: the URL of a Frankfurter API, or `off` for none. |
| `KIPITSPEND_LOCAL_LOGIN` | `true` | `false` makes the provider the only way in. Needs an issuer. |

### Exchange rates

For an entry in another currency than yours, kipitspend fills in the rate of its date. You can type another, and the one
saved with the entry never changes after. A weekend takes the last working day's, a day to come today's. An entry added
offline takes its date's when it is sent; a recurring one gives each entry its date's, unless you type one for all; a
CSV with a currency column gets each line's.

The rates are the central banks' published ones, from [Frankfurter](https://frankfurter.dev): free, open source, no key.
Your server asks it, never your browser, and sends two currency codes and dates, nothing about you, your amounts or your
accounts. Each rate is asked once and kept. When it doesn't answer, the latest rate kept is used, else the last one you
used, else you type it: an entry is never held up. `KIPITSPEND_RATES_URL=off` turns it off; to ask no one, run
[your own Frankfurter](https://frankfurter.dev/deploy/) and give its URL. They are reference rates: your bank's differs.

### Receipts

An entry can have one photo: JPEG, PNG, WebP or GIF, 10 MB at most, 30 per person every 10 minutes. The app makes a
phone's photo smaller before sending it. Only the picture is kept: its place, date and camera never reach the disk. In a
shared space every member sees it; a share link doesn't show it. It goes with its entry, its space or its account: a
deleted entry's file stays ten minutes, for Undo, then is removed. Added offline, a photo waits on the device with its
entry.

With an S3 bucket, browsers never reach it: kipitspend checks who may see a photo and passes it on. Each one is checked
and cleaned in the data directory, then moved to the bucket. Turned on later, the photos already in the data directory
stay there and still show. Turned off again, those in the bucket no longer show, nor are they removed with their
entries; copied from `receipts/` in the bucket to `receipts/` in the data directory, they show again.

**Accounts** (sign-in, invites, passkeys, authenticator apps, sessions, members) are kipitid's shared accounts module,
as in every kipit app. Connected to kipitid, a person's name, language, bans, sign-outs and deletion come from it;
deleting an account deletes all its money data. Whoever signs in at kipitid has their password, second factors and
admin rights there: the People page gives them no password or recovery link and no admin rights, and a ban, a sign-out
or a removal made on it is kipitspend's only. The People page leads to the audit log: the sign-ins, failures and admin
actions of the last year (`KIPITSPEND_AUDIT_RETENTION_DAYS`), to filter.

Connected to kipitid, you can add only your friends to a shared space; a guest needs no friendship. The **Friends** page
makes them: send someone your link, or paste theirs, and one asks and the other accepts. It also has your requests, with
their count in the navigation, and who you blocked. Friends and blocks are kipitid's, so they hold in every kipit app,
and those made in another one show here. Being friends shows nothing of anyone's money, and someone's link shows their
name and picture, never their email. Only accounts linked to kipitid can be friends. Members who aren't friends, or stop
being, stay. Two people with a block between them can't add each other; the spaces they already share stay as they are.
People's kipitid pictures show too (kipitid 0.10.0 or later, for blocks as well). Alone, kipitspend has no friends,
blocks nor pictures, so no Friends page, and lists everyone. The first start of a version that knows friends brings them
from kipitid on its own; until that is done, the form says they are loading.

Shared spaces are kipitid's too (0.15.0 or later): one made here by someone linked to kipitid is there for every kipit
app, with the same name, dates and members, and changes in one app show in the others. The money, the parts, the guests,
the rules and the share links stay kipitspend's. One made in another app waits under **New space** until someone who may
write in it uses it here. Spaces from before stay kipitspend's own: an owner connects one in its **Settings**, once
everyone in it with an account is their friend, and nothing of its money changes. Someone taken out of a space stays as a
guest where its money names them, and has their place again if they come back. Deleting a space deletes its money here and
the space in every app, each keeping what it has in it; deleted in another app, it stays here as kipitspend's own.

kipitspend can wear kipitid's theme (0.12.0 or later): "Use this server's theme" on kipitspend, in Admin › Apps at
kipitid, gives it the colours, corners, font and density set there, within 5 minutes and at the next page load. Off, or
alone, it has its own.

Once kipitid's sync wrote its database, kipitspend starts connected to kipitid only, until it leaves it.

### Leaving kipitid

One command takes kipitspend off kipitid and keeps everyone's account with their money: spaces with their members and
roles, entries, shared balances, budgets, recurring entries and share links. It asks kipitid nothing, so it works once
kipitid is gone.

1. Stop kipitspend and back up its database (`kipitspend.db` in the data folder, and `kipitspend.db-wal` if there is
   one).
2. With the `KIPITSPEND_OIDC_*` settings still there, run it with the email of the person who will be admin. They must
   have signed in to kipitspend before:

   ```sh
   docker compose run --rm kipitspend leave-kipitid ana@example.com
   ```

3. Remove `KIPITSPEND_OIDC_ISSUER`, `KIPITSPEND_OIDC_CLIENT_ID`, `KIPITSPEND_OIDC_CLIENT_SECRET` and
   `KIPITSPEND_LOCAL_LOGIN` from the settings, and start kipitspend. Started with them, it connects to kipitid again: run
   the command again.
4. The admin opens the link the command printed, within 24 hours, and chooses a password. Run again, the command gives a
   new link. The admin pages need a second factor made here: see `KIPITSPEND_SECRET_KEY`.
5. On **People**, those marked *Pending* have no way in yet: *Password link* makes theirs. Someone who had never signed
   in here types their email with it. Everyone in kipitid is listed: give a link only to who should get in.

The shared spaces kipitid held become kipitspend's own, with everyone in them, but for those never used here. Coming back
doesn't connect them again.

Everyone who signed in at kipitid is signed out and their AI agents are disconnected, as at any sign-out everywhere: they
connect them again. kipitid's other admins become members, and its bans are kipitspend's, for an admin to lift. A command
refused or interrupted changes nothing.

To come back, set the same issuer again and restart. Whoever has no password or passkey here signs in at kipitid as
before; the others are asked to link their account once. Profiles are kipitid's again. A ban taken over when leaving stays
until an admin lifts it here too. While kipitspend is off kipitid, everyone can be added to a shared space, friend or not,
but for two people with a block between them: it holds until kipitspend is back and it is lifted at kipitid.

## Backups

Everything is in `KIPITSPEND_DATA_DIR`: the database, `kipitspend.db`, and `receipts/`, the photos of receipts, which no
copy of the database holds. Back up both, the database first (`sqlite3 kipitspend.db "VACUUM INTO 'copy.db'"` while it
runs), then `receipts/`: its files never change, so new ones are enough. Without its file, an entry says its photo can't
be shown. With S3, the bucket is what to back up, and `receipts/` only if it holds some from before. The
`kipitspend.db.pre-migrate-*` copies made before an upgrade hold no photos either.

## Architecture

Clean architecture: dependencies point inward, `domain` has no framework imports. depguard in `.golangci.yml`
enforces the layers.

```
cmd/kipitspend/            composition root: wire(), the HTTP server, the hourly recurring job
internal/
  domain/                  entities, repository ports, coded errors, the clock
  money/                   amounts in minor units: parse, format, convert (test vectors shared with the web app)
  usecase/users/           kipitspend's own profile rules (home currency, time zone)
  usecase/entries/         entries, the overview, the year, the exchange rates suggested
  usecase/receipts/        the photos of receipts: who sees and changes them, the removal of those no entry holds
  usecase/categories/      categories, seeded in the person's language, their order; the rules that pick one from a note
  usecase/budgets/         monthly limits, overall and per category
  usecase/recurring/       templates and the entries they make, in the person's time zone
  usecase/imports/         CSV import (duplicates, category guesses, mappings) and export
  usecase/methods/         payment methods
  infrastructure/
    sqlite/                bun models, repositories, goose migrations
    kipitid/               kipitid's people sync for the accounts module
    frankfurter/           the daily exchange rates
    pictures/              the photos of receipts, without their metadata, on disk or in S3
  delivery/mcp/            the tools AI agents call, over the use cases
  delivery/http/           handlers, the accounts module's routes (accountshttp), kipitid sign-in, security headers
  config/                  KIPITSPEND_* settings
web/                       React app (src/features/<area>, src/lib); web/embed.go embeds web/dist
```

## API

JSON over HTTP with a session cookie (`kipitspend_session`, `__Host-kipitspend_session` over HTTPS). Mutations from
another origin are refused. Amounts are integers in minor units with their currency (`{"amount": 1230, "currency":
"EUR"}`), rates decimal strings, dates `YYYY-MM-DD`. Everything below `/api/overview` is the signed-in person's own:
another person's entry, category, budget, template, mapping, payment method or a group they aren't in answers `404 not_found`, admins
included. Errors answer `{"error": "...", "code": "...", "params": {...}}`; the app shows `errors.<code>` from its
catalogs.

| Method | Path | Auth | Does |
|---|---|---|---|
| GET | `/api/health` | none | 204 when up. |
| | `/api/auth/…`, `/api/me/…`, `/api/invites/…`, `/api/admin/…` | | The accounts module's routes (`accountshttp`): setup, sign-in, sign-up, resets, changing the email, second factors, passkeys, sessions, invites, members, the audit log. |
| PATCH | `/api/me` | session | The module's `{name?, language?}`, plus `homeCurrency` (only before the first entry: `home_currency_locked`) and `timeZone` (IANA). |
| POST | `/api/kipitid/poke` | none | Connected to kipitid: its people changed; kipitspend pulls. |
| GET | `/api/world/v1/app` | none | Connected to kipitid only, as the rest of `/api/world/v1`: `{"app": "kipitspend"}`, for a kipit app that knows this one by its client id alone. |
| GET | `/api/world/v1/spaces/{kipitid}/money` | [pass](#other-kipit-apps) | A shared space by its id at kipitid: `{space, currency, budget, spent, canAdd, members, categories}`; `space` is its id here, a member `{id, name, me?, balance}`, a category `{id, name, spent}`. |
| POST | `/api/world/v1/spaces/{kipitid}/expenses` | pass, to write | `{date, amount, categoryId, note?, paidBy?, key?}` → `201`: an expense for everyone, by the space's default rule if it has one, paid by the person unless `paidBy` names another member. |
| GET POST | `/api/spaces` | session | Your spaces, personal first, with your `role` (`owner`, `editor`, `viewer`) and `waiting` for one made in another kipit app and not used here yet; POST makes a shared one (as a group below), you its owner. Every money route below is a space's: not a member, `404`; a viewer writing, or an editor doing an owner's part, `403 forbidden_role`. |
| GET | `/api/spaces/{space}/overview` | session | `?month=YYYY-MM`: the month's income and spending, by category with the budgets, the six months to it, the latest entries. |
| GET | `/api/spaces/{space}/year` | session | `?year=YYYY`: the year's income and spending, by month and by category, each with `before`, the year before's; `comparedTo` is the last day counted of that one, today's while the year runs. |
| GET | `/api/spaces/{space}/entries` | session | `?month=&category=&kind=&q=&recurring=&before=`: entries, newest first, 100 a page, with the filter's totals; `q` is looked for in notes and in the text read on receipts; `recurring` is the id of the template that made them. |
| POST | `/api/spaces/{space}/entries` | session | `{kind, date, amount, currency, rate?, categoryId, note?, methodId?, key?, by?}` → `201`. Sent again with the same `key` (a ULID), it is added once; `by` is the account it must be sent by. In another currency than the home one, `rate` left out is the one `/api/rates` suggests, `invalid_rate` for none. |
| PUT DELETE | `/api/spaces/{space}/entries/{id}` | session | Replaces (or puts a deleted one back, for Undo; without `rate`, its own stays); deletes. |
| POST | `/api/spaces/{space}/entries/{id}/receipts` | session | `?key=`: adds a photo to an entry's receipt, five at most (`receipts_full`), in a shared space too, by an editor. Takes the file's bytes and answers `{id, type, width, height, key}`, which the entry then has last in `receipts`. Sent again with its `key`, a ULID of the sender's, it isn't added twice. `invalid_picture`, `picture_too_big`, `picture_too_large`, `too_many_photos`. |
| GET DELETE | `/api/spaces/{space}/entries/{id}/receipts/{photo}` | session | One of those photos; an editor takes it away. |
| GET PUT | `/api/spaces/{space}/entries/{id}/receipts/{photo}/text` | session | `{text, articles}`: the text read on that photo, `""` for none, and its articles once corrected, else `null`; an editor keeps the text with `{text}`, 20 000 characters at most (`invalid_receipt_text`). |
| PUT | `/api/spaces/{space}/entries/{id}/receipts/{photo}/articles` | session | An editor's corrections, once the text is kept: `{articles: [{name, quantity, price, amount}]}`, quantity and price in thousandths, amount in minor units, below zero for a discount; 200 at most (`invalid_articles`). |
| GET | `/api/rates` | session | `?from=&to=&date=`: the rate to suggest, `{rate, date?}`: the published one, of the day `date`, or without `date` the last one you used; `404` for none. |
| GET | `/api/rates/last` | session | `?from=&to=`: the rate last used for the pair, `404` for none. |
| GET POST | `/api/spaces/{space}/categories` | session | Every category, archived ones too (seeded on the first call); `{kind, name, icon, colour}` makes one. |
| PATCH | `/api/spaces/{space}/categories/{id}` | session | `{name?, icon?, colour?, archived?}`; Other can't be archived. |
| PUT | `/api/spaces/{space}/categories/order` | session | `{kind, ids}`: every category of the kind once. |
| GET POST | `/api/spaces/{space}/category-rules` | session | The rules that pick a category from the note, in the order they are tried; `{note, categoryId}` adds one last. |
| PUT | `/api/spaces/{space}/category-rules/order` | session | `{ids}`: every rule once. |
| DELETE | `/api/spaces/{space}/category-rules/{id}` | session | |
| GET POST | `/api/spaces/{space}/category-rules/past` | session | The entries the rules would move, `{entryId, from, to, kind, date, amount, currency, note}`, those in Other first, at most 5 000; `{moves: [{entryId, from, to}]}` moves those picked that are still so: `{moved}`. |
| GET PUT | `/api/spaces/{space}/budgets` | session | Every limit; `{categoryId, monthLimit}` sets one (`""` for all spending), `0` or `null` removes it. |
| GET POST | `/api/spaces/{space}/recurring` | session | Templates; POST takes an entry, its `date` the first one, with `every` and `unit` (`day`, `week`, `month`); in another currency without `rate`, each entry takes its date's (`invalid_rate` with the daily rates off); in a shared space an expense in its currency, with `memberId` (who pays, none for the pot), `for` and `ruleId` as its ledger's. |
| PUT PATCH DELETE | `/api/spaces/{space}/recurring/{id}` | session | Replaces; `{paused}` (resuming skips the dates missed); deletes, keeping the entries made. |
| POST | `/api/spaces/{space}/recurring/run` | session | Makes your entries due by today now: `{made}`. The server also runs it every hour. |
| POST | `/api/spaces/{space}/imports/check` | session | `{rows}` (at most 5 000), each `{date, kind, amount, note, currency?, rate?}`: its duplicate flag, guessed category and, in another currency, its rate; nothing stored. |
| POST | `/api/spaces/{space}/imports` | session | `{rows, headerKey?, mapping?}`: stores the rows that aren't duplicates, all or none (a bad row: its code with `params.row`), keeps the mapping. `{imported, skipped}`. |
| GET | `/api/imports/mappings/{key}` | session | The mapping kept for a header line. |
| GET | `/api/spaces/{space}/export.csv` | session | Every entry: date, kind, amount, currency, home amount, rate, category, note, method. |
| GET POST | `/api/payment-methods` | session | Your methods; `{name, icon?}` adds one: `credit-card` (unless told), `banknote`, `landmark`, `smartphone`, `wallet` or `ticket`. |
| PATCH | `/api/payment-methods/{id}` | session | `{name?, icon?, archived?}`. |
| GET | `/api/people` | session | Who you can make a member of a shared space: `{id, name}`. Connected to kipitid, your friends (`friends_loading` until its first sync is done); otherwise everyone. |
| GET | `/api/social/connections` | session | Connected to kipitid only, as the rest of `/api/social` but the pictures: `{friends, incoming, outgoing}`, each `{id, name, picture?}`. |
| GET | `/api/social/people/{id}` | session | Someone by the id in their link: `{user: {id, name, picture?}, relation}`; `visibility` and `canView` are the shared module's and say the same of everyone. |
| PUT DELETE | `/api/social/friends/{id}` | session | Asks, or accepts their request: `{relation}`; unfriends, cancels or declines. `kipitid_failed` when kipitid doesn't answer, `friends_need_kipitid` for an account not linked to it. |
| GET | `/api/social/blocks` | session | Who you blocked. |
| PUT DELETE | `/api/social/blocks/{id}` | session | Blocks; unblocks. |
| GET PATCH DELETE | `/api/spaces/{space}` | session | A shared space (`personal_space` for a personal one): `{name, kind, currency, starts?, ends?, budget, weight, members, monthly?}` makes one with POST `/api/spaces`, you first; `monthly` is true for any kind but `trip` unless given. `kind`: `couple`, `flat`, `trip`, `other`; a member is `{userId, role?}` (an editor unless given) or a guest's `{name}`, with a `weight` (1–100). `linked` says it is kipitid's: its name, kind, dates, members and `closed` are written there, with its errors (`invalid_space_dates` for one date alone, `not_friend`…). PATCH `{name?, kind?, currency?, starts?, ends?, budget?, closed?, monthly?}` (`currency_locked` once it has an entry, a budget or a template) and DELETE (for everyone, its money too) are an owner's. |
| POST | `/api/spaces/{space}/leave` | session | Leaves it, staying a guest by name. A space nobody is left in goes; its last owner can't leave while others are in (`last_owner`). |
| POST | `/api/spaces/{space}/start` | session | An editor uses here a space made in another app: it no longer waits. Its first entry does too. |
| POST | `/api/spaces/{space}/connect` | session | An owner makes a space of kipitspend's own one of kipitid's, with the people in it, friends of theirs (`not_friend`); `space_needs_kipitid` when they aren't linked to it, or alone. |
| POST | `/api/spaces/{space}/members` | session | An owner adds a member: someone `/api/people` lists, or a guest. Anyone else is refused as an id nobody has (`invalid_member`). |
| PATCH DELETE | `/api/spaces/{space}/members/{member}` | session | An owner's: `{weight?, role?, name?, userId?}` (a guest's name, or the person a guest is, then an editor); removes one no entry names (`member_used`; from a linked space, a person always goes, a guest from then on where an entry names them). The last owner stays one (`last_owner`). |
| GET POST | `/api/spaces/{space}/ledger` | session | The entries with who paid and their shares, and the summary (in, spent, left, balances, even up, closing payments); `?month=YYYY-MM` gives the month's entries, in, spent, put in and parts, each member's `carried` balance from before it, and the rest as it ends; an editor's `{kind, date, amount, categoryId?, note?, memberId?, toMemberId?, for?, ruleId?, key?, by?}` adds one, `key` and `by` as for entries. `kind`: `put_in`, `spent` (from the pot or paid by `memberId`, for the members in `for`, all when empty; by the weights, or by `ruleId` when paid by a member), `transfer`. Until every page works in any space, a shared space's `…/entries` writes are refused (`shared_space_entry`). |
| PUT DELETE | `/api/spaces/{space}/ledger/{entry}` | session | An editor replaces; deletes. |
| POST | `/api/spaces/{space}/settle` | session | An editor's `{month}`: records the month's closing payments, on its last day (today for the current month), and answers the month as `ledger?month=` does. |
| GET POST | `/api/spaces/{space}/rules` | session | The space's rules; an owner adds `{name, brackets: [{upTo, bp}], default?}`: what those an expense is for owe, as tax brackets (`upTo` in minor units, 0 for the last, open one; `bp` basis points). |
| PUT DELETE | `/api/spaces/{space}/rules/{rule}` | session | An owner replaces; deletes (the entries it shared keep their shares). |
| GET POST | `/api/spaces/{space}/links` | session | An owner's: the live share links; `{days}` (1 to 365) makes one and answers its `token`, shown this once. |
| DELETE | `/api/spaces/{space}/links/{link}` | session | An owner revokes it. |
| GET | `/api/shared/{token}` | the token | The space of a live link, read-only (`?month=` as for the ledger): members (no account ids or roles), categories, rules, entries, summary; `404` for any other token. |

Passwords: 10 characters minimum, 72 bytes maximum (bcrypt).

## Development

`make test`, `make lint`, `make build` (binary in `bin/`), `make docker`. `make cover` runs every Go test with the race
detector and fails under `COVERAGE_FLOOR`; CI runs it. The journeys in `cmd/kipitspend/journey*_test.go` drive the
real wiring over HTTP on a fresh SQLite database, and `routes_test.go` lists who may call each route. `make e2e`
builds the app and runs the UI tests (`web/e2e`) with Playwright in its Docker image: WebKit at iPhone size and
desktop Chromium, on the real binary and a fresh database. `make bench-memory` measures the server's RSS at rest,
importing 5 000 rows and with 100 000 entries. Rules for contributors (and coding agents) are in [AGENTS.md](AGENTS.md).

## License

MIT.
