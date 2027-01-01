# kipitspend design

Self-hosted money tracker. Phase 1 is personal: log an expense or an income in a few seconds, from a phone or a
desktop, and see where the month went and what is left. Phase 2 added groups, which became shared spaces (a couple, a flat, a trip):
people of the same instance, or guests by name, keep one ledger that shows who paid and who owes whom.
Built on the kipitchat pattern: one Go binary, one SQLite file, the React app embedded, installed as a PWA.

| Topic | Decision |
|---|---|
| Backend | kipitchat pattern: Go, SQLite, bun, goose; one process, one replica |
| Money | integers in minor units (cents) + an ISO 4217 code, end to end; never a float in Go, SQL, JSON or TypeScript |
| Currencies | one home currency per person; an entry in another currency keeps its amount, its currency, the rate and the home amount; the date's rate is suggested, from Frankfurter |
| Dates | calendar dates (`YYYY-MM-DD`) in the person's time zone, not timestamps |
| Client | PWA, React 19 + `@kipit-labs/kipitidy`, desktop and phone layouts from day one |
| Icons | lucide (`lucide-react`, as kipitidy); categories pick from a short list of lucide icons; no emoji |
| Languages | English + French from day one |
| Accounts | the shared `kipitid/accounts` module, as kipitchat: local accounts, kipitid sign-in optional; first account by setup token, sign-up by invite |
| Privacy | an entry is seen by its owner only, admins included; in phase 2 a group's entries by its members only; with spaces (#46), a space's money by its members only |
| Import / export | CSV both ways; import with a column mapping remembered per bank; no bank sync |
| Colour | lime `#a3e635`, slot 6 (the K's upper arm); the logo is an up arrow (income) and a dim down arrow (spending) |
| Image | `ghcr.io/kipit-labs/kipitspend:x.y.z`, amd64 and arm64, MIT |
| RAM | under 25 MiB RSS at rest, held by tests (see Memory budgets) |

The UI as drawn: `docs/mockups/features.html` (open it in a browser). Its emoji are placeholders for lucide icons.

## Screens

Designed for both layouts. **Desktop (≥ 1024 px):** kipitidy's sidebar (Overview, Activity, Budgets, Recurring,
Categories, Import / export; Friends once connected to kipitid; in a shared space, Categories, Members and Settings in a
group of their own, "This space"; for an admin, People and Audit log under Admin: both groups fold; the account is in the menu
under the person's name) and the page beside it, using the width: stat cards in a row, tables, two columns. **Phone (390×844):** a bottom tab bar (Overview, Activity, Budgets,
Friends once connected to kipitid, More), a floating Add button, dialogs as bottom sheets
(`responsive-sheet`). More holds the rest, the space switcher at its top and the account at its bottom.

- **Overview** (home) — a month picker; four figures: income, spent (with the change against the month before),
  left (income − spent, a bar of the share spent), budget left (of the overall limit, days left); a chart of money in
  and out over the last 6 months; spending by category (donut and bars against their budgets); coming up (the next
  recurring entries); the latest entries. Phone: the spent figure large, a stacked category bar, budget left, the
  latest entries by day.
- **Year (#112)** — `/year`, one tap from Overview (Month / Year), in a shared space too: income, spent and left,
  each with the year before's; twelve months of bars, and under them the same figures as a table, month by month, the
  year before's under each; every category used in either year, spending then income, with its change. The bars are
  never the only place a figure is.
- **Add / edit** — an Expense / Income switch (expense by default; income turns the amount lime and offers income
  categories), the amount first with the numeric keypad open (`inputmode="decimal"`), the currency (home by default),
  the category as chips (the person's order, the one a rule gives the note, else the last used, preselected), the date (today), a note, a payment method,
  and "Repeat" which makes it a recurring entry. In another currency, a rate line: `1 GBP = [1.175] EUR`, prefilled
  with the rate of the date (the last one used for that pair when there is none), and the home amount it gives. "Save" closes, "Add another" keeps the form
  open with the same date, and the same category unless a rule gives the next note another. Phone: a bottom sheet; desktop: a dialog, Enter saves, Shift+Enter adds
  another. Editing opens the same form with Delete.
- **Activity** — every entry: search in notes and in the text read on receipts, month, category, Out / In / All. Desktop: a table (date, note,
  category, method, amount), each cell edited in place, the totals of the filter below it. Phone: grouped by day with
  the day's total; swipe left to delete; a toast with Undo (5 s) after a delete, here and everywhere. A tag marks a
  foreign currency (the original amount) and a recurring entry.
- **Budgets** — the overall monthly limit and one bar per category with a limit: spent / limit, left or over (red),
  and for the overall one what is left per day until the month ends. Categories without a limit are listed with "Set".
- **Recurring** — every template: icon, note, how often, next date, amount; the monthly net of the active ones; a
  switch to pause one. One opens on its page (`/recurring/{id}`): what it makes, the total so far and every entry it
  made; each of those entries links back to it from its sheet, or from its mark for a viewer. New / edit: amount, kind, category, note, method, every N days / weeks / months, from a date.
- **Categories** — tabs Spending, Income and Rules; a table in the person's order (drag to reorder: also the chips' order in
  Add), icon, colour, this month's total, budget; archived ones folded at the end. Edit: name, icon (the lucide list),
  colour (the kipit palette), monthly budget (spending only), Archive. Desktop: the edit panel beside the table;
  phone: a sheet. Rules: a text and a category to add one, the list (drag to reorder, remove), and "Try on past
  entries": what they would move, each ticked or not, then Move.
- **Import / export** — Export: one button, a CSV of every entry. Import: three steps. File (a kipitidy
  `FilePicker`); Columns: the first rows with a select per column (Date, Note, Amount, Amount out, Amount in, Kind, Currency and Rate (as the export writes them), Ignore),
  separator and decimal mark detected and changeable, the date format asked when it is ambiguous; Check: each row
  with its kind, guessed category and rate (changeable), duplicates crossed out, a count, Import.
- **Account** — home currency, payment methods (a list), week start, language, theme, time zone; Account and
  security (the `@kipit-labs/accounts` pages); a line saying that entries are visible to their owner only.

Phase 2 (the mockup's group screens predate the pot design and are redrawn with it):

- **Groups** — a card per group: name, kind icon (couple, flat, trip, other), what is left in the pot, spent against
  the budget, and where you stand ("you are €120 behind your part"); ended groups folded below. New group: kind,
  name, currency, optional dates and budget, members (people of this instance, and guests by name) and their parts
  (equal by default).
- **A group** — tabs Activity and Balances. **Activity:** as the personal one, money put in and spent, each line
  saying who put it in or who paid (or "from the pot"); the pot's total and what is left on top. **Balances:** a bar
  per member, what they put in against their part of what was spent, and "Even up": who should put in how much.
- **A group's Members** — who is in it, each with their role and part, changed or removed from the row's menu; Add someone
  (a person or a guest); its share links. **Settings:** name, budget, month by month, closed, its rules, leaving and
  deleting it; each change saves at once. Those who don't own it read both and may leave.
- **Add to a group** — Spent (amount, category, note, paid from the pot or by a member, For: a switch per member, all on) or Put in (amount, who); the
  sheet says that what you put in counts as your spending.

## Features in v1, and what waits

### Entries
- An entry is an expense or an income: kind, date, amount, currency, category, note (up to 200 characters), payment
  method (optional, from the person's list). The amount is positive; the kind gives the sign.
- **Another currency:** the person takes the rate suggested for the date or types another (see Exchange rates); the entry keeps
  `amount` and `currency` as typed, the `rate` as typed (a decimal string, up to 6 decimals), and `home_amount` =
  `amount × rate` rounded half away from zero to the home currency's minor unit (`math/big.Rat`). Totals only ever
  add home amounts.
- **The home currency** is set at sign-up (from the browser's locale, EUR otherwise) and can be changed only while
  the person has no entry (`home_currency_locked`). Converting a whole history waits (see Open questions).
- **Delete** is real (no trash); Undo is the client putting the same entry back with its id within 5 s
  (`PUT /api/entries/{id}`, idempotent).

### Receipts (#114, #122)
- **Five photos an entry at most**, the pages of a long receipt, in the order they were added, of any kind of space and entry: JPEG, PNG, WebP or GIF, told from its bytes, never SVG; 10 MB,
  50 megapixels and 12 000 pixels a side at most. The browser makes a larger JPEG 2560 px first: a receipt still reads.
- **Who sees it:** who sees the entry, checked at each request; an editor changes it. A share link doesn't show it, nor
  says there is one: a receipt can carry a name or a card's last digits, and anyone holding the link would read them.
- **Only the picture is kept**, as in kipitchat: the file is copied part by part as it comes, never decoded nor held
  whole, and only the parts that draw it, by name. Of EXIF, a JPEG's orientation alone stays.
- **Files** are under an id of their own, a new one for each photo, in `receipts/` of the data directory, or in an S3
  bucket when one is set (`domain.PictureStore`).
- **No file outlives its entry:** the database's triggers note the file when the entry loses a photo or is deleted,
  cascades included (its space, its account), and a sweep every minute removes those noted. A file being sent is noted
  first too, and removed after an hour if no entry took it.
- **Undo:** a deleted entry's files wait ten minutes, out of reach. The entry put back with its id, in the same space,
  takes them all back.
- **Sent once:** a photo goes with a key of the sender's (a ULID, kept with it): sent again after a lost answer, it is not
  added twice.
- **In the form**, a photo picked or taken away counts once saved, like the rest. The lists mark entries with one; a viewer,
  who can't open an entry, opens the photos from its mark. Open, they go from one page to the next, by button or arrow key.
- **Offline**, the photos wait on the device (IndexedDB) with their entry. The entry goes first, once, then each photo;
  those that failed alone are sent again. A photo the server refuses is given up with a message: the entry is saved.
- Agents aren't told of receipts, nor find an entry by the text of one, and the CSV export has none.
- **Reading one** (when asked to, in the form): its total and date fill the fields left empty; where something else was
  typed, the form says what the receipt does and takes it on a tap. Never saved alone: of 100 receipts it had never seen,
  it read 83 totals right, 2 wrong, and left 15 empty; no date wrong of 59, 5 left empty. What isn't clear is left empty.
  One tap reads every page not read yet. The total and the date each come from the page that has one; where pages
  disagree, the form says what each says and the person picks.
- **It is read on the device:** the photo goes to no one, not even the server, and the server does no work. PaddleOCR's
  smallest models (PP-OCRv6 tiny) run on ONNX Runtime's WebAssembly in a worker, stopped once done: a phone gets its
  memory back. The app serves them itself, 10 MB gzipped in the binary, loaded at the first reading and kept by the
  browser: then it works offline. On one thread: more need scripts the CSP refuses. The CSP lets WebAssembly compile
  (`'wasm-unsafe-eval'`), never `eval`.
- **Its text is kept** with each photo when it is read, a line a row, tilted rows put level: seen beside the photo by who
  sees the photo, copied, and searched in Activity, accents aside (the reader often misses them). Never read alone: a photo without its text offers to read it when its
  entry is opened. The text belongs to the photo, not the entry: another photo starts without, one brought back by Undo
  has it again, and it is deleted with the file. It is as it was read, mistakes included.
- **Its articles** (#123) are a list beside the photo: name, quantity, unit price, amount. The browser finds them in the
  kept text, so a receipt read before has them too, with nothing to read again; none found is normal. Quantity and unit
  price are integers of thousandths (0,450 kg, 0,655 each), the amount of minor units, below zero for a discount.
- **Checked, never corrected silently:** a row whose quantity × price isn't its amount is marked, and the articles of all
  pages are compared with the entry's amount. A quantity that wasn't read is filled only when one whole number fits.
- **Corrected by a person** in the form, saved with it: from then on that page's list is kept with its text, and goes with
  the photo as the text does. Seen by who sees the photo; agents, share links and the CSV export have none.

### Exchange rates (#111)
- **Source:** [Frankfurter](https://frankfurter.dev), `api.frankfurter.dev/v2`: free, no key nor quota, MIT, the central
  banks' published rates ([terms](https://frankfurter.dev/license/)), all our currencies but the lev (gone in 2026), any
  date. The ECB alone publishes about 30. A hoster turns it off or points at their own copy (`KIPITSPEND_RATES_URL`).
- **What leaves the server:** two currency codes and dates, checked first against our own table; never from the browser.
- **A suggestion:** `GET /api/rates` gives the date's rate, the last published before it for a weekend, today's for a
  date to come. The rate saved with an entry never changes on its own: an edit without one keeps it.
- **Kept** in `day_rates`, the instance's, by pair and date. A day with no rate of its own yet is asked again after an
  hour, for three days. The source not answering: the latest kept, else the last one the person used, else they type it.
  It isn't asked again for a minute.
- **Offline**, the form shows the last rate used as an estimate; an entry whose rate wasn't typed goes without it and
  takes its date's when it is sent.
- **Recurring:** a template without a rate gives each entry its date's; with one, every entry takes it. Templates made
  before keep theirs until it is cleared.
- **Import:** a currency and a rate column; a row without its rate gets its date's, changeable in Check.
- An entry in a shared space is still in the space's currency.
- Rates have 6 decimals at most, so a currency worth very little is up to 1.4 % off (1 VND = 0.000036 EUR).

### Categories
- Each belongs to spending or to income, with a name (unique per person and kind, case-insensitive), a lucide icon
  name from the app's list, a colour from the kipit palette, a position and an archived flag.
- Seeded on the first look at them (`GET /api/categories`). Spending: Food, Groceries, Transport, Housing, Bills, Leisure, Health, Shopping, Travel, Other.
  Income: Salary, Refund, Gift, Other. In the person's language at that moment; renaming is theirs afterwards.
- Archived, never deleted: past entries keep it; it leaves the chips and filters, totals still count it.
- The "Other" category of each kind can't be archived: an import without a match falls back to it.
- **Rules (#113)** pick a category from the note: a text and a category of the space, which says the kind. A rule fits a
  note that contains its text, lower case and spaces collapsed as in searches (accents count). The first that fits
  wins, in the space's order. They belong to the space, so a shared one has its own, an editor's to change; 200 at most.
  They live on the Categories page, not in Settings, which is the person's across spaces. An archived category's rules
  wait; deleting a category deletes them.
- **They never change a category picked by hand.** The form follows them until one is picked, and says which rule chose;
  an edit never does. The server doesn't apply them on its own to an entry sent to it: offline, the form uses the rules
  kept on the device, and what it showed is what is saved.
- **Past entries** move only when asked: the page lists what the rules would move, those in Other ticked, the others not,
  since someone may have picked their category. The server checks each move again, and leaves an entry or a rule
  changed since.

### Budgets
- One optional monthly limit per spending category, and one overall, in the home currency. The month is the calendar
  month in the person's time zone. No envelopes, no rollover.

### Recurring
- A template: kind, amount, currency, rate, category, note, method, every N days / weeks / months, next date, paused.
- Due entries are made by a job at start-up and every hour, and when the person opens the app: every date up to
  today not yet made, each once (see Rules of the domain). Monthly on the 31st falls on the month's last day and comes
  back to the 31st after.
- An entry keeps its template (`recurringId`), through edits and Undo; deleting the template keeps its entries, unlinked.

### Import and export
- **Export:** `GET /api/export.csv`: date, kind, amount (decimal, `.`), currency, home amount, rate, category, note,
  method; UTF-8 with a header, RFC 4180 quoting. Enough to import into anything, kipitspend included.
- **Import:** the file is parsed in the browser (a small CSV parser of our own: quotes, `,` `;` tab), shown, mapped;
  the mapped rows go to the server as entries (`POST /api/imports`, at most 5 000 rows a call), which checks and
  stores them in one transaction. The amount: one signed column, or an Out and an In column. Decimal comma or dot,
  thousands separators and currency signs ignored. Date formats: `YYYY-MM-DD`, `DD/MM/YYYY`, `MM/DD/YYYY`,
  `DD.MM.YYYY`; when every date fits both day-first and month-first, the person picks.
- **The mapping** is remembered per header line (its columns' names joined), so the next file from the same bank
  skips the Columns step.
- **Duplicates:** a row is the same as an entry when date, amount and currency, kind and normalized note (lower case, digits and
  spaces runs collapsed) match. Counted, not just matched: a file with two identical coffees adds two the first time
  and none the second.
- **Category guess:** the space's rules, then the category of the person's latest entry with the same normalized note,
  else Other.

### Settings and accounts
- Home currency, payment methods, week start (Monday / Sunday), time zone (IANA, from the browser at sign-up),
  language, theme. Account pages from `@kipit-labs/accounts`.
- Deleting an account deletes every entry, category, budget, template and mapping of it, in the same transaction.

### Later, not in v1
Bank sync, accounts and net worth, investments, editing,
deleting or browsing entries offline, a kipitchat message when a shared expense is added, splits per expense and
plan lines for a trip, reports beyond a month and a year, tags. Groups, once on this list, are out as shared
spaces (below).

### Phase 2: groups, a common pot (designed 2026-12-18)
One model for a couple, a flat or friends on a trip: a pot the members put money into and spend from. No per-expense
splits and no plan lines.
- **Group:** name, kind (couple, flat, trip, other), one currency, optional dates and budget, its own expense
  categories (seeded like a person's). Members are people of this instance or guests (a name, linked to a person
  later, keeping their history), each with a part: a weight, equal by default (a couple at 60/40 sets 3 and 2).
- **Pot entries:** *put in* (a member, an amount, a date: a transfer to the joint account, cash in the kitty) or
  *spent* (amount, category, note, date, paid from the pot or by a member, and For: the members it was for, all by
  default; "Car to Sintra" for three of four). A member paying a group expense with their
  own card puts that amount in and spends it at once.
- **Balances:** left in the pot = put in − spent. A spent entry is shared on save among its For members by their
  weights (`money.Split`, exact to the minor unit) and the shares are stored, so a later change of weights applies
  to new entries only; a member's part = the sum of their shares; ahead or behind = what they put in − their part. "Even up"
  proposes the put-ins (or, when closing a group, the payments between members, at most members − 1) that bring
  everyone to their part.
- **Personal view:** what you put in, including a group expense you paid yourself, is one expense entry of yours on
  that date: the group's name as its note, in a category you pick per group (a seeded "Shared" by default), converted
  to your home currency with the rate you set for the group when it differs. The group writes and updates it; Activity
  shows it read-only, with a link to the group. The group's expenses themselves never reach your overview.
- **Rules (designed 2026-12-18):** a group's named rules say what the people an expense is for owe, instead of
  their weights: brackets of the amount, each up to a limit (the last one open) at a percentage, applied as tax
  brackets (`money.Tiered`, rounded half up). "Meal vouchers": 50 % up to 25 €, 100 % above; a 40 € meal for the
  family is 12.50 + 15 = 27.50 owed. A spent entry picks a rule (or by parts, as before; the group's default rule
  preselected) and needs a member who paid: what the others it is for owe is split among them by their weights, the
  rest is the payer's own part. Shares are stored as with weights: a rule's change applies to new and edited entries.
- **Share links (designed 2026-12-18):** a member makes a link to a group for people without an account (the family,
  as guests): read-only, the whole group as members see it (balances, even up, entries with their notes), without
  anyone's account id. It lasts 1 to 365 days, and any member can revoke it before. The token is 32 random bytes,
  only its SHA-256 is stored; an unknown, expired or revoked token is `404 not_found`. It is the one read of money
  without its owner's session, scoped to one group and to the token's life.
- **Months (designed 2026-12-18):** a group reads month by month (the current one first, a month picker): the month's
  entries, what came in and was spent, each member's put in and part that month, what they carried over from before
  it, and their balance, even up and closing payments as it ends; later entries don't count. "Settle {month}" records
  its closing payments on its last day (today for the current month): the month is settled when none are left, a
  state worked out, not stored. A share link reads month by month too. A group setting turns it on or off (on for
  any group but a trip by default): off, the group reads from its start as one list, as before.
- Visibility: members only, admins included, and the share links they make; a guest has no login in phase 2. A person who leaves, or deletes their
  account, becomes a guest by name in the group's history.

### Spaces instead of groups (designed 2026-12-19, #46)
Groups made a second copy of every personal feature (recurring, budgets, import, the overview) and mirror entries
between the two. The case we have is one person's ledger the family reads, with part of each expense owed back by a
rule. So money belongs to a **space**, like an organization: one model, every feature in every space. Drawn in
`docs/mockups/spaces.html`: the switcher, a shared space's overview, a viewer, members and roles, New space, Add
with a payer and a rule. Where this
section and Phase 2 above differ, this one wins; Phase 2 stays as the history of the rules it keeps.

- **A space** has a name, a kind (`personal`, `couple`, `flat`, `trip`, `other`), one currency, optional dates and
  budget, month by month or not (as groups), and owns everything that is money: entries, categories, budgets,
  recurring templates, rules, share links. The space's `budget` (a whole-trip limit, against
  everything spent from its start) stays beside the monthly `budgets`: one for a trip, the other for a household.
- **Payment methods and import mappings stay the person's**, across spaces: your card and your bank's CSV are yours
  wherever you use them. An entry's
  method is one of its author's (`created_by`); other members never see its name (the API leaves it out for them, a
  share link too), and it goes NULL when its person deletes their account.
- **Personal space:** made at sign-up (and by the migration for every existing account), kind `personal`, its
  currency the person's home currency (`users.home_currency` moves to `spaces.currency`, locked while the space has an
  entry, as now). Exactly one member, its owner, for life: it can't get members, rules or links, can't be left or
  deleted except with the account. Nothing about members, payers, shares or rules shows in it: it is phase 1's app.
- **Shared space:** what a group is. Made from the switcher, any kind but `personal`, its own currency. Its members
  are people of this instance or guests by name (no account, they owe and are owed, never sign in; linked to a person
  later, keeping their history), each with a weight, as groups.
- **Roles** of a person member: `owner` (settings, members and roles, rules, links, delete the space), `editor` (adds,
  edits and deletes entries, anyone's, recurring templates, categories, budgets, imports; settles a month), `viewer`
  (reads everything a member reads, writes nothing). A guest has no role. Whoever makes a space is its owner. A space
  always keeps an owner: the last one can't leave or be demoted; when the last owner deletes their account, the
  earliest person member left becomes owner; a space with no person left is deleted.
- **Entries:** one table for both. Kinds `expense` and `income` everywhere; `put_in` and `transfer` in a shared
  space only (the pot's moves, as `pot_entries`). An entry in a shared space has its payer (`member_id`: who paid, who
  put in; NULL = from the pot), a rule or by parts, and its shares stored on save, exactly as Phase 2's spent entries.
  A personal entry has none of these. Any entry may be in another currency with a typed rate: `home_amount` is in the
  space's currency.
- **No more mirror entries:** an expense lives once, in its space; the person's "Shared" category and the group's
  per-person category and rate (`/mine`) go. What you put in a shared space no longer shows as an expense of your
  personal space. "Everything I spent", across spaces by your shares, is a later view, computed, never copied.
- **Switcher:** under the name and version in the sidebar's header on desktop, at the top of More on the phone: the spaces you're a member of,
  personal first, then New space. Overview, Activity, Budgets, Recurring, Categories, Import / export act on the
  current one; a shared space adds its Balances tab (even up, settle), Members (roles, parts, links) and Settings (rules,
  leaving, deleting). The web URL carries it: `/spaces/{space}/…` (`/s/` is taken by share links; `/` opens the last one used,
  kept in `localStorage`, else the personal one), so links and the installed PWA reopen in the right one. A viewer
  sees no Add button and no edit. A shared space's ledger is `/spaces/{space}` (Activity, with its
  balances); its Overview, Budgets, Recurring, Categories, Members and Settings are `/spaces/{space}/overview` and so on. Import /
  export stays the personal space's for now: an imported line has no payer nor shares.
- **The recurring job** makes a template's entries up to today in the time zone of the person who made it (UTC when
  they're gone), each once, as now. A shared space's template is an expense in its currency, added from its ledger
  with Repeat: it keeps who pays (`member_id`, NULL = the pot), who it is for (`for_members`, everyone when empty)
  and its rule (`rule_id`, dropped with the rule); each entry's shares are worked out when it is made, among the
  members still there. Its payer can't be removed while the template is kept (`member_used`).
- **Share links, months, even up, settle, rules:** unchanged, per shared space; the share link page reads the space's
  entries, members and balances, never the person-only parts (methods, mappings, budgets).
- **Deleting an account** deletes their personal space with all its money, in the same transaction; in a shared space
  they stay a guest by name where they owe or are owed, as now.

### Spaces of every kipit app
Connected, a shared space can be kipitid's: `spaces.kipitid_space` is its id there, NULL for the app's own.

- **kipitid says** its name, kind, dates, whether it is closed, who is in it and their roles. `groups.Service` writes those
  at kipitid (`client.Spaces`), whose rules hold, then the sync brings them (`sqlite.SyncedSpaces`). **kipitspend says**
  the rest: currency, budgets, months, parts, guests, rules, links and every entry.
- **Made here**, by someone linked to kipitid, it is made there first, then here with what was typed, in place of the copy
  the sync just made. **Made elsewhere**, its copy waits (`waiting`), in its first owner's currency and language, until
  someone uses it or it gets an entry (a trigger, so whatever adds it). The currency changes while no amount is in it.
- **Connecting** an existing space makes one at kipitid with the same people, all friends of the owner's, and only sets
  `kipitid_space` here. Two spaces are never merged.
- **Someone taken out** goes, or stays as a guest where the money names them. `space_members.was_user_id` says who that
  guest was: back in the space, they take the same row, so their history. A guest made a person uses it too.
- **Deleted at kipitid**, or kipitspend leaving it: the space is the app's own, with the members it had; one never used
  goes. A space missing from a snapshot is kept. One nobody here is in any more keeps its money while kipitid has it.
- Deleting an account here doesn't take the person out of kipitid's spaces: they are in them when they sign in again.

### Answering other kipit apps
`/api/world/v1/` (`internal/delivery/http/world.go`) is for other apps' servers, apart from the app's own API, which can go on
changing. kipitid's pass is the only credential: checked by `client.VerifyPass`, then the person is the account of its
subject, refused when banned, and the space is found by its id at kipitid among theirs. From there `groups.Service` answers
under the same rules as the pages. A pass to read adds nothing. Looking at a space not used here yet leaves it waiting.

- It says what a card and a short form need (`groups.Money`), no entry, email or user id.
- `AddExpense` shares as the form does at first: everyone, by the default rule. The rest is done in kipitspend.
- A write is logged with the calling app's client id; the entry is the person's.

## Architecture

Same layers and rules as kipitchat (see `AGENTS.md`): dependencies point inward, enforced by depguard.

```
cmd/kipitspend/      main.go: config, open db, wire, the recurring job, serve; leave.go: the leave-kipitid command
internal/
  config/            env → Config (KIPITSPEND_*)
  ids/               ULIDs
  money/             Amount (int64 minor units), the ISO 4217 table (code → minor unit digits), Parse, Format, Convert (big.Rat), Split
  domain/            entities (Entry, Category, Budget, Recurring, ImportMapping), ports, coded errors, Clock
  usecase/
    entries/         add, edit, delete, list and search, month figures
    categories/      seed, edit, order, archive; the rules that pick one from a note
    budgets/         limits and what is left
    recurring/       templates and the due-entry job
    imports/         mappings, duplicates, category guess, export
    receipts/        the photos of receipts: who sees and changes them, the sweep of those no entry holds
    methods/         payment methods: add, rename, icon, archive
    users/           kipitspend's own profile rules (home currency, time zone, week start)
  infrastructure/
    sqlite/          bun models and repositories; WAL, 1 conn, goose, pre-migrate snapshot
    frankfurter/     the daily exchange rates
    pictures/        the photos of receipts, on disk or in S3
  delivery/http/     handlers, api.go (apiCodes), the embedded web app, security headers
web/
  src/features/      overview, entries, budgets, recurring, categories, imports, settings
  src/lib/           API client, errors, money (parse and format, mirrors internal/money), dates, CSV parser
  public/            icon.svg, PWA icons, manifest, sw.js
```

- **`money` is the only place amounts are parsed, formatted, converted or split**, in Go and in TypeScript. Both sides
  share test vectors (`internal/money/testdata/vectors.json`, read by the Go tests and by vitest), so they can't
  drift.
- **The overview** is a handful of `SUM … GROUP BY` queries over `(owner_id, date)`; nothing is precomputed.
- **The recurring job** is a goroutine: at start-up, every hour, and on `POST /api/recurring/run` (sent by the app
  when it opens, a no-op when nothing is due).
- **One process, one replica.** The only in-memory state is the accounts module's limiter, the exchange rates' minute
  of rest and the count of photos sent.

### Stack
- Go 1.26, `net/http` ServeMux patterns, `log/slog`, `math/big` for conversions.
- SQLite via `modernc.org/sqlite` (no CGO), bun queries, goose migrations. The website's demo, the server built for the browser, takes `github.com/ncruces/go-sqlite3` instead (`driver_js.go`): modernc's doesn't build there.
- Accounts, sessions, invites, passkeys, mail: `kipitid/accounts` with `accountshttp`; kipitid sign-in:
  `kipitid/client`. Who can be added to a shared space
  is decided in one place, `groups.Service.People`: friends when connected to kipitid, whose sync brings them,
  else everyone, as nobody could make friends. Anyone else is refused as an unknown id. It applies to
  adding someone only: members stay whatever becomes of the friendship, and guests need none. Two people with a block
  between them, whoever made it, can't add each other; the spaces they share stay as they are.
- Friends: connected, the shared `social` module's routes and `@kipit-labs/social`'s UI, on a Friends page (a tab on
  phones, so its count of requests shows). Requests and blocks go to kipitid, and the sync brings them back; those with
  an account kipitid doesn't know are the app's own (`kipitid.Friends`). A person is a name and a picture there, friend
  or not: everyone's profile says it is private, so a block doesn't show. Alone there are no friends and no blocking:
  everyone is listed then, so someone missing from the list would know, and a space can be left. Leaving kipitid keeps
  the blocks made there; lifting one takes connecting again.
- Theme: kipitspend has no setting of its own. The one kipitid's admin has it take (`Puller.Theme`, kept in memory) is in
  `/api/auth/state`, and kipitidy's `themeCSS` puts it over `index.css`. The signed-out home page and the icons stay lime.
- Pictures are kipitid's: `users.picture` is the version of a person's, and kipitspend serves it to anyone signed in
  (`socialhttp`'s `ServePicture`). Without one, or without kipitid, the avatar is the generated one, a guest's always; a
  share link carries no picture. The avatar is drawn from `users.avatar_id`, the person's id at kipitid, for the same
  one in every app; only kipitid's ids go there, never another provider's, and no share link carries it.
- React 19 + Vite + TypeScript, Tailwind v4, `@kipit-labs/kipitidy` imported per file (the overview's bars are plain CSS: no chart library), `@kipit-labs/accounts`, TanStack Query, react-router, react-i18next with
  `en.json` + `fr.json`, `lucide-react`.
- PWA as kipitchat: manifest and icons, a hand-written service worker (`web/public/sw.js`): pages network first else
  the last `index.html`, hashed `/assets` from the cache, `/api` never cached; offline, a banner says the figures may
  be out of date. An install card on Overview.
- Adding entries offline (#108), in any space, no more than that. The app keeps what the form needs in `localStorage`
  (`web/src/lib/kept.ts`: the account, spaces, categories and their rules, methods, rates, and the shared spaces opened there; no
  entry nor total), forgotten at sign-out; opened with no connection, or none that answers in 4 s, it shows the form and
  the entries waiting, no figures. An entry that gets no answer (or a 5xx, or a 401) waits in `localStorage`
  (`web/src/features/entries/outbox.ts`), listed on every page, and can be removed. It is sent when the app opens,
  comes back to the front or online, and every 30 s while open: iPhones have no Background Sync. One the server refuses
  stays with the reason, to correct, try again or remove. Each carries its account: signing out warns and leaves them,
  and only that account sees and sends them. A rate not typed offline is its date's when it is sent, else the last one
  used for the pair, else the entry is refused and asks for it.
- Signed out, `/` is a prerendered home page (`web/src/home`, no React shipped); the server picks it, its language and
  whether it links to sign up (`internal/delivery/http/home.go`). The service worker keeps the app only, never it.
- Image `ghcr.io/kipit-labs/kipitspend`, distroless static, non-root, amd64 and arm64.

## Data model

SQLite STRICT tables, TEXT ULID ids, UTC TEXT times, dates as `YYYY-MM-DD` TEXT, amounts as INTEGER minor units.

| Table | Key columns | Notes |
|---|---|---|
| `users`, `sessions`, `invites`, `passkeys`, … | as kipitchat | the accounts module's tables; kipitspend's columns: `home_currency`, `time_zone`, `week_start` |
| `settings` | key, value | the instance's own values: the key signing device cookies (`device_key`), how far kipitid's sync got (`kipitid_cursor`), the kipitid the app left (`kipitid_left`) |
| `friendships` | user_a, user_b, requested_by, created_at, accepted_at | one row per pair, the lower id first; written by kipitid's sync; NULL `accepted_at`: a request. Kept when the app leaves kipitid, unused there |
| `blocks` | blocker_id, blocked_id, created_at | one row per person blocking another; written by kipitid's sync, or here for an account not linked to it; still holds once the app left kipitid |
| `payment_methods` | id, owner_id, name, name_key, icon, position, archived, created_at | unique (owner_id, name_key); archived, never deleted: entries keep theirs |
| `categories` | id, owner_id, kind (expense\|income), name, icon, colour, position, archived, is_other | unique (owner_id, kind, lower(name)) |
| `entries` | id, owner_id, kind, date, amount, currency, rate, home_amount, category_id, note, note_key, method_id, recurring_id, group_id, paid_by, created_at, updated_at | index (owner_id, date); `note_key` is the normalized note (duplicates, guesses); unique (recurring_id, date); `group_id` and `paid_by` stay NULL in phase 1 |
| `budgets` | id, owner_id, category_id (NULL = overall), month_limit | unique (owner_id, category_id) |
| `recurring` | id, owner_id, kind, amount, currency, rate, category_id, note, method_id, every, unit (day\|week\|month), anchor_day, next_date, paused | `anchor_day` keeps the 31st across short months |
| `import_mappings` | id, owner_id, header_key, mapping (JSON), updated_at | unique (owner_id, header_key) |
| `rates_used` | owner_id, from_currency, to_currency, rate, used_at | the last rate per pair, to prefill |
| `day_rates` | from_currency, to_currency, date, of_date, rate, fetched_at | the rates fetched, nobody's: `of_date` is the day the rate is of, `date` itself or the last before that had one |

Phase 2 adds `pots` (the groups: id, name, kind, currency, starts, ends, budget, closed_at, created_at; `groups` is
an SQL keyword), `pot_members` (id, pot_id, user_id or NULL for a guest, name, weight, the person's own category_id
and rate, position), `pot_categories` (a group's own expense categories), `pot_entries` (id, pot_id, kind
put_in|spent|transfer, date, amount, category_id, note, member_id (NULL = from the pot), to_member_id, created_by,
created_at, updated_at) and `pot_shares` (pot_entry_id, member_id, amount; they add up to the entry's amount). A
person's own entry for a put-in keeps `entries.pot_entry_id`; `entries.group_id` and `paid_by` stay unused. Deleting
an account keeps its members as guests by name, and deletes the groups nobody of this instance is left in.
`pot_rules` (id, pot_id, name, brackets as JSON `[{upTo, bp}]`, is_default, position, created_at) are a group's
rules, `pot_entries.rule_id` the rule a spent entry was shared by (NULL: by parts; set NULL when the rule goes), and
`pot_links` (id, pot_id, token_hash unique, created_by, created_at, expires_at) its share links.

**Spaces (#46)** replace the owner and the pots. `pot*` and the accounts module's `user_groups` (kipitid's app
groups, unrelated) are why the names are `space*`:

| Table | Key columns | Notes |
|---|---|---|
| `spaces` | id, kind (personal\|couple\|flat\|trip\|other), name, currency, starts, ends, budget, monthly, closed_at, created_at, kipitid_space (unique, NULL: the app's own), waiting | `users.home_currency` moves here |
| `space_members` | id, space_id, user_id (NULL: a guest), name, role (owner\|editor\|viewer, NULL for a guest), weight, position, created_at, was_user_id | unique (space_id, user_id); index (user_id); a personal space has one row |
| `entries` | `owner_id` → `space_id`; kind adds put_in\|transfer; + member_id, to_member_id, rule_id, created_by; − pot_entry_id, group_id, paid_by | index (space_id, date, id) |
| `entry_keys` | space_id, key, entry_id | the key a new entry was sent with, kept when the entry is deleted: sent again, it is not added twice |
| `entries` | + receipts | JSON array of `{id, type, width, height, key}`, in order, NULL for none; the files are outside the database |
| `loose_receipts` | id, due_at, space_id, entry_id, receipt | the files to remove from `due_at` on, written by triggers; the last three only for a deleted entry, to put it back |
| `receipt_texts` | receipt_id, space_id, text, text_key, articles | what was read on a photo; text_key is what searches look in; articles is a JSON array of `{name, quantity, price, amount}` once corrected, NULL while they are what text says; goes with the file, or its space |
| `entry_shares` | entry_id, member_id, amount | was `pot_shares`; they add up to the entry's amount |
| `categories`, `budgets`, `recurring` | `owner_id` → `space_id`; `recurring` + created_by | uniques keyed on space_id instead |
| `category_rules` | id, space_id, category_id, note, position | index (space_id, position); goes with its category. Not `space_rules`, which share costs |
| `space_rules`, `space_links` | `pot_id` → `space_id` | were `pot_rules`, `pot_links` |
| `rates_used`, `payment_methods`, `import_mappings` | unchanged (`owner_id`) | the person's, across spaces |

A personal space's id is its person's id, and so is its one member's (decided in step 2): made by a trigger on
`users` whatever makes the account, and the groups' entries, still written to a person's own entries until step 3,
need no lookup. `users` keeps the person's own: time zone, week start, language. The `users_delete_pots` trigger becomes one on
spaces: deletes the personal space, makes the member a guest by name elsewhere, promotes the earliest person left
where they were the last owner, deletes a shared space with no person left.

**The migration** (two goose migrations, one per PR of steps 2 and 3 below, released together; tested on a copy of
the production database, 1 person and 1 group, and on a fixture with several):
1. `spaces` and `space_members`; a personal space per user (their home currency, them as owner); `space_id` on every
   money table but `payment_methods` and `import_mappings`, filled from `owner_id`, then the tables rebuilt without `owner_id` (SQLite can't drop a referenced
   column in place).
2. Each pot becomes a shared space with its members (person members `owner`: today any member may do anything);
   `pot_categories` become its expense categories (plus the seeded income ones and the Other of each kind, in the
   language of its first person member); `pot_entries` become entries (currency the pot's, rate NULL, home amount =
   amount, kind spent → expense, `note_key` filled by a Go step: SQLite's lower() is ASCII only), `pot_shares`
   entry shares, rules and links moved; entries with a `pot_entry_id` (the mirrors) deleted; the `pot*` tables and the
   members' Shared categories nobody used otherwise dropped.

## HTTP API

JSON, same-origin session cookie (as kipitchat). Amounts are integers in minor units with their currency
(`{"amount": 1230, "currency": "EUR"}`); rates are decimal strings; dates `YYYY-MM-DD`. Errors are
`{"code", "params"?}` with stable codes, translated by the UI.

| Method | Path | Does |
|---|---|---|
| GET | `/api/overview?month=YYYY-MM` | the month's income, spent, left, by category with budgets, the 6 months before, coming up |
| GET | `/api/year?year=YYYY` | the year by month and by category, against the year before |
| GET | `/api/entries?month=&category=&kind=&q=&recurring=&before=` | entries, newest first, 100 a page, with the filter's totals |
| POST | `/api/entries` | `{kind, date, amount, currency, rate?, categoryId, note?, methodId?}` → `201` the entry |
| PUT | `/api/entries/{id}` | creates or replaces (Undo puts a deleted entry back with its id) |
| DELETE | `/api/entries/{id}` | `204` |
| GET POST PATCH | `/api/categories[/{id}]` | list (archived included), create, edit (name, icon, colour, archived) |
| PUT | `/api/categories/order` | `{kind, ids}` |
| GET PUT | `/api/budgets` | every limit; replace one `{categoryId \| null, monthLimit \| null}` |
| GET POST PUT PATCH DELETE | `/api/recurring[/{id}]` | templates: POST and PUT take an entry (its `date` the next one) with `every` and `unit`; PATCH `{paused}` |
| POST | `/api/recurring/run` | makes the due entries now; `{made}` |
| GET | `/api/rates?from=&to=&date=` | the rate to suggest on the date, with the day it is of; the last one used without; `404` for none |
| GET | `/api/rates/last?from=&to=` | the last rate used for that pair, or `404` |
| GET PUT | `/api/imports/mappings/{headerKey}` | a remembered mapping |
| POST | `/api/imports/check` | `{rows}` → each row's duplicate flag and guessed category, without storing |
| POST | `/api/imports` | `{rows, mapping, headerKey}` → `{imported, skipped}`; one transaction |
| GET | `/api/export.csv` | every entry |
| PATCH | `/api/me` | the accounts module's profile, plus `homeCurrency` and `timeZone` (the app sends the browser's; week start later) |
| GET POST PATCH | `/api/payment-methods[/{id}]` | |
| … | `/api/auth/*`, `/api/admin/*` | the accounts module's routes, as kipitchat |
| GET | `/healthz` | `200` once the database is open |

**Spaces (#46):** every money route above moves under the space: `/api/spaces/{space}/overview`, `…/year`,
`/api/spaces/{space}/entries[/{id}]`, `…/entries/{id}/receipts[/{photo}[/text]]`, `…/receipts/{photo}/articles` (any space's), `…/categories`, `…/category-rules`, `…/budgets`, `…/recurring`, `…/imports`, `…/export.csv`,
and the group routes as they are (`…/members`, `…/rules`, `…/links`, `…/settle`, `…/leave`), the group's entries
with their payers, shares and balances as `…/ledger[/{entry}]` (`?month=`), beside the plain `…/entries`. `GET /api/spaces` lists yours (personal first, with your role), `POST /api/spaces`
makes a shared one, `PATCH` and `DELETE /api/spaces/{space}` are an owner's, `PATCH …/members/{member}` takes
`role`. `/api/groups/*` and `/mine` go; `/api/shared/{token}`, `/api/rates/last`, `/api/payment-methods`, `/api/imports/mappings/{headerKey}`, `/api/me` stay. Not a member, or a
space that doesn't exist: `404 not_found`; a viewer writing, or an editor doing an owner's part: `403 forbidden_role`
(new); members, rules or links on a personal space: `personal_space`; the last owner leaving, demoted or removed:
`409 last_owner`; until step 4, a shared space's entries through `…/entries` rather than its ledger:
`409 shared_space_entry`.

A new entry (`POST …/entries` or `…/ledger`) may carry `key`, a ULID of the sender's, and `by`, the id of the account that
typed it. Sent again with its key, it answers the entry added the first time, or `409 entry_deleted` once deleted; by
another account than the one signed in, `409 other_account`.

Error codes of kipitspend's own: `not_found`, `invalid_entry` (with `params.field`), `invalid_amount`,
`unknown_currency`, `invalid_rate`, `category_kind_mismatch`, `category_archived`, `invalid_category`, `invalid_category_rule`, `name_taken`,
`other_is_required`, `invalid_order`, `invalid_limit`, `budget_category`, `invalid_recurring`, `invalid_time_zone`, `home_currency_locked`, `too_many_rows`, `invalid_picture`, `picture_too_big`, `picture_too_large`, `too_many_photos`, `unauthorized`.

**AI agents (#58):** `/mcp` is an MCP server (`internal/delivery/mcp`, the official Go SDK, stateless) over the same use
cases. The accounts module lets agents in with OAuth and serves its metadata under `/.well-known/`: kipitspend stores
the agents (`agents`, `agent_tokens`) and names the scopes, `read` and `write`, which decide the tools an agent is told
of. Amounts there are decimal strings, parsed and formatted by `internal/money`: an agent mistakes minor units. Tools
read and add; `add_recurring` (#65) makes the entries due by today at once, as the app does when it opens, and answers
them. `pause_recurring` (#66) stops a template added by mistake. `set_budget` (#67) answers the limit it replaced, to
put back; `add_category` (#68) takes only the icons the app draws. `update_entry` and `update_shared_entry` (#69)
change only the fields given and answer the entry as it was. `year_overview` (#112) is the Year page's figures. Nothing deletes.

## Rules of the domain

- **Amounts:** an integer from 1 to 10^13 − 1 minor units (a lot of money, far from int64's edge, safe as a JSON
  number in JavaScript). A string amount is parsed by `money.Parse`: as many decimals as the currency's minor unit at
  most (`12.305` EUR is `invalid_amount`, `12.3` is 1230; JPY takes none). Never a float on the way.
- **Conversion:** `home_amount = round_half_away(amount × rate)` in the home currency's minor unit, with the rate as
  saved (up to 6 decimals, more than 0). The same entry in the home currency has rate NULL and `home_amount = amount`.
- **Totals** add `home_amount`; income counts plus, spending minus. A month is the calendar month in the person's
  time zone; entries are dated, so a time zone change moves nothing.
- **A year** adds up as its months do. While it runs, the year before counts up to the same day (today in the person's
  time zone), everywhere on the page: ten months against twelve would always look like a drop. Entries dated ahead count, as
  in a month. One query a year, grouped in SQL on the `(space_id, date)` index: only the two years are read, 7 ms with
  100 000 entries over 19 years (`make bench-memory`).
- **Ownership:** every repository method takes the owner's id; an entry, category, budget, template or mapping of
  someone else is `404 not_found`, admins included. There is no admin route that lists or reads money.
  The one read without its owner is a group's share link: that group only, read-only, while the token lives.
  **With spaces (#46):** a space's money is its members' alone. The HTTP layer resolves the caller's membership once
  per request (`spaces.Service.Access(ctx, userID, spaceID)` → a `domain.Access`: the space, the person and their role, made only
  there); every use case takes that `Access`, checks the role its action needs, and every repository method that reads
  or writes money takes its space id. Not a member is `404`, admins included; no admin route lists spaces.
- **Categories:** an entry's category has the entry's kind (`category_kind_mismatch`); a new entry can't use an
  archived one (`category_archived`), an old one keeps it.
- **Recurring:** the job makes, for each active template, every date from `next_date` up to today in the owner's time
  zone, each in one transaction with the move of `next_date`; `unique (recurring_id, date)` makes a second run (two
  triggers at once, a crash between) a no-op. A paused template makes nothing and, resumed, starts from its next date
  after today (no backlog).
- **Imports:** checked as a whole before anything is stored: one bad row refuses the call with its row number
  (`invalid_entry`, `params.row`). Duplicates are skipped by count (see Import), so importing the same file twice adds
  nothing the second time.
- **Splits (phase 2, `money.Split` from v1):** an amount split among n parts by weights gives each part its floor
  share, then the leftover minor units go one each to the parts in a stable order (member id); the parts always add up
  to the amount exactly.
- **Rules (phase 2, `money.Tiered`):** each bracket's slice of the amount at its basis points (10000 = 100 %), the
  sum rounded half up: never below 0 nor above the amount, never less for a bigger amount. Brackets: 1 to 10, limits
  going up, only the last one open.
- **Even up (phase 2):** behind = part − put in. Open: the put-ins that bring each member behind to their part.
  Closing: take the member most behind and the one most ahead, pay the smaller of the two, repeat: at most
  members − 1 payments.

## Memory budgets

A personal app on a small server, so tests hold the numbers (`make bench-memory`, Linux, `/proc`, the real `wire()`
in a process of its own):

- **At rest:** at most 25 MiB RSS after start-up.
- **A big history:** 100 000 entries for one person (20 years of a busy life): the overview answers under 50 ms and
  the server stays under 40 MiB RSS; `TestOverviewHeap` holds 10 000 in every test run.
- **An import:** 5 000 rows checked and stored take at most 16 MiB of RSS above rest.
- **Client:** the Activity page with 10 000 entries scrolled to the end stays under 60 MB of JS heap (Playwright,
  Chromium), as kipitchat's channel test; the list is paged and virtualized.
- No library goes in for a few lines: the CSV parser, money and date formatting are our own small code with tests.

## Testing

kipitchat's five layers and rules, unchanged (`make cover`, `make e2e`, `make lint` pass before a change is done).
The brief's required tests, and where they live:

| Test | Layer |
|---|---|
| A split never loses or adds a minor unit, and gives the same parts twice | `internal/money` property test over random amounts, weights and counts |
| Amounts never pass through a float: `"12.30"` → 1230, `"12.305"` EUR refused, JPY with no decimals | `internal/money` and `web/src/lib/money` on the shared vectors |
| Even up brings every member to their part, closing in at most members − 1 payments | `internal/money` (or phase 2's `usecase/groups`) property test |
| A recurring template makes each entry once, also after the server was down over its date, and with two runs at once | `usecase/recurring` unit on a fake clock; sqlite integration for the unique index |
| The same CSV imported twice adds nothing the second time; two identical rows count as two | `usecase/imports` unit; journey |
| Another person's entry, category, budget, template or mapping is 404, for an admin too | HTTP contract over every route of `routeAccess` with a second account |
| A space's money is its members' only; in a shared one a viewer reads, an editor writes money, an owner runs it; an expired or revoked link reads nothing | `TestSpaceRoutesRefuseOthers` and `TestSpaceRoutesByRole` over every space route of `routeAccess`; share-link journey; `spaces.e2e.ts`, `groups.e2e.ts` |
| A foreign amount converts with half-away rounding; totals add home amounts | `internal/money`; `usecase/entries` unit |

Plus: the memory budgets above; the UI journeys (`web/e2e`, WebKit at iPhone size and desktop Chromium): sign up, add
an expense and an income, see the overview, edit in place on desktop, delete with Undo on the phone, set a budget,
make a recurring entry, import a CSV with a decimal comma and day-first dates, export; the app in French. A fake
clock (`domain.Clock` port) for everything with a date in it: no sleeps.

## Build order

One PR stack per phase.

0. **Repo** — `kipit-labs/kipitspend` on GitHub (MIT, public), this design doc, the mockups and a `CLAUDE.md`
   adapted from kipitchat's in the first commits; the icons in `web/public/`. Main's ruleset copied from kipitchat
   (PR required, the CI checks, rebase only) once CI exists.
1. **Skeleton from kipitchat** — config, ids, sqlite, accounts from the module, kipitid sign-in, middleware and
   headers, routes and their access test, the web app with i18n and its missing-key tests, the shell in both layouts
   (sidebar, tab bar, More), PWA (manifest, icons, service worker). Dockerfile (amd64 and arm64), CI, release
   workflow. Slot 6 added to the kipit-labs site.
2. **Money and entries** — `internal/money` and `web/src/lib/money` with the shared vectors; categories (seed, order,
   archive); entries API; the Add sheet and dialog; Activity in both layouts; Overview.
3. **Budgets and recurring** — limits, the Budgets page and the overview's bars; templates, the job, the Recurring
   page, "Repeat" in Add.
4. **Import, export, settings** — CSV parser, mappings, duplicates, guesses, the three steps; export; Settings and
   payment methods; the memory budgets; README. Release 0.1.0.
5. **Groups (phase 2)** — designed 2026-12-18 (Phase 2 above): the group screens redrawn in the mockup first; then
   groups, members and parts; pot entries and balances; the personal entries.
6. **Spaces (#46)** — one PR each: (1) this design, reviewed before code; (2) `spaces`, `space_members` and
   `space_id` on every money table with the personal space only, the routes under `/api/spaces/{space}`, the app
   behaving as today; (3) shared spaces, members and roles, the switcher, groups' features moved over (shares, rules,
   months, links), mirror entries and `/api/groups` gone; (4) recurring and budgets in any space (what #45 asked);
   (5) the privacy matrix (a viewer writing, a non-member reading, an expired link) in `routeAccess` and both
   end-to-end suites; CLAUDE.md's privacy rule rewritten; release.

## Open questions

- **The name** — decided: kipitspend (2026-12-18).
- **The colour** — decided: lime `#a3e635`, slot 6. **The logo** — decided: up arrow and dim down arrow.
- **Income in v1** — decided: yes (2026-12-18).
- **A refund:** income in a Refund category (as drawn and seeded), or a negative expense in the category it came
  back to (so Shopping's total drops)? The first is simpler; the second gives truer category totals.
- **Changing the home currency with entries:** refused in v1. Later, convert the history with one rate, or keep each
  month in the currency it had?
- **Phase 2 guests** — decided (2026-12-18): a read-only share link to the whole group, 1 to 365 days, revocable.
- **Phase 2 pots** — decided (2026-12-18): one pot model for couples and friends (no per-expense splits); parts are
  weights, equal by default; each expense has For (all by default, some members switched off), like Tricount, so
  friends on a trip note who paid each time and close with the payments; what you put in counts as one expense of yours, not your share of the pot's categories.
- **Spaces** — decided (2026-12-19): payment methods stay per person across spaces; a shared space keeps its
  whole-trip budget beside the monthly ones; an editor may edit and delete anyone's entries;
  import mappings stay per person, like methods.
- **Taking money out of a pot** (evening up the other way, closing it): a negative put-in, or an income entry of
  yours?
