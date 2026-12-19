import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Plus, Repeat } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { EmptyState } from "@kipit-labs/kipitidy/empty-state";
import { PageBody } from "@kipit-labs/kipitidy/top-bar";
import { Switch } from "@kipit-labs/kipitidy/switch";

import { TopBar } from "@/features/layout/TopBar";
import { EntrySheet } from "@/features/entries/EntrySheet";
import { GroupEntrySheet } from "@/features/groups/GroupEntrySheet";
import { useCurrentSpace, useGroup } from "@/features/groups/queries";
import { CategoryIcon } from "@/features/entries/parts";
import { byId, useCategories } from "@/features/entries/queries";
import { api, type Category, type Recurring as Template } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { cls } from "@/lib/cls";
import { formatDate } from "@/lib/dates";
import { convert, digits, formatMoney, perMonth } from "@/lib/money";

/** Every template: what it makes, how often, its next date; a switch to pause it; what the active ones add up to in
 * a month. A shared space's are its ledger's entries: who pays, for whom, by which rule. */
export function Recurring() {
  const { t, i18n } = useTranslation();
  const { space, shared, canWrite } = useCurrentSpace();
  const mine = useMe().homeCurrency;
  const home = shared && space ? space.currency : mine;
  const group = useGroup(shared && space ? space.id : "", !!shared);
  const list = useQuery({ queryKey: ["recurring"], queryFn: api.recurring });
  const cats = byId(useCategories().data);
  const [editing, setEditing] = useState<Template | "new">();
  // In the home currency, at each template's rate.
  const monthly = (list.data ?? [])
    .filter((r) => !r.paused)
    .reduce((sum, r) => {
      const inHome = r.currency === home ? r.amount : (convert(r.amount, digits(r.currency), digits(home), r.rate ?? "") ?? 0);
      const m = perMonth(inHome, r.every, r.unit);
      return sum + (r.kind === "income" ? m : -m);
    }, 0);
  return (
    <>
      <TopBar
        crumbs={[{ label: t("nav.recurring") }]}
        actions={
          <Button onClick={() => setEditing("new")}>
            <Plus />
            {t("recurring.new")}
          </Button>
        }
      />
      <PageBody>
        {list.isSuccess && list.data.length === 0 ? (
          <EmptyState icon={Repeat} title={t("recurring.empty")} description={t("recurring.emptyDescription")} />
        ) : (
          <>
            <ul className="divide-y rounded-xl border bg-card">
              {list.data?.map((r) => (
                <Row key={r.id} template={r} category={cats.get(r.categoryId)} canWrite={canWrite} onEdit={() => setEditing(r)} />
              ))}
            </ul>
            {list.isSuccess && (
              <p className="text-right text-sm">
                <span className="text-muted-foreground">{t("recurring.monthly")} </span>
                <span className={cls("font-medium tabular-nums", monthly > 0 && "text-primary")}>
                  {formatMoney(monthly, home, i18n.language, { signDisplay: "exceptZero" })}
                </span>
              </p>
            )}
          </>
        )}
        {shared ? (
          group.data && (
            <GroupEntrySheet
              group={group.data}
              template={editing === "new" ? undefined : editing}
              repeat={editing === "new"}
              open={!!editing && canWrite}
              onOpenChange={(o) => !o && setEditing(undefined)}
            />
          )
        ) : (
          <EntrySheet
            template={editing === "new" ? undefined : editing}
            repeat={editing === "new"}
            open={!!editing}
            onOpenChange={(o) => !o && setEditing(undefined)}
          />
        )}
      </PageBody>
    </>
  );
}

function Row({ template: r, category, canWrite, onEdit }: { template: Template; category?: Category; canWrite: boolean; onEdit: () => void }) {
  const { t, i18n } = useTranslation();
  const qc = useQueryClient();
  const name = r.note || category?.name || "";
  const pause = useMutation({
    mutationFn: (paused: boolean) => api.pauseRecurring(r.id, paused),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["recurring"] }),
  });
  return (
    <li className={cls("flex items-center gap-3 p-3", r.paused && "text-muted-foreground")}>
      <CategoryIcon category={category} />
      <button type="button" onClick={onEdit} disabled={!canWrite} className="min-w-0 flex-1 text-left">
        <span className="block truncate">{name}</span>
        <span className="block text-xs text-muted-foreground">
          {t(`recurring.everyN.${r.unit}`, { count: r.every })}
          {" · "}
          {r.paused ? t("recurring.paused") : t("recurring.nextOn", { date: formatDate(r.nextDate, i18n.language) })}
        </span>
      </button>
      <span className={cls("font-medium whitespace-nowrap tabular-nums", r.kind === "income" && "text-primary")}>
        {r.kind === "income" ? "+" : "−"}
        {formatMoney(r.amount, r.currency, i18n.language)}
      </span>
      <Switch
        aria-label={t("recurring.active", { name })}
        checked={!r.paused}
        disabled={pause.isPending || !canWrite}
        onCheckedChange={(on) => pause.mutate(!on)}
      />
    </li>
  );
}
