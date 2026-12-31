import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useNavigate, useParams } from "react-router";
import { Button } from "@kipit-labs/kipitidy/button";
import { ConfirmDialog } from "@kipit-labs/kipitidy/confirm-dialog";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";
import { FloatingSelect } from "@kipit-labs/kipitidy/floating-select";
import { SettingRow, SettingsGroup } from "@kipit-labs/kipitidy/settings-group";
import { Switch } from "@kipit-labs/kipitidy/switch";
import { PageBody } from "@kipit-labs/kipitidy/top-bar";

import { api, type Group, type GroupEdit } from "@/lib/api";
import { useFriendsOn } from "@/lib/auth";
import { currencyOptions } from "@/lib/currencies";
import { digits, formatInput, formatMoney, parseAmount } from "@/lib/money";

import { FormSheet } from "./FormSheet";
import { refreshGroup, useGroup, useRole } from "./queries";
import { Rules } from "./Rules";
import { SpaceBar } from "./SpaceBar";

/** A shared space's settings, each saved at once: its name, budget, whether it is month by month or closed, its rules;
 * leaving or deleting it. Those who don't own it read them and may leave. */
export function SpaceSettings() {
  const { t, i18n } = useTranslation();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const g = useGroup(useParams().space!).data;
  const { isOwner } = useRole(g?.members);
  const connectable = useFriendsOn();
  const [editing, setEditing] = useState<"name" | "currency" | "budget">();
  const save = useMutation({
    mutationFn: (e: GroupEdit) => api.updateGroup(g!.id, e),
    onSuccess: (saved) => {
      qc.setQueryData(["groups", saved.id], saved);
      refreshGroup(qc);
      setEditing(undefined);
    },
  });
  const connect = useMutation({
    mutationFn: () => api.connectGroup(g!.id),
    onSuccess: (saved) => {
      qc.setQueryData(["groups", saved.id], saved);
      refreshGroup(qc);
    },
  });
  const gone = useMutation({
    mutationFn: (leave: boolean) => (leave ? api.leaveGroup(g!.id) : api.deleteGroup(g!.id)),
    onSuccess: () => {
      refreshGroup(qc);
      void navigate("/");
    },
  });
  if (!g) return <SpaceBar page={t("space.settings")} />;
  const change = (field: "name" | "currency" | "budget", label: string) =>
    isOwner && (
      <Button size="sm" variant="outline" aria-label={t("space.changeOf", { name: label })} onClick={() => setEditing(field)}>
        {t("space.change")}
      </Button>
    );
  return (
    <>
      <SpaceBar group={g} page={t("space.settings")} />
      <PageBody className="mx-auto w-full max-w-3xl space-y-8">
        {!isOwner && <p className="text-sm text-muted-foreground">{t("groups.ownersOnly")}</p>}
        <SettingsGroup title={t("space.space")}>
          <SettingRow label={t("groups.name")} value={g.name}>
            {change("name", t("groups.name"))}
          </SettingRow>
          <SettingRow label={t("groups.currency")} hint={isOwner && t("space.currencyHint")} value={g.currency}>
            {change("currency", t("groups.currency"))}
          </SettingRow>
          <SettingRow label={t("space.budget")} value={g.budget ? formatMoney(g.budget, g.currency, i18n.language) : t("space.noBudget")}>
            {change("budget", t("space.budget"))}
          </SettingRow>
          <SettingRow label={t("groups.monthly")} hint={t("groups.monthlyHint")}>
            <Switch aria-label={t("groups.monthly")} checked={g.monthly} disabled={!isOwner || save.isPending} onCheckedChange={(monthly) => save.mutate({ monthly })} />
          </SettingRow>
          <SettingRow label={t("groups.isClosed")} hint={t("space.closedHint")}>
            <Switch aria-label={t("groups.isClosed")} checked={!!g.closedAt} disabled={!isOwner || save.isPending} onCheckedChange={(closed) => save.mutate({ closed })} />
          </SettingRow>
          {g.linked && <SettingRow label={t("space.linked")} hint={t("space.linkedHint")} />}
          {!g.linked && connectable && isOwner && !g.closedAt && (
            <SettingRow label={t("space.linked")} hint={t("space.connectHint")}>
              <ConfirmDialog
                trigger={
                  <Button size="sm" variant="outline" disabled={connect.isPending}>
                    {t("space.connect")}
                  </Button>
                }
                title={t("space.connectTitle", { name: g.name })}
                description={t("space.connectHint")}
                confirmLabel={t("space.connect")}
                cancelLabel={t("groups.cancel")}
                onConfirm={() => connect.mutate()}
              />
            </SettingRow>
          )}
        </SettingsGroup>
        <Rules group={g} canEdit={isOwner} />
        <SettingsGroup>
          <SettingRow label={t("groups.leave")} hint={t("groups.leaveHint")}>
            <ConfirmDialog
              trigger={
                <Button size="sm" variant="outline" disabled={gone.isPending}>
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
          </SettingRow>
          {isOwner && (
            <SettingRow label={t("groups.delete")} hint={t(g.linked ? "space.deleteLinkedHint" : "groups.deleteHint")}>
              <ConfirmDialog
                trigger={
                  <Button size="sm" variant="destructive" disabled={gone.isPending}>
                    {t("space.delete")}
                  </Button>
                }
                title={t("groups.deleteTitle", { name: g.name })}
                description={t(g.linked ? "space.deleteLinkedHint" : "groups.deleteHint")}
                confirmLabel={t("groups.delete")}
                cancelLabel={t("groups.cancel")}
                destructive
                onConfirm={() => gone.mutate(false)}
              />
            </SettingRow>
          )}
        </SettingsGroup>
        <FormSheet title={t("groups.name")} open={editing === "name"} onOpenChange={() => setEditing(undefined)}>
          <NameForm group={g} pending={save.isPending} onSave={save.mutate} />
        </FormSheet>
        <FormSheet title={t("groups.currency")} open={editing === "currency"} onOpenChange={() => setEditing(undefined)}>
          <CurrencyForm group={g} pending={save.isPending} onSave={save.mutate} />
        </FormSheet>
        <FormSheet title={t("space.budget")} open={editing === "budget"} onOpenChange={() => setEditing(undefined)}>
          <BudgetForm group={g} pending={save.isPending} onSave={save.mutate} />
        </FormSheet>
      </PageBody>
    </>
  );
}

type FormProps = { group: Group; pending: boolean; onSave: (e: GroupEdit) => void };

function NameForm({ group: g, pending, onSave }: FormProps) {
  const { t } = useTranslation();
  const [name, setName] = useState(g.name);
  return (
    <FormSheet.Form pending={pending} onSubmit={() => name.trim() && onSave({ name: name.trim() })}>
      <FloatingInput label={t("groups.name")} required maxLength={60} autoComplete="off" value={name} onChange={(e) => setName(e.target.value)} />
    </FormSheet.Form>
  );
}

function CurrencyForm({ group: g, pending, onSave }: FormProps) {
  const { t, i18n } = useTranslation();
  const [currency, setCurrency] = useState(g.currency);
  return (
    <FormSheet.Form pending={pending} onSubmit={() => onSave({ currency })}>
      <FloatingSelect label={t("groups.currency")} value={currency} onValueChange={setCurrency} options={currencyOptions(i18n.language)} />
    </FormSheet.Form>
  );
}

function BudgetForm({ group: g, pending, onSave }: FormProps) {
  const { t, i18n } = useTranslation();
  const places = digits(g.currency);
  const [text, setText] = useState(g.budget ? formatInput(g.budget, places, i18n.language) : "");
  const budget = text.trim() ? parseAmount(text, places) : 0;
  return (
    <FormSheet.Form pending={pending} onSubmit={() => budget !== null && onSave({ budget })}>
      <FloatingInput
        label={t("groups.budget")}
        inputMode="decimal"
        autoComplete="off"
        value={text}
        onChange={(e) => setText(e.target.value)}
        aria-invalid={budget === null}
        description={budget === null ? t("errors.invalid_amount") : undefined}
      />
    </FormSheet.Form>
  );
}
