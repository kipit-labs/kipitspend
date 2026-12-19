import { useQuery } from "@tanstack/react-query";
import { Link2Off } from "lucide-react";
import { createElement, useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { useParams } from "react-router";
import { EmptyState } from "@kipit-labs/kipitidy/empty-state";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { PageBody, TopBar } from "@kipit-labs/kipitidy/top-bar";

import { MonthPicker, Segmented } from "@/features/entries/parts";
import { api, ApiError } from "@/lib/api";
import { thisMonth } from "@/lib/dates";
import { setTitle } from "@/lib/title";

import { Activity } from "./Group";
import { Members } from "./Members";
import { kindIcon } from "./queries";
import { RuleText } from "./Rules";

/** A group read through a share link, signed out: its money and members, read-only, until the link expires. */
export function SharedGroup() {
  const { t, i18n } = useTranslation();
  const token = useParams().token!;
  const [month, setMonth] = useState(thisMonth);
  // Whether the group is month by month comes with its first answer; until then, this month.
  const [monthly, setMonthly] = useState(true);
  const asked = monthly ? month : "";
  const shared = useQuery({ queryKey: ["shared", token, asked], queryFn: () => api.shared(token, asked), placeholderData: (prev) => prev, retry: (n, err) => !(err instanceof ApiError) && n < 2 });
  const [tab, setTab] = useState<"activity" | "members">("activity");
  const name = shared.data?.group.name;
  // Adjusted while rendering: the answer for this month says the group isn't month by month.
  if (monthly && shared.data?.group.monthly === false) setMonthly(false);
  useEffect(() => {
    if (name) setTitle(name);
  }, [name]);

  if (shared.isPending) return <Loading className="min-h-svh items-center" />;
  if (!shared.data)
    return (
      <main className="grid min-h-svh place-items-center p-4">
        <EmptyState icon={Link2Off} title={t("shared.gone")} description={t("shared.goneHint")} />
      </main>
    );
  const { group: g, entries, summary, categories, rules, expiresAt } = shared.data;
  const until = new Intl.DateTimeFormat(i18n.language, { dateStyle: "long" }).format(new Date(expiresAt));
  return (
    <main>
      <TopBar
        trigger={false}
        crumbs={[
          {
            label: (
              <>
                {createElement(kindIcon[g.kind], { className: "size-4 shrink-0 text-muted-foreground", "aria-hidden": true })}
                <span className="truncate">{g.name}</span>
              </>
            ),
          },
        ]}
        title={g.name}
      />
      <PageBody className="max-w-5xl">
        <p className="text-sm text-muted-foreground">{t("shared.until", { date: until })}</p>
        {rules.length > 0 && (
          <ul aria-label={t("rules.title")} className="space-y-1 text-sm text-muted-foreground">
            {rules.map((r) => (
              <li key={r.id}>
                <span className="font-medium text-foreground">{r.name}</span> · <RuleText brackets={r.brackets} currency={g.currency} />
              </li>
            ))}
          </ul>
        )}
        <div className="flex flex-wrap items-center gap-3">
          {g.monthly && <MonthPicker month={month} onChange={setMonth} />}
          <Segmented
            label={t("groups.view")}
            value={tab}
            options={(["activity", "members"] as const).map((v) => ({ value: v, label: t(`groups.tabs.${v}`) }))}
            onChange={setTab}
          />
        </div>
        {tab === "activity" ? (
          <Activity group={g} entries={entries} summary={summary} categories={categories} rules={rules} />
        ) : (
          <Members group={g} summary={summary} month={g.monthly ? month : undefined} entries={entries.length} />
        )}
      </PageBody>
    </main>
  );
}
