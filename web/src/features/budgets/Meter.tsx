import { useTranslation } from "react-i18next";

import { cls } from "@/lib/cls";
import { formatMoney } from "@/lib/money";

/** What is spent against a limit: a bar, red once over, and what is left or over. */
export function Meter({ spent, limit, currency, colour }: { spent: number; limit: number; currency: string; colour?: string }) {
  const { t, i18n } = useTranslation();
  const over = spent > limit;
  const fmt = (n: number) => formatMoney(n, currency, i18n.language);
  return (
    <div className="space-y-1">
      <div
        role="meter"
        aria-valuemin={0}
        aria-valuemax={limit}
        aria-valuenow={Math.min(spent, limit)}
        aria-valuetext={t("budgets.of", { spent: fmt(spent), limit: fmt(limit) })}
        className="h-2 overflow-hidden rounded-full bg-muted"
      >
        <div
          className={cls("h-full rounded-full", over ? "bg-destructive" : !colour && "bg-primary")}
          style={{ width: `${Math.min(100, (spent * 100) / limit)}%`, background: over ? undefined : colour }}
        />
      </div>
      <p className="flex justify-between text-xs text-muted-foreground tabular-nums">
        <span>{t("budgets.of", { spent: fmt(spent), limit: fmt(limit) })}</span>
        <span className={cls(over && "font-medium text-destructive")}>
          {over ? t("budgets.over", { amount: fmt(spent - limit) }) : t("budgets.left", { amount: fmt(limit - spent) })}
        </span>
      </p>
    </div>
  );
}
