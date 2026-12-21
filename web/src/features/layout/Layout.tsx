import { useSignOut } from "@kipit-labs/accounts";
import { ChartPie, FolderInput, List, LogOut, Repeat, Settings, ShieldCheck, Shapes, Target, UserRound } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Link, Outlet, useLocation } from "react-router";
import { toast } from "sonner";
import { AppShell, type AppShellGroup } from "@kipit-labs/kipitidy/app-shell";
import { DropdownMenuItem, DropdownMenuSeparator } from "@kipit-labs/kipitidy/dropdown-menu";
import { useSidebar } from "@kipit-labs/kipitidy/sidebar";
import { SidebarBrand } from "@kipit-labs/kipitidy/sidebar-brand";
import { SidebarUser } from "@kipit-labs/kipitidy/sidebar-user";

import { AddEntry } from "@/features/entries/AddEntry";
import { GroupSheet } from "@/features/groups/GroupSheet";
import { useCurrentSpace } from "@/features/groups/queries";
import { Switcher } from "@/features/groups/Switcher";
import { useStartup } from "@/features/recurring/useStartup";
import { isAdmin } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { errorMessage } from "@/lib/errors";
import { focusHeading } from "@/lib/focus";
import { useOnline } from "@/lib/online";
import { setTitle } from "@/lib/title";

/** Each nav entry of the space whose pages start with base ("" the personal one, /spaces/:id a shared one), with the
 * paths that are its pages; a path matches itself and what is under it, unless exact. `tab: false` entries sit under
 * More on phones. A shared space's activity is its ledger; importing is the personal space's alone, for now. */
const navOf = (base: string) => [
  {
    items: [
      base
        ? { href: `${base}/overview`, icon: ChartPie, label: "nav.overview", paths: [`${base}/overview`] }
        : { href: "/", icon: ChartPie, label: "nav.overview", paths: ["/"] },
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
 * Budgets, the rest under More, the space switcher at its top).
 */
export function Layout() {
  const { t } = useTranslation();
  const path = useLocation().pathname;
  const me = useMe();
  const online = useOnline();
  useStartup();
  const [adding, setAdding] = useState(false);
  const { base } = useCurrentSpace();
  const groups = navOf(base);
  const nav: AppShellGroup[] = groups.map((g) => ({
    items: g.items
      .filter((i) => i.href !== "/admin" || isAdmin(me))
      .map(({ paths, label, exact, ...i }) => ({
        ...i,
        label: t(label),
        current: path === i.href,
        active: under(path, paths, exact),
      })),
  }));
  // The page names the tab; a page swapped in takes the focus to its heading, as a page load would leave it at the
  // top, so screen readers say where they are and the keyboard starts there.
  const item = groups.flatMap((g) => g.items).find((i) => under(path, i.paths, "exact" in i && i.exact));
  useEffect(() => setTitle(item ? t(item.label) : ""), [item, t]);
  const main = useRef<HTMLDivElement>(null);
  const first = useRef(true);
  useEffect(() => {
    if (first.current) {
      first.current = false;
      return;
    }
    focusHeading(main.current);
  }, [path]);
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
      {/* Kept on screen so the change is read out; what the app showed stays, said to be maybe out of date. */}
      <p role="status" className="shrink-0 bg-muted text-center text-sm">
        {!online && <span className="block px-4 py-1.5">{t("errors.offlineStale")}</span>}
      </p>
      <div
        ref={main}
        className="flex-1 [&_h1]:outline-none"
      >
        <Outlet />
      </div>
      {/* The import's steps end with their own buttons, where this one would sit; a shared space adds to itself. */}
      {!under(path, ["/import"]) && !path.startsWith("/spaces/") && <AddEntry floating />}
      <GroupSheet open={adding} onOpenChange={setAdding} />
    </AppShell>
  );
}

/** Who is signed in, at the bottom of the sidebar: their account, and signing out. */
function UserMenu() {
  const { t } = useTranslation();
  const me = useMe();
  const { setOpenMobile } = useSidebar();
  const signOut = useSignOut((err) => toast.error(t("errors.generic"), { description: errorMessage(err) }));
  return (
    <SidebarUser person={me} detail={me.email} label={t("nav.user", { name: me.name })}>
      <DropdownMenuItem asChild onSelect={() => setOpenMobile(false)}>
        <Link to="/settings">
          <UserRound aria-hidden />
          {t("nav.account")}
        </Link>
      </DropdownMenuItem>
      <DropdownMenuSeparator />
      <DropdownMenuItem variant="destructive" onSelect={() => signOut.mutate()}>
        <LogOut aria-hidden />
        {t("nav.signOut")}
      </DropdownMenuItem>
    </SidebarUser>
  );
}
