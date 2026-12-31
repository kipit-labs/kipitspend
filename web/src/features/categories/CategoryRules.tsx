import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Plus, Trash2 } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Badge } from "@kipit-labs/kipitidy/badge";
import { Button } from "@kipit-labs/kipitidy/button";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";
import { FloatingSelect } from "@kipit-labs/kipitidy/floating-select";

import { CategoryIcon } from "@/features/entries/parts";
import { byId, categoryRulesQuery, useCategories, useCategoryRules } from "@/features/entries/queries";
import { api, type CategoryRule } from "@/lib/api";

import { PastEntries } from "./PastEntries";
import { Sorted } from "./Sorted";

/** A space's category rules, tried from the top: added, moved, removed at once, and tried on past entries. Failures are
 * toasted by the app's mutation cache. */
export function CategoryRules({ space, canWrite }: { space: string; canWrite: boolean }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const query = categoryRulesQuery(space);
  const rules = useCategoryRules(space).data ?? [];
  const categories = useCategories().data ?? [];
  const cats = byId(categories);
  const [note, setNote] = useState("");
  const [categoryId, setCategoryId] = useState("");
  const [trying, setTrying] = useState(false);
  // The past entries they would move with them.
  const refresh = () => qc.invalidateQueries({ queryKey: query.queryKey });
  const add = useMutation({
    mutationFn: () => api.addCategoryRule(space, { note, categoryId }),
    onSuccess: () => {
      setNote("");
      void refresh();
    },
  });
  const order = useMutation({
    mutationFn: (ids: string[]) => api.orderCategoryRules(space, ids),
    onMutate: (ids) => qc.setQueryData(query.queryKey, (rs) => rs && [...rs].sort((a, b) => ids.indexOf(a.id) - ids.indexOf(b.id))),
    onSettled: refresh,
  });
  const remove = useMutation({ mutationFn: (id: string) => api.deleteCategoryRule(space, id), onSuccess: refresh });

  const row = (r: CategoryRule) => {
    const c = cats.get(r.categoryId);
    return (
      <>
        <CategoryIcon category={c} />
        <span className="min-w-0 flex-1 break-words">
          <span className="font-medium">{r.note}</span>
          <span className="block text-sm text-muted-foreground">
            {c?.name}
            {c?.archived && <Badge variant="outline" className="ml-2">{t("categoryRules.archived")}</Badge>}
          </span>
        </span>
        {canWrite && (
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={t("categoryRules.remove", { note: r.note })}
            disabled={remove.isPending}
            onClick={() => remove.mutate(r.id)}
          >
            <Trash2 />
          </Button>
        )}
      </>
    );
  };

  return (
    <div className="space-y-4">
      <p className="text-sm text-muted-foreground">{t(rules.length || canWrite ? "categoryRules.hint" : "categoryRules.none")}</p>
      {canWrite && (
        <form
          className="grid items-start gap-2 sm:grid-cols-[1fr_1fr_auto]"
          onSubmit={(e) => {
            e.preventDefault();
            if (categoryId) add.mutate();
          }}
        >
          <FloatingInput
            label={t("categoryRules.note")}
            required
            maxLength={100}
            autoComplete="off"
            value={note}
            onChange={(e) => setNote(e.target.value)}
          />
          <FloatingSelect
            label={t("categoryRules.category")}
            value={categoryId}
            onValueChange={setCategoryId}
            options={categories
              .filter((c) => !c.archived)
              .map((c) => ({ value: c.id, label: c.name, group: t(`categories.kinds.${c.kind}`) }))}
          />
          <Button type="submit" variant="outline" className="h-14" disabled={!categoryId} loading={add.isPending}>
            <Plus />
            {t("categoryRules.add")}
          </Button>
        </form>
      )}
      {rules.length > 0 &&
        (canWrite ? (
          <Sorted items={rules} name={(r) => r.note} label={t("categoryRules.title")} onReorder={(ids) => order.mutate(ids)}>
            {row}
          </Sorted>
        ) : (
          <ul aria-label={t("categoryRules.title")} className="divide-y rounded-xl border bg-card">
            {rules.map((r) => (
              <li key={r.id} className="flex items-center gap-3 p-3">
                {row(r)}
              </li>
            ))}
          </ul>
        ))}
      {canWrite &&
        rules.length > 0 &&
        (trying ? (
          <PastEntries space={space} onClose={() => setTrying(false)} />
        ) : (
          <Button variant="outline" onClick={() => setTrying(true)}>
            {t("categoryRules.try")}
          </Button>
        ))}
    </div>
  );
}
