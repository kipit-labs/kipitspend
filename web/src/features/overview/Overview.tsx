import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowDownLeft, ArrowUpRight, ChartPie, Target, Wallet } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Link, useNavigate } from "react-router";
import { EmptyState } from "@kipit-labs/kipitidy/empty-state";
import { FloatingSelect } from "@kipit-labs/kipitidy/floating-select";
import { InstallCard } from "@kipit-labs/kipitidy/install-card";
import { PageBody } from "@kipit-labs/kipitidy/top-bar";
import { StatCard } from "@kipit-labs/kipitidy/stat-card";

import { Meter } from "@/features/budgets/Meter";
import { TopBar } from "@/features/layout/TopBar";
import { AddEntry } from "@/features/entries/AddEntry";
import { useCurrentSpace } from "@/features/groups/queries";
import { EntrySheet } from "@/features/entries/EntrySheet";
import { Amount, CategoryIcon, MonthPicker, Segmented } from "@/features/entries/parts";
import { byId, useCategories } from "@/features/entries/queries";
import { currencyOptions } from "@/lib/currencies";
import { api, keepInSpace, type Entry, type Overview as Data } from "@/lib/api";
import { authQuery, useMe } from "@/lib/auth";
import { cls } from "@/lib/cls";
import { daysLeft, formatDate, thisMonth } from "@/lib/dates";
import { formatMoney } from "@/lib/money";

import { Bars } from "./Bars";

/** Switches the overview between a month and a year, each a page of its own. */
export function Period({ value }: { value: "month" | "year" }) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const { base } = useCurrentSpace();
  return (
    <Segmented
      label={t("year.period")}
      value={value}
      options={(["month", "year"] as const).map((p) => ({ value: p, label: t(`year.periods.${p}`) }))}
      onChange={(p) => void navigate(p === "year" ? `${base}/year` : base ? `${base}/overview` : "/")}
    />
  );
}

/** Home: a month's income, spending and what is left, the six months to it, spending by category, its latest entries. */
export function Overview() {
  const { t } = useTranslation();
  const [month, setMonth] = useState(thisMonth);
  const o = useQuery({ queryKey: ["overview", month], queryFn: () => api.overview(month), placeholderData: keepInSpace });
  // A shared space's entries are added in its ledger, in its own currency.
  const { shared } = useCurrentSpace();
  const empty = !shared && o.data && !o.isPlaceholderData && month === thisMonth() && o.data.latest.length === 0 && o.data.months.every((m) => !m.income && !m.expense);
  return (
    <>
      <TopBar crumbs={[{ label: t("nav.overview") }]} actions={shared ? undefined : <AddEntry />} />
      <PageBody>
        <InstallCard
          title={t("install.title")}
          description={t("install.description")}
          iosDescription={t("install.ios")}
          installLabel={t("install.install")}
          failedLabel={t("errors.generic")}
          dismissLabel={t("install.dismiss")}
        />
        {empty ? (
          <FirstSteps />
        ) : (
          <>
            <div className="flex flex-wrap items-center justify-between gap-2">
              <MonthPicker month={month} onChange={setMonth} />
              <Period value="month" />
            </div>
            {o.data && <Month data={o.data} />}
          </>
        )}
      </PageBody>
    </>
  );
}

/** Before the first entry: the home currency, which changes only until then. */
function FirstSteps() {
  const { t, i18n } = useTranslation();
  const qc = useQueryClient();
  const me = useMe();
  const set = useMutation({
    mutationFn: api.setHomeCurrency,
    onSuccess: () => qc.invalidateQueries({ queryKey: authQuery.queryKey }),
  });
  return (
    <EmptyState
      icon={ChartPie}
      title={t("overview.empty")}
      description={t("overview.emptyDescription")}
      action={
        <FloatingSelect
          label={t("overview.homeCurrency")}
          value={me.homeCurrency}
          onValueChange={(c) => set.mutate(c)}
          disabled={set.isPending}
          options={currencyOptions(i18n.language)}
          className="w-48"
        />
      }
    />
  );
}

function Month({ data }: { data: Data }) {
  const { t, i18n } = useTranslation();
  const cats = byId(useCategories().data);
  const [editing, setEditing] = useState<Entry>();
  const { shared, base } = useCurrentSpace();
  const fmt = (n: number) => formatMoney(n, data.currency, i18n.language);
  const now = data.months.at(-1)!;
  const before = data.months.at(-2)!;
  const left = now.income - now.expense;
  const change = before.expense ? Math.round(((now.expense - before.expense) * 100) / before.expense) : null;
  const spent = data.byCategory.reduce((s, c) => s + c.amount, 0);
  const limit = (id: string) => data.budgets.find((b) => b.categoryId === id)?.monthLimit;
  const overall = limit("");
  return (
    <>
      <div className={cls("grid gap-3", overall ? "sm:grid-cols-2 xl:grid-cols-4" : "sm:grid-cols-3")}>
        <StatCard icon={ArrowDownLeft} label={t("totals.income")} value={fmt(now.income)} />
        <StatCard
          icon={ArrowUpRight}
          label={t("totals.spent")}
          value={fmt(now.expense)}
          hint={change === null ? undefined : t("overview.change", { change: new Intl.NumberFormat(i18n.language, { signDisplay: "exceptZero" }).format(change) })}
        />
        <StatCard icon={Wallet} label={t("overview.left")} value={fmt(left)} tone={left < 0 ? "bad" : undefined} />
        {!!overall && (
          <StatCard
            icon={Target}
            label={t("overview.budgetLeft")}
            value={fmt(overall - now.expense)}
            tone={overall < now.expense ? "bad" : undefined}
            hint={
              daysLeft(data.month) > 0
                ? t("overview.daysLeft", { count: daysLeft(data.month), limit: fmt(overall) })
                : t("budgets.of", { spent: fmt(now.expense), limit: fmt(overall) })
            }
          />
        )}
      </div>

      <div className="grid gap-6 lg:grid-cols-2">
        <section className="flex flex-col gap-3 rounded-xl border bg-card p-4">
          <h2 className="font-heading font-semibold">{t("overview.months")}</h2>
          <Bars months={data.months} currency={data.currency} />
        </section>

        <section className="space-y-3 rounded-xl border bg-card p-4">
          <h2 className="font-heading font-semibold">{t("overview.byCategory")}</h2>
          {data.byCategory.length === 0 ? (
            <p className="text-sm text-muted-foreground">{t("overview.noSpending")}</p>
          ) : (
            <ul className="space-y-3">
              {data.byCategory.map((b) => {
                const c = cats.get(b.categoryId);
                return (
                  <li key={b.categoryId} className="flex items-center gap-3">
                    <CategoryIcon category={c} />
                    <div className="min-w-0 flex-1 space-y-1">
                      <div className="flex justify-between gap-2 text-sm">
                        <span className="truncate">{c?.name}</span>
                        <span className="font-medium tabular-nums">{fmt(b.amount)}</span>
                      </div>
                      {limit(b.categoryId) ? (
                        <Meter spent={b.amount} limit={limit(b.categoryId)!} currency={data.currency} colour={c?.colour} />
                      ) : (
                        <div aria-hidden className="h-1.5 overflow-hidden rounded-full bg-muted">
                          <div className="h-full rounded-full" style={{ width: `${(b.amount * 100) / spent}%`, background: c?.colour }} />
                        </div>
                      )}
                    </div>
                  </li>
                );
              })}
            </ul>
          )}
        </section>
      </div>

      {data.month === thisMonth() && <ComingUp />}

      <section className="space-y-3">
        <h2 className="font-heading font-semibold">{t("overview.latest")}</h2>
        {data.latest.length === 0 ? (
          <p className="text-sm text-muted-foreground">{t("activity.empty")}</p>
        ) : (
          <ul className="divide-y rounded-xl border bg-card">
            {data.latest.map((e) => {
              const c = cats.get(e.categoryId);
              const row = (
                <>
                  <CategoryIcon category={c} />
                  <span className="min-w-0 flex-1">
                    <span className="block truncate">{e.note || c?.name}</span>
                    <span className="block text-xs text-muted-foreground">{formatDate(e.date, i18n.language)}</span>
                  </span>
                  <Amount entry={e} />
                </>
              );
              // A shared space's entry opens in its ledger, where who paid and the shares are.
              return (
                <li key={e.id}>
                  {shared ? (
                    <Link to={base} className="flex w-full items-center gap-3 p-3 text-left">
                      {row}
                    </Link>
                  ) : (
                    <button type="button" onClick={() => setEditing(e)} className="flex w-full items-center gap-3 p-3 text-left">
                      {row}
                    </button>
                  )}
                </li>
              );
            })}
          </ul>
        )}
      </section>
      <EntrySheet entry={editing} open={!!editing} onOpenChange={(o) => !o && setEditing(undefined)} />
    </>
  );
}

/** The next dates of the active recurring entries, soonest first. */
function ComingUp() {
  const { t, i18n } = useTranslation();
  const cats = byId(useCategories().data);
  const list = useQuery({ queryKey: ["recurring"], queryFn: api.recurring });
  const { base } = useCurrentSpace();
  const next = (list.data ?? [])
    .filter((r) => !r.paused)
    .sort((a, b) => a.nextDate.localeCompare(b.nextDate))
    .slice(0, 5);
  if (next.length === 0) return null;
  return (
    <section className="space-y-3">
      <div className="flex items-baseline justify-between gap-2">
        <h2 className="font-heading font-semibold">{t("overview.comingUp")}</h2>
        <Link to={`${base}/recurring`} className="text-sm text-muted-foreground hover:text-foreground">
          {t("overview.allRecurring")}
        </Link>
      </div>
      <ul className="divide-y rounded-xl border bg-card">
        {next.map((r) => {
          const c = cats.get(r.categoryId);
          return (
            <li key={r.id} className="flex items-center gap-3 p-3">
              <CategoryIcon category={c} />
              <span className="min-w-0 flex-1">
                <span className="block truncate">{r.note || c?.name}</span>
                <span className="block text-xs text-muted-foreground">{formatDate(r.nextDate, i18n.language)}</span>
              </span>
              <Amount entry={r} />
            </li>
          );
        })}
      </ul>
    </section>
  );
}
