import { useTranslation } from "react-i18next";

import type { Totals } from "@/lib/api";
import { cls } from "@/lib/cls";
import { formatDate, formatMonth } from "@/lib/dates";
import { formatMoney } from "@/lib/money";

/** Each month's income and spending as two bars, as tall as the card beside it, 10rem at least. */
export function Bars({ months, currency }: { months: (Totals & { month: string })[]; currency: string }) {
  const { t, i18n } = useTranslation();
  const fmt = (n: number) => formatMoney(n, currency, i18n.language);
  const top = Math.max(1, ...months.flatMap((m) => [m.income, m.expense]));
  const many = months.length > 6;
  return (
    <ul className={cls("flex min-h-40 flex-1 items-end", many ? "gap-1 sm:gap-3" : "gap-3")}>
      {months.map((m, i) => (
        // Hover or focus shows the month's figures at once; screen readers read them from the sr-only line.
        <li key={m.month} tabIndex={0} className="group relative flex h-full flex-1 flex-col items-center gap-1 outline-none">
          <span className="sr-only">
            {t("overview.monthLine", { month: formatMonth(m.month, i18n.language), income: fmt(m.income), spent: fmt(m.expense) })}
          </span>
          <span
            aria-hidden
            className={cls(
              "flex w-full flex-1 items-end justify-center rounded-md group-hover:bg-muted/60 group-focus-visible:bg-muted/60",
              many ? "gap-0.5 sm:gap-1" : "gap-1",
            )}
          >
            <span className="w-full max-w-3 rounded-t bg-primary" style={{ height: `${(m.income * 100) / top}%` }} />
            <span className="w-full max-w-3 rounded-t bg-muted-foreground/40" style={{ height: `${(m.expense * 100) / top}%` }} />
          </span>
          <span aria-hidden className="text-xs text-muted-foreground capitalize">
            {many ? formatDate(m.month, i18n.language, { month: "narrow" }) : formatMonth(m.month, i18n.language, true)}
          </span>
          <div
            aria-hidden
            className={cls(
              "pointer-events-none absolute top-0 z-10 hidden w-max space-y-1 rounded-lg border bg-popover p-3 text-sm shadow-md group-hover:block group-focus-visible:block",
              // The edge months open inward, so the card stays in the chart.
              i < months.length / 3 ? "left-0" : i >= (months.length * 2) / 3 ? "right-0" : "left-1/2 -translate-x-1/2",
            )}
          >
            <p className="font-medium capitalize">{formatMonth(m.month, i18n.language)}</p>
            <Figure colour="bg-primary" label={t("totals.income")} value={fmt(m.income)} />
            <Figure colour="bg-muted-foreground/40" label={t("totals.spent")} value={fmt(m.expense)} />
            <Figure label={t("overview.left")} value={fmt(m.income - m.expense)} />
          </div>
        </li>
      ))}
    </ul>
  );
}

/** A line of the month card: a colour mark, a label, the amount. */
function Figure({ colour, label, value }: { colour?: string; label: string; value: string }) {
  return (
    <p className="flex items-center gap-2">
      <span className={cls("size-2.5 rounded-sm", colour ?? "invisible")} />
      <span className="text-muted-foreground">{label}</span>
      <span className="ml-auto pl-4 font-medium tabular-nums">{value}</span>
    </p>
  );
}
