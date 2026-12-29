import { useQuery } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { Navigate, useLocation, useNavigate } from "react-router";
import {
  AcceptInvite,
  AccountsProvider,
  ConfirmEmail,
  ConnectAgent,
  ForgotPassword,
  LinkAccount,
  NewRecoveryCodes,
  Register,
  ResetPassword,
  SecondStep,
  Setup,
  SignIn,
  VerifyEmail,
} from "@kipit-labs/accounts";
import { Button } from "@kipit-labs/kipitidy/button";
import { Loading } from "@kipit-labs/kipitidy/loading";

import { isLanguage, setLanguage } from "@/i18n";
import { fetcher, pictureOf, setSpace } from "@/lib/api";
import { authQuery, signedOutPaths } from "@/lib/auth";
import { forgetKept, hasKept } from "@/lib/kept";
import { useOnline } from "@/lib/online";

import { Offline } from "./features/entries/Offline";
import { dropAll } from "./features/entries/outbox";
import { sharedIn, useSpaces } from "./features/groups/queries";
import { Layout } from "./features/layout/Layout";
import { AccountsLayout } from "./features/layout/TopBar";

const onLanguage = (lng: string) => isLanguage(lng) && setLanguage(lng);

/** Signed out, "/" is the server's home page: signing in has its own address, which a reload keeps. */
const paths = { signIn: "/login", audit: (email?: string) => `/admin/audit?${new URLSearchParams(email ? { email } : {})}` };

/** Starting takes this long before the app offers what works offline: a bad connection may hold a request for minutes. */
const WAIT_MS = 4000;
/** How often the app tries to start again from the offline screen: a connection may come back unsaid. */
const RETRY_MS = 15_000;

/** The accounts package's pages on kipitspend's router and requests; with a provider, it is the home one. */
export function App() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const auth = useQuery(authQuery).data;
  // Signing out forgets what is kept for offline, and leaves the entries waiting; a deleted account takes them along.
  const user = auth?.user?.id;
  const leaving: typeof fetcher = async (url, init) => {
    const res = await fetcher<never>(url, init);
    const deleted = init.method === "DELETE" && url === "/api/me";
    if (url === "/api/auth/logout" || deleted) forgetKept();
    if (deleted && user) dropAll(user);
    return res;
  };
  const home = auth?.oidc
    ? { name: new URL(auth.oidc).host, start: "/api/auth/oidc/start", account: auth.account }
    : undefined;
  return (
    <AccountsProvider
      appName="kipitspend"
      logo={
        <span className="flex items-center justify-center gap-2 font-heading text-lg font-semibold">
          <img src="/icon.svg" alt="" className="size-7" />
          kipitspend
        </span>
      }
      navigate={(href, options) => void navigate(href, options)}
      fetcher={leaving}
      home={home}
      paths={paths}
      providers={false}
      usernames={false}
      agentScopes={{ read: t("agents.read"), write: t("agents.write") }}
      onLanguage={onLanguage}
      page={AccountsLayout}
      picture={pictureOf}
    >
      <Screen />
      <NewRecoveryCodes />
    </AccountsProvider>
  );
}

/** Shows the sign-in screen the auth state calls for, else the app. */
function Screen() {
  const { t } = useTranslation();
  const auth = useQuery({ ...authQuery, refetchInterval: (q) => q.state.status === "error" && hasKept() && RETRY_MS });
  const { pathname } = useLocation();
  const online = useOnline();
  const language = auth.data?.user?.language;
  // The account's language follows the user across devices.
  useEffect(() => {
    if (isLanguage(language)) setLanguage(language);
  }, [language]);
  // Opened offline (the shell kept by sw.js), the app starts once the connection is back.
  const { isError, refetch } = auth;
  useEffect(() => {
    if (online && isError) void refetch();
  }, [online, isError, refetch]);

  const offline = !online && !auth.data;
  // Down until the app starts, however many tries it takes; the form of an entry being typed holds it back.
  const started = !!auth.data;
  const [down, setDown] = useState(false);
  const [adding, setAdding] = useState(false);
  useEffect(() => {
    const timer = setTimeout(setDown, started || offline || isError ? 0 : WAIT_MS, !started);
    return () => clearTimeout(timer);
  }, [started, offline, isError]);
  if ((adding || (!started && (down || offline || isError))) && hasKept())
    return (
      <Offline message={t(offline ? "errors.offline" : "errors.network")} retry={() => void refetch()} adding={adding} onAdding={setAdding} />
    );
  if (auth.isPending && !offline) return <Loading className="min-h-svh items-center" />;
  if (auth.isError || !auth.data) return <Failed offline={offline} retry={() => auth.refetch()} />;
  const { setupRequired, registrationOpen, mfa, user } = auth.data;
  // An emailed link works signed in too: it may be another account's, or the person's on a shared device.
  if (pathname === "/reset-password") return <ResetPassword />;
  if (pathname === "/verify-email") return <VerifyEmail />;
  if (pathname === "/confirm-email" && !setupRequired) return <ConfirmEmail />;
  if (pathname === "/invite") return <AcceptInvite />;
  if (!user) {
    if (setupRequired) return <Setup />;
    if (mfa?.length) return <SecondStep methods={mfa} />;
    if (pathname === "/link-account") return <LinkAccount />;
    if (pathname === "/forgot-password") return <ForgotPassword />;
    if (pathname === "/register" && registrationOpen) return <Register />;
    return <SignIn />;
  }
  // Signed out, an AI agent's request waits on this same page behind the sign-in.
  if (pathname === "/connect-agent") return <ConnectAgent />;
  if (signedOutPaths.includes(pathname)) return <Navigate to="/" replace />;
  return <InSpace />;
}

/** The space the last page was in, reopened by the app's home once, when the app starts there. */
const LAST = "space";

/** The app in the URL's space (/spaces/:id/…), else the personal one: the money requests go to it. The app's home
 * opens in the space last used, while the person is still in it. */
function InSpace() {
  const spaces = useSpaces();
  const { pathname } = useLocation();
  const shared = sharedIn(pathname);
  // The space to reopen, when the app starts on its home.
  const [opening, setOpening] = useState(() => (pathname === "/" ? localStorage.getItem(LAST) : null));
  useEffect(() => {
    if (spaces.isSuccess) localStorage.setItem(LAST, shared ?? "");
  }, [spaces.isSuccess, shared]);
  if (spaces.isPending) return <Loading className="min-h-svh items-center" />;
  if (spaces.isError) return <Failed offline={false} retry={() => spaces.refetch()} />;
  // Once away from the home, it is never reopened.
  if (opening && pathname !== "/") setOpening(null);
  else if (opening && spaces.data.some((s) => s.id === opening && s.kind !== "personal"))
    return <Navigate to={`/spaces/${opening}/overview`} replace />;
  // A space you aren't in (any more) is no page: the personal space's home instead.
  if (shared && !spaces.data.some((s) => s.id === shared)) return <Navigate to="/" replace />;
  // Set before any page asks for money; the first space is the personal one.
  setSpace(shared ?? spaces.data[0].id);
  return <Layout />;
}

/** The app couldn't start: offline, or the server didn't answer. */
function Failed({ offline, retry }: { offline: boolean; retry: () => void }) {
  const { t } = useTranslation();
  return (
    <div className="flex min-h-svh flex-col items-center justify-center gap-4 p-4 text-center">
      <p role={offline ? "status" : undefined}>{t(offline ? "errors.offline" : "errors.network")}</p>
      <Button variant="outline" onClick={retry}>
        {t("common.retry")}
      </Button>
    </div>
  );
}
