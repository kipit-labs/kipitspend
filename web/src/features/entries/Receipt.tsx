import { useMutation, useQueries } from "@tanstack/react-query";
import { Check, ChevronLeft, ChevronRight, LoaderCircle, Paperclip, ScanText, X } from "lucide-react";
import { useEffect, useRef, useState, type Dispatch, type ReactNode, type SetStateAction } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { CopyButton } from "@kipit-labs/kipitidy/copy-button";
import { Dialog, DialogContent, DialogTitle, DialogTrigger } from "@kipit-labs/kipitidy/dialog";
import { FilePicker } from "@kipit-labs/kipitidy/file-picker";

import { api, receiptURL, type Article, type Receipt, type ReceiptText } from "@/lib/api";
import { formatDate, today } from "@/lib/dates";
import { digits, formatInput, formatMoney, parseAmount } from "@/lib/money";
import { useOnline } from "@/lib/online";
import { ulid } from "@/lib/ulid";

import { Articles } from "./Articles";
import { Segmented } from "./parts";
import { MAX_BYTES, MAX_PHOTOS, TYPES, type Page } from "./photos";
import { articlesOf } from "./reader/articles";
import { together, type Said } from "./reader/pages";
import { readReceipt } from "./reader/read";

type SetPages = Dispatch<SetStateAction<Page[]>>;
/** entry is its id, when it is there already. */
type FieldProps = { space?: string; entry?: string; pages: Page[]; onChange: SetPages } & ReadProps;
type ReadProps = {
  /** What the form holds, to tell whether it is what the receipt says. */
  form: { amount: string; currency: string; date: string };
  /** Puts what the receipt says in the form: only where nothing was typed, unless all. */
  onRead: (read: { amount?: string; date?: string }, all: boolean) => void;
};

/** What was read on each of the entry's photos, by its id: undefined until known. */
function useTexts(space?: string, entry?: string, receipts: Receipt[] = []): Map<string, ReceiptText | undefined> {
  const texts = useQueries({
    queries: receipts.map((r) => ({
      queryKey: ["receipt", r.id],
      queryFn: () => api.receiptText(space!, entry!, r.id),
      enabled: !!space && !!entry,
      staleTime: 0, // read since, perhaps on another device
    })),
  });
  return new Map(receipts.map((r, i) => [r.id, texts[i]!.data]));
}

/** The photos of an entry's receipt, a page each: picked or taken with the camera, seen, taken away. Nothing is sent until
 * the form is. */
export function ReceiptField({ space, entry, pages, onChange, form, onRead }: FieldProps) {
  const { t } = useTranslation();
  const [refused, setRefused] = useState<string>();
  const saved = useTexts(space, entry, pages.flatMap((p) => p.saved ?? []));
  const shown = pages.flatMap((p) => {
    const src = p.file ?? (space && entry ? receiptURL(space, entry, p.saved!) : undefined);
    const kept = p.saved && saved.get(p.saved.id);
    const onArticles = (articles: Article[]) => onChange((all) => all.map((x) => (x.key === p.key ? { ...x, articles } : x)));
    return src ? [{ page: p, src, text: p.text ?? kept?.text, articles: p.articles ?? kept?.articles ?? undefined, onArticles }] : [];
  });
  const unread = shown.flatMap(({ page, src, text }) => (page.file ? text === undefined : text === "" && !page.found) ? [{ page, src }] : []);
  const pick = (files: File[]) => {
    let why: string | undefined;
    const good = files.filter((file) => {
      // A larger JPEG is made smaller before it is sent.
      const no = !TYPES.includes(file.type) ? "errors.invalid_picture" : file.type !== "image/jpeg" && file.size > MAX_BYTES ? "errors.picture_too_big" : undefined;
      why ??= no;
      return !no;
    });
    const room = MAX_PHOTOS - pages.length;
    if (good.length > room) why ??= "errors.receipts_full";
    setRefused(why);
    onChange((all) => [...all, ...good.slice(0, room).map((file) => ({ key: ulid(), file }))]);
  };
  return (
    <div role="group" aria-label={t("receipt.label")} className="space-y-2">
      {shown.length > 0 && (
        <div className="rounded-lg border">
          <ul className="flex flex-wrap gap-2 p-2">
            {shown.map(({ page, src }, i) => (
              <li key={page.key} className="relative">
                <See pages={shown} start={i} currency={form.currency} amount={parseAmount(form.amount, digits(form.currency))}>
                  <button
                    type="button"
                    aria-label={shown.length > 1 ? t("receipt.seePage", { page: i + 1 }) : t("receipt.see")}
                    className="block cursor-zoom-in rounded-md outline-none focus-visible:ring-2 focus-visible:ring-ring"
                  >
                    <Picture src={src} alt={nameOf(t, i, shown.length)} className="h-24 w-20 rounded-md bg-muted object-cover text-xs" />
                  </button>
                </See>
                <Button
                  type="button"
                  variant="secondary"
                  size="icon"
                  aria-label={shown.length > 1 ? t("receipt.removePage", { page: i + 1 }) : t("receipt.remove")}
                  className="absolute top-1 right-1 size-7"
                  onClick={() => {
                    setRefused(undefined);
                    onChange((all) => all.filter((p) => p.key !== page.key));
                  }}
                >
                  <X />
                </Button>
              </li>
            ))}
          </ul>
          <Reading unread={unread} pages={pages} onChange={onChange} form={form} onRead={onRead} />
        </div>
      )}
      {pages.length < MAX_PHOTOS ? (
        <FilePicker
          variant="field"
          multiple
          label={t("receipt.label")}
          placeholder={t(pages.length ? "receipt.add" : "receipt.choose")}
          accept={TYPES.join(",")}
          aria-invalid={!!refused}
          description={refused && t(refused)}
          onFiles={pick}
        />
      ) : (
        refused && <p className="text-sm text-destructive">{t(refused)}</p>
      )}
    </div>
  );
}

type T = ReturnType<typeof useTranslation>["t"];
const nameOf = (t: T, i: number, count: number) => (count > 1 ? t("receipt.page", { page: i + 1, count }) : t("receipt.photo"));

/** Reads the photos not read yet, on this device, when asked to: the total and date they say together, and the text of each
 * to keep. */
function Reading({ unread, pages, onChange, form, onRead }: { unread: { page: Page; src: string | Blob }[]; pages: Page[]; onChange: SetPages } & ReadProps) {
  const { t, i18n } = useTranslation();
  const online = useOnline();
  const places = digits(form.currency);
  const [now, setNow] = useState<string>(); // the key of the page being read
  const money = (n: number) => formatMoney(n, form.currency, i18n.language);
  const day = (d: string) => formatDate(d, i18n.language);
  const read = useMutation({
    meta: { error: false },
    networkMode: "always",
    mutationFn: async () => {
      const found = new Map(pages.map((p) => [p.key, p.found]));
      let failed: unknown;
      for (const { page, src } of unread) {
        setNow(page.key);
        try {
          const f = await readReceipt(src, places, today());
          found.set(page.key, f);
          onChange((all) => all.map((p) => (p.key === page.key ? { ...p, found: f, text: f.text } : p)));
        } catch (err) {
          failed = err; // the others may be read
        }
      }
      const { totals, dates } = together([...found.values()]);
      onRead({ amount: totals.length === 1 ? formatInput(totals[0]!.value, places, i18n.language) : undefined, date: dates.length === 1 ? dates[0]!.value : undefined }, false);
      if (failed) throw failed;
    },
  });
  const { totals, dates } = together(pages.map((p) => p.found));
  const some = pages.some((p) => p.found);
  if (!some && !unread.length) return null;
  const amount = parseAmount(form.amount, places);
  const total = totals.length === 1 ? totals[0]!.value : null;
  const date = dates.length === 1 ? dates[0]!.value : null;
  const what = [total !== null && money(total), date && day(date)].filter(Boolean).join("\u2003");
  const same = (total === null || amount === total) && (date === null || form.date === date);
  const apart = totals.length > 1 || dates.length > 1;
  const kept = unread.every(({ page }) => page.saved);
  const use = (r: { total?: number | null; date?: string | null }) =>
    onRead({ amount: typeof r.total === "number" ? formatInput(r.total, places, i18n.language) : undefined, date: r.date ?? undefined }, true);
  /** The values of a kind the pages don't agree on, each to take. */
  const choices = <V,>(said: Said<V>[], show: (v: V) => string, has: V | null, take: (v: V) => void) =>
    said.length > 1 &&
    said.map(({ value, page }) => (
      <li key={page} className="flex min-h-9 items-center gap-2">
        <span className="min-w-0 flex-1">
          <span className="font-medium tabular-nums">{show(value)}</span> <span className="text-xs text-muted-foreground">{t("receipt.onPage", { page })}</span>
        </span>
        {has === value ? (
          <span className="flex items-center gap-1 text-xs text-muted-foreground">
            <Check aria-hidden className="size-4" />
            {t("receipt.inForm")}
          </span>
        ) : (
          <Button type="button" variant="outline" size="sm" aria-label={t("receipt.useThat", { value: show(value) })} onClick={() => take(value)}>
            {t("receipt.use")}
          </Button>
        )}
      </li>
    ));
  return (
    <div className="border-t px-3 py-1.5 text-sm">
      <div className="flex min-h-9 items-center gap-2">
        <div role="status" className="min-w-0 flex-1">
          {read.isPending ? (
            <span className="flex items-center gap-2 text-muted-foreground">
              <LoaderCircle aria-hidden className="size-4 shrink-0 animate-spin motion-reduce:animate-none" />
              {pages.length > 1 ? t("receipt.readingPage", { page: pages.findIndex((p) => p.key === now) + 1, count: pages.length }) : t("receipt.reading")}
            </span>
          ) : read.isError && unread.length ? (
            <span className="text-destructive">{t(online ? "receipt.notRead" : "receipt.notReadOffline")}</span>
          ) : !some ? (
            <span className="text-muted-foreground">{t(kept ? "receipt.readText" : "receipt.readHint")}</span>
          ) : !what && !apart ? (
            <span className="text-muted-foreground">{t(pages.every((p) => p.saved) && pages.some((p) => p.text) ? "receipt.kept" : "receipt.nothingRead")}</span>
          ) : (
            <>
              {what && <span className="block font-medium tabular-nums">{what}</span>}
              <span className="block text-xs text-muted-foreground">
                {t(!same ? "receipt.differs" : apart ? "receipt.disagree" : total === null ? "receipt.onlyDate" : date === null ? "receipt.onlyTotal" : "receipt.check")}
              </span>
            </>
          )}
        </div>
        {what && !same && !read.isPending && (
          <Button type="button" variant="outline" size="sm" onClick={() => use({ total, date })}>
            {t("receipt.use")}
          </Button>
        )}
        {unread.length > 0 && !read.isPending && (
          <Button type="button" variant="outline" size="sm" onClick={() => read.mutate()}>
            <ScanText />
            {t(read.isError ? "receipt.readAgain" : "receipt.read")}
          </Button>
        )}
      </div>
      {apart && !read.isPending && (
        <ul className="border-t py-1">
          {choices(totals, money, amount, (v) => use({ total: v }))}
          {choices(dates, day, form.date, (v) => use({ date: v }))}
        </ul>
      )}
    </div>
  );
}

type Receipts = { id: string; amount: number; receipts?: Receipt[] };

/** Marks an entry with a receipt; with space, a button that opens it, for who can't open the entry. */
export function ReceiptMark({ entry, space }: { entry: Receipts; space?: { id: string; currency: string } }) {
  const { t } = useTranslation();
  if (!entry.receipts?.length) return null;
  const icon = (label?: string) => (
    <Paperclip role="img" aria-label={label} aria-hidden={!label} className="ml-1.5 inline size-3.5 align-[-2px] text-muted-foreground" />
  );
  if (!space) return icon(t("receipt.has"));
  return (
    <See of={{ space: space.id, entry }} currency={space.currency} amount={entry.amount}>
      <button type="button" aria-label={t("receipt.see")} className="-my-2 py-2 pr-2">
        {icon()}
      </button>
    </See>
  );
}

/** articles are those corrected: absent, they are what text says. onArticles keeps others, for who may. */
type Seen = { src: string | Blob; text?: string; articles?: Article[]; onArticles?: (as: Article[]) => void };
/** currency and amount are the entry's. */
type Money = { currency: string; amount: number | null };
type SeeProps = Money & ({ pages: Seen[]; start?: number } | { of: { space: string; entry: Receipts } });

/** Opens the photos as large as the screen lets them, from its child, the one at start first, with what was read on each:
 * those given, or an entry's with what is kept of them. */
function See({ children, ...props }: SeeProps & { children: ReactNode }) {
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
        {"of" in props ? <Kept {...props.of} currency={props.currency} amount={props.amount} /> : <Pages {...props} />}
      </DialogContent>
    </Dialog>
  );
}

function Kept({ space, entry, ...money }: { space: string; entry: Receipts } & Money) {
  const texts = useTexts(space, entry.id, entry.receipts);
  const pages = entry.receipts!.map((r) => {
    const kept = texts.get(r.id);
    return { src: receiptURL(space, entry.id, r), text: kept?.text, articles: kept?.articles ?? undefined };
  });
  return <Pages pages={pages} {...money} />;
}

/** One page at a time; the arrow keys go to the others too. */
function Pages({ pages, start = 0, currency, amount }: { pages: Seen[]; start?: number } & Money) {
  const { t } = useTranslation();
  const [at, setAt] = useState(start);
  const count = pages.length;
  const { src, text, onArticles } = pages[at]!;
  const lists = pages.map((p) => p.articles ?? (p.text ? articlesOf(p.text, digits(currency)) : []));
  const sum = lists.flat().reduce((n, a) => n + a.amount, 0);
  const [view, setView] = useState<"articles" | "text">();
  const shown = view ?? (lists[at]!.length || pages[at]!.articles ? "articles" : "text");
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const by = { ArrowLeft: -1, ArrowRight: 1 }[e.key];
      if (by) setAt((i) => Math.min(Math.max(i + by, 0), count - 1));
    };
    addEventListener("keydown", onKey);
    return () => removeEventListener("keydown", onKey);
  }, [count]);
  return (
    <>
      <div className="flex min-h-8 items-center gap-1 pr-10 pl-1">
        <DialogTitle className="min-w-0 flex-1 leading-6">{nameOf(t, at, count)}</DialogTitle>
        {count > 1 && (
          <>
            <Button type="button" variant="ghost" size="icon" aria-label={t("receipt.previous")} disabled={at === 0} onClick={() => setAt(at - 1)}>
              <ChevronLeft />
            </Button>
            <Button type="button" variant="ghost" size="icon" aria-label={t("receipt.next")} disabled={at === count - 1} onClick={() => setAt(at + 1)}>
              <ChevronRight />
            </Button>
          </>
        )}
      </div>
      <div className="flex max-h-[calc(90svh-4rem)] flex-col gap-2 overflow-y-auto md:flex-row">
        <Picture key={at} src={src} alt={nameOf(t, at, count)} className="mx-auto h-auto max-h-[calc(90svh-4rem)] w-auto max-w-full min-w-0 rounded-md object-contain" />
        {text && (
          <section aria-label={t("receipt.said")} className="min-w-0 rounded-md bg-muted md:w-96 md:shrink-0 md:overflow-y-auto">
            {lists[at]!.length || onArticles ? (
              <>
                <div className="sticky top-0 z-10 bg-muted p-2">
                  <Segmented
                    label={t("receipt.said")}
                    value={shown}
                    options={(["articles", "text"] as const).map((v) => ({ value: v, label: t(`receipt.views.${v}`) }))}
                    onChange={setView}
                    className="w-full grid-cols-2 border"
                  />
                </div>
                {shown === "articles" ? <Articles key={at} list={lists[at]!} sum={{ articles: sum, entry: amount }} currency={currency} onChange={onArticles} /> : <Text text={text} />}
              </>
            ) : (
              <Text text={text} />
            )}
          </section>
        )}
      </div>
    </>
  );
}

/** All that was read on a page, as it was. */
function Text({ text }: { text: string }) {
  const { t } = useTranslation();
  return (
    <div role="region" aria-label={t("receipt.text")}>
      <div className="flex items-center justify-between py-1 pr-1 pl-3 text-xs text-muted-foreground">
        {t("receipt.text")}
        <CopyButton value={text} label={t("receipt.copyText")} />
      </div>
      <div className="px-3 pb-3 font-mono text-xs leading-5 break-words whitespace-pre-wrap select-text">
        {text.split("\n").map((row, i) => (
          <p key={i} className="pl-4 -indent-4">{row}</p>
        ))}
      </div>
    </div>
  );
}

/** The photo at src, or that it can't be shown: offline, or its file gone. */
function Picture({ src, alt, className }: { src: string | Blob; alt: string; className: string }) {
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
  return <img ref={img} src={typeof src === "string" ? src : undefined} alt={alt} onError={() => setBroken(true)} className={className} />;
}
