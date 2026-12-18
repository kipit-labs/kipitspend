import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ArrowDown, ArrowUp, Pencil, Plus } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { PageHeader } from "@kipit-labs/kipitidy/page-header";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@kipit-labs/kipitidy/tabs";

import { CategoryIcon } from "@/features/entries/parts";
import { categoriesQuery, useCategories } from "@/features/entries/queries";
import { api, type Category, type Kind } from "@/lib/api";

import { CategorySheet } from "./CategorySheet";

/** The categories of each kind in the person's order, which is also the order of the chips in Add; archived ones
 * folded at the end. */
export function Categories() {
  const { t } = useTranslation();
  const [kind, setKind] = useState<Kind>("expense");
  const [editing, setEditing] = useState<Category | "new">();
  const all = useCategories().data ?? [];
  return (
    <div className="space-y-6">
      <PageHeader
        title={t("nav.categories")}
        actions={
          <Button onClick={() => setEditing("new")}>
            <Plus />
            {t("categories.new")}
          </Button>
        }
      />
      <Tabs value={kind} onValueChange={(k) => setKind(k as Kind)}>
        <TabsList>
          <TabsTrigger value="expense">{t("categories.kinds.expense")}</TabsTrigger>
          <TabsTrigger value="income">{t("categories.kinds.income")}</TabsTrigger>
        </TabsList>
        {(["expense", "income"] as const).map((k) => (
          <TabsContent key={k} value={k} className="space-y-4 pt-2">
            <Ordered list={all.filter((c) => c.kind === k && !c.archived)} kind={k} onEdit={setEditing} />
            <Archived list={all.filter((c) => c.kind === k && c.archived)} onEdit={setEditing} />
          </TabsContent>
        ))}
      </Tabs>
      <CategorySheet
        category={editing === "new" ? undefined : editing}
        kind={kind}
        open={!!editing}
        onOpenChange={(o) => !o && setEditing(undefined)}
      />
    </div>
  );
}

// shortcut: moved by buttons, one step at a time; drag to reorder (docs/design.md, Categories) waits for a later pass.
function Ordered({ list, kind, onEdit }: { list: Category[]; kind: Kind; onEdit: (c: Category) => void }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const order = useMutation({
    mutationFn: (ids: string[]) => api.orderCategories(kind, ids),
    onSettled: () => qc.invalidateQueries({ queryKey: categoriesQuery.queryKey }),
  });
  const move = (i: number, by: number) => {
    const ids = list.map((c) => c.id);
    [ids[i], ids[i + by]] = [ids[i + by], ids[i]];
    order.mutate(ids);
  };
  return (
    <ul className="divide-y rounded-xl border bg-card">
      {list.map((c, i) => (
        <li key={c.id} className="flex items-center gap-3 p-3">
          <CategoryIcon category={c} />
          <span className="flex-1 truncate">{c.name}</span>
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={t("categories.up", { name: c.name })}
            disabled={i === 0 || order.isPending}
            onClick={() => move(i, -1)}
          >
            <ArrowUp />
          </Button>
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={t("categories.down", { name: c.name })}
            disabled={i === list.length - 1 || order.isPending}
            onClick={() => move(i, 1)}
          >
            <ArrowDown />
          </Button>
          <Button variant="ghost" size="icon-sm" aria-label={t("categories.edit", { name: c.name })} onClick={() => onEdit(c)}>
            <Pencil />
          </Button>
        </li>
      ))}
    </ul>
  );
}

function Archived({ list, onEdit }: { list: Category[]; onEdit: (c: Category) => void }) {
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
            <Button variant="ghost" size="icon-sm" aria-label={t("categories.edit", { name: c.name })} onClick={() => onEdit(c)}>
              <Pencil />
            </Button>
          </li>
        ))}
      </ul>
    </details>
  );
}
