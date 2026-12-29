import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Pencil, Plus } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { PageBody } from "@kipit-labs/kipitidy/top-bar";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@kipit-labs/kipitidy/tabs";

import { TopBar } from "@/features/layout/TopBar";
import { CategoryIcon } from "@/features/entries/parts";
import { useCurrentSpace } from "@/features/groups/queries";
import { categoriesQuery, useCategories } from "@/features/entries/queries";
import { api, type Category, type Kind } from "@/lib/api";

import { CategoryRules } from "./CategoryRules";
import { CategorySheet } from "./CategorySheet";
import { Sorted } from "./Sorted";

/** The categories of each kind in the person's order, which is also the order of the chips in Add; archived ones
 * folded at the end. And the rules that pick one from a note. */
export function Categories() {
  const { t } = useTranslation();
  const [tab, setTab] = useState<Kind | "rules">("expense");
  const [editing, setEditing] = useState<Category | "new">();
  const all = useCategories().data ?? [];
  // A viewer of a shared space reads them only.
  const { space, canWrite } = useCurrentSpace();
  const edit = canWrite ? setEditing : undefined;
  return (
    <>
      <TopBar
        crumbs={[{ label: t("nav.categories") }]}
        actions={
          edit && tab !== "rules" && (
            <Button onClick={() => setEditing("new")}>
              <Plus />
              {t("categories.new")}
            </Button>
          )
        }
      />
      <PageBody>
        <Tabs value={tab} onValueChange={(k) => setTab(k as typeof tab)}>
          <TabsList>
            <TabsTrigger value="expense">{t("categories.kinds.expense")}</TabsTrigger>
            <TabsTrigger value="income">{t("categories.kinds.income")}</TabsTrigger>
            <TabsTrigger value="rules">{t("categoryRules.title")}</TabsTrigger>
          </TabsList>
          {(["expense", "income"] as const).map((k) => (
            <TabsContent key={k} value={k} className="space-y-4 pt-2">
              <Ordered list={all.filter((c) => c.kind === k && !c.archived)} kind={k} onEdit={edit} />
              <Archived list={all.filter((c) => c.kind === k && c.archived)} onEdit={edit} />
            </TabsContent>
          ))}
          <TabsContent value="rules" className="pt-2">
            {space && <CategoryRules space={space.id} canWrite={canWrite} />}
          </TabsContent>
        </Tabs>
        <CategorySheet
          category={editing === "new" ? undefined : editing}
          kind={tab === "rules" ? "expense" : tab}
          open={!!editing}
          onOpenChange={(o) => !o && setEditing(undefined)}
        />
      </PageBody>
    </>
  );
}

/** Active categories, reordered by dragging their handle (or Space and the arrows). */
function Ordered({ list, kind, onEdit }: { list: Category[]; kind: Kind; onEdit?: (c: Category) => void }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const order = useMutation({
    mutationFn: (ids: string[]) => api.orderCategories(kind, ids),
    // Shown in the new order at once; the server's list replaces it once saved, or puts it back on an error.
    onMutate: (ids) =>
      qc.setQueryData<Category[]>(categoriesQuery.queryKey, (all = []) => {
        const at = new Map(ids.map((id, i) => [id, i]));
        const mine = all.filter((c) => at.has(c.id)).sort((x, y) => at.get(x.id)! - at.get(y.id)!);
        return [...all.filter((c) => !at.has(c.id)), ...mine];
      }),
    onSettled: () => qc.invalidateQueries({ queryKey: categoriesQuery.queryKey }),
  });
  if (!onEdit)
    return (
      <ul className="divide-y rounded-xl border bg-card" aria-label={t(`categories.kinds.${kind}`)}>
        {list.map((c) => (
          <li key={c.id} className="flex items-center gap-3 p-3">
            <CategoryIcon category={c} />
            <span className="flex-1 truncate">{c.name}</span>
          </li>
        ))}
      </ul>
    );
  return (
    <Sorted items={list} name={(c) => c.name} label={t(`categories.kinds.${kind}`)} onReorder={(ids) => order.mutate(ids)}>
      {(c) => (
        <>
          <CategoryIcon category={c} />
          <span className="flex-1 truncate">{c.name}</span>
          <Button variant="ghost" size="icon-sm" aria-label={t("categories.edit", { name: c.name })} onClick={() => onEdit(c)}>
            <Pencil />
          </Button>
        </>
      )}
    </Sorted>
  );
}

function Archived({ list, onEdit }: { list: Category[]; onEdit?: (c: Category) => void }) {
  const { t } = useTranslation();
  if (list.length === 0) return null;
  return (
    <details className="rounded-xl border bg-card">
      <summary className="cursor-pointer p-3 text-sm text-muted-foreground">{t("categories.archived", { count: list.length })}</summary>
      <ul className="divide-y border-t">
        {list.map((c) => (
          <li key={c.id} className="flex items-center gap-3 p-3 text-muted-foreground">
            <CategoryIcon category={c} />
            <span className="flex-1 truncate">{c.name}</span>
            {onEdit && (
              <Button variant="ghost" size="icon-sm" aria-label={t("categories.edit", { name: c.name })} onClick={() => onEdit(c)}>
                <Pencil />
              </Button>
            )}
          </li>
        ))}
      </ul>
    </details>
  );
}
