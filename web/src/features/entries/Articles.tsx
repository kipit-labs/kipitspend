import { Plus, TriangleAlert } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";

import type { Article } from "@/lib/api";
import { digits, formatInput, formatMoney, formatThousandths, MAX_AMOUNT, parseAmount } from "@/lib/money";

import { addsUp } from "./reader/articles";

/** What the articles of every page come to, against the entry's amount, null when it isn't known. */
export type Sum = { articles: number; entry: number | null };

/** The articles of a page, each corrected, taken away or added with onChange. */
export function Articles({ list, sum, currency, onChange }: { list: Article[]; sum: Sum; currency: string; onChange?: (as: Article[]) => void }) {
  const { t, i18n } = useTranslation();
  const [editing, setEditing] = useState<number>(); // list.length for a new one
  const places = digits(currency);
  const money = (n: number) => (n < 0 ? "−" : "") + formatMoney(Math.abs(n), currency, i18n.language);
  const bare = (n: number) => (n < 0 ? "−" : "") + formatInput(Math.abs(n), places, i18n.language);
  const off = sum.entry === null ? 0 : sum.articles - sum.entry;
  const form = (i: number) => (
    <ArticleForm
      article={list[i]}
      places={places}
      onSave={(a) => {
        onChange!(i < list.length ? list.map((x, n) => (n === i ? a : x)) : [...list, a]);
        setEditing(undefined);
      }}
      onRemove={
        i < list.length
          ? () => {
              onChange!(list.filter((_, n) => n !== i));
              setEditing(undefined);
            }
          : undefined
      }
      onCancel={() => setEditing(undefined)}
    />
  );
  return (
    <div className="px-3 pb-3 text-sm">
      {list.length === 0 && <p className="py-2 text-muted-foreground">{t("articles.none")}</p>}
      {list.length > 0 && (
        <table aria-label={t("articles.title")} className="w-full table-fixed tabular-nums">
          <thead className="text-xs text-muted-foreground">
            <tr className="[&>th]:py-1 [&>th]:font-normal">
              <th scope="col" className="text-left">{t("articles.name")}</th>
              <th scope="col" className="w-14 text-right">{t("articles.quantity")}</th>
              <th scope="col" className="w-16 text-right">{t("articles.price")}</th>
              <th scope="col" className="w-20 text-right">{t("articles.amount")}</th>
            </tr>
          </thead>
          <tbody>
            {list.map((a, i) =>
              editing === i ? (
                <tr key={i}>
                  <td colSpan={4} className="border-t py-2">{form(i)}</td>
                </tr>
              ) : (
                <tr key={i} className="border-t align-top [&>td]:py-1.5">
                  <td className="break-words">
                    {onChange ? (
                      <button
                        type="button"
                        aria-label={t("articles.correct", { name: a.name })}
                        className="-my-1.5 block w-full rounded-sm py-1.5 text-left underline decoration-muted-foreground/40 decoration-dotted underline-offset-4 outline-none hover:decoration-foreground focus-visible:ring-2 focus-visible:ring-ring"
                        onClick={() => setEditing(i)}
                      >
                        {a.name}
                      </button>
                    ) : (
                      a.name
                    )}
                    {!addsUp(a, places) && (
                      <span className="flex items-start gap-1 text-xs text-destructive">
                        <TriangleAlert aria-hidden className="mt-0.5 size-3 shrink-0" />
                        {t(a.quantity === undefined ? "articles.noQuantity" : "articles.off")}
                      </span>
                    )}
                  </td>
                  <td className="text-right">{a.quantity !== undefined && formatThousandths(a.quantity, 0, i18n.language)}</td>
                  <td className="text-right">{a.price !== undefined && formatThousandths(a.price, places, i18n.language)}</td>
                  <td className="text-right font-medium">{bare(a.amount)}</td>
                </tr>
              ),
            )}
          </tbody>
        </table>
      )}
      {editing === list.length
        ? <div className="border-t py-2">{form(list.length)}</div>
        : onChange && (
          <Button type="button" variant="ghost" size="sm" className="mt-1 -ml-2" onClick={() => setEditing(list.length)}>
            <Plus />
            {t("articles.add")}
          </Button>
        )}
      {list.length > 0 && (
        <p role="status" className="mt-1 border-t pt-2">
          <span className="flex justify-between gap-2">
            {t("articles.sum")} <span className="font-medium tabular-nums">{money(sum.articles)}</span>
          </span>
          {sum.entry !== null && (
            <span className={off ? "text-xs text-destructive" : "text-xs text-muted-foreground"}>
              {off ? t("articles.sumOff", { off: money(Math.abs(off)), amount: money(sum.entry) }) : t("articles.sumRight")}
            </span>
          )}
        </p>
      )}
    </div>
  );
}

/** Not a <form>: it is inside the entry's, which Enter would save. */
function ArticleForm({ article, places, onSave, onRemove, onCancel }: { article?: Article; places: number; onSave: (a: Article) => void; onRemove?: () => void; onCancel: () => void }) {
  const { t, i18n } = useTranslation();
  const show = (n: number | undefined, min: number) => (n === undefined ? "" : formatThousandths(n, min, i18n.language));
  const [v, setV] = useState({
    name: article?.name ?? "",
    quantity: show(article?.quantity, 0),
    price: show(article?.price, places),
    amount: article ? (article.amount < 0 ? "-" : "") + formatInput(Math.abs(article.amount), places, i18n.language) : "",
  });
  const [tried, setTried] = useState(false);
  const less = /^\s*[-−]/.test(v.amount);
  const amount = parseAmount(v.amount.replace(/^\s*[-−]/, ""), places);
  /** undefined for nothing typed, null for what isn't a number. */
  const thousandths = (s: string) => {
    const n = s.trim() ? parseAmount(s, 3) : undefined;
    return n === 0 || (n && n > MAX_AMOUNT / 10) ? null : n;
  };
  const [quantity, price] = [thousandths(v.quantity), thousandths(v.price)];
  const name = v.name.trim();
  const save = () => {
    setTried(true);
    if (!name || amount === null || quantity === null || price === null) return;
    onSave({ name, ...(quantity && { quantity }), ...(price && { price }), amount: less && amount ? -amount : amount });
  };
  const field = (key: keyof typeof v, bad: boolean, autoFocus = false) => (
    <FloatingInput
      label={t(`articles.${key}`)}
      autoComplete="off"
      autoFocus={autoFocus}
      maxLength={key === "name" ? 200 : 20}
      inputMode={key === "name" || key === "amount" ? undefined : "decimal"} // a phone's decimal keys have no minus
      value={v[key]}
      onChange={(e) => setV({ ...v, [key]: e.target.value })}
      aria-invalid={tried && bad}
    />
  );
  return (
    <div
      role="group"
      aria-label={article ? t("articles.correct", { name: article.name }) : t("articles.add")}
      className="space-y-2"
      onKeyDown={(e) => {
        if (e.key === "Enter" && e.target instanceof HTMLInputElement) {
          e.preventDefault();
          e.stopPropagation();
          save();
        } else if (e.key === "ArrowLeft" || e.key === "ArrowRight") e.stopPropagation(); // in the field, not to another page
      }}
    >
      {field("name", !name, true)}
      <div className="grid grid-cols-3 gap-2">
        {field("quantity", quantity === null)}
        {field("price", price === null)}
        {field("amount", amount === null)}
      </div>
      <div className="flex justify-end gap-2">
        {onRemove && (
          <Button type="button" variant="destructive" size="sm" className="mr-auto" onClick={onRemove}>
            {t("articles.remove")}
          </Button>
        )}
        <Button type="button" variant="outline" size="sm" onClick={onCancel}>
          {t("articles.cancel")}
        </Button>
        <Button type="button" size="sm" onClick={save}>
          {t("articles.done")}
        </Button>
      </div>
    </div>
  );
}
