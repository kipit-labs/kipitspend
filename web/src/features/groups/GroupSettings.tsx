import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router";
import { X } from "lucide-react";
import { Button } from "@kipit-labs/kipitidy/button";
import { CheckboxField } from "@kipit-labs/kipitidy/checkbox-field";
import { ConfirmDialog } from "@kipit-labs/kipitidy/confirm-dialog";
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

import { useCategories } from "@/features/entries/queries";
import { api, type Group, type Member, type MemberInput } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { digits, formatInput, parseAmount } from "@/lib/money";

import { refreshGroup, usePeople } from "./queries";
import { Rules } from "./Rules";
import { ShareLinks } from "./ShareLinks";

/** A group's settings: its name, budget and whether it's closed, its members and parts, the person's own category and
 * rate for it; leaving it, deleting it. Members change at once, the rest on Save. */
export function GroupSettings({ group: g, open, onOpenChange }: { group: Group; open: boolean; onOpenChange: (o: boolean) => void }) {
  const { t } = useTranslation();
  return (
    <ResponsiveSheet open={open} onOpenChange={onOpenChange}>
      <ResponsiveSheetContent>
        <ResponsiveSheetHeader>
          <ResponsiveSheetTitle>{t("groups.settings")}</ResponsiveSheetTitle>
          <ResponsiveSheetDescription>{g.name}</ResponsiveSheetDescription>
        </ResponsiveSheetHeader>
        {open && <Fields group={g} close={() => onOpenChange(false)} />}
      </ResponsiveSheetContent>
    </ResponsiveSheet>
  );
}

// Radix selects take no "" value: this one stands for none, the Shared category.
const SHARED = "shared";

function Fields({ group: g, close }: { group: Group; close: () => void }) {
  const { t, i18n } = useTranslation();
  const me = useMe();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const mine = useQuery({ queryKey: ["groups", g.id, "mine"], queryFn: () => api.mine(g.id) }).data;
  const cats = (useCategories().data ?? []).filter((c) => c.kind === "expense" && !c.archived);
  const [name, setName] = useState(g.name);
  const [budget, setBudget] = useState(g.budget ? formatInput(g.budget, digits(g.currency), i18n.language) : "");
  const [closed, setClosed] = useState(!!g.closedAt);
  const [monthly, setMonthly] = useState(g.monthly);
  const [category, setCategory] = useState<string>();
  const [rate, setRate] = useState<string>();
  const foreign = g.currency !== me.homeCurrency;
  const budgetAmount = budget.trim() ? parseAmount(budget, digits(g.currency)) : 0;

  const save = useMutation({
    mutationFn: async () => {
      await api.updateGroup(g.id, { name, budget: budgetAmount ?? 0, closed, monthly });
      if (category !== undefined || rate !== undefined)
        await api.setMine(g.id, { categoryId: category === SHARED ? "" : (category ?? mine?.categoryId ?? ""), rate: rate ?? mine?.rate ?? "" });
    },
    onSuccess: () => {
      refreshGroup(qc);
      close();
    },
  });
  const gone = useMutation({
    mutationFn: (leave: boolean) => (leave ? api.leaveGroup(g.id) : api.deleteGroup(g.id)),
    onSuccess: () => {
      refreshGroup(qc);
      void navigate("/groups");
    },
  });

  return (
    <form
      className="flex flex-col"
      onSubmit={(e) => {
        e.preventDefault();
        if (name.trim() && budgetAmount !== null) save.mutate();
      }}
    >
      <div className="space-y-4 px-4 pb-4">
        <FloatingInput label={t("groups.name")} required maxLength={60} autoComplete="off" value={name} onChange={(e) => setName(e.target.value)} />
        <FloatingInput
          label={t("groups.budget")}
          inputMode="decimal"
          autoComplete="off"
          value={budget}
          onChange={(e) => setBudget(e.target.value)}
          aria-invalid={budgetAmount === null}
          description={budgetAmount === null ? t("errors.invalid_amount") : undefined}
        />
        <CheckboxField label={t("groups.monthly")} description={t("groups.monthlyHint")} checked={monthly} onCheckedChange={setMonthly} />
        <CheckboxField label={t("groups.closeIt")} checked={closed} onCheckedChange={setClosed} />
        <Members group={g} />
        <Rules group={g} />
        <ShareLinks group={g} />
        <fieldset className="space-y-3">
          <legend className="mb-2 text-sm text-muted-foreground">{t("groups.yours")}</legend>
          {mine && (
            <FloatingSelect
              label={t("groups.myCategory")}
              value={category ?? (mine.categoryId || SHARED)}
              onValueChange={setCategory}
              options={[{ value: SHARED, label: t("groups.sharedCategory") }, ...cats.map((c) => ({ value: c.id, label: c.name }))]}
            />
          )}
          {mine && foreign && (
            <FloatingInput
              label={t("groups.myRate", { from: g.currency, to: me.homeCurrency })}
              inputMode="decimal"
              autoComplete="off"
              value={rate ?? mine.rate}
              onChange={(e) => setRate(e.target.value)}
              description={t("groups.myRateHint")}
            />
          )}
        </fieldset>
      </div>
      <ResponsiveSheetFooter>
        <ConfirmDialog
          trigger={
            <Button type="button" variant="outline" disabled={gone.isPending}>
              {t("groups.leave")}
            </Button>
          }
          title={t("groups.leaveTitle", { name: g.name })}
          description={t("groups.leaveHint")}
          confirmLabel={t("groups.leave")}
          cancelLabel={t("groups.cancel")}
          destructive
          onConfirm={() => gone.mutate(true)}
        />
        <ConfirmDialog
          trigger={
            <Button type="button" variant="destructive" disabled={gone.isPending}>
              {t("groups.delete")}
            </Button>
          }
          title={t("groups.deleteTitle", { name: g.name })}
          description={t("groups.deleteHint")}
          confirmLabel={t("groups.delete")}
          cancelLabel={t("groups.cancel")}
          destructive
          onConfirm={() => gone.mutate(false)}
        />
        <Button type="submit" loading={save.isPending}>
          {t("entry.save")}
        </Button>
      </ResponsiveSheetFooter>
    </form>
  );
}

/** The members and their parts, changed at once: a part on leaving its field, a member added or removed on a tap. */
function Members({ group: g }: { group: Group }) {
  const { t } = useTranslation();
  const me = useMe();
  const qc = useQueryClient();
  const people = (usePeople().data ?? []).filter((p) => !g.members.some((m) => m.userId === p.id));
  const [guest, setGuest] = useState("");
  const done = () => refreshGroup(qc);
  const add = useMutation({ mutationFn: (m: MemberInput) => api.addMember(g.id, m), onSuccess: done });
  const update = useMutation({ mutationFn: ({ id, m }: { id: string; m: MemberInput }) => api.updateMember(g.id, id, m), onSuccess: done });
  const remove = useMutation({ mutationFn: (id: string) => api.removeMember(g.id, id), onSuccess: done });
  const label = (m: Member) => (m.userId === me.id ? t("groups.you") : m.name);

  return (
    <fieldset className="space-y-2">
      <legend className="mb-2 text-sm text-muted-foreground">{t("groups.members")}</legend>
      <ul className="divide-y rounded-lg border">
        {g.members.map((m) => (
          <li key={m.id} className="flex items-center gap-2 px-3 py-2">
            <span className="min-w-0 flex-1 truncate text-sm">
              {label(m)}
              {!m.userId && <span className="ml-2 text-xs text-muted-foreground">{t("groups.guest")}</span>}
            </span>
            <input
              key={m.weight}
              type="number"
              min={1}
              max={100}
              inputMode="numeric"
              aria-label={t("groups.partOf", { name: label(m) })}
              defaultValue={m.weight}
              onBlur={(e) => {
                const w = Math.min(100, Math.max(1, Number(e.target.value) || 1));
                if (w !== m.weight) update.mutate({ id: m.id, m: { weight: w } });
              }}
              className="h-8 w-14 rounded-md border bg-background px-2 text-right tabular-nums"
            />
            {m.userId !== me.id ? (
              <Button type="button" variant="ghost" size="icon-sm" aria-label={t("groups.removeMember", { name: m.name })} onClick={() => remove.mutate(m.id)}>
                <X />
              </Button>
            ) : (
              <span className="size-8" />
            )}
          </li>
        ))}
      </ul>
      {people.length > 0 && (
        <FloatingSelect
          label={t("groups.addPerson")}
          value=""
          onValueChange={(userId) => add.mutate({ userId })}
          options={people.map((p) => ({ value: p.id, label: p.name }))}
        />
      )}
      <div className="flex items-start gap-2">
        <FloatingInput label={t("groups.guestName")} maxLength={60} autoComplete="off" value={guest} onChange={(e) => setGuest(e.target.value)} className="flex-1" />
        <Button
          type="button"
          variant="outline"
          className="h-14"
          disabled={!guest.trim() || add.isPending}
          onClick={() => add.mutate({ name: guest.trim() }, { onSuccess: () => setGuest("") })}
        >
          {t("groups.addGuest")}
        </Button>
      </div>
    </fieldset>
  );
}
