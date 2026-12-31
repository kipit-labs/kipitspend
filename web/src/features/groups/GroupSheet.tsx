import { useMutation, useQueryClient } from "@tanstack/react-query";
import { createElement, useState } from "react";
import { enGB, fr } from "react-day-picker/locale";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router";
import { X } from "lucide-react";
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
} from "@kipit-labs/kipitidy/responsive-sheet";

import { currencyOptions } from "@/lib/currencies";
import { api, type GroupKind, type MemberInput } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { cls } from "@/lib/cls";
import { today } from "@/lib/dates";
import { digits, parseAmount } from "@/lib/money";

import { AddPerson } from "./AddPerson";
import { MemberAvatar } from "./MemberAvatar";
import { KINDS, kindIcon, useSpaces } from "./queries";

/** Makes a group: its kind, name, currency, dates and budget if any, and its members with their parts. */
export function GroupSheet({ open, onOpenChange }: { open: boolean; onOpenChange: (o: boolean) => void }) {
  const { t } = useTranslation();
  return (
    <ResponsiveSheet open={open} onOpenChange={onOpenChange}>
      <ResponsiveSheetContent>
        <ResponsiveSheetHeader>
          <ResponsiveSheetTitle>{t("groups.new")}</ResponsiveSheetTitle>
          <ResponsiveSheetDescription>{t("groups.newHint")}</ResponsiveSheetDescription>
        </ResponsiveSheetHeader>
        {open && <Waiting close={() => onOpenChange(false)} />}
        {open && <Fields close={() => onOpenChange(false)} />}
      </ResponsiveSheetContent>
    </ResponsiveSheet>
  );
}

/** The spaces made in other apps and not used here yet: picking one uses it, rather than making a second. */
function Waiting({ close }: { close: () => void }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const spaces = useSpaces().data?.filter((s) => s.waiting && s.role !== "viewer") ?? [];
  const use = useMutation({
    mutationFn: api.startGroup,
    onSuccess: async (_, id) => {
      await qc.invalidateQueries({ queryKey: ["spaces"] });
      close();
      void navigate(`/spaces/${id}`);
    },
  });
  if (spaces.length === 0) return null;
  return (
    <section aria-labelledby="waiting" className="space-y-2 px-4 pb-6">
      <h3 id="waiting" className="text-sm font-medium">
        {t("groups.waiting")}
      </h3>
      <p className="text-sm text-muted-foreground">{t("groups.waitingHint")}</p>
      <ul aria-labelledby="waiting" className="divide-y rounded-lg border">
        {spaces.map((s) => (
          <li key={s.id} className="flex items-center gap-3 px-3 py-2">
            {createElement(kindIcon[s.kind as GroupKind], { className: "size-4 shrink-0", "aria-hidden": true })}
            <span className="min-w-0 flex-1 truncate">{s.name}</span>
            <Button type="button" size="sm" variant="outline" aria-label={t("groups.use", { name: s.name })} disabled={use.isPending} onClick={() => use.mutate(s.id)}>
              {t("groups.useIt")}
            </Button>
          </li>
        ))}
      </ul>
    </section>
  );
}

/** A member as typed: a person or a guest, by their name, and their part as typed. */
type Row = MemberInput & { key: string; name: string; picture?: string; avatarId?: string; weight: number };

function Fields({ close }: { close: () => void }) {
  const { t, i18n } = useTranslation();
  const me = useMe();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const [kind, setKind] = useState<GroupKind>("couple");
  const [name, setName] = useState("");
  const [currency, setCurrency] = useState(me.homeCurrency);
  const [dated, setDated] = useState(false);
  const [starts, setStarts] = useState(today);
  const [ends, setEnds] = useState(today);
  const [budget, setBudget] = useState("");
  const [weight, setWeight] = useState(1);
  const [rows, setRows] = useState<Row[]>([]);
  const [guest, setGuest] = useState("");
  const budgetAmount = budget.trim() ? parseAmount(budget, digits(currency)) : 0;
  const total = weight + rows.reduce((n, r) => n + r.weight, 0);
  const pct = (w: number) => `${Math.round((w / total) * 100)}%`;

  const create = useMutation({
    mutationFn: () =>
      api.createGroup({
        name,
        kind,
        currency,
        starts: dated ? starts : undefined,
        ends: dated ? ends : undefined,
        budget: budgetAmount ?? 0,
        weight,
        members: rows.map(({ userId, name, weight }) => (userId ? { userId, weight } : { name, weight })),
      }),
    onSuccess: async (g) => {
      // In the list before its page opens: a space not in it is left for the home.
      await qc.invalidateQueries({ queryKey: ["spaces"] });
      close();
      void navigate(`/spaces/${g.id}`);
    },
  });

  const weightField = (label: string, value: number, set: (w: number) => void) => (
    <span className="flex items-center gap-2">
      <input
        type="number"
        min={1}
        max={100}
        inputMode="numeric"
        aria-label={t("groups.partOf", { name: label })}
        value={value}
        onChange={(e) => set(Math.min(100, Math.max(1, Number(e.target.value) || 1)))}
        className="h-8 w-14 rounded-md border bg-background px-2 text-right tabular-nums"
      />
      <span className="w-10 text-right text-sm text-muted-foreground tabular-nums">{pct(value)}</span>
    </span>
  );

  return (
    <form
      className="flex flex-col"
      onSubmit={(e) => {
        e.preventDefault();
        if (name.trim() && budgetAmount !== null) create.mutate();
      }}
    >
      <div className="space-y-4 px-4 pb-4">
        <div role="radiogroup" aria-label={t("groups.kind")} className="flex flex-wrap gap-2">
          {KINDS.map((k) => (
            <button
              key={k}
              type="button"
              role="radio"
              aria-checked={kind === k}
              onClick={() => setKind(k)}
              className={cls(
                "flex items-center gap-1.5 rounded-full border px-3 py-1.5 text-sm transition-colors",
                kind === k ? "border-primary bg-primary/10 font-medium" : "text-muted-foreground hover:bg-muted",
              )}
            >
              {createElement(kindIcon[k], { className: "size-4", "aria-hidden": true })}
              {t(`groups.kinds.${k}`)}
            </button>
          ))}
        </div>
        <FloatingInput label={t("groups.name")} required maxLength={60} autoComplete="off" value={name} onChange={(e) => setName(e.target.value)} />
        <div className="grid grid-cols-2 gap-3">
          <FloatingSelect label={t("groups.currency")} value={currency} onValueChange={setCurrency} options={currencyOptions(i18n.language)} />
          <FloatingInput
            label={t("groups.budget")}
            inputMode="decimal"
            autoComplete="off"
            value={budget}
            onChange={(e) => setBudget(e.target.value)}
            aria-invalid={budgetAmount === null}
            description={budgetAmount === null ? t("errors.invalid_amount") : undefined}
          />
        </div>
        <CheckboxField label={t("groups.dated")} checked={dated} onCheckedChange={setDated} />
        {dated && (
          <div className="grid grid-cols-2 gap-3">
            <DateField label={t("groups.starts")} value={starts} locale={i18n.language === "fr" ? fr : enGB} onChange={setStarts} />
            <DateField label={t("groups.ends")} value={ends} locale={i18n.language === "fr" ? fr : enGB} onChange={setEnds} />
          </div>
        )}

        <fieldset className="min-w-0 space-y-2">
          <legend className="mb-2 text-sm text-muted-foreground">{t("groups.members")}</legend>
          <ul className="divide-y rounded-lg border">
            <li className="flex items-center gap-2 px-3 py-2">
              <MemberAvatar member={me} />
              <span className="flex-1 text-sm">{t("groups.you")}</span>
              {weightField(t("groups.you"), weight, setWeight)}
              <span className="size-8" />
            </li>
            {rows.map((r) => {
              const label = r.name;
              return (
                <li key={r.key} className="flex items-center gap-2 px-3 py-2">
                  <MemberAvatar member={{ ...r, id: r.key }} />
                  <span className="min-w-0 flex-1 truncate text-sm">
                    {label}
                    {!r.userId && <span className="ml-2 text-xs text-muted-foreground">{t("groups.guest")}</span>}
                  </span>
                  {weightField(label, r.weight, (w) => setRows(rows.map((x) => (x.key === r.key ? { ...x, weight: w } : x))))}
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    aria-label={t("groups.removeMember", { name: label })}
                    onClick={() => setRows(rows.filter((x) => x.key !== r.key))}
                  >
                    <X />
                  </Button>
                </li>
              );
            })}
          </ul>
          <AddPerson
            taken={[me.id, ...rows.map((r) => r.userId)]}
            onAdd={(p) => setRows([...rows, { key: p.id, userId: p.id, name: p.name, picture: p.picture, avatarId: p.avatarId, weight: 1 }])}
          />
          <div className="flex items-start gap-2">
            <FloatingInput
              label={t("groups.guestName")}
              maxLength={60}
              autoComplete="off"
              value={guest}
              onChange={(e) => setGuest(e.target.value)}
              className="flex-1"
            />
            <Button
              type="button"
              variant="outline"
              className="h-14"
              disabled={!guest.trim()}
              onClick={() => {
                setRows([...rows, { key: `guest-${Date.now()}`, name: guest.trim(), weight: 1 }]);
                setGuest("");
              }}
            >
              {t("groups.addGuest")}
            </Button>
          </div>
        </fieldset>
      </div>
      <ResponsiveSheetFooter>
        <Button type="submit" loading={create.isPending}>
          {t("groups.create")}
        </Button>
      </ResponsiveSheetFooter>
    </form>
  );
}
