import { Navigate, Outlet } from "react-router";
import { AdminGate } from "@kipit-labs/accounts";
import { PageBody } from "@kipit-labs/kipitidy/top-bar";

import { accountPage } from "@/features/layout/TopBar";
import { isAdmin } from "@/lib/api";
import { useMe } from "@/lib/auth";

export { Invites as AdminInvites, Members as AdminMembers } from "@kipit-labs/accounts";

/** The admin's pages: people and invites. They need a second factor, passed within the last minutes. */
export function AdminLayout() {
  const me = useMe();
  if (!isAdmin(me)) return <Navigate to="/settings" replace />;
  return (
    <PageBody className={accountPage}>
      <AdminGate>
        <Outlet />
      </AdminGate>
    </PageBody>
  );
}
