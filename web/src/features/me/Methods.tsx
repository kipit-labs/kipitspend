import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Archive, ArchiveRestore, Pencil, Plus } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";
import { Section } from "@kipit-labs/kipitidy/section";

import { methodsQuery, useMethods } from "@/features/entries/queries";
import { api, type PaymentMethod } from "@/lib/api";

type Change = { id: string; name?: string; archived?: boolean };

/** The person's payment methods: added, renamed in place, archived (folded at the end) and restored. Failures are
 * toasted by the app's mutation cache. */
export function Methods() {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const all = useMethods().data ?? [];
  const [name, setName] = useState("");
  const [renaming, setRenaming] = useState<string>();
  const refresh = () => qc.invalidateQueries({ queryKey: methodsQuery.queryKey });
  const create = useMutation({
    mutationFn: api.createMethod,
    onSuccess: () => {
      setName("");
      void refresh();
    },
  });
  const update = useMutation({
    mutationFn: ({ id, ...m }: Change) => api.updateMethod(id, m),
    onSuccess: () => {
      setRenaming(undefined);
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
            renaming === m.id ? (
              <li key={m.id} className="px-3 py-2.5">
                <Rename method={m} pending={update.isPending} onSave={(n) => update.mutate({ id: m.id, name: n })} onCancel={() => setRenaming(undefined)} />
              </li>
            ) : (
              <li key={m.id} className="flex items-center gap-2 px-3 py-2.5">
                <span className="min-w-0 flex-1 truncate text-sm">{m.name}</span>
                <Button variant="ghost" size="icon-sm" aria-label={t("methods.rename", { name: m.name })} onClick={() => setRenaming(m.id)}>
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
        className="flex items-start gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          create.mutate(name);
        }}
      >
        <FloatingInput
          label={t("methods.name")}
          required
          maxLength={40}
          autoComplete="off"
          value={name}
          onChange={(e) => setName(e.target.value)}
          className="flex-1"
        />
        <Button type="submit" variant="outline" className="h-12" loading={create.isPending}>
          <Plus />
          {t("methods.add")}
        </Button>
      </form>
      {archived.length > 0 && (
        <details className="rounded-lg border">
          <summary className="cursor-pointer px-3 py-2.5 text-sm text-muted-foreground">{t("methods.archived", { count: archived.length })}</summary>
          <ul className="divide-y border-t">
            {archived.map((m) => (
              <li key={m.id} className="flex items-center gap-2 px-3 py-2.5 text-muted-foreground">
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

function Rename({ method, pending, onSave, onCancel }: { method: PaymentMethod; pending: boolean; onSave: (name: string) => void; onCancel: () => void }) {
  const { t } = useTranslation();
  const [name, setName] = useState(method.name);
  return (
    <form
      className="flex items-start gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        onSave(name);
      }}
    >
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
      <Button type="submit" className="h-12" loading={pending}>
        {t("methods.save")}
      </Button>
      <Button type="button" variant="ghost" className="h-12" onClick={onCancel}>
        {t("methods.cancel")}
      </Button>
    </form>
  );
}
