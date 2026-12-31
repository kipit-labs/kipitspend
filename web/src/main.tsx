import { MutationCache, QueryCache, QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { ThemeProvider } from "next-themes";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { createBrowserRouter, Navigate, RouterProvider } from "react-router";
import { toast } from "sonner";
import { noteStepUp } from "@kipit-labs/accounts";
import { setPageTitle } from "@kipit-labs/kipitidy/page-title";
import { Toaster } from "@kipit-labs/kipitidy/sonner";
import { TooltipProvider } from "@kipit-labs/kipitidy/tooltip";
import { listenForInstall } from "@kipit-labs/kipitidy/use-install";

import "./index.css";
import i18n from "./i18n";
import { App } from "./App";
import { ApiError, queryKeyHash } from "./lib/api";
import { errorMessage } from "./lib/errors";
import { keep } from "./lib/kept";
import { AdminAudit, AdminLayout, AdminMembers } from "./features/admin/Admin";
import { Budgets } from "./features/budgets/Budgets";
import { Categories } from "./features/categories/Categories";
import { Activity } from "./features/entries/Activity";
import { Friends } from "./features/friends/Friends";
import { Group } from "./features/groups/Group";
import { SharedGroup } from "./features/groups/SharedGroup";
import { SpaceMembers } from "./features/groups/SpaceMembers";
import { SpaceSettings } from "./features/groups/SpaceSettings";
import { Import } from "./features/imports/Import";
import { Recurring } from "./features/recurring/Recurring";
import { Schedule } from "./features/recurring/Schedule";
import { Theme } from "./features/layout/Theme";
import { Me } from "./features/me/Me";
import { Overview } from "./features/overview/Overview";
import { Year } from "./features/overview/Year";

// A 401 anywhere means the session (or the sign-in waiting for its second step) is gone: re-check auth to show the
// sign-in; so does an entry another account typed. An admin action asking for a fresh second factor turns the admin pages to asking for one.
const onError = (err: Error) => {
  if (err instanceof ApiError && (err.status === 401 || err.code === "other_account")) void queryClient.invalidateQueries({ queryKey: ["auth"] });
  noteStepUp(queryClient, err);
};
declare module "@tanstack/react-query" {
  interface Register {
    // error: the toast title when the mutation fails. false when the caller shows the error itself.
    mutationMeta: { error?: string | false };
  }
}

const queryClient: QueryClient = new QueryClient({
  queryCache: new QueryCache({ onError }),
  mutationCache: new MutationCache({
    onError: (err, _vars, _ctx, mutation) => {
      onError(err);
      const title = mutation.meta?.error;
      if (title !== false) toast.error(title ?? i18n.t("errors.generic"), { description: errorMessage(err) });
    },
  }),
  defaultOptions: {
    queries: { retry: (n, err) => !(err instanceof ApiError && err.status < 500) && n < 2, queryKeyHashFn: queryKeyHash },
  },
});

keep(queryClient); // to add entries when opened offline

const router = createBrowserRouter([
  // A group's share link: read signed out, outside the app.
  { path: "/s/:token", element: <SharedGroup /> },
  {
    path: "/",
    element: <App />,
    children: [
      { index: true, element: <Overview /> },
      { path: "activity", element: <Activity /> },
      { path: "year", element: <Year /> },
      { path: "budgets", element: <Budgets /> },
      // A shared space: its ledger is its activity; its other pages are the personal ones'.
      { path: "spaces/:space", element: <Group /> },
      { path: "spaces/:space/overview", element: <Overview /> },
      { path: "spaces/:space/year", element: <Year /> },
      { path: "spaces/:space/budgets", element: <Budgets /> },
      { path: "spaces/:space/recurring", element: <Recurring /> },
      { path: "spaces/:space/recurring/:id", element: <Schedule /> },
      { path: "spaces/:space/categories", element: <Categories /> },
      { path: "spaces/:space/members", element: <SpaceMembers /> },
      { path: "spaces/:space/settings", element: <SpaceSettings /> },
      { path: "recurring", element: <Recurring /> },
      { path: "recurring/:id", element: <Schedule /> },
      { path: "categories", element: <Categories /> },
      { path: "friends/:person?", element: <Friends /> },
      { path: "import", element: <Import /> },
      { path: "settings", element: <Me /> },
      {
        path: "admin",
        element: <AdminLayout />,
        children: [
          { index: true, element: <AdminMembers /> },
          { path: "invites", element: <Navigate to="/admin" replace /> },
          { path: "audit", element: <AdminAudit /> },
        ],
      },
      { path: "*", element: <Navigate to="/" replace /> },
    ],
  },
], { basename: import.meta.env.BASE_URL.replace(/\/$/, "") || undefined }); // the demo's is a folder

setPageTitle({ app: "kipitspend" });

// Whoever hid kipitspend's own install card, from before the kit's, doesn't see the kit's either.
try {
  if (localStorage.getItem("kipitspend.install-dismissed")) localStorage.setItem("kipitidy.install-dismissed", "1");
} catch {
  // Storage blocked: nothing was kept.
}
listenForInstall(); // the browser's install prompt can come before the card mounts

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <ThemeProvider attribute="class" defaultTheme="system" enableSystem disableTransitionOnChange>
      <QueryClientProvider client={queryClient}>
        <Theme />
        <TooltipProvider>
          <RouterProvider router={router} />
          <Toaster position="top-center" />
        </TooltipProvider>
      </QueryClientProvider>
    </ThemeProvider>
  </StrictMode>,
);

// Keeps the app shell for opening with no signal (public/sw.js); the demo has its own.
if (import.meta.env.PROD && import.meta.env.MODE !== "demo" && "serviceWorker" in navigator) navigator.serviceWorker.register("/sw.js").catch(() => {});
