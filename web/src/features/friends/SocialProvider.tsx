import { useQueryClient } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { useNavigate } from "react-router";
import { SocialProvider as Provider } from "@kipit-labs/social";

import { fetcher } from "@/lib/api";
import { useMe } from "@/lib/auth";

import { friendPath } from "./link";

/** The shared friends UI on kipitspend's routes and session. */
export function SocialProvider({ children }: { children: ReactNode }) {
  const navigate = useNavigate();
  const qc = useQueryClient();
  return (
    <Provider
      apiBase="/api/social"
      appName="kipitspend"
      href={(person) => friendPath(person.id)}
      viewerId={useMe().id}
      navigate={(href) => void navigate(href)}
      onChange={() => void qc.invalidateQueries({ queryKey: ["people"] })} // who can be added to a space
      fetcher={fetcher}
    >
      {children}
    </Provider>
  );
}
