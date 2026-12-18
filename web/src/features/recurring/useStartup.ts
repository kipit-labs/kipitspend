import { useQueryClient } from "@tanstack/react-query";
import { useEffect } from "react";

import { refreshEntries } from "@/features/entries/queries";
import { api } from "@/lib/api";
import { authQuery, useMe } from "@/lib/auth";

/** On opening the app: tells the server the browser's time zone the first time, then has it make the recurring
 * entries due by today in it, and shows them. */
export function useStartup() {
  const qc = useQueryClient();
  const { id, timeZone } = useMe();
  useEffect(() => {
    const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;
    // Offline or failing: the hourly job makes them all the same.
    if (!timeZone && zone) {
      // Told, the account changes: this runs again, then makes the entries.
      api.setTimeZone(zone).then(() => qc.invalidateQueries({ queryKey: authQuery.queryKey }), () => {});
      return;
    }
    api.runRecurring().then(({ made }) => made > 0 && refreshEntries(qc), () => {});
  }, [id, timeZone, qc]);
}
