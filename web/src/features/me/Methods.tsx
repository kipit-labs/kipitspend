import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Archive, ArchiveRestore, Pencil, Plus } from "lucide-react";
import { createElement, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";
import { Section } from "@kipit-labs/kipitidy/section";

import { methodsQuery, useMethods } from "@/features/entries/queries";
import { api, type PaymentMethod } from "@/lib/api";
import { cls } from "@/lib/cls";
import { methodIcon, methodIcons } from "@/lib/icons";

type Change = { id: string; name?: string; icon?: string; archived?: boolean };

/** The person's payment methods: added with their icon, changed in place, archived (folded at the end) and restored. Failures are
 * toasted by the app's mutation cache. */
export function Methods() {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const all = useMethods().data ?? [];
  const [name, setName] = useState("");
  const [icon, setIcon] = useState("credit-card");
  const [editing, setEditing] = useState<string>();
  const refresh = () => qc.invalidateQueries({ queryKey: methodsQuery.queryKey });
  const create = useMutation({
    mutationFn: api.createMethod,
    onSuccess: () => {
      setName("");
      setIcon("credit-card");
      void refresh();
    },
  });
  const update = useMutation({
    mutationFn: ({ id, ...m }: Change) => api.updateMethod(id, m),
    onSuccess: () => {
      setEditing(undefined);
      void refresh();
    },
  });
  const active = all.filter((m) => !m.archived);
  const archived = all.filter((m) => m.archived);

  return (
    <Section title={<h2>{t("methods.title")}</h2>} description={t("methods.hint")}>
      {active.length > 0 && (
        <ul aria-label={t("methods.title")} className="divide-y rounded-lg border">
          {active.map((m) =>
            editing === m.id ? (
              <li key={m.id} className="px-3 py-2.5">
                <Edit method={m} pending={update.isPending} onSave={(e) => update.mutate({ id: m.id, ...e })} onCancel={() => setEditing(undefined)} />
              </li>
            ) : (
              <li key={m.id} className="flex items-center gap-2 px-3 py-2.5">
                {createElement(methodIcon(m.icon), { className: "size-4 shrink-0 text-muted-foreground", "aria-hidden": true })}
                <span className="min-w-0 flex-1 truncate text-sm">{m.name}</span>
                <Button variant="ghost" size="icon-sm" aria-label={t("methods.edit", { name: m.name })} onClick={() => setEditing(m.id)}>
                  <Pencil />
                </Button>
                <Button
                  variant="ghost"
                  size="icon-sm"
                  aria-label={t("methods.archive", { name: m.name })}
                  disabled={update.isPending}
                  onClick={() => update.mutate({ id: m.id, archived: true })}
                >
                  <Archive />
                </Button>
              </li>
            ),
          )}
        </ul>
      )}
      <form
        className="space-y-2"
        onSubmit={(e) => {
          e.preventDefault();
          create.mutate({ name, icon });
        }}
      >
        <div className="flex items-start gap-2">
          <FloatingInput
            label={t("methods.name")}
            required
            maxLength={40}
            autoComplete="off"
            value={name}
            onChange={(e) => setName(e.target.value)}
            className="flex-1"
          />
          <Button type="submit" variant="outline" className="h-14" loading={create.isPending}>
            <Plus />
            {t("methods.add")}
          </Button>
        </div>
        <IconPick value={icon} onChange={setIcon} />
      </form>
      {archived.length > 0 && (
        <details className="rounded-lg border">
          <summary className="cursor-pointer px-3 py-2.5 text-sm text-muted-foreground">{t("methods.archived", { count: archived.length })}</summary>
          <ul className="divide-y border-t">
            {archived.map((m) => (
              <li key={m.id} className="flex items-center gap-2 px-3 py-2.5 text-muted-foreground">
                {createElement(methodIcon(m.icon), { className: "size-4 shrink-0 text-muted-foreground", "aria-hidden": true })}
                <span className="min-w-0 flex-1 truncate text-sm">{m.name}</span>
                <Button
                  variant="ghost"
                  size="icon-sm"
                  aria-label={t("methods.restore", { name: m.name })}
                  disabled={update.isPending}
                  onClick={() => update.mutate({ id: m.id, archived: false })}
                >
                  <ArchiveRestore />
                </Button>
              </li>
            ))}
          </ul>
        </details>
      )}
    </Section>
  );
}

/** The icon a method shows. */
function IconPick({ value, onChange }: { value: string; onChange: (icon: string) => void }) {
  const { t } = useTranslation();
  return (
    <div role="radiogroup" aria-label={t("categories.icon")} className="flex flex-wrap gap-1">
      {Object.entries(methodIcons).map(([name, Icon]) => (
        <button
          key={name}
          type="button"
          role="radio"
          aria-checked={value === name}
          aria-label={t(`icons.${name}`)}
          onClick={() => onChange(name)}
          className={cls("grid size-10 place-items-center rounded-md transition-colors hover:bg-muted", value === name && "bg-primary/15 ring-2 ring-primary")}
        >
          <Icon className="size-5" />
        </button>
      ))}
    </div>
  );
}

function Edit({ method, pending, onSave, onCancel }: { method: PaymentMethod; pending: boolean; onSave: (m: Pick<PaymentMethod, "name" | "icon">) => void; onCancel: () => void }) {
  const { t } = useTranslation();
  const [name, setName] = useState(method.name);
  const [icon, setIcon] = useState(method.icon);
  return (
    <form
      className="space-y-2"
      onSubmit={(e) => {
        e.preventDefault();
        onSave({ name, icon });
      }}
    >
      <div className="flex items-start gap-2">
        <FloatingInput
          label={t("methods.newName", { name: method.name })}
          required
          maxLength={40}
          autoComplete="off"
          autoFocus
          value={name}
          onChange={(e) => setName(e.target.value)}
          onKeyDown={(e) => e.key === "Escape" && onCancel()}
          className="flex-1"
        />
        <Button type="submit" className="h-14" loading={pending}>
          {t("methods.save")}
        </Button>
        <Button type="button" variant="ghost" className="h-14" onClick={onCancel}>
          {t("methods.cancel")}
        </Button>
      </div>
      <IconPick value={icon} onChange={setIcon} />
    </form>
  );
}
