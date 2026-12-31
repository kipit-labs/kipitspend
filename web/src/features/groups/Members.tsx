import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { ConfirmDialog } from "@kipit-labs/kipitidy/confirm-dialog";

import { api, type Group, type GroupEntryInput, type Payment, type Summary } from "@/lib/api";
import { cls } from "@/lib/cls";
import { formatMonth, today } from "@/lib/dates";
import { formatMoney } from "@/lib/money";

import { MemberAvatar } from "./MemberAvatar";
import { Standing } from "./Standing";
import { refreshGroup } from "./queries";

type Props = {
  group: Group;
  /** The month's summary (YYYY-MM; none for a group not month by month: all of it), and how many entries it has. */
  summary: Summary;
  month?: string;
  entries: number;
  /** The person's account id: none on a share link. */
  me?: string;
  /** Without it, nothing can be recorded nor settled. */
  onRecord?: (e: Partial<GroupEntryInput>) => void;
};

/** A month's members: who put in how much against their part and what they carried over, the put-ins that even
 * everyone up, and the payments that settle everything as the month ends. */
export function Members({ group: g, summary: s, month, entries, me, onRecord }: Props) {
  const { t, i18n } = useTranslation();
  const qc = useQueryClient();
  const settle = useMutation({ mutationFn: () => api.settle(g.id, month!), onSuccess: () => refreshGroup(qc) });
  const monthName = month ? formatMonth(month, i18n.language) : "";
  const fmt = (n: number) => formatMoney(n, g.currency, i18n.language);
  const total = g.members.reduce((n, m) => n + m.weight, 0);
  const top = Math.max(1, ...s.balances.map((b) => Math.abs(b.balance)));
  // Sentences name everyone, "you" included: "You puts in" wouldn't read.
  const name = (id: string) => g.members.find((m) => m.id === id)?.name ?? "";
  const isMe = (id: string) => !!me && g.members.find((m) => m.id === id)?.userId === me;
  const pays = (p: Payment) =>
    !p.from
      ? t("groups.potPays", { to: name(p.to), amount: fmt(p.amount) })
      : !p.to
        ? t("groups.putsIn", { name: name(p.from), amount: fmt(p.amount) })
        : t("groups.pays", { from: name(p.from), to: name(p.to), amount: fmt(p.amount) });
  const record = (p: Payment): Partial<GroupEntryInput> =>
    p.to ? { kind: "transfer", amount: p.amount, memberId: p.from || undefined, toMemberId: p.to, date: today() } : { kind: "put_in", amount: p.amount, memberId: p.from, date: today() };
  return (
    <div className="grid gap-6 lg:grid-cols-[3fr_2fr]">
      <section aria-labelledby="who-put-in" className="min-w-0 space-y-3 rounded-xl border bg-card p-4">
        <h2 id="who-put-in" className="font-heading font-semibold">
          {t("groups.whoPutIn")}
        </h2>
        <ul aria-labelledby="who-put-in" className="divide-y">
          {g.members.map((m, i) => {
            const b = s.balances[i];
            return (
              <li key={m.id} className="flex items-center gap-3 py-2.5">
                <MemberAvatar member={m} className="size-8" />
                <span className="min-w-0 flex-1">
                  <span className="block truncate">
                    {name(m.id)}<span className="text-sm text-muted-foreground">&emsp;{Math.round((m.weight / total) * 100)}%</span>
                    {/* A share link has no account ids (no me): nobody is told apart there. */}
                    {me && !m.userId && <span className="ml-2 text-xs text-muted-foreground">{t("groups.guest")}</span>}
                  </span>
                  <span className="block text-sm text-muted-foreground">{t("groups.putInOfPart", { putIn: fmt(b.putIn), part: fmt(b.part) })}</span>
                  {!!b.carried && (
                    <span className="block text-sm text-muted-foreground">
                      {t(b.carried > 0 ? "groups.carriedAhead" : "groups.carriedBehind", { amount: fmt(Math.abs(b.carried)) })}
                    </span>
                  )}
                </span>
                <span aria-hidden className="relative hidden h-1.5 w-24 rounded-full bg-muted sm:block">
                  <i
                    className={cls("absolute h-full rounded-full", b.balance >= 0 ? "left-1/2 bg-primary" : "right-1/2 bg-destructive")}
                    style={{ width: `${(Math.abs(b.balance) / top) * 50}%` }}
                  />
                </span>
                <span className="max-w-1/2 min-w-0 text-right break-words">
                  <Standing balance={b.balance} currency={g.currency} name={isMe(m.id) ? undefined : name(m.id)} />
                </span>
              </li>
            );
          })}
        </ul>
      </section>

      <div className="min-w-0 space-y-6">
        <section aria-labelledby="even-up" className="space-y-3 rounded-xl border bg-card p-4">
          <div>
            <h2 id="even-up" className="font-heading font-semibold">
              {t("groups.evenUp")}
            </h2>
            <p className="text-sm text-muted-foreground">{t("groups.evenUpHint")}</p>
          </div>
          {s.evenUp.length === 0 ? (
            <p className="text-sm">{t("groups.allEven")}</p>
          ) : (
            <ul aria-labelledby="even-up" className="divide-y">
              {s.evenUp.map((p) => (
                <li key={p.from} className="flex items-center gap-2 py-2">
                  <span className="min-w-0 flex-1 text-sm break-words">{t("groups.putsIn", { name: name(p.from), amount: fmt(p.amount) })}</span>
                  {onRecord && (
                    <Button size="sm" variant="outline" onClick={() => onRecord(record(p))}>
                      {t("groups.record")}
                    </Button>
                  )}
                </li>
              ))}
            </ul>
          )}
        </section>

        <section aria-labelledby="closing" className="space-y-3 rounded-xl border bg-card p-4">
          <div>
            <h2 id="closing" className="font-heading font-semibold">
              {t("groups.closing")}
            </h2>
            <p className="text-sm text-muted-foreground">{month ? t("groups.closingHint", { month: monthName }) : t("groups.closingHintAll")}</p>
          </div>
          {s.close.length === 0 ? (
            <p className="text-sm">
              {t("groups.nothingToClose")} {month && entries > 0 && t("groups.settled", { month: monthName })}
            </p>
          ) : (
            <ul aria-labelledby="closing" className="divide-y">
              {s.close.map((p) => (
                <li key={`${p.from}-${p.to}`} className="flex items-center gap-2 py-2">
                  <span className="min-w-0 flex-1 text-sm break-words">{pays(p)}</span>
                  {onRecord && (
                    <Button size="sm" variant="outline" onClick={() => onRecord(record(p))}>
                      {t("groups.record")}
                    </Button>
                  )}
                </li>
              ))}
            </ul>
          )}
          {onRecord && month && s.close.length > 0 && (
            <ConfirmDialog
              trigger={
                <Button className="w-full" disabled={settle.isPending}>
                  {t("groups.settle", { month: monthName })}
                </Button>
              }
              title={t("groups.settleTitle", { month: monthName })}
              description={t("groups.settleHint")}
              confirmLabel={t("groups.settle", { month: monthName })}
              cancelLabel={t("groups.cancel")}
              onConfirm={() => settle.mutate()}
            />
          )}
        </section>
      </div>
    </div>
  );
}
