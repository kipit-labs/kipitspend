import { useSignOut } from "@kipit-labs/accounts";
import { ChartPie, FolderInput, List, LogOut, Repeat, Settings, ShieldCheck, Shapes, Target, UserRound, Users } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Link, Outlet, ScrollRestoration, useLocation } from "react-router";
import { toast } from "sonner";
import { ConfirmDialog } from "@kipit-labs/kipitidy/confirm-dialog";
import { AppShell, type AppShellGroup } from "@kipit-labs/kipitidy/app-shell";
import { DropdownMenuItem, DropdownMenuSeparator } from "@kipit-labs/kipitidy/dropdown-menu";
import { usePageFocus } from "@kipit-labs/kipitidy/page-focus";
import { usePageTitle } from "@kipit-labs/kipitidy/page-title";
import { useSidebar } from "@kipit-labs/kipitidy/sidebar";
import { SidebarBrand } from "@kipit-labs/kipitidy/sidebar-brand";
import { SidebarUser } from "@kipit-labs/kipitidy/sidebar-user";

import { DemoBanner } from "@/demo/DemoBanner";
import { AddEntry } from "@/features/entries/AddEntry";
import { useSendWaiting, useWaiting } from "@/features/entries/outbox";
import { useCategories, useCategoryRules, useMethods } from "@/features/entries/queries";
import { Waiting } from "@/features/entries/Waiting";
import { useRequests } from "@/features/friends/requests";
import { SocialProvider } from "@/features/friends/SocialProvider";
import { GroupSheet } from "@/features/groups/GroupSheet";
import { useCurrentSpace, useGroup, useGroupCategories, useGroupRules } from "@/features/groups/queries";
import { Switcher } from "@/features/groups/Switcher";
import { useStartup } from "@/features/recurring/useStartup";
import { isAdmin, pictureOf } from "@/lib/api";
import { useFriendsOn, useMe } from "@/lib/auth";
import { errorMessage } from "@/lib/errors";
import { useOnline } from "@/lib/online";

/** Each nav entry of the space whose pages start with base ("" the personal one, /spaces/:id a shared one), with the
 * paths that are its pages; a path matches itself and what is under it, unless exact. `tab: false` entries sit under
 * More on phones. A shared space's activity is its ledger; importing is the personal space's alone, for now. Friends,
 * when connected to kipitid, is a tab too: its count of requests would not show under More. */
const navOf = (base: string, friends: boolean) => [
  {
    items: [
      base
        ? { href: `${base}/overview`, icon: ChartPie, label: "nav.overview", paths: [`${base}/overview`, `${base}/year`] }
        : { href: "/", icon: ChartPie, label: "nav.overview", paths: ["/", "/year"] },
      base
        ? { href: base, icon: List, label: "nav.activity", paths: [base], exact: true }
        : { href: "/activity", icon: List, label: "nav.activity", paths: ["/activity"] },
      { href: `${base}/budgets`, icon: Target, label: "nav.budgets", paths: [`${base}/budgets`] },
      { href: `${base}/recurring`, icon: Repeat, label: "nav.recurring", paths: [`${base}/recurring`], tab: false },
      { href: `${base}/categories`, icon: Shapes, label: "nav.categories", paths: [`${base}/categories`], tab: false },
    ],
  },
  {
    items: [
      ...(friends ? [{ href: "/friends", icon: Users, label: "nav.friends", paths: ["/friends"] }] : []),
      ...(base ? [] : [{ href: "/import", icon: FolderInput, label: "nav.import", paths: ["/import"], tab: false }]),
      { href: "/settings", icon: Settings, label: "nav.settings", paths: ["/settings"], tab: false },
      { href: "/admin", icon: ShieldCheck, label: "nav.admin", paths: ["/admin"], tab: false },
    ],
  },
];

const under = (path: string, paths: string[], exact?: boolean) =>
  paths.some((p) => path === p || (!exact && p !== "/" && path.startsWith(p + "/")));

/**
 * The signed-in app: an icon rail from md, a full sidebar from lg, a bottom tab bar on phones (Overview, Activity,
 * Budgets, Friends, the rest under More, the space switcher at its top).
 */
export function Layout() {
  const { t } = useTranslation();
  const path = useLocation().pathname;
  const me = useMe();
  const online = useOnline();
  useStartup();
  useSendWaiting();
  // Loaded on every page, for an entry added once offline.
  useCategories();
  useMethods();
  const [adding, setAdding] = useState(false);
  const { base, space, shared } = useCurrentSpace();
  useCategoryRules(space?.id);
  const groups = navOf(base, useFriendsOn());
  const requests = useRequests();
  const nav: AppShellGroup[] = groups.map((g) => ({
    items: g.items
      .filter((i) => i.href !== "/admin" || isAdmin(me))
      .map(({ paths, label, exact, ...i }) => ({
        ...i,
        label: t(label),
        current: path === i.href,
        active: under(path, paths, exact),
        ...(i.href === "/friends" && requests > 0 && { badge: requests, badgeLabel: t("friends.requests", { count: requests }) }),
      })),
  }));
  const item = groups.flatMap((g) => g.items).find((i) => under(path, i.paths, "exact" in i && i.exact));
  usePageTitle(item ? t(item.label) : "");
  usePageFocus(path);
  return (
    <AppShell
      nav={nav}
      moreLabel={t("nav.more")}
      navLabel={t("nav.main")}
      skipLabel={t("nav.skip")}
      collapse="md"
      // Link, not NavLink: the shell sets aria-current itself, from `current` and `active`.
      renderLink={(item, children) => <Link to={item.href}>{children}</Link>}
      header={
        <>
          <SidebarBrand
            logo={<img src="/icon.svg" alt="" className="rounded-[27%] dark:ring-1 dark:ring-white/25" />}
            name="kipitspend"
            version={__APP_VERSION__}
          />
          <Switcher onNew={() => setAdding(true)} />
        </>
      }
      footer={<UserMenu />}
    >
      {import.meta.env.MODE === "demo" && <DemoBanner />}
      {/* Kept on screen so the change is read out; what the app showed stays, said to be maybe out of date. */}
      <p role="status" className="shrink-0 bg-muted text-center text-sm">
        {!online && <span className="block px-4 py-1.5">{t("errors.offlineStale")}</span>}
      </p>
      {shared && space && <ForOffline group={space.id} />}
      <div className="px-4 pt-4 empty:hidden">
        <Waiting space={space?.id} />
      </div>
      <div className="flex-1">
        <SocialProvider>
          <Outlet />
        </SocialProvider>
      </div>
      {/* A link opens its page at the top; back and forward, where it was left. */}
      <ScrollRestoration />
      {/* The import's steps and one's link on Friends end with their own buttons, where this one would sit; a shared
          space adds to itself. */}
      {!under(path, ["/import", "/friends"]) && !path.startsWith("/spaces/") && <AddEntry floating />}
      <GroupSheet open={adding} onOpenChange={setAdding} />
    </AppShell>
  );
}

/** Loads what the form of a shared space's entry needs, whatever its page. */
function ForOffline({ group }: { group: string }) {
  useGroup(group);
  useGroupCategories(group);
  useGroupRules(group);
  return null;
}

/** Who is signed in, at the bottom of the sidebar: their account, and signing out. */
function UserMenu() {
  const { t } = useTranslation();
  const me = useMe();
  const { setOpenMobile } = useSidebar();
  const signOut = useSignOut((err) => toast.error(t("errors.generic"), { description: errorMessage(err) }));
  const waiting = useWaiting(me.id).length;
  const [asking, setAsking] = useState(false);
  return (
    <>
      <SidebarUser person={me} src={pictureOf(me)} detail={me.email} label={t("nav.user", { name: me.name })}>
        <DropdownMenuItem asChild onSelect={() => setOpenMobile(false)}>
          <Link to="/settings">
            <UserRound aria-hidden />
            {t("nav.account")}
          </Link>
        </DropdownMenuItem>
        <DropdownMenuSeparator />
        <DropdownMenuItem variant="destructive" onSelect={() => (waiting ? setAsking(true) : signOut.mutate())}>
          <LogOut aria-hidden />
          {t("nav.signOut")}
        </DropdownMenuItem>
      </SidebarUser>
      <ConfirmDialog
        open={asking}
        onOpenChange={setAsking}
        title={t("waiting.signOutTitle", { count: waiting })}
        description={t("waiting.signOut")}
        confirmLabel={t("nav.signOut")}
        cancelLabel={t("waiting.cancel")}
        onConfirm={() => signOut.mutate()}
      />
    </>
  );
}
