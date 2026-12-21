import { ArrowDownLeft, ArrowRight, ArrowUpRight, Wallet } from "lucide-react";
import { createElement, type CSSProperties, type ReactNode } from "react";
import { useTranslation } from "react-i18next";

import { cls } from "@/lib/cls";
import { formatDate, formatMonth } from "@/lib/dates";
import { categoryIcon } from "@/lib/icons";
import { formatMoney, formatPlain } from "@/lib/money";

import { dentist, dentistOwed, expenses, lines, month, monthSpent, payments, people, rent, rentParts, steps, tripTotal } from "./figures";

/** Amounts in the page's language; signed shows + or −. */
function useMoney() {
  const { i18n } = useTranslation();
  return (amount: number, signed = false) => formatMoney(amount, "EUR", i18n.language, signed ? { signDisplay: "exceptZero" } : {});
}

const card = "rounded-3xl border border-line bg-card text-ink";

function Icon({ name, colour }: { name: string; colour: string }) {
  return (
    <span aria-hidden className="grid size-9 shrink-0 place-items-center rounded-full" style={{ background: `color-mix(in oklab, ${colour} 20%, transparent)` }}>
      {/* Mixed with the ink, so a yellow or a lime still shows on white. */}
      {createElement(categoryIcon(name), { className: "size-4", style: { color: `color-mix(in oklab, ${colour} 70%, var(--ink))` } })}
    </span>
  );
}

const nth = (n: number, more: Record<string, string> = {}) => ({ "--n": n, ...more }) as CSSProperties;

/** The bars' scale: the furthest anyone gets from even, on either side. */
const widest = Math.max(...steps.flat().map(Math.abs));

/** A trip from its first expense to the payments that settle it. */
export function Trip() {
  const { t } = useTranslation();
  const money = useMoney();
  const last = steps.length - 1;
  return (
    <figure aria-label={t("home.trip.alt")} className={`trip ${card} mx-auto w-full max-w-[30rem] p-5 shadow-[0_30px_60px_-30px_rgb(28_36_16/0.55)] sm:p-7`}>
      <figcaption className="flex items-end justify-between gap-4">
        <span>
          <span className="block font-display text-2xl font-bold tracking-tight">{t("home.trip.name")}</span>
          <span className="text-sm text-soft">{t("home.trip.people")}</span>
        </span>
        <span className="text-right">
          <span className="block text-sm text-soft">{t("home.trip.total")}</span>
          <span className="font-semibold tabular-nums">{money(tripTotal)}</span>
        </span>
      </figcaption>

      <ul className="mt-4 divide-y divide-line border-y border-line">
        {expenses.map((e, n) => (
          <li key={e.key} className="py-2.5">
            <div className="land flex items-center gap-3" style={nth(n)}>
              <Icon name={e.icon} colour={e.colour} />
              <span className="min-w-0 flex-1 leading-tight">
                <span className="block font-medium">{t(`home.trip.${e.key}`)}</span>
                <span className="text-sm text-soft">{t("home.trip.paid", { name: people[e.payer] })}</span>
              </span>
              <span className="font-medium tabular-nums">{money(e.amount)}</span>
            </div>
          </li>
        ))}
      </ul>

      <p className="mt-5 text-sm text-soft">{t("home.trip.stand")}</p>
      <ul className="mt-2 space-y-2">
        {people.map((name, i) => {
          const bars = Object.fromEntries(steps.map((s, n) => [`--b${n}`, String(s[i] / widest)]));
          return (
            <li key={name} className="grid grid-cols-[2.75rem_1fr_5.75rem] items-center gap-3">
              <span className="font-medium">{name}</span>
              {/* From the middle: right for ahead, left for behind. */}
              <span aria-hidden className="relative h-3 rounded-full bg-line/60">
                <span
                  className={cls("balance absolute inset-y-0 left-1/2 w-1/2 origin-left rounded-r-full", steps[last][i] > 0 ? "bg-mark" : "bg-behind")}
                  style={nth(0, bars)}
                />
                <span className="absolute -inset-y-0.5 left-1/2 w-0.5 -translate-x-1/2 bg-ink" />
              </span>
              <span className={cls("grid justify-items-end font-semibold tabular-nums", steps[last][i] > 0 ? "text-mark" : "text-behind")}>
                {steps.slice(0, last).map((s, n) => (
                  <span key={n} aria-hidden className="passing [grid-area:1/1]" style={nth(n)}>
                    {money(s[i], true)}
                  </span>
                ))}
                <span className="settled [grid-area:1/1]" style={nth(last)}>
                  {money(steps[last][i], true)}
                </span>
              </span>
            </li>
          );
        })}
      </ul>

      <div className="settled mt-5 rounded-2xl bg-lime p-4 text-on-lime" style={nth(last + 1)}>
        <p className="text-sm">{t("home.trip.even")}</p>
        <ul className="mt-1 space-y-1">
          {payments.map((p) => (
            <li key={p.from} className="flex justify-between gap-4 text-lg font-semibold">
              {t("home.trip.pays", { from: p.from, to: p.to })}
              <span className="tabular-nums">{money(p.amount)}</span>
            </li>
          ))}
        </ul>
      </div>
    </figure>
  );
}

/** A rent by parts, and a dentist's bill by brackets: the height of each slice is the share owed. */
export function Split() {
  const { t } = useTranslation();
  const money = useMoney();
  const low = (dentist.limit * 100) / dentist.amount;
  const limit = money(dentist.limit);
  return (
    <div className="grid gap-4">
      <figure className={`${card} p-5 sm:p-7`}>
        <figcaption className="flex items-baseline justify-between gap-4">
          <span>
            <span className="block text-lg font-semibold">{t("home.split.rent")}</span>
            <span className="text-sm text-soft">{t("home.split.rentParts", { a: rent.weights[0], b: rent.weights[1] })}</span>
          </span>
          <span className="font-semibold tabular-nums">{money(rent.amount)}</span>
        </figcaption>
        <ul className="mt-4 flex gap-1">
          {rentParts.map((part, i) => (
            <li
              key={people[i]}
              className={cls("p-3 leading-tight sm:p-4", i === 0 ? "rounded-l-2xl bg-lime text-on-lime" : "rounded-r-2xl bg-line")}
              style={{ flexGrow: rent.weights[i], flexBasis: 0 }}
            >
              <span className="block text-sm">{people[i]}</span>
              <span className="font-semibold tabular-nums">{money(part)}</span>
            </li>
          ))}
        </ul>
      </figure>

      <figure className={`${card} p-5 sm:p-7`}>
        <figcaption className="flex items-baseline justify-between gap-4">
          <span>
            <span className="block text-lg font-semibold">{t("home.split.dentist")}</span>
            <span className="text-sm text-soft">{t("home.split.dentistPaid")}</span>
          </span>
          <span className="font-semibold tabular-nums">{money(dentist.amount)}</span>
        </figcaption>
        <div role="img" aria-label={t("home.split.ruleAlt", { limit })} className="mt-4 flex h-28 overflow-hidden rounded-2xl bg-line">
          <div className="flex items-end border-r-2 border-card" style={{ width: `${low}%` }}>
            <div className="grid h-1/2 w-full place-items-center bg-lime text-sm font-semibold text-on-lime">50%</div>
          </div>
          <div className="grid flex-1 place-items-center bg-lime text-sm font-semibold text-on-lime">100%</div>
        </div>
        <p className="mt-3 text-sm text-soft">{t("home.split.rule", { limit })}</p>
        <dl className="mt-3 flex justify-between gap-4 border-t border-line pt-3">
          <Figure label={t("home.split.owes")}>{money(dentistOwed)}</Figure>
          <Figure label={t("home.split.keeps")}>{money(dentist.amount - dentistOwed)}</Figure>
        </dl>
      </figure>
    </div>
  );
}

function Figure({ label, icon, children }: { label: string; icon?: ReactNode; children: ReactNode }) {
  return (
    <div>
      <dt className="flex items-center gap-1 text-sm text-soft">
        {icon}
        {label}
      </dt>
      <dd className="font-semibold tabular-nums sm:text-lg">{children}</dd>
    </div>
  );
}

/** A person's month: in, out, left, and each category against its limit. */
export function Month() {
  const { t, i18n } = useTranslation();
  const money = useMoney();
  const icon = "size-3.5";
  const most = Math.max(...month.categories.map((c) => c.spent));
  return (
    <figure className={`${card} p-5 sm:p-7`}>
      <figcaption className="font-display text-2xl font-bold tracking-tight first-letter:uppercase">{formatMonth(month.id, i18n.language)}</figcaption>
      <dl className="mt-4 flex flex-wrap justify-between gap-x-4 gap-y-2 border-b border-line pb-4">
        <Figure label={t("totals.income")} icon={<ArrowDownLeft aria-hidden className={icon} />}>
          {money(month.income)}
        </Figure>
        <Figure label={t("totals.spent")} icon={<ArrowUpRight aria-hidden className={icon} />}>
          {money(monthSpent)}
        </Figure>
        <Figure label={t("overview.left")} icon={<Wallet aria-hidden className={icon} />}>
          {money(month.income - monthSpent)}
        </Figure>
      </dl>
      <Limit spent={monthSpent} limit={month.limit} title={t("budgets.overall")} />
      <ul className="border-t border-line pt-2">
        {month.categories.map((c) => (
          <li key={c.key} className="flex items-center gap-3">
            <Icon name={c.icon} colour={c.colour} />
            <div className="min-w-0 flex-1">
              <Limit spent={c.spent} limit={c.limit} most={most} colour={c.colour} title={t(`home.month.${c.key}`)} />
            </div>
          </li>
        ))}
      </ul>
    </figure>
  );
}

/** An amount spent: its bar against its limit, red once over, else against the biggest category. */
function Limit({ title, spent, limit, most = 0, colour = "var(--mark)" }: { title: string; spent: number; limit: number; most?: number; colour?: string }) {
  const { t } = useTranslation();
  const money = useMoney();
  const over = limit > 0 && spent > limit;
  return (
    <div className="py-2.5">
      <div className="flex justify-between gap-4 text-sm font-medium">
        <span>{title}</span>
        <span className="tabular-nums">{money(spent)}</span>
      </div>
      <div aria-hidden className="mt-1.5 h-2 overflow-hidden rounded-full bg-line">
        <div
          className="h-full rounded-full"
          style={{ width: `${Math.min(100, (spent * 100) / (limit || most))}%`, background: over ? "var(--behind)" : colour }}
        />
      </div>
      {limit > 0 && (
        <p className="mt-1 flex justify-between gap-4 text-xs text-soft tabular-nums">
          <span>{t("budgets.of", { spent: money(spent), limit: money(limit) })}</span>
          <span className={cls(over && "font-semibold text-behind")}>
            {over ? t("budgets.over", { amount: money(spent - limit) }) : t("budgets.left", { amount: money(limit - spent) })}
          </span>
        </p>
      )}
    </div>
  );
}

/** A bank's file as it comes, and its lines as entries. */
export function BankFile() {
  const { t, i18n } = useTranslation();
  const money = useMoney();
  const french = i18n.language === "fr";
  const numeric = { day: "2-digit", month: "2-digit", year: "numeric" } as const;
  return (
    <div>
      <figure className="rounded-3xl bg-field p-5 pb-12 text-on-field sm:p-7 sm:pb-14">
        <figcaption className="text-sm text-on-field-soft">{t("home.bank.file")}</figcaption>
        <pre className="mt-2 font-mono text-xs leading-relaxed whitespace-pre-wrap sm:text-sm">
          {[
            t("home.bank.csv"),
            ...lines.map((l) => {
              const amount = `-${formatPlain(l.amount, 2)}`;
              return [formatDate(l.date, french ? "fr" : "en-GB", numeric), t(`home.bank.${l.key}`), french ? amount.replace(".", ",") : amount].join(";");
            }),
          ].join("\n")}
        </pre>
      </figure>
      <figure className={`${card} relative -mt-7 px-5 py-4 sm:mx-5 sm:px-6`}>
        <figcaption className="text-sm text-soft">{t("home.bank.result")}</figcaption>
        <ul className="mt-1 divide-y divide-line">
          {lines.map((l) => {
            const c = month.categories.find((c) => c.key === l.category)!;
            return (
              <li key={l.key} className={cls("flex items-center gap-3 py-2.5", l.again && "text-soft")}>
                <Icon name={c.icon} colour={c.colour} />
                <span className="min-w-0 flex-1 leading-tight">
                  <span className={cls("block truncate font-medium", l.again && "line-through")}>{t(`home.bank.${l.key}`)}</span>
                  <span className="flex items-center gap-1 text-sm text-soft">
                    {!l.again && <ArrowRight aria-hidden className="size-3.5" />}
                    {l.again ? t("import.duplicate") : t(`home.month.${l.category}`)}
                  </span>
                </span>
                <span className={cls("tabular-nums", l.again ? "line-through" : "font-medium")}>{money(-l.amount)}</span>
              </li>
            );
          })}
        </ul>
      </figure>
    </div>
  );
}
