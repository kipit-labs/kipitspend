import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { createElement, useState, type ReactNode } from "react";
import { enGB, fr } from "react-day-picker/locale";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { Button } from "@kipit-labs/kipitidy/button";
import { CheckboxField } from "@kipit-labs/kipitidy/checkbox-field";
import { DateField } from "@kipit-labs/kipitidy/date-field";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";
import { FloatingSelect } from "@kipit-labs/kipitidy/floating-select";
import { MetaItem } from "@kipit-labs/kipitidy/meta";
import {
  ResponsiveSheet,
  ResponsiveSheetContent,
  ResponsiveSheetDescription,
  ResponsiveSheetFooter,
  ResponsiveSheetHeader,
  ResponsiveSheetTitle,
  ResponsiveSheetTrigger,
} from "@kipit-labs/kipitidy/responsive-sheet";

import { currencyOptions } from "@/lib/currencies";
import { api, type Entry, type EntryInput, type Kind, type Recurring, type Unit } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { useOnline } from "@/lib/online";
import { ulid } from "@/lib/ulid";
import { formatDate, today } from "@/lib/dates";
import { errorMessage } from "@/lib/errors";
import { useFocusBack } from "@/lib/focusBack";
import { categoryIcon, methodIcon } from "@/lib/icons";
import { convert, digits, formatInput, formatMoney, parseAmount } from "@/lib/money";
import { cls } from "@/lib/cls";
import { ruleFor } from "@/features/categories/ruleFor";
import { useSpaces } from "@/features/groups/queries";

import { MadeBy, Segmented } from "./parts";
import { add, type Waiting } from "./outbox";
import { pagesOf, saveReceipts, type Page } from "./photos";
import { ReceiptField } from "./Receipt";
import { rateQuery, refreshEntries, useCategories, useCategoryRules, useMethods } from "./queries";

const lastCategory = (kind: Kind) => `kipitspend.lastCategory.${kind}`;

type SheetProps = {
  /** The entry edited. */
  entry?: Entry;
  /** The recurring template edited. */
  template?: Recurring;
  /** A new entry the server refused, put right here. */
  draft?: Waiting & { to: "entries"; pages?: Page[] };
  /** A new template: Repeat on, and no switch for it. */
  repeat?: boolean;
  /** The button that opens it, which gets the focus back once closed. */
  trigger?: ReactNode;
  open: boolean;
  onOpenChange: (o: boolean) => void;
};

/** Adds an entry or a recurring one, or edits `entry` or `template`: a bottom sheet on phones, a dialog from md. Enter
 * saves, Shift+Enter saves and keeps the form open for another. */
export function EntrySheet({ entry, template, draft, repeat, trigger, open, onOpenChange }: SheetProps) {
  const { t } = useTranslation();
  const title = template ? "recurring.edit" : repeat ? "recurring.new" : entry ? "entry.edit" : "entry.add";
  const focusBack = useFocusBack(open);
  return (
    <ResponsiveSheet open={open} onOpenChange={onOpenChange}>
      {trigger && <ResponsiveSheetTrigger asChild>{trigger}</ResponsiveSheetTrigger>}
      <ResponsiveSheetContent onCloseAutoFocus={trigger ? undefined : focusBack}>
        <ResponsiveSheetHeader>
          <ResponsiveSheetTitle>{t(title)}</ResponsiveSheetTitle>
          <ResponsiveSheetDescription className="sr-only">{t("entry.description")}</ResponsiveSheetDescription>
        </ResponsiveSheetHeader>
        {/* Mounted only while open, so each opening starts afresh. */}
        {open && <Fields entry={entry} template={template} draft={draft} repeat={repeat} close={() => onOpenChange(false)} />}
      </ResponsiveSheetContent>
    </ResponsiveSheet>
  );
}

/** rate is null until typed: the date's rate shows meanwhile. */
type Form = {
  kind: Kind;
  amount: string;
  currency: string;
  rate: string | null;
  categoryId: string;
  /** "" for none. */
  methodId: string;
  date: string;
  note: string;
  repeat: boolean;
  every: string;
  unit: Unit;
};

function Fields({ entry, template, draft, repeat, close }: Omit<SheetProps, "trigger" | "open" | "onOpenChange"> & { close: () => void }) {
  const { t, i18n } = useTranslation();
  const qc = useQueryClient();
  const me = useMe();
  const home = me.homeCurrency;
  const online = useOnline();
  const personal = useSpaces().data?.[0];
  const categories = useCategories().data ?? [];
  const rules = useCategoryRules(personal?.id).data ?? [];
  const methods = useMethods().data ?? [];
  const from = entry ?? draft?.body ?? (template && { ...template, date: template.nextDate });
  const [v, setV] = useState<Form>(() => {
    const blank = { repeat: !!repeat, every: "1", unit: "month" as Unit };
    return from
      ? { ...blank, ...from, amount: formatInput(from.amount, digits(from.currency), i18n.language), rate: from.rate ?? null, repeat: !!template,
          every: String(template?.every ?? 1), methodId: from.methodId ?? "" }
      : { ...blank, kind: "expense", amount: "", currency: home, rate: null, categoryId: "", methodId: "", date: today(), note: "" };
  });
  const editing = entry ?? template;
  const [pages, setPages] = useState(() => draft?.pages ?? pagesOf(entry?.receipts));
  const [had] = useState(() => [...(entry?.receipts ?? [])]);
  const adding = !editing && !v.repeat;
  // Kept while the entry is tried again, so it is never added twice.
  const [key, setKey] = useState(() => draft?.id ?? ulid());
  const every = /^\d{1,4}$/.test(v.every) && Number(v.every) >= 1 && Number(v.every) <= 1000 ? Number(v.every) : null;
  const [tried, setTried] = useState(false);
  const choices = categories.filter((c) => c.kind === v.kind && (!c.archived || c.id === editing?.categoryId));
  const picked = choices.some((c) => c.id === v.categoryId);
  const rule = picked ? undefined : ruleFor(rules, choices, v.note);
  // Until one is picked: the note's by the rules, the last one used for the kind, else its first.
  const categoryId = picked
    ? v.categoryId
    : rule?.categoryId ?? (choices.find((c) => c.id === localStorage.getItem(lastCategory(v.kind))) ?? choices[0])?.id ?? "";
  // Active methods, and the archived one the edited entry has: shown only when there is an active one.
  const methodChoices = methods.filter((m) => !m.archived || m.id === editing?.methodId);

  const foreign = v.currency !== home;
  const lastRate = useQuery({
    queryKey: ["rate", v.currency, home],
    queryFn: () => api.lastRate(v.currency, home),
    enabled: foreign && !editing,
  });
  const dayRate = useQuery({ ...rateQuery(v.currency, home, v.date), enabled: foreign && !v.rate && !!v.date });
  const noAnswer = dayRate.data === undefined && (!online || dayRate.isError);
  const rate = v.rate ?? (dayRate.data?.rate || (noAnswer && lastRate.data) || "");
  // Recurring, each entry takes its date's rate unless one is typed.
  const daily = v.repeat && !v.rate && !!dayRate.data?.date;
  // Not typed and not known yet, the server finds it: offline, when the entry is sent.
  const rateLater = foreign && v.rate === null && dayRate.data === undefined;

  const amount = parseAmount(v.amount, digits(v.currency));
  const homeAmount = !foreign ? amount : amount && convert(amount, digits(v.currency), digits(home), rate);
  const input = (): EntryInput => ({
    kind: v.kind,
    date: v.date,
    amount: amount!,
    currency: v.currency,
    rate: (foreign && !daily && !rateLater && rate) || undefined,
    categoryId,
    methodId: v.methodId || undefined,
    note: v.note,
  });

  const rateText = () => {
    if (homeAmount) {
      const amount = formatMoney(homeAmount, home, i18n.language);
      if (rateLater) return t("waiting.rateAbout", { amount });
      if (daily) return t("recurring.dailyRateNow", { amount });
      const day = v.rate === null && dayRate.data?.date;
      return day ? t("entry.homeAmountOn", { amount, date: formatDate(day, i18n.language) }) : t("entry.homeAmount", { amount });
    }
    if (daily) return t("recurring.dailyRate");
    if (rateLater) return noAnswer && !rate ? t("waiting.rateHint") : undefined;
    return tried ? t("errors.invalid_rate") : undefined;
  };

  const save = useMutation({
    networkMode: adding ? "always" : undefined, // offline, the entry waits on the device rather than in the form
    mutationFn: async ({ e }: { e: EntryInput; another: boolean }) => {
      if (template) return api.putRecurring(template.id, { ...e, every: every!, unit: v.unit });
      if (entry) {
        await api.putEntry(entry.id, e);
        return saveReceipts(personal!.id, entry.id, pages, had);
      }
      if (adding) {
        const title = e.note.trim() || choices.find((c) => c.id === e.categoryId)!.name;
        return add({ id: key, by: me.id, space: { id: personal!.id, name: "", currency: home }, title, to: "entries", body: e }, home, pages);
      }
      await api.createRecurring({ ...e, every: every!, unit: v.unit });
      // Its first entries, when due by today.
      return api.runRecurring();
    },
    onSuccess: (sent, { e, another }) => {
      setKey(ulid());
      if (e.rate) qc.setQueryData(["rate", e.currency, home], e.rate); // the next one's, offline too
      if (sent === false) toast(t("waiting.kept"));
      localStorage.setItem(lastCategory(e.kind), e.categoryId);
      refreshEntries(qc);
      void qc.invalidateQueries({ queryKey: ["recurring"] });
      if (another) {
        setV((v) => ({ ...v, amount: "", note: "", categoryId: "" })); // the last one used, unless a rule says
        setPages([]);
        setTried(false);
        if (sent !== false) toast.success(t("entry.added"));
      } else close();
    },
  });
  const remove = useMutation({
    mutationFn: () => (template ? api.deleteRecurring(template.id) : api.deleteEntry(entry!.id)),
    onSuccess: () => {
      refreshEntries(qc);
      close();
      if (template) {
        void qc.invalidateQueries({ queryKey: ["recurring"] });
        return toast(t("recurring.deleted"));
      }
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
    if (amount && (homeAmount || rateLater || daily) && categoryId && v.date && (!v.repeat || every)) save.mutate({ e: input(), another });
  };

  return (
    <form
      className="flex flex-col"
      onSubmit={(e) => {
        e.preventDefault();
        submit(false);
      }}
      onKeyDown={(e) => {
        if (e.key === "Enter" && e.shiftKey && !editing && !draft) {
          e.preventDefault();
          submit(true);
        }
      }}
    >
      <div className="space-y-4 px-4 pb-4">
      <MadeBy entry={entry} onClick={close} />
      <Segmented
        label={t("entry.kind")}
        value={v.kind}
        options={(["expense", "income"] as const).map((k) => ({ value: k, label: t(`entry.kinds.${k}`) }))}
        onChange={(kind) => setV({ ...v, kind, categoryId: "" })}
        className="w-full grid-cols-2"
      />

      <div className="grid grid-cols-[1fr_8.5rem] gap-3">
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
          onValueChange={(currency) => setV({ ...v, currency, rate: (currency === from?.currency && from.rate) || null })}
          options={currencyOptions(i18n.language)}
        />
      </div>

      {foreign && (
        <FloatingInput
          label={t("entry.rate", { from: v.currency, to: home })}
          inputMode="decimal"
          autoComplete="off"
          required={!rateLater && !daily}
          value={rate}
          onChange={(e) => setV({ ...v, rate: e.target.value })}
          aria-invalid={tried && !homeAmount && !rateLater && !daily}
          description={rateText()}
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
        <DateField
          label={t(v.repeat ? (template ? "recurring.next" : "recurring.from") : "entry.date")}
          value={v.date}
          locale={i18n.language === "fr" ? fr : enGB}
          onChange={(date) => setV({ ...v, date })}
        />
        <FloatingInput
          label={t("entry.note")}
          maxLength={200}
          autoComplete="off"
          value={v.note}
          onChange={(e) => setV({ ...v, note: e.target.value })}
          description={rule && <span role="status">{t("categoryRules.picked", { note: rule.note })}</span>}
        />
      </div>

      {methods.some((m) => !m.archived) && (
        <FloatingSelect
          label={t("entry.method")}
          value={v.methodId || "none"}
          onValueChange={(m) => setV({ ...v, methodId: m === "none" ? "" : m })}
          options={[{ value: "none", label: t("entry.noMethod") }, ...methodChoices.map((m) => ({ value: m.id, label: <MetaItem icon={methodIcon(m.icon)} className="gap-2 [&>svg]:size-4">{m.name}</MetaItem> }))]}
        />
      )}

      {!v.repeat && (
        <ReceiptField
          space={personal?.id}
          entry={entry?.id}
          pages={pages}
          onChange={setPages}
          form={v}
          onRead={(r, all) =>
            setV((v) => ({ ...v, amount: (all || !v.amount) && r.amount ? r.amount : v.amount, date: (all || (!from && v.date === today())) && r.date ? r.date : v.date }))
          }
        />
      )}

      {!editing && !draft && !repeat && (online || v.repeat) && (
        <CheckboxField label={t("recurring.repeat")} checked={v.repeat} onCheckedChange={(repeat) => setV({ ...v, repeat })} />
      )}
      {v.repeat && (
        <div className="grid grid-cols-2 gap-3">
          <FloatingInput
            label={t("recurring.every")}
            inputMode="numeric"
            autoComplete="off"
            required
            value={v.every}
            onChange={(e) => setV({ ...v, every: e.target.value })}
            aria-invalid={tried && !every}
            description={tried && !every ? t("errors.invalid_recurring") : undefined}
          />
          <FloatingSelect
            label={t("recurring.unit")}
            value={v.unit}
            onValueChange={(unit) => setV({ ...v, unit: unit as Unit })}
            options={(["day", "week", "month"] as const).map((u) => ({
              value: u,
              label: t(`recurring.units.${u}`, { count: every ?? 1 }),
            }))}
          />
        </div>
      )}

      </div>
      <ResponsiveSheetFooter>
        {editing ? (
          <Button type="button" variant="destructive" disabled={remove.isPending} onClick={() => remove.mutate()}>
            {t("entry.delete")}
          </Button>
        ) : draft ? null : (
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
