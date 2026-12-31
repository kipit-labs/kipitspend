import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { Button } from "@kipit-labs/kipitidy/button";
import { CheckboxField } from "@kipit-labs/kipitidy/checkbox-field";

import { Amount } from "@/features/entries/parts";
import { byId, categoryRulesQuery, refreshEntries, useCategories } from "@/features/entries/queries";
import { api } from "@/lib/api";
import { formatDate } from "@/lib/dates";
import { errorMessage } from "@/lib/errors";

/** Entries shown at a time. */
const PAGE = 100;

/** The entries the rules would move, each to tick: those in Other are, as nobody gave them a category; the others were
 * put where they are, and move only if the person ticks them. Nothing changes until Move. */
export function PastEntries({ space, onClose }: { space: string; onClose: () => void }) {
  const { t, i18n } = useTranslation();
  const qc = useQueryClient();
  const cats = byId(useCategories().data);
  const rulesKey = categoryRulesQuery(space).queryKey;
  const past = useQuery({
    queryKey: [...rulesKey, "past"],
    queryFn: () => api.pastByRules(space),
    gcTime: 0,
    refetchOnWindowFocus: false,
  });
  const list = past.data ?? [];
  const [ticked, setTicked] = useState<Record<string, boolean>>({});
  const [shown, setShown] = useState(PAGE);
  const on = (p: (typeof list)[number]) => ticked[p.entryId] ?? !!cats.get(p.from)?.other;
  const chosen = list.filter(on);
  const move = useMutation({
    mutationFn: () => api.moveByRules(space, chosen.map(({ entryId, from, to }) => ({ entryId, from, to }))),
    onSuccess: ({ moved }) => {
      toast.success(t("categoryRules.moved", { count: moved }));
      setTicked({});
      void qc.invalidateQueries({ queryKey: rulesKey });
      refreshEntries(qc);
      void qc.invalidateQueries({ queryKey: ["groups"] });
    },
  });
  return (
    <section aria-labelledby="past" className="space-y-3">
      <h2 id="past" className="font-heading text-lg font-semibold">
        {t("categoryRules.past")}
      </h2>
      <p role="status" className="text-sm text-muted-foreground">
        {past.isError ? errorMessage(past.error) : past.isSuccess && t(list.length ? "categoryRules.pastHint" : "categoryRules.pastNone")}
      </p>
      {list.length > 0 && (
        <>
          <CheckboxField
            label={t("categoryRules.all")}
            checked={chosen.length === list.length}
            onCheckedChange={(all) => setTicked(Object.fromEntries(list.map((p) => [p.entryId, all])))}
          />
          <ul aria-label={t("categoryRules.past")} className="divide-y rounded-xl border bg-card">
            {list.slice(0, shown).map((p) => (
              <li key={p.entryId} className="flex items-center gap-3 px-4 py-3">
                <CheckboxField
                  className="min-w-0 flex-1"
                  label={<span className="min-w-0 break-words">{p.note}</span>}
                  description={`${formatDate(p.date, i18n.language)}\u2003${cats.get(p.from)?.name} → ${cats.get(p.to)?.name}`}
                  checked={on(p)}
                  onCheckedChange={(v) => setTicked({ ...ticked, [p.entryId]: v })}
                />
                <Amount entry={p} />
              </li>
            ))}
          </ul>
          {shown < list.length && (
            <Button variant="outline" className="w-full" onClick={() => setShown(shown + PAGE)}>
              {t("import.more", { count: list.length - shown })}
            </Button>
          )}
        </>
      )}
      {/* On phones, clear of the floating Add button. */}
      <div className="flex gap-2 sm:justify-end">
        <Button variant="outline" onClick={onClose}>
          {t("categoryRules.close")}
        </Button>
        {list.length > 0 && (
          <Button loading={move.isPending} disabled={chosen.length === 0} onClick={() => move.mutate()}>
            {t("categoryRules.moveThem", { count: chosen.length })}
          </Button>
        )}
      </div>
    </section>
  );
}
