import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { createElement, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { Button } from "@kipit-labs/kipitidy/button";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";
import { FloatingSelect } from "@kipit-labs/kipitidy/floating-select";
import {
  ResponsiveSheet,
  ResponsiveSheetContent,
  ResponsiveSheetDescription,
  ResponsiveSheetFooter,
  ResponsiveSheetHeader,
  ResponsiveSheetTitle,
} from "@kipit-labs/kipitidy/responsive-sheet";

import { api, type Entry, type EntryInput, type Kind } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { today } from "@/lib/dates";
import { errorMessage } from "@/lib/errors";
import { categoryIcon } from "@/lib/icons";
import { convert, CURRENCIES, digits, formatMoney, formatPlain, parseAmount } from "@/lib/money";
import { cls } from "@/lib/cls";

import { Segmented } from "./parts";
import { refreshEntries, useCategories } from "./queries";

const lastCategory = (kind: Kind) => `kipitspend.lastCategory.${kind}`;

/** Adds an entry, or edits `entry`: a bottom sheet on phones, a dialog from md. Enter saves, Shift+Enter saves and
 * keeps the form open for another. */
export function EntrySheet({ entry, open, onOpenChange }: { entry?: Entry; open: boolean; onOpenChange: (o: boolean) => void }) {
  const { t } = useTranslation();
  return (
    <ResponsiveSheet open={open} onOpenChange={onOpenChange}>
      <ResponsiveSheetContent>
        <ResponsiveSheetHeader>
          <ResponsiveSheetTitle>{t(entry ? "entry.edit" : "entry.add")}</ResponsiveSheetTitle>
          <ResponsiveSheetDescription className="sr-only">{t("entry.description")}</ResponsiveSheetDescription>
        </ResponsiveSheetHeader>
        {/* Mounted only while open, so each opening starts afresh. */}
        {open && <Fields entry={entry} close={() => onOpenChange(false)} />}
      </ResponsiveSheetContent>
    </ResponsiveSheet>
  );
}

/** rate is null until typed: the last rate used for the pair shows meanwhile. */
type Form = { kind: Kind; amount: string; currency: string; rate: string | null; categoryId: string; date: string; note: string };

function Fields({ entry, close }: { entry?: Entry; close: () => void }) {
  const { t, i18n } = useTranslation();
  const qc = useQueryClient();
  const home = useMe().homeCurrency;
  const categories = useCategories().data ?? [];
  const [v, setV] = useState<Form>(() =>
    entry
      ? { ...entry, amount: formatPlain(entry.amount, digits(entry.currency)), rate: entry.rate ?? null }
      : { kind: "expense", amount: "", currency: home, rate: null, categoryId: "", date: today(), note: "" },
  );
  const [tried, setTried] = useState(false);
  const choices = categories.filter((c) => c.kind === v.kind && (!c.archived || c.id === entry?.categoryId));
  // The last category used for the kind, else its first.
  const categoryId = choices.some((c) => c.id === v.categoryId)
    ? v.categoryId
    : (choices.find((c) => c.id === localStorage.getItem(lastCategory(v.kind))) ?? choices[0])?.id ?? "";

  const foreign = v.currency !== home;
  const lastRate = useQuery({
    queryKey: ["rate", v.currency, home],
    queryFn: () => api.lastRate(v.currency, home),
    enabled: foreign && !entry,
  });
  const rate = v.rate ?? lastRate.data ?? "";

  const amount = parseAmount(v.amount, digits(v.currency));
  const homeAmount = !foreign ? amount : amount && convert(amount, digits(v.currency), digits(home), rate);
  const input = (): EntryInput => ({
    kind: v.kind,
    date: v.date,
    amount: amount!,
    currency: v.currency,
    rate: foreign ? rate : undefined,
    categoryId,
    note: v.note,
  });

  const save = useMutation({
    mutationFn: ({ e }: { e: EntryInput; another: boolean }) => (entry ? api.putEntry(entry.id, e) : api.addEntry(e)),
    onSuccess: (_, { e, another }) => {
      localStorage.setItem(lastCategory(e.kind), e.categoryId);
      refreshEntries(qc);
      if (another) {
        setV((v) => ({ ...v, amount: "", note: "" }));
        setTried(false);
        toast.success(t("entry.added"));
      } else close();
    },
  });
  const remove = useMutation({
    mutationFn: () => api.deleteEntry(entry!.id),
    onSuccess: () => {
      refreshEntries(qc);
      close();
      const back = { ...entry! };
      toast(t("entry.deleted"), {
        duration: 5000,
        action: {
          label: t("entry.undo"),
          onClick: () =>
            api.putEntry(back.id, back).then(
              () => refreshEntries(qc),
              (err: unknown) => toast.error(t("errors.generic"), { description: errorMessage(err) }),
            ),
        },
      });
    },
  });
  const submit = (another: boolean) => {
    setTried(true);
    if (amount && homeAmount && categoryId && v.date) save.mutate({ e: input(), another });
  };

  return (
    <form
      className="space-y-4 px-4"
      onSubmit={(e) => {
        e.preventDefault();
        submit(false);
      }}
      onKeyDown={(e) => {
        if (e.key === "Enter" && e.shiftKey && !entry) {
          e.preventDefault();
          submit(true);
        }
      }}
    >
      <Segmented
        label={t("entry.kind")}
        value={v.kind}
        options={(["expense", "income"] as const).map((k) => ({ value: k, label: t(`entry.kinds.${k}`) }))}
        onChange={(kind) => setV({ ...v, kind, categoryId: "" })}
        className="w-full grid-cols-2"
      />

      <div className="grid grid-cols-[1fr_7rem] gap-3">
        <FloatingInput
          label={t("entry.amount")}
          inputMode="decimal"
          autoComplete="off"
          autoFocus
          required
          value={v.amount}
          onChange={(e) => setV({ ...v, amount: e.target.value })}
          aria-invalid={tried && !amount}
          description={tried && !amount ? t("errors.invalid_amount") : undefined}
          inputClassName={cls("text-2xl font-semibold tabular-nums", v.kind === "income" && "text-primary")}
        />
        <FloatingSelect
          label={t("entry.currency")}
          value={v.currency}
          onValueChange={(currency) => setV({ ...v, currency, rate: null })}
          options={CURRENCIES.map((c) => ({ value: c, label: c }))}
        />
      </div>

      {foreign && (
        <FloatingInput
          label={t("entry.rate", { from: v.currency, to: home })}
          inputMode="decimal"
          autoComplete="off"
          required
          value={rate}
          onChange={(e) => setV({ ...v, rate: e.target.value })}
          aria-invalid={tried && !homeAmount}
          description={
            homeAmount
              ? t("entry.homeAmount", { amount: formatMoney(homeAmount, home, i18n.language) })
              : tried
                ? t("errors.invalid_rate")
                : undefined
          }
        />
      )}

      <div role="radiogroup" aria-label={t("entry.category")} className="flex flex-wrap gap-2">
        {choices.map((c) => {
          return (
            <button
              key={c.id}
              type="button"
              role="radio"
              aria-checked={c.id === categoryId}
              onClick={() => setV({ ...v, categoryId: c.id })}
              className={cls(
                "flex items-center gap-1.5 rounded-full border px-3 py-1.5 text-sm transition-colors",
                c.id === categoryId ? "border-primary bg-primary/10 font-medium" : "text-muted-foreground hover:bg-muted",
              )}
            >
              {createElement(categoryIcon(c.icon), { className: "size-4", style: { color: c.colour }, "aria-hidden": true })}
              {c.name}
            </button>
          );
        })}
      </div>

      <div className="grid grid-cols-2 gap-3">
        <FloatingInput
          label={t("entry.date")}
          type="date"
          required
          value={v.date}
          onChange={(e) => setV({ ...v, date: e.target.value })}
        />
        <FloatingInput
          label={t("entry.note")}
          maxLength={200}
          autoComplete="off"
          value={v.note}
          onChange={(e) => setV({ ...v, note: e.target.value })}
        />
      </div>

      <ResponsiveSheetFooter className="px-0">
        {entry ? (
          <Button type="button" variant="destructive" disabled={remove.isPending} onClick={() => remove.mutate()}>
            {t("entry.delete")}
          </Button>
        ) : (
          <Button type="button" variant="outline" disabled={save.isPending} onClick={() => submit(true)}>
            {t("entry.addAnother")}
          </Button>
        )}
        <Button type="submit" disabled={save.isPending}>
          {t("entry.save")}
        </Button>
      </ResponsiveSheetFooter>
    </form>
  );
}
