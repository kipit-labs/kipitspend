import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";
import { PageBody } from "@kipit-labs/kipitidy/top-bar";
import {
  ResponsiveSheet,
  ResponsiveSheetContent,
  ResponsiveSheetDescription,
  ResponsiveSheetFooter,
  ResponsiveSheetHeader,
  ResponsiveSheetTitle,
} from "@kipit-labs/kipitidy/responsive-sheet";

import { TopBar } from "@/features/layout/TopBar";
import { CategoryIcon } from "@/features/entries/parts";
import { useCategories } from "@/features/entries/queries";
import { useCurrentSpace } from "@/features/groups/queries";
import { api } from "@/lib/api";
import { daysLeft, formatMonth, thisMonth } from "@/lib/dates";
import { useFocusBack } from "@/lib/focusBack";
import { digits, formatInput, formatMoney, parseAmount } from "@/lib/money";

import { Meter } from "./Meter";

type Editing = { categoryId: string; name: string; limit?: number };

/** This month against the limits: all spending, then each spending category with one; the others can get one. */
export function Budgets() {
  const { t, i18n } = useTranslation();
  const month = thisMonth();
  const o = useQuery({ queryKey: ["overview", month], queryFn: () => api.overview(month) }).data;
  const categories = (useCategories().data ?? []).filter((c) => c.kind === "expense" && !c.archived);
  const [editing, setEditing] = useState<Editing>();
  // A viewer of a shared space reads the limits.
  const { canWrite } = useCurrentSpace();
  if (!o) return <TopBar crumbs={[{ label: t("nav.budgets") }]} />;
  const limit = (id: string) => o.budgets.find((b) => b.categoryId === id)?.monthLimit;
  const spentIn = (id: string) => o.byCategory.find((b) => b.categoryId === id)?.amount ?? 0;
  const spent = o.months.at(-1)!.expense;
  const overall = limit("");
  const days = daysLeft(month);
  const fmt = (n: number) => formatMoney(n, o.currency, i18n.language);
  const withLimit = categories.filter((c) => limit(c.id));
  const without = categories.filter((c) => !limit(c.id));
  return (
    <>
      <TopBar crumbs={[{ label: t("nav.budgets") }]} />
      <PageBody>
        <p className="text-sm text-muted-foreground">{formatMonth(month, i18n.language)}</p>
        <section aria-labelledby="overall" className="space-y-3 rounded-xl border bg-card p-4">
          <div className="flex items-center justify-between gap-2">
            <h2 id="overall" className="font-heading font-semibold">{t("budgets.overall")}</h2>
            {canWrite && (
              <Button variant="outline" size="sm" onClick={() => setEditing({ categoryId: "", name: t("budgets.overall"), limit: overall })}>
                {t(overall ? "budgets.edit" : "budgets.set")}
              </Button>
            )}
          </div>
          {overall ? (
            <>
              <Meter spent={spent} limit={overall} currency={o.currency} />
              {overall > spent && days > 0 && (
                <p className="text-sm">{t("budgets.perDay", { amount: fmt(Math.floor((overall - spent) / days)), count: days })}</p>
              )}
            </>
          ) : (
            <p className="text-sm text-muted-foreground">{t("budgets.noOverall")}</p>
          )}
        </section>

        {withLimit.length > 0 && (
          <ul className="grid gap-3 lg:grid-cols-2">
            {withLimit.map((c) => (
              <li key={c.id} className="space-y-3 rounded-xl border bg-card p-4">
                <div className="flex items-center gap-3">
                  <CategoryIcon category={c} />
                  <h2 className="flex-1 truncate font-medium">{c.name}</h2>
                  {canWrite && (
                    <Button variant="ghost" size="sm" onClick={() => setEditing({ categoryId: c.id, name: c.name, limit: limit(c.id) })}>
                      {t("budgets.edit")}
                      <span className="sr-only"> {c.name}</span>
                    </Button>
                  )}
                </div>
                <Meter spent={spentIn(c.id)} limit={limit(c.id)!} currency={o.currency} colour={c.colour} />
              </li>
            ))}
          </ul>
        )}

        {without.length > 0 && (
          <section className="space-y-2">
            <h2 className="font-heading font-semibold">{t("budgets.noLimit")}</h2>
            <ul className="divide-y rounded-xl border bg-card">
              {without.map((c) => (
                <li key={c.id} className="flex items-center gap-3 p-3">
                  <CategoryIcon category={c} />
                  <span className="flex-1 truncate">{c.name}</span>
                  <span className="text-sm text-muted-foreground tabular-nums">{fmt(spentIn(c.id))}</span>
                  {canWrite && (
                    <Button variant="outline" size="sm" onClick={() => setEditing({ categoryId: c.id, name: c.name })}>
                      {t("budgets.set")}
                      <span className="sr-only"> {c.name}</span>
                    </Button>
                  )}
                </li>
              ))}
            </ul>
          </section>
        )}
        <LimitSheet editing={editing} onClose={() => setEditing(undefined)} />
      </PageBody>
    </>
  );
}

/** Sets or removes one monthly limit. */
function LimitSheet({ editing, onClose }: { editing?: Editing; onClose: () => void }) {
  const { t } = useTranslation();
  const focusBack = useFocusBack(!!editing);
  return (
    <ResponsiveSheet open={!!editing} onOpenChange={(o) => !o && onClose()}>
      <ResponsiveSheetContent onCloseAutoFocus={focusBack}>
        <ResponsiveSheetHeader>
          <ResponsiveSheetTitle>{t("budgets.title", { name: editing?.name })}</ResponsiveSheetTitle>
          <ResponsiveSheetDescription className="sr-only">{t("budgets.description")}</ResponsiveSheetDescription>
        </ResponsiveSheetHeader>
        {editing && <LimitFields editing={editing} close={onClose} />}
      </ResponsiveSheetContent>
    </ResponsiveSheet>
  );
}

function LimitFields({ editing, close }: { editing: Editing; close: () => void }) {
  const { t, i18n } = useTranslation();
  const qc = useQueryClient();
  const home = useCurrentSpace().space?.currency ?? "";
  const [text, setText] = useState(editing.limit ? formatInput(editing.limit, digits(home), i18n.language) : "");
  const [tried, setTried] = useState(false);
  const amount = parseAmount(text, digits(home));
  const save = useMutation({
    mutationFn: (monthLimit: number) => api.setBudget({ categoryId: editing.categoryId, monthLimit }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["overview"] });
      close();
    },
  });
  return (
    <form
      className="flex flex-col"
      onSubmit={(e) => {
        e.preventDefault();
        setTried(true);
        if (amount) save.mutate(amount);
      }}
    >
      <div className="space-y-4 px-4 pb-4">
      <FloatingInput
        label={t("budgets.limit", { currency: home })}
        inputMode="decimal"
        autoComplete="off"
        autoFocus
        required
        value={text}
        onChange={(e) => setText(e.target.value)}
        aria-invalid={tried && !amount}
        description={tried && !amount ? t("errors.invalid_limit") : undefined}
      />
      </div>
      <ResponsiveSheetFooter>
        {editing.limit && (
          <Button type="button" variant="outline" disabled={save.isPending} onClick={() => save.mutate(0)}>
            {t("budgets.remove")}
          </Button>
        )}
        <Button type="submit" loading={save.isPending}>
          {t("budgets.save")}
        </Button>
      </ResponsiveSheetFooter>
    </form>
  );
}
