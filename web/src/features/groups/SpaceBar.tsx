import type { ReactNode } from "react";
import { Link } from "react-router";

import { TopBar } from "@/features/layout/TopBar";
import type { Group } from "@/lib/api";

/** The top bar of a shared space's own pages: the space, leading to its activity, then the page. */
export function SpaceBar({ group: g, page, actions }: { group?: Group; page: string; actions?: ReactNode }) {
  return <TopBar crumbs={[...(g ? [{ label: g.name, link: <Link to={`/spaces/${g.id}`} /> }] : []), { label: page }]} title={page} actions={actions} />;
}
