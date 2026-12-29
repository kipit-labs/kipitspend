import { useQuery } from "@tanstack/react-query";
import { ArrowDownLeft, ArrowUpRight, Wallet } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { PageBody } from "@kipit-labs/kipitidy/top-bar";
import { StatCard } from "@kipit-labs/kipitidy/stat-card";

import { AddEntry } from "@/features/entries/AddEntry";
import { CategoryIcon, YearPicker } from "@/features/entries/parts";
import { byId, useCategories } from "@/features/entries/queries";
import { useCurrentSpace } from "@/features/groups/queries";
import { TopBar } from "@/features/layout/TopBar";
import { api, keepInSpace, type Kind, type Totals, type Year as Data } from "@/lib/api";
import { cls } from "@/lib/cls";
import { formatDate, thisMonth } from "@/lib/dates";
import { formatMoney } from "@/lib/money";

import { Bars } from "./Bars";
import { Period } from "./Overview";

/** A year against the year before: its income, spending and what is left, by month and by category. */
export function Year() {
  const { t } = useTranslation();
  const [year, setYear] = useState(() => Number(thisMonth().slice(0, 4)));
  // Under "overview", so what refreshes the month's figures refreshes these.
  const y = useQuery({ queryKey: ["overview", "year", year], queryFn: () => api.year(year), placeholderData: keepInSpace });
  const { shared } = useCurrentSpace();
  return (
    <>
      <TopBar crumbs={[{ label: t("nav.overview") }]} actions={shared ? undefined : <AddEntry />} />
      <PageBody>
        <div className="flex flex-wrap items-center justify-between gap-2">
          <YearPicker year={year} onChange={setYear} />
          <Period value="year" />
        </div>
        {y.data && <Figures data={y.data} />}
      </PageBody>
    </>
  );
}

const left = (t: Totals) => t.income - t.expense;

function Figures({ data }: { data: Data }) {
  const { t, i18n } = useTranslation();
  const before = data.comparedTo.slice(0, 4);
  const fmt = (n: number) => formatMoney(n, data.currency, i18n.language);
  const change = useChange();
  const hint = (now: number, was: number) => {
    const by = change(now, was);
    return by ? t("year.inChange", { amount: fmt(was), year: before, change: by }) : t("year.in", { amount: fmt(was), year: before });
  };
  if (data.byCategory.length === 0) return <p className="text-sm text-muted-foreground">{t("year.empty", { year: data.year, before })}</p>;
  return (
    <>
      <div className="space-y-2">
        <div className="grid gap-3 sm:grid-cols-3">
          <StatCard icon={ArrowDownLeft} label={t("totals.income")} value={fmt(data.total.income)} hint={hint(data.total.income, data.before.income)} />
          <StatCard icon={ArrowUpRight} label={t("totals.spent")} value={fmt(data.total.expense)} hint={hint(data.total.expense, data.before.expense)} />
          <StatCard
            icon={Wallet}
            label={t("overview.left")}
            value={fmt(left(data.total))}
            tone={left(data.total) < 0 ? "bad" : undefined}
            hint={t("year.in", { amount: fmt(left(data.before)), year: before })}
          />
        </div>
        {!data.comparedTo.endsWith("-12-31") && (
          <p className="text-sm text-muted-foreground">
            {t("year.until", { year: before, date: formatDate(data.comparedTo, i18n.language, { day: "numeric", month: "long" }) })}
          </p>
        )}
      </div>
      <section aria-labelledby="months" className="space-y-4 rounded-xl border bg-card p-4">
        <h2 id="months" className="font-heading font-semibold">
          {t("year.months")}
        </h2>
        <div className="flex h-48">
          <Bars months={data.months} currency={data.currency} />
        </div>
        <Months data={data} />
      </section>
      <div className="grid items-start gap-6 lg:grid-cols-2">
        <Categories data={data} kind="expense" title={t("year.spending")} />
        <Categories data={data} kind="income" title={t("year.income")} />
      </div>
    </>
  );
}

/** now against was, in signed whole percents; none from nothing. */
function useChange() {
  const { i18n } = useTranslation();
  return (now: number, was: number) =>
    was ? new Intl.NumberFormat(i18n.language, { signDisplay: "exceptZero", maximumFractionDigits: 0 }).format(((now - was) * 100) / was) : undefined;
}

const cell = "py-2 pl-3 text-right align-top font-medium whitespace-nowrap tabular-nums";
const under = "block text-xs font-normal text-muted-foreground";

/** Each month's figures, the year before's under them. */
function Months({ data }: { data: Data }) {
  const { t, i18n } = useTranslation();
  const fmt = (n: number) => (n ? formatMoney(n, data.currency, i18n.language) : "–");
  const row = (name: string, now: Totals, was: Totals, counted: boolean) => (
    <tr key={name}>
      <th scope="row" className="py-2 text-left align-top font-medium">
        <span className="capitalize">{name}</span>
        {counted && <span className={under}>{data.comparedTo.slice(0, 4)}</span>}
      </th>
      {[(x: Totals) => x.income, (x: Totals) => x.expense, left].map((of, i) => (
        <td key={i} className={cls(cell, i === 2 && of(now) < 0 && "text-destructive")}>
          {fmt(of(now))}
          {counted && <span className={under}>{fmt(of(was))}</span>}
        </td>
      ))}
    </tr>
  );
  return (
    <div className="overflow-x-auto">
      <table className="w-full text-sm">
        <thead className="text-muted-foreground">
          <tr>
            <th scope="col" className="text-left font-normal">
              {t("year.month")}
            </th>
            <th scope="col" className="pl-3 text-right font-normal">
              <span className="mr-1.5 inline-block size-2.5 rounded-sm bg-primary" aria-hidden />
              {t("totals.income")}
            </th>
            <th scope="col" className="pl-3 text-right font-normal">
              <span className="mr-1.5 inline-block size-2.5 rounded-sm bg-muted-foreground/40" aria-hidden />
              {t("totals.spent")}
            </th>
            <th scope="col" className="pl-3 text-right font-normal">
              {t("overview.left")}
            </th>
          </tr>
        </thead>
        <tbody className="divide-y">
          {data.months.map((m) =>
            // A month the year before doesn't count yet has nothing to compare with.
            row(formatDate(m.month, i18n.language, { month: "long" }), m, m.before, m.month.slice(5) <= data.comparedTo.slice(5, 7)),
          )}
        </tbody>
      </table>
    </div>
  );
}

/** What each category of kind adds up to, beside the year before. */
function Categories({ data, kind, title }: { data: Data; kind: Kind; title: string }) {
  const { t, i18n } = useTranslation();
  const cats = byId(useCategories().data);
  const change = useChange();
  const fmt = (n: number) => (n ? formatMoney(n, data.currency, i18n.language) : "–");
  const list = data.byCategory.filter((c) => c.kind === kind);
  if (list.length === 0) return null;
  return (
    <section aria-labelledby={kind} className="space-y-3 rounded-xl border bg-card p-4">
      <h2 id={kind} className="font-heading font-semibold">
        {title}
      </h2>
      <div className="overflow-x-auto">
        <table className="w-full text-sm">
          <thead className="text-muted-foreground">
            <tr>
              <th scope="col" className="text-left font-normal">
                {t("year.category")}
              </th>
              <th scope="col" className="pl-3 text-right font-normal">
                {data.year}
              </th>
              <th scope="col" className="pl-3 text-right font-normal">
                {data.comparedTo.slice(0, 4)}
              </th>
            </tr>
          </thead>
          <tbody className="divide-y">
            {list.map((c) => {
              const by = change(c.amount, c.before);
              return (
                <tr key={c.categoryId}>
                  <th scope="row" className="py-2 text-left font-normal">
                    <span className="flex items-center gap-3">
                      <CategoryIcon category={cats.get(c.categoryId)} />
                      <span className="min-w-0 break-words">{cats.get(c.categoryId)?.name}</span>
                    </span>
                  </th>
                  <td className={cell}>
                    {fmt(c.amount)}
                    {by && <span className={under}>{by} %</span>}
                  </td>
                  <td className={cls(cell, "font-normal text-muted-foreground")}>{fmt(c.before)}</td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
    </section>
  );
}
