import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link2, Trash2 } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { CopyField } from "@kipit-labs/kipitidy/copy-button";
import { FloatingSelect } from "@kipit-labs/kipitidy/floating-select";

import { api, type Group } from "@/lib/api";

const DURATIONS = [1, 7, 30, 90, 365];

/** A group's share links: made for a while, copied once (only their hash is kept), revoked at once. Failures are
 * toasted by the mutation cache. */
export function ShareLinks({ group: g }: { group: Group }) {
  const { t, i18n } = useTranslation();
  const qc = useQueryClient();
  const key = ["groups", g.id, "links"];
  const links = useQuery({ queryKey: key, queryFn: () => api.links(g.id) }).data ?? [];
  const [days, setDays] = useState("7");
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
    <fieldset className="min-w-0 space-y-2">
      <legend className="mb-1 text-sm text-muted-foreground">{t("shareLinks.title")}</legend>
      <p className="text-xs text-muted-foreground">{t("shareLinks.hint")}</p>
      {links.length > 0 && (
        <ul aria-label={t("shareLinks.title")} className="divide-y rounded-lg border">
          {links.map((l) => (
            <li key={l.id} className="flex items-center gap-2 px-3 py-2">
              <span className="min-w-0 flex-1 text-sm break-words">
                {t("shareLinks.until", { date: date(l.expiresAt) })}
                {by(l.createdBy) && <span className="block text-xs text-muted-foreground">{t("shareLinks.by", { name: by(l.createdBy) })}</span>}
              </span>
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                aria-label={t("shareLinks.revoke", { date: date(l.expiresAt) })}
                disabled={revoke.isPending}
                onClick={() => revoke.mutate(l.id)}
              >
                <Trash2 />
              </Button>
            </li>
          ))}
        </ul>
      )}
      {made && (
        <div className="space-y-1">
          <CopyField label={t("shareLinks.link")} value={made} />
          <p className="text-xs text-muted-foreground">{t("shareLinks.once")}</p>
        </div>
      )}
      <div className="flex items-start gap-2">
        <FloatingSelect
          label={t("shareLinks.lasts")}
          value={days}
          onValueChange={setDays}
          options={DURATIONS.map((d) => ({ value: String(d), label: t("shareLinks.days", { count: d }) }))}
          className="flex-1"
        />
        <Button type="button" variant="outline" className="h-14" loading={create.isPending} onClick={() => create.mutate()}>
          <Link2 />
          {t("shareLinks.make")}
        </Button>
      </div>
    </fieldset>
  );
}
