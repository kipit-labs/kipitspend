import { useMutation, useQuery } from "@tanstack/react-query";
import { LoaderCircle, Paperclip, ScanText, Trash2 } from "lucide-react";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { CopyButton } from "@kipit-labs/kipitidy/copy-button";
import { Dialog, DialogContent, DialogTitle, DialogTrigger } from "@kipit-labs/kipitidy/dialog";
import { FilePicker } from "@kipit-labs/kipitidy/file-picker";

import { api, receiptURL, type Receipt } from "@/lib/api";
import { formatDate, today } from "@/lib/dates";
import { digits, formatInput, formatMoney, parseAmount } from "@/lib/money";
import { useOnline } from "@/lib/online";

import { MAX_BYTES, TYPES, type Photo } from "./photos";
import type { Found } from "./reader/extract";
import { readReceipt } from "./reader/read";

type FieldProps = { space?: string; entry?: { id: string; receipt?: Receipt }; value: Photo; onChange: (p: Photo) => void } & ReadProps;
type ReadProps = {
  /** What the form holds, to tell whether it is what the receipt says. */
  form: { amount: string; currency: string; date: string };
  /** Puts what the receipt says in the form: only where nothing was typed, unless all. */
  onRead: (read: { amount?: string; date?: string; text: string }, all: boolean) => void;
};

/** What was read on the entry's receipt, "" for nothing. */
const useText = (space?: string, entry?: { id: string; receipt?: Receipt }) =>
  useQuery({
    queryKey: ["receipt", entry?.receipt?.id],
    queryFn: () => api.receiptText(space!, entry!.id),
    enabled: !!space && !!entry?.receipt,
    staleTime: 0, // read since, perhaps on another device
  }).data;

/** The photo of an entry's receipt: picked or taken with the camera, seen, taken away. Nothing is sent until the form is. */
export function ReceiptField({ space, entry, value, onChange, form, onRead }: FieldProps) {
  const { t } = useTranslation();
  const [refused, setRefused] = useState<string>();
  const had = value.file === undefined && entry?.receipt ? entry : undefined;
  const src = value.file ?? (had && space ? receiptURL(space, had.id, had.receipt!) : undefined);
  const saved = useText(space, had);
  const text = value.text ?? saved;
  if (!src)
    return (
      <FilePicker
        variant="field"
        label={t("receipt.label")}
        placeholder={t("receipt.choose")}
        accept={TYPES.join(",")}
        aria-invalid={!!refused}
        description={refused && t(refused)}
        onFiles={([file]) => {
          // A larger JPEG is made smaller before it is sent.
          const why = !TYPES.includes(file.type) ? "errors.invalid_picture" : file.type !== "image/jpeg" && file.size > MAX_BYTES ? "errors.picture_too_big" : undefined;
          setRefused(why);
          if (!why) onChange({ file });
        }}
      />
    );
  return (
    <div role="group" aria-label={t("receipt.label")} className="rounded-lg border">
      <div className="flex items-center gap-3 p-2">
        <See src={src} text={text}>
          <button type="button" aria-label={t("receipt.see")} className="shrink-0 cursor-zoom-in rounded-md outline-none focus-visible:ring-2 focus-visible:ring-ring">
            <Picture src={src} className="size-14 rounded-md bg-muted object-cover text-xs" />
          </button>
        </See>
        <span className="min-w-0 flex-1 text-sm">{t("receipt.label")}</span>
        <Button type="button" variant="ghost" size="icon" aria-label={t("receipt.remove")} onClick={() => onChange(entry?.receipt ? { file: null } : {})}>
          <Trash2 />
        </Button>
      </div>
      {(!had || saved === "") && (
        <Reading
          src={src}
          form={form}
          kept={!!had}
          onRead={(read, all) => {
            onChange({ ...value, text: read.text });
            onRead(read, all);
          }}
        />
      )}
    </div>
  );
}

/** Reads the photo at src, on this device, when asked to: its total and date, and its text to keep. kept: the entry has
 * it already, so its text is what is missing. */
function Reading({ src, form, kept, onRead }: { src: string | Blob; kept: boolean } & ReadProps) {
  const { t, i18n } = useTranslation();
  const online = useOnline();
  const places = digits(form.currency);
  const inForm = ({ total, date, text }: Found) => ({ text, amount: total === null ? undefined : formatInput(total, places, i18n.language), date: date ?? undefined });
  const read = useMutation({ meta: { error: false }, networkMode: "always", mutationFn: () => readReceipt(src, places, today()) });
  const found = read.data;
  const what = found && [found.total !== null && formatMoney(found.total, form.currency, i18n.language), found.date && formatDate(found.date, i18n.language)].filter(Boolean).join("\u2003");
  const same = found && (found.total === null || parseAmount(form.amount, places) === found.total) && (found.date === null || form.date === found.date);
  return (
    <div className="flex min-h-12 items-center gap-2 border-t px-3 py-1.5 text-sm">
      <div role="status" className="min-w-0 flex-1">
        {read.isPending ? (
          <span className="flex items-center gap-2 text-muted-foreground">
            <LoaderCircle aria-hidden className="size-4 shrink-0 animate-spin motion-reduce:animate-none" />
            {t("receipt.reading")}
          </span>
        ) : read.isError ? (
          <span className="text-destructive">{t(online ? "receipt.notRead" : "receipt.notReadOffline")}</span>
        ) : !found ? (
          <span className="text-muted-foreground">{t(kept ? "receipt.readText" : "receipt.readHint")}</span>
        ) : !what ? (
          <span className="text-muted-foreground">{t(kept && found.text ? "receipt.kept" : "receipt.nothingRead")}</span>
        ) : (
          <>
            <span className="font-medium tabular-nums">{what}</span>
            <span className="block text-xs text-muted-foreground">
              {t(!same ? "receipt.differs" : found.total === null ? "receipt.onlyDate" : found.date === null ? "receipt.onlyTotal" : "receipt.check")}
            </span>
          </>
        )}
      </div>
      {(read.isIdle || read.isError) && (
        <Button type="button" variant="outline" size="sm" onClick={() => read.mutate(undefined, { onSuccess: (f) => onRead(inForm(f), false) })}>
          <ScanText />
          {t(read.isIdle ? "receipt.read" : "receipt.readAgain")}
        </Button>
      )}
      {what && !same && (
        <Button type="button" variant="outline" size="sm" onClick={() => onRead(inForm(found), true)}>
          {t("receipt.use")}
        </Button>
      )}
    </div>
  );
}

/** Marks an entry with a receipt; with space, a button that opens it, for who can't open the entry. */
export function ReceiptMark({ entry, space }: { entry: { id: string; receipt?: Receipt }; space?: string }) {
  const { t } = useTranslation();
  if (!entry.receipt) return null;
  const icon = (label?: string) => (
    <Paperclip role="img" aria-label={label} aria-hidden={!label} className="ml-1.5 inline size-3.5 align-[-2px] text-muted-foreground" />
  );
  if (!space) return icon(t("receipt.has"));
  return (
    <See src={receiptURL(space, entry.id, entry.receipt)} of={{ space, entry }}>
      <button type="button" aria-label={t("receipt.see")} className="-my-2 py-2 pr-2">
        {icon()}
      </button>
    </See>
  );
}

type SeeProps = { src: string | Blob; text?: string; of?: { space: string; entry: { id: string; receipt?: Receipt } } };

/** Opens the photo at src as large as the screen lets it, from its child, with what was read on it: text, or what is kept
 * of an entry's. */
function See({ src, text, of, children }: SeeProps & { children: ReactNode }) {
  const { t } = useTranslation();
  return (
    <Dialog>
      <DialogTrigger asChild>{children}</DialogTrigger>
      <DialogContent
        closeLabel={t("receipt.close")}
        aria-describedby={undefined}
        className="w-max max-w-[calc(100%-1rem)] p-2 sm:max-w-[calc(100%-2rem)]"
        onOpenAutoFocus={(e) => {
          // The first button copies the text: focused, its tooltip opens over the one that closes.
          e.preventDefault();
          (e.currentTarget as HTMLElement).focus();
        }}
      >
        <DialogTitle className="pt-1 pr-10 pl-1 leading-6">{t("receipt.photo")}</DialogTitle>
        <div className="flex max-h-[calc(90svh-4rem)] flex-col gap-2 overflow-y-auto md:flex-row">
          <Picture src={src} className="mx-auto h-auto max-h-[calc(90svh-4rem)] w-auto max-w-full min-w-0 rounded-md object-contain" />
          {of ? <KeptText {...of} /> : <Text text={text} />}
        </div>
      </DialogContent>
    </Dialog>
  );
}

function KeptText({ space, entry }: { space: string; entry: { id: string; receipt?: Receipt } }) {
  return <Text text={useText(space, entry)} />;
}

/** What was read on a receipt: under its photo on phones, beside it from md. */
function Text({ text }: { text?: string }) {
  const { t } = useTranslation();
  if (!text) return null;
  return (
    <section aria-label={t("receipt.text")} className="min-w-0 rounded-md bg-muted md:w-80 md:shrink-0 md:overflow-y-auto">
      <div className="sticky top-0 flex items-center justify-between bg-muted py-1 pr-1 pl-3 text-xs text-muted-foreground">
        {t("receipt.text")}
        <CopyButton value={text} label={t("receipt.copyText")} />
      </div>
      <div className="px-3 pb-3 font-mono text-xs leading-5 break-words whitespace-pre-wrap select-text">
        {text.split("\n").map((row, i) => (
          <p key={i} className="pl-4 -indent-4">{row}</p>
        ))}
      </div>
    </section>
  );
}

/** The photo at src, or that it can't be shown: offline, or its file gone. */
function Picture({ src, className }: { src: string | Blob; className: string }) {
  const { t } = useTranslation();
  const [broken, setBroken] = useState(false);
  const img = useRef<HTMLImageElement>(null);
  useEffect(() => {
    if (typeof src === "string") return;
    const url = URL.createObjectURL(src);
    img.current!.src = url;
    return () => URL.revokeObjectURL(url);
  }, [src]);
  if (broken) return <span className={`block p-1 text-muted-foreground ${className}`}>{t("receipt.unavailable")}</span>;
  return <img ref={img} src={typeof src === "string" ? src : undefined} alt={t("receipt.photo")} onError={() => setBroken(true)} className={className} />;
}
