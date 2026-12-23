import { Navigate, Outlet, useLocation } from "react-router";
import { AdminGate, AuditLog } from "@kipit-labs/accounts";

import { isAdmin } from "@/lib/api";
import { useMe } from "@/lib/auth";

export { Invites as AdminInvites, Members as AdminMembers } from "@kipit-labs/accounts";

/** The security events, filtered by the page's query string. */
export function AdminAudit() {
  return <AuditLog search={useLocation().search} />;
}

/** The admin's pages: people, invites and the audit log. They need a second factor, passed within the last minutes. */
export function AdminLayout() {
  const me = useMe();
  if (!isAdmin(me)) return <Navigate to="/settings" replace />;
  return (
    <AdminGate>
      <Outlet />
    </AdminGate>
  );
}
