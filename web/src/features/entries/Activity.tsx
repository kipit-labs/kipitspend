import { useInfiniteQuery } from "@tanstack/react-query";
import { List, Search } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Badge } from "@kipit-labs/kipitidy/badge";
import { Button } from "@kipit-labs/kipitidy/button";
import { EmptyState } from "@kipit-labs/kipitidy/empty-state";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";
import { FloatingSelect } from "@kipit-labs/kipitidy/floating-select";
import { Meta, MetaItem } from "@kipit-labs/kipitidy/meta";
import { PageBody } from "@kipit-labs/kipitidy/top-bar";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@kipit-labs/kipitidy/table";

import { TopBar } from "@/features/layout/TopBar";
import { api, keepInSpace, type Category, type Entry, type Kind, type PaymentMethod, type Totals } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { formatDate, thisMonth } from "@/lib/dates";
import { methodIcon } from "@/lib/icons";
import { formatMoney } from "@/lib/money";

import { AddEntry } from "./AddEntry";
import { EntrySheet } from "./EntrySheet";
import { ReceiptMark } from "./Receipt";
import { Amount, CategoryIcon, MonthPicker, RecurringMark, Segmented } from "./parts";
import { byId, useCategories, useMethods } from "./queries";

type KindFilter = Kind | "all";

/** Every entry of a month, searchable by note, by category and kind: a table from md, by day on phones. */
export function Activity() {
  const { t } = useTranslation();
  const [month, setMonth] = useState(thisMonth);
  const [kind, setKind] = useState<KindFilter>("all");
  const [category, setCategory] = useState("");
  const [q, setQ] = useState("");
  const [editing, setEditing] = useState<Entry>();
  const categories = useCategories().data;
  const cats = byId(categories);
  const methods = byId(useMethods().data);
  const filter = { month, kind: kind === "all" ? undefined : kind, category: category || undefined, q: q.trim() || undefined };
  const pages = useInfiniteQuery({
    queryKey: ["entries", filter],
    queryFn: ({ pageParam }) => api.entries(filter, pageParam),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (p) => p.next,
    placeholderData: keepInSpace,
  });
  const entries = pages.data?.pages.flatMap((p) => p.entries) ?? [];
  const totals = pages.data?.pages[0].totals;

  return (
    <>
      <TopBar crumbs={[{ label: t("nav.activity") }]} actions={<AddEntry />} />
      <PageBody>
        <div className="flex flex-wrap items-center gap-3">
          <MonthPicker month={month} onChange={setMonth} />
          <Segmented
            label={t("activity.kind")}
            value={kind}
            options={(["all", "expense", "income"] as const).map((k) => ({ value: k, label: t(`activity.kinds.${k}`) }))}
            onChange={setKind}
          />
          <FloatingSelect
            label={t("entry.category")}
            value={category || "all"}
            onValueChange={(c) => setCategory(c === "all" ? "" : c)}
            options={[
              { value: "all", label: t("activity.allCategories") },
              ...(categories ?? []).filter((c) => !c.archived).map((c) => ({ value: c.id, label: c.name })),
            ]}
            className="w-48"
          />
          <FloatingInput
            type="search"
            size="sm"
            label={t("activity.search")}
            icon={<Search className="size-4" />}
            value={q}
            onChange={(e) => setQ(e.target.value)}
            className="min-w-48 flex-1"
          />
        </div>

        {pages.isSuccess && entries.length === 0 ? (
          <EmptyState icon={List} title={t("activity.empty")} description={t("activity.emptyDescription")} />
        ) : (
          <>
            <EntryTable entries={entries} categories={cats} methods={methods} onEdit={setEditing} />
            <ByDay entries={entries} categories={cats} methods={methods} onEdit={setEditing} />
            {pages.hasNextPage && (
              <Button variant="outline" className="w-full" loading={pages.isFetchingNextPage} onClick={() => void pages.fetchNextPage()}>
                {t("activity.more")}
              </Button>
            )}
            {totals && <TotalsLine totals={totals} />}
          </>
        )}
        <EntrySheet entry={editing} open={!!editing} onOpenChange={(o) => !o && setEditing(undefined)} />
      </PageBody>
    </>
  );
}

type ListProps = {
  entries: Entry[];
  categories: Map<string, Category>;
  methods: Map<string, PaymentMethod>;
  onEdit: (e: Entry) => void;
};

/** What an entry is called: its note, else its category. */
const label = (e: Entry, c?: Category) => e.note || c?.name || "";

// shortcut: a row opens the edit sheet; editing each cell in place (docs/design.md, Activity) waits for a later pass.
function EntryTable({ entries, categories, methods, onEdit }: ListProps) {
  const { t, i18n } = useTranslation();
  return (
    <Table className="max-md:hidden">
      <TableHeader>
        <TableRow>
          <TableHead>{t("entry.date")}</TableHead>
          <TableHead>{t("entry.note")}</TableHead>
          <TableHead>{t("entry.category")}</TableHead>
          <TableHead>{t("activity.method")}</TableHead>
          <TableHead className="text-right">{t("entry.amount")}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {entries.map((e) => {
          const c = categories.get(e.categoryId);
          const method = methods.get(e.methodId ?? "");
          return (
            <TableRow key={e.id}>
              <TableCell className="text-muted-foreground">{formatDate(e.date, i18n.language)}</TableCell>
              <TableCell>
                <button type="button" className="text-left hover:underline" onClick={() => onEdit(e)}>
                  {label(e, c)}
                </button>
                <RecurringMark entry={e} to="" />
                <ReceiptMark entry={e} />
              </TableCell>
              <TableCell>
                <span className="flex items-center gap-2">
                  <CategoryIcon category={c} className="size-6" />
                  {c?.name}
                </span>
              </TableCell>
              <TableCell className="text-muted-foreground">{method && <MetaItem icon={methodIcon(method.icon)}>{method.name}</MetaItem>}</TableCell>
              <TableCell className="text-right">
                <AmountWithHome entry={e} />
              </TableCell>
            </TableRow>
          );
        })}
      </TableBody>
    </Table>
  );
}

// shortcut: delete is in the edit sheet; swipe left to delete (docs/design.md, Activity) waits for a later pass.
function ByDay({ entries, categories, methods, onEdit }: ListProps) {
  const { i18n } = useTranslation();
  const home = useMe().homeCurrency;
  // Newest first, so a day's entries follow each other.
  const days = new Map<string, Entry[]>();
  for (const e of entries) days.set(e.date, [...(days.get(e.date) ?? []), e]);
  return (
    <div className="space-y-4 md:hidden">
      {[...days].map(([day, list]) => {
        const net = list.reduce((s, e) => s + (e.kind === "income" ? e.homeAmount : -e.homeAmount), 0);
        return (
          <section key={day} aria-label={formatDate(day, i18n.language, { dateStyle: "full" })}>
            <h2 className="flex justify-between px-1 pb-1 text-sm text-muted-foreground">
              <span className="capitalize">{formatDate(day, i18n.language, { weekday: "short", day: "numeric", month: "short" })}</span>
              <span className="tabular-nums">{formatMoney(net, home, i18n.language, { signDisplay: "exceptZero" })}</span>
            </h2>
            <ul className="divide-y rounded-xl border bg-card">
              {list.map((e) => {
                const c = categories.get(e.categoryId);
                // Under the label: the category when the note is the label, then the method.
                const category = e.note && c?.name;
                const method = methods.get(e.methodId ?? "");
                return (
                  <li key={e.id}>
                    <button type="button" onClick={() => onEdit(e)} className="flex w-full items-center gap-3 p-3 text-left">
                      <CategoryIcon category={c} />
                      <span className="min-w-0 flex-1">
                        <span className="block truncate">
                          {label(e, c)}
                          <RecurringMark entry={e} />
                          <ReceiptMark entry={e} />
                        </span>
                        {(category || method) && (
                          <Meta>
                            {category && <MetaItem>{category}</MetaItem>}
                            {method && <MetaItem icon={methodIcon(method.icon)}>{method.name}</MetaItem>}
                          </Meta>
                        )}
                      </span>
                      <AmountWithHome entry={e} />
                    </button>
                  </li>
                );
              })}
            </ul>
          </section>
        );
      })}
    </div>
  );
}

/** The amount as typed, and in the home currency under it when it was another. */
function AmountWithHome({ entry }: { entry: Entry }) {
  const { i18n } = useTranslation();
  const home = useMe().homeCurrency;
  return (
    <span className="inline-flex flex-col items-end">
      <Amount entry={entry} />
      {entry.currency !== home && (
        <Badge variant="outline" className="mt-0.5 tabular-nums">
          {formatMoney(entry.homeAmount, home, i18n.language)}
        </Badge>
      )}
    </span>
  );
}

function TotalsLine({ totals }: { totals: Totals }) {
  const { t, i18n } = useTranslation();
  const home = useMe().homeCurrency;
  const fmt = (n: number) => formatMoney(n, home, i18n.language);
  return (
    <dl className="flex flex-wrap justify-end gap-x-6 gap-y-1 text-sm">
      <div className="flex gap-2">
        <dt className="text-muted-foreground">{t("totals.income")}</dt>
        <dd className="font-medium text-primary tabular-nums">{fmt(totals.income)}</dd>
      </div>
      <div className="flex gap-2">
        <dt className="text-muted-foreground">{t("totals.spent")}</dt>
        <dd className="font-medium tabular-nums">{fmt(totals.expense)}</dd>
      </div>
      <div className="flex gap-2">
        <dt className="text-muted-foreground">{t("totals.net")}</dt>
        <dd className="font-medium tabular-nums">{fmt(totals.income - totals.expense)}</dd>
      </div>
    </dl>
  );
}

