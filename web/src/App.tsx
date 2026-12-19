import { useQuery } from "@tanstack/react-query";
import { useEffect } from "react";
import { useTranslation } from "react-i18next";
import { Navigate, useLocation, useNavigate } from "react-router";
import {
  AcceptInvite,
  AccountsProvider,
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
import { api, fetcher, setSpace } from "@/lib/api";
import { authQuery, signedOutPaths } from "@/lib/auth";
import { useOnline } from "@/lib/online";

import { Layout } from "./features/layout/Layout";

const onLanguage = (lng: string) => isLanguage(lng) && setLanguage(lng);

/** The accounts package's pages on kipitspend's router and requests; with a provider, it is the home one. */
export function App() {
  const navigate = useNavigate();
  const auth = useQuery(authQuery).data;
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
      fetcher={fetcher}
      home={home}
      providers={false}
      usernames={false}
      onLanguage={onLanguage}
    >
      <Screen />
      <NewRecoveryCodes />
    </AccountsProvider>
  );
}

/** Shows the sign-in screen the auth state calls for, else the app. */
function Screen() {
  const auth = useQuery(authQuery);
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
  if (auth.isPending && !offline) return <Loading className="min-h-svh items-center" />;
  if (auth.isError || !auth.data) return <Failed offline={offline} retry={() => auth.refetch()} />;
  const { setupRequired, registrationOpen, mfa, user } = auth.data;
  // An emailed link works signed in too: it may be another account's, or the person's on a shared device.
  if (pathname === "/reset-password") return <ResetPassword />;
  if (pathname === "/verify-email") return <VerifyEmail />;
  if (pathname === "/invite") return <AcceptInvite />;
  if (!user) {
    if (setupRequired) return <Setup />;
    if (mfa?.length) return <SecondStep methods={mfa} />;
    if (pathname === "/link-account") return <LinkAccount />;
    if (pathname === "/forgot-password") return <ForgotPassword />;
    if (pathname === "/register" && registrationOpen) return <Register />;
    return <SignIn />;
  }
  if (signedOutPaths.includes(pathname)) return <Navigate to="/" replace />;
  return <InSpace />;
}

/** The app in the person's personal space: the money requests go to it. */
function InSpace() {
  const spaces = useQuery({ queryKey: ["spaces"], queryFn: api.spaces, staleTime: Infinity });
  if (spaces.isPending) return <Loading className="min-h-svh items-center" />;
  if (spaces.isError) return <Failed offline={false} retry={() => spaces.refetch()} />;
  // The first is the personal one; set before any page asks for money.
  setSpace(spaces.data[0].id);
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
