import { ChevronLeft, ChevronRight, Repeat } from "lucide-react";
import { createElement } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";

import type { Category, Entry } from "@/lib/api";
import { cls } from "@/lib/cls";
import { addMonths, formatMonth, thisMonth } from "@/lib/dates";
import { categoryIcon } from "@/lib/icons";
import { formatMoney } from "@/lib/money";

/** An entry's amount as the person typed it, signed by its kind; income in the app's colour. */
export function Amount({ entry, className }: { entry: Pick<Entry, "kind" | "amount" | "currency">; className?: string }) {
  const { i18n } = useTranslation();
  const sign = entry.kind === "income" ? "+" : "−";
  return (
    <span className={cls("font-medium whitespace-nowrap tabular-nums", entry.kind === "income" && "text-primary", className)}>
      {sign}
      {formatMoney(entry.amount, entry.currency, i18n.language)}
    </span>
  );
}

/** A category's icon in its colour. */
export function CategoryIcon({ category, className }: { category?: Category; className?: string }) {
  return (
    <span
      aria-hidden
      className={cls("grid size-8 shrink-0 place-items-center rounded-full", className)}
      style={{ background: `color-mix(in oklab, ${category?.colour ?? "#e5e5ea"} 18%, transparent)` }}
    >
      {createElement(categoryIcon(category?.icon ?? ""), { className: "size-4", style: { color: category?.colour } })}
    </span>
  );
}

/** The month shown, with the months before and after; no month after this one. */
export function MonthPicker({ month, onChange }: { month: string; onChange: (m: string) => void }) {
  const { t, i18n } = useTranslation();
  return (
    <div className="flex items-center gap-1">
      <Button variant="ghost" size="icon-sm" aria-label={t("month.previous")} onClick={() => onChange(addMonths(month, -1))}>
        <ChevronLeft />
      </Button>
      <span aria-live="polite" className="min-w-36 text-center font-medium capitalize">
        {formatMonth(month, i18n.language)}
      </span>
      <Button
        variant="ghost"
        size="icon-sm"
        aria-label={t("month.next")}
        disabled={month >= thisMonth()}
        onClick={() => onChange(addMonths(month, 1))}
      >
        <ChevronRight />
      </Button>
    </div>
  );
}

/** One choice of a few, as radios drawn as a segmented control. */
export function Segmented<T extends string>({
  label,
  value,
  options,
  onChange,
  className,
}: {
  label: string;
  value: T;
  options: { value: T; label: string }[];
  onChange: (v: T) => void;
  className?: string;
}) {
  return (
    <div role="radiogroup" aria-label={label} className={cls("inline-grid grid-flow-col gap-1 rounded-lg bg-muted p-1", className)}>
      {options.map((o) => (
        <button
          key={o.value}
          type="button"
          role="radio"
          aria-checked={value === o.value}
          onClick={() => onChange(o.value)}
          className={cls(
            "rounded-md px-3 py-1.5 text-sm font-medium text-muted-foreground transition-colors",
            value === o.value && "bg-background text-foreground shadow-sm",
          )}
        >
          {o.label}
        </button>
      ))}
    </div>
  );
}


/** Marks an entry a recurring template made. */
export function RecurringMark({ entry }: { entry: Entry }) {
  const { t } = useTranslation();
  if (!entry.recurringId) return null;
  return <Repeat role="img" aria-label={t("activity.recurring")} className="ml-1.5 inline size-3.5 align-[-2px] text-muted-foreground" />;
}
