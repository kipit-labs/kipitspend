import { useTranslation } from "react-i18next";

import { cls } from "@/lib/cls";
import { formatMoney } from "@/lib/money";

/** Where someone stands: ahead or behind their part. */
export function Standing({ balance, currency, name }: { balance: number; currency: string; name?: string }) {
  const { t, i18n } = useTranslation();
  const amount = formatMoney(Math.abs(balance), currency, i18n.language);
  const key = balance > 0 ? "ahead" : balance < 0 ? "behind" : "even";
  return (
    <span className={cls("font-medium tabular-nums", balance > 0 && "text-primary", balance < 0 && "text-destructive")}>
      {t(`groups.standing.${name ? "their" : "you"}.${key}`, { amount, name })}
    </span>
  );
}
