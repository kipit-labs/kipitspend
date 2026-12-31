import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link2, Plus } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { CopyField } from "@kipit-labs/kipitidy/copy-button";
import { FloatingSelect } from "@kipit-labs/kipitidy/floating-select";
import { SettingsGroup } from "@kipit-labs/kipitidy/settings-group";

import { api, type Group } from "@/lib/api";

import { FormSheet } from "./FormSheet";

const DURATIONS = [1, 7, 30, 90, 365];

/** A group's share links: made for a while, copied once (only their hash is kept), revoked at once. Failures are
 * toasted by the mutation cache. */
export function ShareLinks({ group: g }: { group: Group }) {
  const { t, i18n } = useTranslation();
  const qc = useQueryClient();
  const key = ["groups", g.id, "links"];
  const links = useQuery({ queryKey: key, queryFn: () => api.links(g.id) }).data ?? [];
  const [days, setDays] = useState("7");
  const [making, setMaking] = useState(false);
  const [made, setMade] = useState<string>();
  const refresh = () => void qc.invalidateQueries({ queryKey: key });
  const create = useMutation({
    mutationFn: () => api.createLink(g.id, Number(days)),
    onSuccess: (l) => {
      setMade(`${location.origin}${import.meta.env.BASE_URL}s/${l.token}`);
      refresh();
    },
  });
  const revoke = useMutation({ mutationFn: (id: string) => api.deleteLink(g.id, id), onSuccess: refresh });
  const date = (iso: string) => new Intl.DateTimeFormat(i18n.language, { dateStyle: "medium" }).format(new Date(iso));
  const by = (user?: string) => g.members.find((m) => m.userId === user)?.name;

  return (
    <SettingsGroup
      title={t("shareLinks.title")}
      description={t("shareLinks.hint")}
      actions={
        <Button
          size="sm"
          variant="outline"
          onClick={() => {
            setMade(undefined);
            setMaking(true);
          }}
        >
          <Plus />
          {t("shareLinks.make")}
        </Button>
      }
    >
      {links.length === 0 ? (
        <p className="text-muted-foreground">{t("shareLinks.none")}</p>
      ) : (
        <ul aria-label={t("shareLinks.title")} className="divide-y">
          {links.map((l) => (
            <li key={l.id} className="flex items-center gap-3 py-2.5 first:pt-0 last:pb-0">
              <Link2 aria-hidden className="size-4 shrink-0 text-muted-foreground" />
              <div className="min-w-0 flex-1 wrap-anywhere">
                <p className="font-medium">{t("shareLinks.until", { date: date(l.expiresAt) })}</p>
                {by(l.createdBy) && <p className="text-xs text-muted-foreground">{t("shareLinks.by", { name: by(l.createdBy) })}</p>}
              </div>
              <Button size="sm" variant="outline" aria-label={t("shareLinks.revokeOf", { date: date(l.expiresAt) })} disabled={revoke.isPending} onClick={() => revoke.mutate(l.id)}>
                {t("shareLinks.revoke")}
              </Button>
            </li>
          ))}
        </ul>
      )}
      <FormSheet title={t("shareLinks.make")} description={t("shareLinks.hint")} open={making} onOpenChange={setMaking}>
        {made ? (
          <div className="space-y-1 px-4 pb-4">
            <CopyField label={t("shareLinks.link")} value={made} />
            <p className="text-xs text-muted-foreground">{t("shareLinks.once")}</p>
          </div>
        ) : (
          <FormSheet.Form pending={create.isPending} submit={t("shareLinks.make")} onSubmit={create.mutate}>
            <FloatingSelect
              label={t("shareLinks.lasts")}
              value={days}
              onValueChange={setDays}
              options={DURATIONS.map((d) => ({ value: String(d), label: t("shareLinks.days", { count: d }) }))}
            />
          </FormSheet.Form>
        )}
      </FormSheet>
    </SettingsGroup>
  );
}
