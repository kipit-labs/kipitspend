import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { Pencil } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Link, Navigate, useParams } from "react-router";
import { Button } from "@kipit-labs/kipitidy/button";
import { Meta, MetaItem } from "@kipit-labs/kipitidy/meta";
import { PageBody } from "@kipit-labs/kipitidy/top-bar";

import { TopBar } from "@/features/layout/TopBar";
import { EntrySheet } from "@/features/entries/EntrySheet";
import { Amount, CategoryIcon } from "@/features/entries/parts";
import { byId, useCategories } from "@/features/entries/queries";
import { GroupEntrySheet } from "@/features/groups/GroupEntrySheet";
import { useCurrentSpace, useGroup, useGroupEntries } from "@/features/groups/queries";
import { api, type Entry } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { formatDate } from "@/lib/dates";
import { formatMoney } from "@/lib/money";

/** One template: what it makes, how often, and every entry it made, which open to edit. A viewer of a shared space
 * reads it. */
export function Schedule() {
  const { t, i18n } = useTranslation();
  const id = useParams().id!;
  const { space, shared, base, canWrite } = useCurrentSpace();
  const mine = useMe().homeCurrency;
  const home = shared && space ? space.currency : mine;
  const list = useQuery({ queryKey: ["recurring"], queryFn: api.recurring });
  const cats = byId(useCategories().data);
  const pages = useInfiniteQuery({
    queryKey: ["entries", { recurring: id }],
    queryFn: ({ pageParam }) => api.entries({ recurring: id }, pageParam),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (p) => p.next,
  });
  // A shared space's entries are edited as its ledger has them: with who paid and for whom.
  const inLedger = shared && canWrite && !!space;
  const group = useGroup(space?.id ?? "", inLedger).data;
  const ledger = useGroupEntries(space?.id ?? "", "", inLedger).data;
  const [sheet, setSheet] = useState<"template" | Entry>();

  const r = list.data?.find((x) => x.id === id);
  // Deleted, or another space's.
  if (list.isSuccess && !r) return <Navigate to={`${base}/recurring`} replace />;
  if (!r) return <TopBar crumbs={[{ label: "" }]} />;

  const category = cats.get(r.categoryId);
  const name = r.note || category?.name || "";
  const entries = pages.data?.pages.flatMap((p) => p.entries) ?? [];
  const totals = pages.data?.pages[0].totals;
  const template = sheet === "template" ? r : undefined;
  const entry = sheet === "template" ? undefined : sheet;
  const inLedgerEntry = entry && ledger?.entries.find((e) => e.id === entry.id);
  const close = (o: boolean) => !o && setSheet(undefined);
  return (
    <>
      <TopBar
        crumbs={[{ label: t("nav.recurring"), link: <Link to={`${base}/recurring`} /> }, { label: name }]}
        actions={
          canWrite && (
            <Button variant="outline" onClick={() => setSheet("template")}>
              <Pencil />
              {t("recurring.editShort")}
            </Button>
          )
        }
      />
      <PageBody>
        <div className="flex items-center gap-3 rounded-xl border bg-card p-3">
          <CategoryIcon category={category} />
          <div className="min-w-0 flex-1">
            <p className="truncate font-medium">{name}</p>
            <Meta className="text-sm">
              <MetaItem>{t(`recurring.everyN.${r.unit}`, { count: r.every })}</MetaItem>
              <MetaItem>{r.paused ? t("recurring.paused") : t("recurring.nextOn", { date: formatDate(r.nextDate, i18n.language) })}</MetaItem>
            </Meta>
          </div>
          <Amount entry={r} />
        </div>

        <section className="space-y-3">
          <div className="flex items-baseline justify-between gap-2">
            <h2 className="font-heading font-semibold">{t("recurring.made")}</h2>
            {totals && entries.length > 0 && (
              <p className="text-sm">
                <span className="text-muted-foreground">{t("recurring.total")} </span>
                <span className="font-medium tabular-nums">
                  {formatMoney(totals.income - totals.expense, home, i18n.language, { signDisplay: "exceptZero" })}
                </span>
              </p>
            )}
          </div>
          {pages.isSuccess && entries.length === 0 && <p className="text-sm text-muted-foreground">{t("recurring.madeNone")}</p>}
          {entries.length > 0 && (
            <ul className="divide-y rounded-xl border bg-card">
              {entries.map((e) => {
                const row = (
                  <>
                    <span className="min-w-0 flex-1">
                      <span className="block">{formatDate(e.date, i18n.language)}</span>
                      {/* Only what was changed since: the template's note is above. */}
                      {e.note && e.note !== r.note && <span className="block truncate text-xs text-muted-foreground">{e.note}</span>}
                    </span>
                    <Amount entry={e} />
                  </>
                );
                return (
                  <li key={e.id}>
                    {canWrite ? (
                      <button type="button" onClick={() => setSheet(e)} className="flex w-full items-center gap-3 p-3 text-left hover:bg-muted/50">
                        {row}
                      </button>
                    ) : (
                      <div className="flex items-center gap-3 p-3">{row}</div>
                    )}
                  </li>
                );
              })}
            </ul>
          )}
          {pages.hasNextPage && (
            <Button variant="outline" className="w-full" loading={pages.isFetchingNextPage} onClick={() => void pages.fetchNextPage()}>
              {t("activity.more")}
            </Button>
          )}
        </section>

        {!shared ? (
          <EntrySheet entry={entry} template={template} open={!!sheet} onOpenChange={close} />
        ) : (
          group && (
            <GroupEntrySheet
              group={group}
              entry={inLedgerEntry}
              template={template}
              open={!!(template ?? inLedgerEntry)}
              onOpenChange={close}
            />
          )
        )}
      </PageBody>
    </>
  );
}
