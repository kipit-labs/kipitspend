import { ArrowDownLeft, ArrowRightLeft, ArrowUpRight, HandCoins, Settings, Wallet } from "lucide-react";
import { createElement, useState } from "react";
import { useTranslation } from "react-i18next";
import { useParams } from "react-router";
import { Button } from "@kipit-labs/kipitidy/button";
import { EmptyState } from "@kipit-labs/kipitidy/empty-state";
import { Meta, MetaItem } from "@kipit-labs/kipitidy/meta";
import { PageBody } from "@kipit-labs/kipitidy/top-bar";
import { StatCard } from "@kipit-labs/kipitidy/stat-card";

import { TopBar } from "@/features/layout/TopBar";
import { ReceiptMark } from "@/features/entries/Receipt";
import { MonthPicker, RecurringMark, Segmented } from "@/features/entries/parts";
import type { Category, Group as GroupT, GroupEntry, GroupEntryInput, Rule, Summary } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { cls } from "@/lib/cls";
import { formatDate, thisMonth } from "@/lib/dates";
import { categoryIcon } from "@/lib/icons";
import { formatMoney } from "@/lib/money";

import { AddGroupEntry } from "./AddGroupEntry";
import { GroupSettings } from "./GroupSettings";
import { GroupEntrySheet } from "./GroupEntrySheet";
import { MemberAvatar } from "./MemberAvatar";
import { Standing } from "./Standing";
import { Members } from "./Members";
import { kindIcon, membersById, useGroup, useGroupCategories, useGroupEntries, useGroupRules, useRole } from "./queries";

type Tab = "activity" | "members";

/** A shared space: what came in and went out, and its members. A viewer reads it; an editor adds and edits. */
export function Group() {
  const { t } = useTranslation();
  const id = useParams().space!;
  const me = useMe().id;
  const [month, setMonth] = useState(thisMonth);
  const g = useGroup(id).data;
  // A group not month by month reads from its start ("").
  const data = useGroupEntries(id, g && !g.monthly ? "" : month, !!g).data;
  const categories = useGroupCategories(id).data ?? [];
  const rules = useGroupRules(id).data ?? [];
  const [tab, setTab] = useState<Tab>("activity");
  const [sheet, setSheet] = useState<{ entry?: GroupEntry; start?: Partial<GroupEntryInput> }>();
  const [settings, setSettings] = useState(false);
  const { canWrite } = useRole(g?.members);
  if (!g || !data) return <TopBar crumbs={[{ label: "" }]} />;
  return (
    <>
      <TopBar
        crumbs={[
          {
            label: (
              <>
                {createElement(kindIcon[g.kind], { className: "size-4 shrink-0 text-muted-foreground", "aria-hidden": true })}
                <span className="truncate">{g.name}</span>
              </>
            ),
          },
        ]}
        title={g.name}
        actions={
          <>
            <Button variant="outline" size="icon" aria-label={t("groups.settings")} onClick={() => setSettings(true)}>
              <Settings />
            </Button>
            {canWrite && <AddGroupEntry group={g} />}
          </>
        }
      />
      <PageBody>
        {g.closedAt && <p className="text-sm text-muted-foreground">{t("groups.isClosed")}</p>}
        <div className="flex flex-wrap items-center gap-3">
          {g.monthly && <MonthPicker month={month} onChange={setMonth} />}
          <Segmented
            label={t("groups.view")}
            value={tab}
            options={(["activity", "members"] as const).map((v) => ({ value: v, label: t(`groups.tabs.${v}`) }))}
            onChange={setTab}
          />
        </div>
        {tab === "activity" ? (
          <Activity group={g} entries={data.entries} summary={data.summary} categories={categories} rules={rules} me={me} onEdit={canWrite ? (entry) => setSheet({ entry }) : undefined} />
        ) : (
          <Members group={g} summary={data.summary} month={g.monthly ? month : undefined} entries={data.entries.length} me={me} onRecord={canWrite ? (start) => setSheet({ start }) : undefined} />
        )}
        {canWrite && <AddGroupEntry group={g} floating />}
        <GroupSettings group={g} open={settings} onOpenChange={setSettings} />
        <GroupEntrySheet group={g} entry={sheet?.entry} start={sheet?.start} open={!!sheet} onOpenChange={(o) => !o && setSheet(undefined)} />
      </PageBody>
    </>
  );
}

type ActivityProps = {
  group: GroupT;
  entries: GroupEntry[];
  summary: Summary;
  categories: Category[];
  rules: Rule[];
  /** The person's account id: none on a share link. */
  me?: string;
  /** Without it, the entries can't be opened. */
  onEdit?: (e: GroupEntry) => void;
};

/** What came in and went out, day by day. */
export function Activity({ group: g, entries, summary: s, categories: cs, rules, me, onEdit }: ActivityProps) {
  const { t, i18n } = useTranslation();
  const categories = new Map(cs.map((c) => [c.id, c]));
  const ruleName = new Map(rules.map((r) => [r.id, r.name]));
  const members = membersById(g.members);
  const fmt = (n: number) => formatMoney(n, g.currency, i18n.language);
  const mine = me ? g.members.findIndex((m) => m.userId === me) : -1;
  const name = (id?: string) => (!id ? t("groupEntry.pot") : g.members[mine]?.id === id ? t("groups.you") : (members.get(id)?.name ?? ""));
  const who = (id: string, text: string) => (
    <>
      <MemberAvatar member={members.get(id) ?? { id }} className="size-4" />
      {text}
    </>
  );
  const days = new Map<string, GroupEntry[]>();
  for (const e of entries) days.set(e.date, [...(days.get(e.date) ?? []), e]);
  return (
    <div className="space-y-6">
      <div className="grid gap-3 sm:grid-cols-3">
        <StatCard icon={Wallet} label={t("groups.left")} value={fmt(s.left)} tone={s.left < 0 ? "bad" : undefined} />
        <StatCard icon={ArrowDownLeft} label={t("groups.in")} value={fmt(s.in)} />
        <StatCard
          icon={ArrowUpRight}
          label={t("groups.spent")}
          value={fmt(s.spent)}
          hint={g.budget > 0 ? t("groups.ofBudget", { budget: fmt(g.budget) }) : undefined}
          tone={g.budget > 0 && s.spent > g.budget ? "bad" : undefined}
        />
      </div>
      {mine >= 0 && (
        <p className="text-sm">
          <Standing balance={s.balances[mine].balance} currency={g.currency} />
        </p>
      )}
      {entries.length === 0 ? (
        <EmptyState icon={HandCoins} title={t("groups.noEntries")} description={t("groups.noEntriesHint")} />
      ) : (
        <ul aria-label={t("groups.tabs.activity")} className="space-y-4">
          {[...days].map(([day, es]) => (
            <li key={day}>
              <h2 className="mb-1 text-sm font-medium text-muted-foreground">{formatDate(day, i18n.language, { weekday: "short", day: "numeric", month: "short" })}</h2>
              <ul className="divide-y rounded-xl border bg-card">
                {es.map((e) => {
                  const c = e.categoryId ? categories.get(e.categoryId) : undefined;
                  const title =
                    e.kind === "spent" ? e.note || c?.name || t("groupEntry.kinds.spent") : e.note || t(`groupEntry.kinds.${e.kind}`);
                  const detail =
                    e.kind === "spent"
                      ? [c?.name, e.memberId ? who(e.memberId, t("groupEntry.paidBy", { name: name(e.memberId) })) : t("groupEntry.fromPot"), e.ruleId && ruleName.get(e.ruleId)]
                      : e.kind === "put_in"
                        ? [e.memberId ? who(e.memberId, name(e.memberId)) : name()]
                        : [`${name(e.memberId)} → ${name(e.toMemberId)}`];
                  const Row = onEdit ? "button" : "div";
                  return (
                    <li key={e.id}>
                      <Row
                        {...(onEdit && { type: "button" as const, onClick: () => onEdit(e) })}
                        className={cls("flex w-full items-center gap-3 p-3 text-left", onEdit && "hover:bg-muted/50")}
                      >
                        <span
                          aria-hidden
                          className="grid size-8 shrink-0 place-items-center rounded-full"
                          style={{ background: `color-mix(in oklab, ${c?.colour ?? "#a3e635"} 18%, transparent)` }}
                        >
                          {createElement(e.kind === "spent" ? categoryIcon(c?.icon ?? "") : e.kind === "put_in" ? HandCoins : ArrowRightLeft, {
                            className: "size-4",
                            style: { color: c?.colour },
                          })}
                        </span>
                        <span className="min-w-0 flex-1">
                          <span className="block truncate">
                            {title}
                            {/* A row that opens has the link in its sheet. */}
                            <RecurringMark entry={e} to={onEdit ? undefined : `/spaces/${g.id}`} />
                            <ReceiptMark entry={e} space={onEdit ? undefined : g.id} />
                          </span>
                          <Meta className="text-sm">
                            {detail.filter(Boolean).map((d, i) => (
                              <MetaItem key={i}>{d}</MetaItem>
                            ))}
                          </Meta>
                        </span>
                        <span className={cls("font-medium whitespace-nowrap tabular-nums", e.kind === "put_in" && "text-primary")}>
                          {e.kind === "spent" ? "−" : e.kind === "put_in" ? "+" : ""}
                          {fmt(e.amount)}
                        </span>
                      </Row>
                    </li>
                  );
                })}
              </ul>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
