import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";
import {
  ResponsiveSheet,
  ResponsiveSheetContent,
  ResponsiveSheetDescription,
  ResponsiveSheetFooter,
  ResponsiveSheetHeader,
  ResponsiveSheetTitle,
} from "@kipit-labs/kipitidy/responsive-sheet";

import { categoriesQuery } from "@/features/entries/queries";
import { api, type Category, type CategoryEdit, type Kind } from "@/lib/api";
import { cls } from "@/lib/cls";
import { useFocusBack } from "@/lib/focusBack";
import { categoryIcons, PALETTE } from "@/lib/icons";

/** Adds a category of kind, or edits `category`: name, icon, colour, archived. */
export function CategorySheet({
  category,
  kind,
  open,
  onOpenChange,
}: {
  category?: Category;
  kind: Kind;
  open: boolean;
  onOpenChange: (o: boolean) => void;
}) {
  const { t } = useTranslation();
  const focusBack = useFocusBack(open);
  return (
    <ResponsiveSheet open={open} onOpenChange={onOpenChange}>
      <ResponsiveSheetContent onCloseAutoFocus={focusBack}>
        <ResponsiveSheetHeader>
          <ResponsiveSheetTitle>{category ? category.name : t(`categories.newOf.${kind}`)}</ResponsiveSheetTitle>
          <ResponsiveSheetDescription className="sr-only">{t("categories.description")}</ResponsiveSheetDescription>
        </ResponsiveSheetHeader>
        {open && <Fields category={category} kind={kind} close={() => onOpenChange(false)} />}
      </ResponsiveSheetContent>
    </ResponsiveSheet>
  );
}

function Fields({ category, kind, close }: { category?: Category; kind: Kind; close: () => void }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const [v, setV] = useState(() => category ?? { name: "", icon: "circle-ellipsis", colour: PALETTE[0], archived: false, other: false });
  const save = useMutation({
    mutationFn: (edit: CategoryEdit) =>
      category ? api.updateCategory(category.id, edit) : api.createCategory({ kind, name: v.name, icon: v.icon, colour: v.colour }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: categoriesQuery.queryKey });
      close();
    },
  });
  const edit = { name: v.name, icon: v.icon, colour: v.colour };
  return (
    <form
      className="flex flex-col"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate(edit);
      }}
    >
      <div className="space-y-4 px-4 pb-4">
      <FloatingInput
        label={t("categories.name")}
        required
        maxLength={40}
        autoComplete="off"
        value={v.name}
        onChange={(e) => setV({ ...v, name: e.target.value })}
      />
      <fieldset>
        <legend className="mb-2 text-sm font-medium">{t("categories.icon")}</legend>
        <div role="radiogroup" aria-label={t("categories.icon")} className="grid grid-cols-8 gap-1">
          {Object.entries(categoryIcons).map(([name, Icon]) => (
            <button
              key={name}
              type="button"
              role="radio"
              aria-checked={v.icon === name}
              aria-label={t(`icons.${name}`)}
              onClick={() => setV({ ...v, icon: name })}
              className={cls(
                "grid aspect-square place-items-center rounded-md transition-colors hover:bg-muted",
                v.icon === name && "bg-primary/15 ring-2 ring-primary",
              )}
            >
              <Icon className="size-5" style={{ color: v.colour }} />
            </button>
          ))}
        </div>
      </fieldset>
      <fieldset>
        <legend className="mb-2 text-sm font-medium">{t("categories.colour")}</legend>
        <div role="radiogroup" aria-label={t("categories.colour")} className="flex flex-wrap gap-2">
          {PALETTE.map((c, i) => (
            <button
              key={c}
              type="button"
              role="radio"
              aria-checked={v.colour === c}
              aria-label={t("categories.colourN", { n: i + 1 })}
              onClick={() => setV({ ...v, colour: c })}
              className={cls("size-8 rounded-full ring-offset-2 ring-offset-background", v.colour === c && "ring-2 ring-foreground")}
              style={{ background: c }}
            />
          ))}
        </div>
      </fieldset>
      </div>
      <ResponsiveSheetFooter>
        {category && !category.other && (
          <Button type="button" variant="outline" disabled={save.isPending} onClick={() => save.mutate({ ...edit, archived: !v.archived })}>
            {t(v.archived ? "categories.unarchive" : "categories.archive")}
          </Button>
        )}
        <Button type="submit" loading={save.isPending}>
          {t("categories.save")}
        </Button>
      </ResponsiveSheetFooter>
    </form>
  );
}
