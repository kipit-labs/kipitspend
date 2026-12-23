import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Pencil, Plus, Trash2, X } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { CheckboxField } from "@kipit-labs/kipitidy/checkbox-field";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";

import { api, type Group, type Rule, type RuleInput } from "@/lib/api";
import { digits, formatInput, formatMoney, formatPlain, type Bracket } from "@/lib/money";

import { refreshGroup, useGroupRules } from "./queries";
import { percent, readBrackets, type BracketRow } from "./rules";

/** A group's rules, changed at once: added, edited in place, deleted. Failures are toasted by the mutation cache. */
export function Rules({ group: g }: { group: Group }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const rules = useGroupRules(g.id).data ?? [];
  const [editing, setEditing] = useState<string>(); // a rule's id, or "new"
  const done = () => {
    setEditing(undefined);
    refreshGroup(qc);
  };
  const save = useMutation({
    mutationFn: (r: RuleInput) => (editing === "new" ? api.addRule(g.id, r) : api.putRule(g.id, editing!, r)),
    onSuccess: done,
  });
  const remove = useMutation({ mutationFn: (id: string) => api.deleteRule(g.id, id), onSuccess: done });
  const form = (r?: Rule) => (
    <RuleForm group={g} rule={r} pending={save.isPending} onSave={(x) => save.mutate(x)} onCancel={() => setEditing(undefined)} />
  );

  return (
    <fieldset className="min-w-0 space-y-2">
      <legend className="mb-1 text-sm text-muted-foreground">{t("rules.title")}</legend>
      <p className="text-xs text-muted-foreground">{t("rules.hint")}</p>
      {rules.length > 0 && (
        <ul aria-label={t("rules.title")} className="divide-y rounded-lg border">
          {rules.map((r) =>
            editing === r.id ? (
              <li key={r.id} className="p-3">
                {form(r)}
              </li>
            ) : (
              <li key={r.id} className="flex items-center gap-2 px-3 py-2">
                <span className="min-w-0 flex-1 text-sm break-words">
                  <span className="font-medium">{r.name}</span>
                  {r.default && <span className="ml-2 text-xs text-muted-foreground">{t("rules.isDefault")}</span>}
                  <span className="block text-xs text-muted-foreground">
                    <RuleText brackets={r.brackets} currency={g.currency} />
                  </span>
                </span>
                <Button type="button" variant="ghost" size="icon-sm" aria-label={t("rules.edit", { name: r.name })} onClick={() => setEditing(r.id)}>
                  <Pencil />
                </Button>
                <Button
                  type="button"
                  variant="ghost"
                  size="icon-sm"
                  aria-label={t("rules.delete", { name: r.name })}
                  disabled={remove.isPending}
                  onClick={() => remove.mutate(r.id)}
                >
                  <Trash2 />
                </Button>
              </li>
            ),
          )}
        </ul>
      )}
      {editing === "new" ? (
        <div className="rounded-lg border p-3">{form()}</div>
      ) : (
        <Button type="button" variant="outline" onClick={() => setEditing("new")}>
          <Plus />
          {t("rules.add")}
        </Button>
      )}
    </fieldset>
  );
}

/** A rule's brackets as a sentence: "50 % up to €25.00 · 100 % above". */
export function RuleText({ brackets, currency }: { brackets: Bracket[]; currency: string }) {
  const { t, i18n } = useTranslation();
  return brackets
    .map((b, i) => {
      const p = t("rules.percent", { value: percent(b.bp, i18n.language) });
      if (b.upTo) return t("rules.upTo", { percent: p, amount: formatMoney(b.upTo, currency, i18n.language) });
      return i ? t("rules.above", { percent: p }) : p;
    })
    .join(" · ");
}

/** Edits a rule: its name, its brackets (each up to an amount, the last one with no limit) and whether it's
 * preselected. Not a form: it sits in the group settings' one. */
function RuleForm({ group: g, rule, pending, onSave, onCancel }: { group: Group; rule?: Rule; pending: boolean; onSave: (r: RuleInput) => void; onCancel: () => void }) {
  const { t, i18n } = useTranslation();
  const places = digits(g.currency);
  const [name, setName] = useState(rule?.name ?? "");
  const [rows, setRows] = useState<BracketRow[]>(
    rule?.brackets.map((b) => ({ upTo: b.upTo ? formatInput(b.upTo, places, i18n.language) : "", percent: formatPlain(b.bp, 2).replace(/\.?0+$/, "") })) ?? [
      { upTo: "", percent: "100" },
    ],
  );
  const [isDefault, setDefault] = useState(rule?.default ?? false);
  const [tried, setTried] = useState(false);
  const brackets = readBrackets(rows, places);
  const set = (i: number, r: Partial<BracketRow>) => setRows(rows.map((x, j) => (j === i ? { ...x, ...r } : x)));

  return (
    <div className="space-y-3">
      <FloatingInput label={t("rules.name")} required maxLength={60} autoComplete="off" value={name} onChange={(e) => setName(e.target.value)} />
      <ol aria-label={t("rules.brackets")} className="space-y-2">
        {rows.map((r, i) => {
          const last = i === rows.length - 1;
          return (
            <li key={i} className="flex items-start gap-2">
              {last ? (
                <span className="flex h-14 flex-1 items-center text-sm text-muted-foreground">{t(i ? "rules.rest" : "rules.all")}</span>
              ) : (
                <FloatingInput
                  label={t("rules.limit", { n: i + 1, currency: g.currency })}
                  inputMode="decimal"
                  autoComplete="off"
                  value={r.upTo}
                  onChange={(e) => set(i, { upTo: e.target.value })}
                  className="flex-1"
                />
              )}
              <FloatingInput
                label={t("rules.share", { n: i + 1 })}
                inputMode="decimal"
                autoComplete="off"
                value={r.percent}
                onChange={(e) => set(i, { percent: e.target.value })}
                className="w-28"
              />
              {rows.length > 1 && (
                <Button
                  type="button"
                  variant="ghost"
                  size="icon-sm"
                  className="mt-3"
                  aria-label={t("rules.removeBracket", { n: i + 1 })}
                  onClick={() => setRows(rows.filter((_, j) => j !== i).map((x, j, a) => (j === a.length - 1 ? { ...x, upTo: "" } : x)))}
                >
                  <X />
                </Button>
              )}
            </li>
          );
        })}
      </ol>
      {tried && !brackets && <p className="text-sm text-destructive">{t("errors.invalid_rule")}</p>}
      {rows.length < 10 && (
        <Button type="button" variant="ghost" size="sm" onClick={() => setRows([...rows.slice(0, -1), { upTo: "", percent: "" }, rows[rows.length - 1]])}>
          <Plus />
          {t("rules.addBracket")}
        </Button>
      )}
      <CheckboxField label={t("rules.default")} checked={isDefault} onCheckedChange={setDefault} />
      <div className="flex justify-end gap-2">
        <Button type="button" variant="ghost" onClick={onCancel}>
          {t("groups.cancel")}
        </Button>
        <Button
          type="button"
          loading={pending}
          onClick={() => {
            setTried(true);
            if (name.trim() && brackets) onSave({ name: name.trim(), brackets, default: isDefault });
          }}
        >
          {t("rules.save")}
        </Button>
      </div>
    </div>
  );
}
