import { useIsFetching, useQueryClient } from "@tanstack/react-query";
import { Trash2 } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { Button } from "@kipit-labs/kipitidy/button";
import { focusHeading } from "@kipit-labs/kipitidy/page-focus";
import { Meta, MetaItem } from "@kipit-labs/kipitidy/meta";

import { ApiError } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { cls } from "@/lib/cls";
import { formatDate } from "@/lib/dates";
import { errorMessage } from "@/lib/errors";
import { formatMoney } from "@/lib/money";

import { EntrySheet } from "./EntrySheet";
import { keepPhoto, keptPhoto, type Page } from "./photos";
import { drop, put, retry, sendingKey, useWaiting, type Waiting as Entry } from "./outbox";

const signs = { income: "+", put_in: "+", expense: "−", spent: "−", transfer: "" };

/** The entries not sent yet, those the server refused first, with the reason; nothing when there are none. space is the one
 * shown: a refused entry of the personal space is put right in it alone, where its categories are. */
export function Waiting({ space }: { space?: string }) {
  const { t, i18n } = useTranslation();
  const qc = useQueryClient();
  const list = useWaiting(useMe().id);
  const sending = useIsFetching({ queryKey: sendingKey }) > 0;
  const [fixing, setFixing] = useState<Entry & { to: "entries"; pages?: Page[] }>();
  const status = (w: Entry) => {
    if (w.error) {
      const { status, message, code, params } = w.error;
      return t("waiting.refused", { reason: errorMessage(new ApiError(status, message, code, params)) });
    }
    if (w.added) return t("waiting.photos", { count: w.photos?.length ?? 1 });
    const noRate = w.to === "entries" && w.body.currency !== w.space.currency && !w.body.rate;
    return t(noRate ? "waiting.rateLater" : "waiting.waiting");
  };
  const pagesOf = async (w: Entry): Promise<Page[]> =>
    (await Promise.all((w.photos ?? []).map(async (p) => ({ ...p, file: await keptPhoto(p.key).catch(() => undefined) })))).flatMap(({ file, ...p }) => (file ? [{ ...p, file }] : []));
  const remove = async (w: Entry) => {
    const pages = await pagesOf(w);
    drop(w.id);
    focusHeading();
    const undo = async () => {
      for (const p of pages) await keepPhoto(p.key, p.file!);
      put(w);
    };
    toast(w.added ? t("waiting.photosRemoved", { count: w.photos?.length ?? 1 }) : t("waiting.removed"), { duration: 5000, action: { label: t("entry.undo"), onClick: () => void undo() } });
  };
  return (
    <>
      {list.length > 0 && (
        <section aria-labelledby="waiting" className="rounded-xl border bg-card">
          <div className="border-b p-3">
            <h2 id="waiting" className="font-medium">
              {t("waiting.title", { count: list.length })}
            </h2>
            <p className="text-sm text-muted-foreground">{t("waiting.hint")}</p>
          </div>
          <ul aria-labelledby="waiting" className="max-h-72 divide-y overflow-y-auto">
            {[...list].sort((a, b) => Number(!a.error) - Number(!b.error)).map((w) => (
              <li key={w.id} className="flex items-center gap-3 p-3">
                <div className="min-w-0 flex-1">
                  <p className="truncate">{w.title}</p>
                  <Meta>
                    <MetaItem>{formatDate(w.body.date, i18n.language)}</MetaItem>
                    {w.space.name && <MetaItem>{w.space.name}</MetaItem>}
                  </Meta>
                  <p className={cls("text-sm", w.error ? "text-destructive" : "text-muted-foreground")}>{status(w)}</p>
                  {w.error && (
                    <div className="mt-2 flex gap-2">
                      {w.to === "entries" && w.space.id === space && (
                        <Button variant="outline" size="sm" aria-label={t("waiting.fix", { title: w.title })} onClick={async () => setFixing({ ...w, pages: await pagesOf(w) })}>
                          {t("waiting.fixShort")}
                        </Button>
                      )}
                      <Button
                        variant="outline"
                        size="sm"
                        aria-label={t("waiting.retry", { title: w.title })}
                        onClick={() => {
                          retry(w.id);
                          void qc.invalidateQueries({ queryKey: sendingKey });
                        }}
                      >
                        {t("waiting.retryShort")}
                      </Button>
                    </div>
                  )}
                </div>
                <span className="font-medium whitespace-nowrap tabular-nums">
                  {signs[w.body.kind]}
                  {formatMoney(w.body.amount, w.to === "entries" ? w.body.currency : w.space.currency, i18n.language)}
                </span>
                {/* While it is being sent, it may be the server's already. */}
                <Button
                  variant="ghost"
                  size="icon"
                  aria-label={t("waiting.remove", { title: w.title })}
                  disabled={sending && !w.error}
                  onClick={() => void remove(w)}
                >
                  <Trash2 />
                </Button>
              </li>
            ))}
          </ul>
        </section>
      )}
      <EntrySheet draft={fixing} open={!!fixing} onOpenChange={(o) => !o && setFixing(undefined)} />
    </>
  );
}
