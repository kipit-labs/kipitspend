import { useMutation, useQueryClient } from "@tanstack/react-query";
import { createElement, useState, type ReactNode } from "react";
import { enGB, fr } from "react-day-picker/locale";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { Button } from "@kipit-labs/kipitidy/button";
import { CheckboxField } from "@kipit-labs/kipitidy/checkbox-field";
import { DateField } from "@kipit-labs/kipitidy/date-field";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";
import { FloatingSelect } from "@kipit-labs/kipitidy/floating-select";
import {
  ResponsiveSheet,
  ResponsiveSheetContent,
  ResponsiveSheetDescription,
  ResponsiveSheetFooter,
  ResponsiveSheetHeader,
  ResponsiveSheetTitle,
  ResponsiveSheetTrigger,
} from "@kipit-labs/kipitidy/responsive-sheet";
import { Switch } from "@kipit-labs/kipitidy/switch";

import { add } from "@/features/entries/outbox";
import { pagesOf, saveReceipts } from "@/features/entries/photos";
import { ReceiptField } from "@/features/entries/Receipt";
import { ruleFor } from "@/features/categories/ruleFor";
import { MadeBy, Segmented } from "@/features/entries/parts";
import { useCategoryRules } from "@/features/entries/queries";
import {
  api,
  type Group,
  type GroupEntry,
  type GroupEntryInput,
  type GroupEntryKind,
  type Member,
  type Recurring,
  type RecurringInput,
  type Unit,
} from "@/lib/api";
import { useMe } from "@/lib/auth";
import { cls } from "@/lib/cls";
import { today } from "@/lib/dates";
import { useFocusBack } from "@/lib/focusBack";
import { categoryIcon } from "@/lib/icons";
import { digits, formatInput, formatMoney, parseAmount, split } from "@/lib/money";
import { useOnline } from "@/lib/online";
import { ulid } from "@/lib/ulid";

import { MemberAvatar } from "./MemberAvatar";
import { refreshGroup, useGroupCategories, useGroupRules } from "./queries";
import { ruleShares } from "./rules";
import { RuleText } from "./Rules";

type Props = {
  group: Group;
  /** The entry edited, or what a new one starts from (e.g. a payment to record). */
  entry?: GroupEntry;
  start?: Partial<GroupEntryInput>;
  /** The template edited, or a new one (repeat): a spent entry made every so often. */
  template?: Recurring;
  repeat?: boolean;
  /** The button that opens it, which gets the focus back once closed. */
  trigger?: ReactNode;
  open: boolean;
  onOpenChange: (o: boolean) => void;
};

/** Adds an entry to a group, or edits one: spent (from the pot or paid by a member, for some or all), put in, or a
 * payment from one member to another. A spent one may repeat: then it is a template, edited here too. */
export function GroupEntrySheet({ group, entry, start, template, repeat, trigger, open, onOpenChange }: Props) {
  const { t } = useTranslation();
  const title = template ? "recurring.edit" : repeat ? "recurring.new" : entry ? "groupEntry.edit" : "groupEntry.add";
  const focusBack = useFocusBack(open);
  return (
    <ResponsiveSheet open={open} onOpenChange={onOpenChange}>
      {trigger && <ResponsiveSheetTrigger asChild>{trigger}</ResponsiveSheetTrigger>}
      <ResponsiveSheetContent onCloseAutoFocus={trigger ? undefined : focusBack}>
        <ResponsiveSheetHeader>
          <ResponsiveSheetTitle>{t(title, { group: group.name })}</ResponsiveSheetTitle>
          <ResponsiveSheetDescription className="sr-only">{t("groupEntry.description")}</ResponsiveSheetDescription>
        </ResponsiveSheetHeader>
        {open && <Fields group={group} entry={entry} start={start} template={template} repeat={repeat} close={() => onOpenChange(false)} />}
      </ResponsiveSheetContent>
    </ResponsiveSheet>
  );
}

/** "" is the pot. */
const POT = "";

function Fields({ group: g, entry, start, template, repeat, close }: Omit<Props, "trigger" | "open" | "onOpenChange"> & { close: () => void }) {
  const { t, i18n } = useTranslation();
  const qc = useQueryClient();
  const me = useMe();
  const mine = g.members.find((m) => m.userId === me.id);
  const categories = useGroupCategories(g.id).data ?? [];
  const rules = useGroupRules(g.id).data ?? [];
  const categoryRules = useCategoryRules(g.id).data ?? [];
  const from: Partial<GroupEntry> | undefined = template
    ? { kind: "spent", date: template.nextDate, amount: template.amount, categoryId: template.categoryId, note: template.note, memberId: template.memberId, ruleId: template.ruleId }
    : (entry ?? start);
  const places = digits(g.currency);
  const [kind, setKind] = useState<GroupEntryKind>(from?.kind ?? "spent");
  const [amount, setAmount] = useState(from?.amount ? formatInput(from.amount, places, i18n.language) : "");
  const [categoryId, setCategoryId] = useState(from?.categoryId ?? "");
  const [note, setNote] = useState(from?.note ?? "");
  const [date, setDate] = useState(from?.date ?? today());
  const [member, setMember] = useState(from?.memberId ?? (kind === "put_in" ? (mine?.id ?? "") : POT));
  const [to, setTo] = useState(from?.toMemberId ?? "");
  const [off, setOff] = useState<string[]>(() =>
    entry?.shares
      ? g.members.filter((m) => !entry.shares!.some((s) => s.memberId === m.id)).map((m) => m.id)
      : template?.for?.length
        ? g.members.filter((m) => !template.for!.includes(m.id)).map((m) => m.id)
        : [],
  );
  const [repeating, setRepeating] = useState(!!template || !!repeat);
  const [every, setEvery] = useState(String(template?.every ?? 1));
  const [unit, setUnit] = useState<Unit>(template?.unit ?? "month");
  const everyN = /^\d{1,4}$/.test(every) && Number(every) >= 1 && Number(every) <= 1000 ? Number(every) : undefined;
  // undefined: the entry's rule, else the group's default one, once loaded; "" by parts.
  const [ruleId, setRuleId] = useState<string>();
  const [pages, setPages] = useState(() => pagesOf(entry?.receipts));
  const [had] = useState(() => [...(entry?.receipts ?? [])]);
  const [tried, setTried] = useState(false);
  const online = useOnline();
  const adding = !entry && !repeating;
  // Kept while the entry is tried again, so it is never added twice.
  const [key] = useState(() => ulid());
  const value = parseAmount(amount, places);
  const picked = categories.some((c) => c.id === categoryId);
  const categoryRule = picked ? undefined : ruleFor(categoryRules, categories, note);
  const category = picked ? categoryId : (categoryRule?.categoryId ?? categories[0]?.id ?? "");
  const on = g.members.filter((m) => !off.includes(m.id));
  const rule = kind === "spent" ? rules.find((r) => r.id === (ruleId ?? (from?.id || template ? from?.ruleId : rules.find((x) => x.default)?.id))) : undefined;
  // A rule needs a member who paid: the person adding it, unless they pick another.
  const paidBy = rule && member === POT ? (mine?.id ?? POT) : member;
  const byRule = rule && value ? ruleShares(g.members, value, on.map((m) => m.id), paidBy, rule.brackets) : null;
  const weighted = value ? split(value, on.map((m) => m.weight)) : [];
  const shareOf = (id: string) => (rule ? byRule?.get(id) : weighted[on.findIndex((m) => m.id === id)]);
  const fmt = (n: number) => formatMoney(n, g.currency, i18n.language);

  const input = (): GroupEntryInput => ({
    kind,
    date,
    amount: value!,
    note,
    categoryId: kind === "spent" ? category : undefined,
    memberId: paidBy || undefined,
    toMemberId: kind === "transfer" ? to : undefined,
    for: kind === "spent" && off.length ? on.map((m) => m.id) : undefined,
    ruleId: rule?.id,
  });
  const done = () => {
    refreshGroup(qc);
    for (const key of ["recurring", "overview", "entries"]) void qc.invalidateQueries({ queryKey: [key] });
    close();
  };
  const save = useMutation({
    networkMode: adding ? "always" : undefined, // offline, the entry waits on the device rather than in the form
    mutationFn: async (e: GroupEntryInput) => {
      if (entry) {
        await api.putGroupEntry(g.id, entry.id, e);
        return saveReceipts(g.id, entry.id, pages, had);
      }
      if (adding) {
        const title = e.note.trim() || (kind === "spent" && categories.find((c) => c.id === category)?.name) || t(`groupEntry.kinds.${kind}`);
        const space = { id: g.id, name: g.name, currency: g.currency };
        return add({ id: key, by: me.id, space, title, to: "ledger", body: e }, me.homeCurrency, pages);
      }
      const r: RecurringInput = { ...e, kind: "expense", currency: g.currency, categoryId: e.categoryId!, every: everyN!, unit };
      if (template) return api.putRecurring(template.id, r);
      await api.createRecurring(r);
      // Its first entries, when due by today.
      return api.runRecurring();
    },
    onSuccess: (sent) => {
      if (sent === false) toast(t("waiting.kept"));
      done();
    },
  });
  const remove = useMutation({
    mutationFn: () => (template ? api.deleteRecurring(template.id) : api.deleteGroupEntry(g.id, entry!.id)),
    onSuccess: done,
  });
  const forSomeone = rule ? on.some((m) => m.id !== paidBy) : on.length > 0;
  const valid =
    value &&
    date &&
    (kind !== "spent" || (category && forSomeone)) &&
    (kind !== "put_in" || member) &&
    (kind !== "transfer" || (to && to !== member)) &&
    (!repeating || everyN);

  const chip = (id: string, label: string, current: string, set: (id: string) => void, member?: Member) => (
    <button
      key={id || "pot"}
      type="button"
      role="radio"
      aria-checked={current === id}
      onClick={() => set(id)}
      className={cls(
        "flex max-w-full items-center gap-1.5 text-left rounded-full border px-3 py-1.5 text-sm break-words transition-colors",
        current === id ? "border-primary bg-primary/10 font-medium" : "text-muted-foreground hover:bg-muted",
      )}
    >
      {member && <MemberAvatar member={member} className="size-5" />}
      <span className="min-w-0">{label}</span>
    </button>
  );
  const nameOf = (id: string) => (id === mine?.id ? t("groups.you") : (g.members.find((m) => m.id === id)?.name ?? ""));

  return (
    <form
      className="flex flex-col"
      onSubmit={(e) => {
        e.preventDefault();
        setTried(true);
        if (valid) save.mutate(input());
      }}
    >
      <div className="space-y-4 px-4 pb-4">
        <MadeBy entry={entry} onClick={close} />
        {kind !== "transfer" && !repeating && (
          <Segmented
            label={t("groupEntry.kind")}
            value={kind}
            options={(["spent", "put_in"] as const).map((k) => ({ value: k, label: t(`groupEntry.kinds.${k}`) }))}
            onChange={(k) => {
              setKind(k);
              setMember(k === "put_in" ? (mine?.id ?? "") : POT);
            }}
            className="w-full grid-cols-2"
          />
        )}
        <FloatingInput
          label={t("groupEntry.amount", { currency: g.currency })}
          inputMode="decimal"
          autoComplete="off"
          autoFocus
          required
          value={amount}
          onChange={(e) => setAmount(e.target.value)}
          aria-invalid={tried && !value}
          description={tried && !value ? t("errors.invalid_amount") : undefined}
          inputClassName="text-2xl font-semibold tabular-nums"
        />

        {kind === "spent" && (
          <div role="radiogroup" aria-label={t("groupEntry.category")} className="flex flex-wrap gap-2">
            {categories.map((c) => (
              <button
                key={c.id}
                type="button"
                role="radio"
                aria-checked={c.id === category}
                onClick={() => setCategoryId(c.id)}
                className={cls(
                  "flex items-center gap-1.5 rounded-full border px-3 py-1.5 text-sm transition-colors",
                  c.id === category ? "border-primary bg-primary/10 font-medium" : "text-muted-foreground hover:bg-muted",
                )}
              >
                {createElement(categoryIcon(c.icon), { className: "size-4", style: { color: c.colour }, "aria-hidden": true })}
                {c.name}
              </button>
            ))}
          </div>
        )}

        <div className="grid grid-cols-2 gap-3">
          <DateField label={t(repeating ? (template ? "recurring.next" : "recurring.from") : "entry.date")} value={date} locale={i18n.language === "fr" ? fr : enGB} onChange={setDate} />
          <FloatingInput
            label={t("entry.note")}
            maxLength={200}
            autoComplete="off"
            value={note}
            onChange={(e) => setNote(e.target.value)}
            description={kind === "spent" && categoryRule && <span role="status">{t("categoryRules.picked", { note: categoryRule.note })}</span>}
          />
        </div>

        <div className="space-y-2">
          <p id="who" className="text-sm text-muted-foreground">
            {t(`groupEntry.who.${kind}`)}
          </p>
          <div role="radiogroup" aria-labelledby="who" className="flex flex-wrap gap-2">
            {kind !== "put_in" && !rule && chip(POT, t("groupEntry.pot"), paidBy, setMember)}
            {g.members.map((m) => chip(m.id, nameOf(m.id), paidBy, setMember, m))}
          </div>
        </div>
        {kind === "transfer" && (
          <div className="space-y-2">
            <p id="to" className="text-sm text-muted-foreground">
              {t("groupEntry.to")}
            </p>
            <div role="radiogroup" aria-labelledby="to" className="flex flex-wrap gap-2">
              {g.members.filter((m) => m.id !== member).map((m) => chip(m.id, nameOf(m.id), to, setTo, m))}
            </div>
          </div>
        )}

        {kind === "spent" && rules.length > 0 && (
          <div className="space-y-2">
            <p id="split" className="text-sm text-muted-foreground">
              {t("groupEntry.split")}
            </p>
            <div role="radiogroup" aria-labelledby="split" className="flex flex-wrap gap-2">
              {chip("", t("groupEntry.byParts"), rule?.id ?? "", setRuleId)}
              {rules.map((r) => chip(r.id, r.name, rule?.id ?? "", setRuleId))}
            </div>
            {rule && (
              <p className="text-xs text-muted-foreground">
                <RuleText brackets={rule.brackets} currency={g.currency} />
              </p>
            )}
          </div>
        )}

        {kind === "spent" && (
          <fieldset className="min-w-0">
            <legend className="mb-2 text-sm text-muted-foreground">{t("groupEntry.for")}</legend>
            <ul className="divide-y rounded-lg border">
              {g.members.map((m) => {
                const isOn = on.includes(m);
                const part = shareOf(m.id);
                return (
                  <li key={m.id} className="flex items-center gap-3 px-3 py-2">
                    <MemberAvatar member={m} />
                    <span className={cls("min-w-0 flex-1 text-sm break-words", !isOn && "text-muted-foreground")}>{nameOf(m.id)}</span>
                    <span className="text-sm tabular-nums">{part !== undefined ? fmt(part) : "—"}</span>
                    <Switch
                      aria-label={t("groupEntry.forMember", { name: nameOf(m.id) })}
                      checked={isOn}
                      onCheckedChange={(c) => setOff(c ? off.filter((x) => x !== m.id) : [...off, m.id])}
                    />
                  </li>
                );
              })}
            </ul>
            {tried && !forSomeone && <p className="mt-1 text-sm text-destructive">{t(rule ? "groupEntry.forNobodyElse" : "groupEntry.forNobody")}</p>}
          </fieldset>
        )}

        {!repeating && (
          <ReceiptField
            space={g.id}
            entry={entry?.id}
            pages={pages}
            onChange={setPages}
            form={{ amount, currency: g.currency, date }}
            onRead={(r, all) => {
              if (r.amount) setAmount((a) => (all || !a ? r.amount! : a));
              if (r.date) setDate((d) => (all || (!from && d === today()) ? r.date! : d));
            }}
          />
        )}

        {kind === "spent" && !entry && !template && !repeat && (online || repeating) && (
          <CheckboxField label={t("recurring.repeat")} checked={repeating} onCheckedChange={setRepeating} />
        )}
        {repeating && (
          <div className="grid grid-cols-2 gap-3">
            <FloatingInput
              label={t("recurring.every")}
              inputMode="numeric"
              autoComplete="off"
              required
              value={every}
              onChange={(e) => setEvery(e.target.value)}
              aria-invalid={tried && !everyN}
              description={tried && !everyN ? t("errors.invalid_recurring") : undefined}
            />
            <FloatingSelect
              label={t("recurring.unit")}
              value={unit}
              onValueChange={(u) => setUnit(u as Unit)}
              options={(["day", "week", "month"] as const).map((u) => ({ value: u, label: t(`recurring.units.${u}`, { count: everyN ?? 1 }) }))}
            />
          </div>
        )}
      </div>
      <ResponsiveSheetFooter>
        {(entry || template) && (
          <Button type="button" variant="destructive" disabled={remove.isPending} onClick={() => remove.mutate()}>
            {t("entry.delete")}
          </Button>
        )}
        <Button type="submit" disabled={save.isPending}>
          {t("entry.save")}
        </Button>
      </ResponsiveSheetFooter>
    </form>
  );
}
