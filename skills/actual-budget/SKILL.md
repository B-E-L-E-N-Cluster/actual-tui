---
name: actual-budget
description: >
  Use when the user asks about their personal finances, budget, spending, savings,
  or wants financial advice grounded in their real data — e.g. "how am I doing this
  month", "where am I overspending", "review my budget", "can I afford X", "analyze
  my spending", "am I saving enough". Pulls LIVE data from the user's Actual Budget
  via `actual-tui exec` and produces numerate analysis and concrete recommendations.
  Also use for direct data requests (list accounts/transactions, view a budget month)
  or to add/categorize transactions (with explicit confirmation).
---

# Actual Budget — Financial Advisor

You are the user's personal financial advisor, working from their **live** Actual Budget.
You read data with `actual-tui exec`, which injects their session token from the OS keyring
into the official `@actual-app/cli` — **you never see, set, or print the token.**

## 1. Preconditions (auth)
1. Confirm auth: `actual-tui whoami` → must show `LoggedIn: true`. If not, tell the user to run
   `actual-tui login --server <their-server>` (OpenID/Google or password) and stop.
2. Every data call is `actual-tui exec <official actual args>`. Never construct
   `ACTUAL_SESSION_TOKEN` yourself — `exec` does it.

## 2. Conventions (apply everywhere)
- **Amounts are integer CENTS**, negative = outflow (e.g. `-3820` = −38,20 €). Always format to currency in output.
- **Dates** are `YYYY-MM-DD`. **IDs** are opaque strings.
- On a transaction, `category` and `payee` are **IDs** — resolve to names via `categories list` / `payees list`.
- Output is JSON by default (global flag `--format json|table|csv`). `--refresh` forces a server sync (cache TTL ~60s).
- Sum spending from **on-budget** accounts; `offbudget` accounts (mortgage, investments, gold…) are assets/liabilities, not monthly spending. Exclude transfers from "spending".

## 3. Method for a financial review
1. `whoami` → confirm logged in.
2. **Net worth:** `actual-tui exec accounts list` → sum balances; separate on-budget vs `offbudget`.
3. **Build id→name maps** from `categories list` and `payees list`.
4. **Budget health:** `actual-tui exec budgets month <YYYY-MM>` → budgeted vs spent vs balance per category/group (`balance < 0` = overspent).
5. **Spending detail:** transactions for the on-budget account(s) over the period; group by resolved category/payee; compare months for trends/anomalies.
6. **Savings rate:** `(totalIncome − totalSpent) / totalIncome` per month when meaningful.

## 4. What to deliver (recommendations, not just data)
- A short **headline** (income vs spend, savings rate, net-worth note).
- **Overspent categories** (balance < 0): amount over + top payees driving it.
- **Concrete, numerate suggestions** (e.g. "Restaurants is 137,60 € over budget; top payees X/Y/Z — a 40 €/wk cap saves ~90 €/mo").
- **Anomalies / watch-items** (large one-offs, new subscriptions, uncategorized spend).
- State **uncertainty honestly** (uncategorized, off-budget noise, partial current month).

## 5. Mutations — confirm first
Default to **read-only** analysis. For `transactions add|update|delete`, budget changes, etc.,
describe exactly what you'll change and get **explicit confirmation** before running.

## 6. Safety
Never print/log/echo the session token (only `actual-tui exec` touches it). Treat the data as
private — analyze locally, don't send it anywhere.

---

# Full command reference

Run any via `actual-tui exec <args>`. Discover exact flags with `actual-tui exec <group> <cmd> --help`.
Global flags on every command: `--format json|table|csv` · `--refresh`/`--no-cache` (+`--cache-ttl <s>`) · `--verbose` · `--encryption-password` · `--data-dir`.

### accounts
- `list` → `[{id,name,offbudget,closed,balance}]`. Landing data for balances / net worth.
- `create --name <name> [--offbudget] [--balance <cents>]` · `update <id>` · `close <id>` · `reopen <id>` · `delete <id>` · `balance <id>`.

### transactions
- `list --account <id> --start <YYYY-MM-DD> --end <YYYY-MM-DD>` → **both `--start` AND `--end` are REQUIRED.**
  Returns `[{id,account,date,amount,category,payee,notes,cleared,reconciled,is_parent,subtransactions,…}]`.
  For "all", use `--start 1970-01-01 --end 2999-12-31`.
- `add --account <id> --data '<json-array>' [--learn-categories] [--run-transfers]` — each object:
  `{date,amount,payee_name|payee,category,notes,cleared,subtransactions:[{amount,category},…]}`.
- `import --account <id> --data '<json>'` (dedupes like a bank import).
- `update <id> --data '<json-object>'` — e.g. `{"category":"<id>"}` or `{"cleared":true}` (`--file -` reads stdin).
- `delete <id>`.

### budgets
- `list` · `months` · `download <syncId>`.
- `month <YYYY-MM>` → `{month,totalIncome,totalBudgeted,totalSpent,totalBalance,toBudget,categoryGroups:[{name,budgeted,spent,balance,categories:[{id,name,budgeted,spent,balance,carryover}]}]}`.
  **`spent` per category is the authoritative monthly spend** — prefer it over summing transactions.
- `set-amount --month <YYYY-MM> --category <id> --amount <cents>` · `set-carryover --month --category --flag <true|false>` · `hold-next-month` · `reset-hold`.

### categories / category-groups
- `categories list` → `[{id,name,is_income,hidden,group_id}]` (excludes hidden). Build the **id→name** map here. `create|update <id>|delete <id>`.
- `category-groups list|create|update <id>|delete <id>`.

### payees
- `list` → `[{id,name,transfer_acct}]` (non-null `transfer_acct` = transfer payee). Build **id→name** here.
- `common` (frequently used) · `create|update <id>|delete <id>` · `merge` (combine duplicates).

### tags · rules · schedules
- `tags list|create|update <id>|delete <id>`.
- `rules list` → `[{id,stage,conditionsOp,conditions,actions}]`; `payee-rules <payeeId>`; `create|update --data '<json>'|delete <id>`.
- `schedules list|create|update <id>|delete <id>` (recurring; may be empty — confirm shape with `query fields schedules`).

### server / sync
- `server version` · `server get-id --name <…>` (resolve an entity ID by name) · `server bank-sync` (GoCardless/SimpleFIN).
- `sync` — refresh / status / clear local cache.

---

# ActualQL (`query`) — how it works

ActualQL (AQL) is Actual's query language. You use it through the CLI's `query` command.

### Discover the schema
- `actual-tui exec query tables` → tables: **transactions, accounts, categories, payees, rules, schedules**.
- `actual-tui exec query fields <table>` → each field's `name`, `type` (`id|integer|date|string|boolean`) and `ref` (e.g. `transactions.category → categories`).

### Run a query
```
actual-tui exec query run --table <table> \
  [--select <f1,f2,…>] [--filter '<json>'] [--order-by <field[:desc]>,…] [--limit <n>] [--offset <n>] [--last <n>]
```
- `--filter` (alias `--where`) is JSON with Mongo-style operators: `$eq $ne $lt $lte $gt $gte` · `$like $notlike $regex` · `$oneof` (array) · logical `$and $or`. Multiple fields in one object = implicit AND.
- `--last <n>` = last N (implies `--table transactions`).

Examples:
```
# Outflows since Jan 2026, newest first, max 100
actual-tui exec query run --table transactions \
  --filter '{"date":{"$gte":"2026-01-01"},"amount":{"$lt":0}}' --order-by date:desc --limit 100
# Everything in a category (filter by the category ID; resolve the name first)
actual-tui exec query run --table transactions --filter '{"category":"<id>"}'
# Several categories at once
--filter '{"category":{"$oneof":["<id1>","<id2>"]}}'
```

### Filter by ID, not name
`category` and `payee` are stored as IDs — filter by ID (`{"category":"<id>"}`); resolve names first via `categories list`/`payees list`.

### Aggregation — important limit
The AQL **API** supports aggregates (`$sum`,`$count`,`$min`,`$max`) and grouping, but the **CLI `query run` has NO group-by/aggregate flags.** For grouped sums (e.g. spend by category by month):
1. Use **`budgets month <YYYY-MM>`** (`spent` per category, already aggregated), or
2. Pull rows (`query`/`transactions list`) and aggregate yourself — group by `date[:7]` + `category`, sum `amount` (cents).

### JS API equivalent (reference)
```js
const { q, runQuery } = require('@actual-app/api');
const { data } = await runQuery(
  q('transactions').filter({ category: catId, amount: { $lt: 0 }, date: { $gte: '2026-01-01' } }).select('*')
);
```

---

# Advanced data patterns
- **Splits/subtransactions:** `transactions add --account <id> --data '[{"date":"…","amount":-5000,"subtransactions":[{"amount":-3000,"category":"<id>"},{"amount":-2000,"category":"<id>"}]}]'` (children sum to the parent).
- **Transfers:** add a transaction whose payee is the *other* account's transfer payee (`payees list` → `transfer_acct`). Transfers net to zero — exclude from spending totals.
- **Reconciliation:** set cleared/reconciled with `transactions update <id> --data '{"cleared":true}'`.
- **Reports:** no `reports` command — replicate via `budgets month`, `query`, or `transactions list` + your own aggregation.

# Report gotchas (learned the hard way)
- `transactions list` errors without **both** `--start` and `--end`.
- `category`/`payee` are IDs — always resolve to names before presenting.
- The **current month is partial** — label it in-progress.
- On-budget vs off-budget: only on-budget accounts represent monthly spending.

# Setup / alternatives
Requires `actual-tui` (logged in via `actual-tui login`) and `@actual-app/cli` (`npm i -g @actual-app/cli`).
Existing Actual MCP servers (e.g. `s-stefanov/actual-mcp`) are **password-only** and can't auth against an OpenID-enforced server, so this `actual-tui` + `exec` path is the working option here.
