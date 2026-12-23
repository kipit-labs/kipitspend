import { useQuery } from "@tanstack/react-query";
import { socialKeys, type Connections } from "@kipit-labs/social";

import { fetcher } from "@/lib/api";
import { useFriendsOn } from "@/lib/auth";

/** How many friend requests wait for the person; none is asked for with no friends to make, as useConnections would. */
export const useRequests = () =>
  useQuery({
    queryKey: socialKeys.connections(),
    queryFn: () => fetcher<Connections>("/api/social/connections", {}),
    enabled: useFriendsOn(),
  }).data?.incoming.length ?? 0;
