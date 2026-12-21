import { type ReactNode, useMemo } from "react";
import { I18nextProvider, useTranslation } from "react-i18next";

import i18n, { type Language } from "@/i18n";
import { languageOptions } from "@/i18n/languages";

import { BankFile, Month, Split, Trip } from "./visuals";

/** The home page of the signed out, prerendered once per language; open has the links to sign up. */
export function HomePage({ lang, open }: { lang: Language; open: boolean }) {
  const instance = useMemo(() => i18n.cloneInstance({ lng: lang, initAsync: false }), [lang]);
  return (
    <I18nextProvider i18n={instance}>
      <div className="bg-page font-sans text-ink antialiased">
        <Header open={open} />
        <main>
          <Hero open={open} />
          <Sections />
          <Details />
          <Closing open={open} />
        </main>
        <Footer />
      </div>
    </I18nextProvider>
  );
}

const headline = "font-display font-bold tracking-[-0.035em] text-balance";
const container = "mx-auto max-w-7xl px-4 sm:px-8";
/** On the field, focus rings take its ink. */
const onField = "bg-field text-on-field [&_:focus-visible]:outline-on-field";

function Header({ open }: { open: boolean }) {
  const { t, i18n } = useTranslation();
  return (
    <header className={onField}>
      <div className={`${container} flex items-center justify-between gap-3 py-4`}>
        <a href="/" className="flex items-center gap-2 rounded-md font-display text-lg font-bold tracking-tight">
          <img src="/icon.svg" alt="" width={28} height={28} className="rounded-md dark:ring-1 dark:ring-white/20" />
          <span className="max-[23rem]:sr-only">kipitspend</span>
        </a>
        <nav aria-label={t("home.account")} className="flex items-center gap-1 text-sm font-medium">
          {/* Plain links: the server remembers the choice and serves the page in that language. */}
          {languageOptions.map(({ value, label, flag: Flag }) => (
            <a
              key={value}
              href={`/?lang=${value}`}
              hrefLang={value}
              lang={value}
              aria-label={label}
              title={label}
              aria-current={i18n.language === value ? "true" : undefined}
              className="grid h-10 w-10 place-items-center rounded-full hover:bg-on-field/10 aria-[current]:bg-on-field/15"
            >
              <Flag className="h-3 w-4.5 rounded-[2px] shadow-[0_0_0_0.5px_rgb(0_0_0/0.3)]" />
            </a>
          ))}
          <a href="/login" className="rounded-full px-3 py-2.5 whitespace-nowrap hover:bg-on-field/10">
            {t("home.signIn")}
          </a>
          {/* On phones the hero's button, just below, is enough. */}
          {open && (
            <a href="/register" className="rounded-full bg-action px-4 py-2.5 whitespace-nowrap text-on-action hover:opacity-90 max-sm:hidden">
              {t("home.createAccount")}
            </a>
          )}
        </nav>
      </div>
    </header>
  );
}

/** Create an account, then sign in; sign in alone while no one may sign up. */
function Actions({ open }: { open: boolean }) {
  const { t } = useTranslation();
  const main = "rounded-full bg-action px-6 py-3.5 font-semibold text-on-action hover:opacity-90";
  return (
    <div className="mt-8 flex flex-wrap items-center gap-2">
      {open ? (
        <>
          <a href="/register" className={main}>
            {t("home.createAccount")}
          </a>
          <a href="/login" className="rounded-full px-5 py-3.5 font-semibold hover:bg-on-field/10">
            {t("home.signIn")}
          </a>
        </>
      ) : (
        <a href="/login" className={main}>
          {t("home.signIn")}
        </a>
      )}
    </div>
  );
}

/** The headline on the lime field, and the trip's sheet hanging over its edge. */
function Hero({ open }: { open: boolean }) {
  const { t } = useTranslation();
  return (
    <section className="relative">
      <div aria-hidden className="absolute inset-x-0 top-0 bottom-40 bg-field lg:bottom-16" />
      <div className={`${container} relative grid gap-12 pt-10 text-on-field sm:pt-14 lg:grid-cols-12 lg:gap-8 lg:pt-12 [&_:focus-visible]:outline-on-field`}>
        <div className="lg:col-span-7">
          <h1 className={`${headline} max-w-[12ch] text-[clamp(2.75rem,6.6vw,6rem)] leading-[0.94]`}>{t("home.hero.title")}</h1>
          <p className="mt-6 max-w-[33rem] text-lg leading-relaxed text-pretty text-on-field-soft sm:text-xl">{t("home.hero.text")}</p>
          <Actions open={open} />
        </div>
        <div className="lg:col-span-5 lg:pt-10">
          <Trip />
        </div>
      </div>
    </section>
  );
}

function Section({ title, aside, flip, children }: { title: string; aside: ReactNode; flip?: boolean; children: ReactNode }) {
  return (
    <section className={`${container} grid items-center gap-10 py-14 md:py-20 lg:grid-cols-12`}>
      <div className={flip ? "lg:order-2 lg:col-span-5 lg:col-start-8" : "lg:col-span-5"}>
        <h2 className={`${headline} text-[clamp(2rem,3.8vw,3.25rem)] leading-none`}>{title}</h2>
        <div className="mt-5 max-w-[36rem] space-y-4 text-lg leading-relaxed text-pretty text-soft">{children}</div>
      </div>
      <div className={flip ? "min-w-0 lg:order-1 lg:col-span-6" : "min-w-0 lg:col-span-6 lg:col-start-7"}>{aside}</div>
    </section>
  );
}

function Sections() {
  const { t } = useTranslation();
  return (
    <div className="pt-6 md:pt-10">
      <Section title={t("home.split.title")} aside={<Split />}>
        <p>{t("home.split.parts")}</p>
        <p>{t("home.split.rules")}</p>
      </Section>
      <Section title={t("home.month.title")} aside={<Month />} flip>
        <p>{t("home.month.text")}</p>
        <p>{t("home.month.private")}</p>
      </Section>
      <Section title={t("home.bank.title")} aside={<BankFile />}>
        <p>{t("home.bank.text")}</p>
        <p>{t("home.bank.again")}</p>
      </Section>
    </div>
  );
}

// Translated under home.details.<key>.
const details = ["recurring", "currency", "links", "months", "export", "install"] as const;

function Details() {
  const { t } = useTranslation();
  return (
    <section className={`${container} py-14 md:py-20`}>
      <h2 className={`${headline} text-[clamp(2rem,3.8vw,3.25rem)] leading-none`}>{t("home.details.title")}</h2>
      <dl className="mt-10 grid gap-x-12 sm:grid-cols-2 lg:grid-cols-3">
        {details.map((d) => (
          <div key={d} className="border-t border-line py-6">
            <dt className="font-display text-xl font-semibold tracking-tight">{t(`home.details.${d}.term`)}</dt>
            <dd className="mt-2 leading-relaxed text-pretty text-soft">{t(`home.details.${d}.text`)}</dd>
          </div>
        ))}
      </dl>
    </section>
  );
}

/** The field again, with the icon's two arrows: money in, money out. */
function Closing({ open }: { open: boolean }) {
  const { t } = useTranslation();
  return (
    <section className={`${onField} relative mt-10 overflow-hidden`}>
      <svg
        viewBox="0 0 44 40"
        aria-hidden
        className="absolute -right-10 bottom-0 h-full opacity-20 max-md:hidden lg:right-10 lg:opacity-100"
        fill="none"
        stroke="currentColor"
        strokeWidth={4}
      >
        <path d="M12 44V10M3 19l9-9 9 9" />
        <path d="M30 -4V30M21 21l9 9 9-9" opacity={0.35} />
      </svg>
      <div className={`${container} relative py-20 md:py-28`}>
        <h2 className={`${headline} max-w-[13ch] text-[clamp(2.5rem,5.6vw,5rem)] leading-[0.95]`}>{t("home.closing.title")}</h2>
        <p className="mt-5 max-w-[30rem] text-lg leading-relaxed text-on-field-soft">{t(open ? "home.closing.open" : "home.closing.closed")}</p>
        <Actions open={open} />
      </div>
    </section>
  );
}

function Footer() {
  const { t } = useTranslation();
  return (
    <footer className={`${container} flex flex-wrap items-center justify-between gap-4 py-8 text-sm text-soft`}>
      <span className="flex items-center gap-2">
        <img src="/icon.svg" alt="" width={20} height={20} className="rounded dark:ring-1 dark:ring-white/20" />
        kipitspend
      </span>
      <a href="https://github.com/kipit-labs/kipitspend" className="rounded py-1 underline underline-offset-4 hover:text-ink">
        {t("home.source")}
      </a>
    </footer>
  );
}
