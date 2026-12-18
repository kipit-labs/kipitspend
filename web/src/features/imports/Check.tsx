import { useMutation, useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { FloatingSelect } from "@kipit-labs/kipitidy/floating-select";

import { CategoryIcon } from "@/features/entries/parts";
import { byId, useCategories } from "@/features/entries/queries";
import { ApiError, api, type ImportRow } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { cls } from "@/lib/cls";
import { formatDate } from "@/lib/dates";
import { errorMessage } from "@/lib/errors";
import { formatMoney } from "@/lib/money";

/** Rows shown at a time: a bank's year is thousands of them. */
const PAGE = 100;

/** Each row with its kind and guessed category (changeable), duplicates crossed out, a count, Import. */
export function Check({
  rows,
  onBack,
  onImport,
}: {
  rows: ImportRow[];
  onBack: () => void;
  onImport: (rows: ImportRow[]) => Promise<unknown>;
}) {
  const { t, i18n } = useTranslation();
  const home = useMe().homeCurrency;
  const categories = useCategories().data ?? [];
  const cats = byId(categories);
  const checked = useQuery({ queryKey: ["import-check", rows], queryFn: () => api.checkImport(rows), staleTime: Infinity, gcTime: 0 });
  const [chosen, setChosen] = useState<Record<number, string>>({});
  const [shown, setShown] = useState(PAGE);
  const save = useMutation({
    mutationFn: () => onImport(rows.map((r, i) => ({ ...r, categoryId: chosen[i] ?? checked.data?.[i]?.categoryId }))),
  });
  const dups = checked.data?.filter((c) => c.duplicate).length ?? 0;
  const failed = save.error ?? checked.error;
  const line = failed instanceof ApiError ? Number(failed.params?.row ?? 0) : 0;

  return (
    <section aria-labelledby="check" className="space-y-4">
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <h2 id="check" className="font-heading text-lg font-semibold">
          {t("import.check")}
        </h2>
        {checked.isSuccess && (
          <p className="text-sm text-muted-foreground">
            {t("import.count", { count: rows.length - dups })} · {t("import.duplicates", { count: dups })}
          </p>
        )}
      </div>
      <ul className="divide-y rounded-xl border bg-card" aria-busy={checked.isPending}>
        {rows.slice(0, shown).map((r, i) => {
          const c = checked.data?.[i];
          const value = chosen[i] ?? c?.categoryId ?? "";
          return (
            <li key={i} className="grid grid-cols-[auto_1fr_auto] items-center gap-x-3 gap-y-2 px-4 py-3 sm:grid-cols-[auto_1fr_auto_14rem]">
              <CategoryIcon category={cats.get(value)} />
              <div className={cls("min-w-0", c?.duplicate && "text-muted-foreground line-through")}>
                <p className="truncate font-medium">{r.note || t(`entry.kinds.${r.kind}`)}</p>
                <p className="text-sm text-muted-foreground">{formatDate(r.date, i18n.language)}</p>
              </div>
              <span className={cls("font-medium whitespace-nowrap tabular-nums", r.kind === "income" && "text-primary", c?.duplicate && "line-through")}>
                {r.kind === "income" ? "+" : "−"}
                {formatMoney(r.amount, home, i18n.language)}
              </span>
              <div className="col-span-3 sm:col-span-1">
                {c?.duplicate ? (
                  <p className="text-sm text-muted-foreground">{t("import.duplicate")}</p>
                ) : (
                  c && (
                    <FloatingSelect
                      label={t("import.categoryOf", { line: i + 2 })}
                      value={value}
                      options={categories
                        .filter((k) => k.kind === r.kind && (!k.archived || k.id === value))
                        .map((k) => ({ value: k.id, label: k.name }))}
                      onValueChange={(v) => setChosen({ ...chosen, [i]: v })}
                    />
                  )
                )}
              </div>
            </li>
          );
        })}
      </ul>
      {shown < rows.length && (
        <Button variant="outline" className="w-full" onClick={() => setShown(shown + PAGE)}>
          {t("import.more", { count: rows.length - shown })}
        </Button>
      )}
      {failed && (
        <p role="alert" className="text-sm text-destructive">
          {line ? t("import.rowError", { line: line + 1, message: errorMessage(failed) }) : errorMessage(failed)}
        </p>
      )}
      <div className="flex justify-end gap-2">
        <Button variant="outline" onClick={onBack}>
          {t("import.back")}
        </Button>
        <Button loading={save.isPending} disabled={!checked.isSuccess} onClick={() => save.mutate()}>
          {t("import.import", { count: rows.length - dups })}
        </Button>
      </div>
    </section>
  );
}
