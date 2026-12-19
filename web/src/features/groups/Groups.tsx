import { createElement, useState } from "react";
import { Plus, Users } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { Button } from "@kipit-labs/kipitidy/button";
import { EmptyState } from "@kipit-labs/kipitidy/empty-state";
import { PageBody } from "@kipit-labs/kipitidy/top-bar";

import { TopBar } from "@/features/layout/TopBar";
import type { GroupCard } from "@/lib/api";
import { cls } from "@/lib/cls";
import { formatDate } from "@/lib/dates";
import { formatMoney } from "@/lib/money";

import { GroupSheet } from "./GroupSheet";
import { kindIcon, useGroups } from "./queries";

/** The person's groups, a card each; closed ones folded below. */
export function Groups() {
  const { t } = useTranslation();
  const groups = useGroups().data;
  const [adding, setAdding] = useState(false);
  const open = groups?.filter((g) => !g.closedAt) ?? [];
  const closed = groups?.filter((g) => g.closedAt) ?? [];
  const add = (
    <Button onClick={() => setAdding(true)}>
      <Plus />
      {t("groups.new")}
    </Button>
  );
  return (
    <>
      <TopBar crumbs={[{ label: t("nav.groups") }]} actions={groups?.length ? add : undefined} />
      <PageBody>
        <p className="text-sm text-muted-foreground">{t("groups.hint")}</p>
        {groups?.length === 0 && <EmptyState icon={Users} title={t("groups.none")} description={t("groups.noneHint")} action={add} />}
        {open.length > 0 && (
          <ul aria-label={t("nav.groups")} className="grid gap-3 lg:grid-cols-2">
            {open.map((g) => (
              <Card key={g.id} group={g} />
            ))}
          </ul>
        )}
        {closed.length > 0 && (
          <section aria-labelledby="closed" className="space-y-3">
            <h2 id="closed" className="text-sm text-muted-foreground">
              {t("groups.closed")}
            </h2>
            <ul aria-labelledby="closed" className="grid gap-3 opacity-70 lg:grid-cols-2">
              {closed.map((g) => (
                <Card key={g.id} group={g} />
              ))}
            </ul>
          </section>
        )}
        <GroupSheet open={adding} onOpenChange={setAdding} />
      </PageBody>
    </>
  );
}

function Card({ group: g }: { group: GroupCard }) {
  const { t, i18n } = useTranslation();
  const fmt = (n: number) => formatMoney(n, g.currency, i18n.language);
  const dates = [g.starts, g.ends].filter(Boolean).map((d) => formatDate(d!, i18n.language, { day: "numeric", month: "short" }));
  return (
    <li>
      <Link to={`/groups/${g.id}`} className="block space-y-3 rounded-xl border bg-card p-4 transition-colors hover:bg-muted/50">
        <div className="flex items-center gap-3">
          {createElement(kindIcon[g.kind], { className: "size-5 text-muted-foreground", "aria-hidden": true })}
          <h2 className="min-w-0 flex-1 truncate font-medium">{g.name}</h2>
          <span className="text-sm text-muted-foreground">{dates.length ? dates.join(" – ") : t(`groups.kinds.${g.kind}`)}</span>
        </div>
        {g.budget > 0 && (
          <div className="h-2 overflow-hidden rounded-full bg-muted" aria-hidden>
            <div className="h-full rounded-full bg-primary" style={{ width: `${Math.min(100, (g.spent / g.budget) * 100)}%` }} />
          </div>
        )}
        <div className="flex flex-wrap justify-between gap-2 text-sm">
          <span className="text-muted-foreground">
            {g.budget > 0 ? t("groups.spentOf", { spent: fmt(g.spent), budget: fmt(g.budget) }) : t("groups.leftInPot", { amount: fmt(g.left) })}
          </span>
          <Standing balance={g.balance} currency={g.currency} />
        </div>
      </Link>
    </li>
  );
}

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
