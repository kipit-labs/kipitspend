import { Paperclip, Trash2 } from "lucide-react";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { Dialog, DialogContent, DialogTitle, DialogTrigger } from "@kipit-labs/kipitidy/dialog";
import { FilePicker } from "@kipit-labs/kipitidy/file-picker";

import { receiptURL, type Receipt } from "@/lib/api";

import { MAX_BYTES, TYPES, type Photo } from "./photos";

type FieldProps = { space?: string; entry?: { id: string; receipt?: Receipt }; value: Photo; onChange: (p: Photo) => void };

/** The photo of an entry's receipt: picked or taken with the camera, seen, taken away. Nothing is sent until the form is. */
export function ReceiptField({ space, entry, value, onChange }: FieldProps) {
  const { t } = useTranslation();
  const [refused, setRefused] = useState<string>();
  const src = value ?? (value === undefined && space && entry?.receipt ? receiptURL(space, entry.id, entry.receipt) : undefined);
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
          if (!why) onChange(file);
        }}
      />
    );
  return (
    <div role="group" aria-label={t("receipt.label")} className="flex items-center gap-3 rounded-lg border p-2">
      <See src={src}>
        <button type="button" aria-label={t("receipt.see")} className="shrink-0 cursor-zoom-in rounded-md outline-none focus-visible:ring-2 focus-visible:ring-ring">
          <Picture src={src} className="size-14 rounded-md bg-muted object-cover text-xs" />
        </button>
      </See>
      <span className="min-w-0 flex-1 text-sm">{t("receipt.label")}</span>
      <Button type="button" variant="ghost" size="icon" aria-label={t("receipt.remove")} onClick={() => onChange(entry?.receipt ? null : undefined)}>
        <Trash2 />
      </Button>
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
    <See src={receiptURL(space, entry.id, entry.receipt)}>
      <button type="button" aria-label={t("receipt.see")} className="-my-2 py-2 pr-2">
        {icon()}
      </button>
    </See>
  );
}

/** Opens the photo at src as large as the screen lets it, from its child. */
function See({ src, children }: { src: string | Blob; children: ReactNode }) {
  const { t } = useTranslation();
  return (
    <Dialog>
      <DialogTrigger asChild>{children}</DialogTrigger>
      <DialogContent closeLabel={t("receipt.close")} aria-describedby={undefined} className="w-auto max-w-[calc(100%-1rem)] p-2 sm:max-w-[calc(100%-2rem)]">
        <DialogTitle className="pt-1 pr-10 pl-1 leading-6">{t("receipt.photo")}</DialogTitle>
        <Picture src={src} className="mx-auto h-auto max-h-[calc(90svh-4rem)] w-auto max-w-full rounded-md" />
      </DialogContent>
    </Dialog>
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
