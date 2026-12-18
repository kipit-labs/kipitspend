import { AccountPage, Setting, useUpdateMe } from "@kipit-labs/accounts";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { FloatingSelect } from "@kipit-labs/kipitidy/floating-select";
import { ThemeSelect } from "@kipit-labs/kipitidy/theme-select";

import type { User } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { errorMessage } from "@/lib/errors";
import { CURRENCIES } from "@/lib/money";

import { Methods } from "./Methods";

/** The browser's zones; the saved one too when the browser lacks it. */
const zones = (saved: string) => {
  const all = Intl.supportedValuesOf("timeZone");
  return saved && !all.includes(saved) ? [saved, ...all] : all;
};

/** Settings: the account (profile, language, password, passkeys, second factors, sessions, deletion) with
 * kipitspend's own settings in its profile, and the payment methods. */
export function Me() {
  const { t } = useTranslation();
  const me = useMe();
  const update = useUpdateMe<User>((err) => toast.error(t("errors.generic"), { description: errorMessage(err) }));
  return (
    <AccountPage
      profile={
        <>
          <FloatingSelect
            label={t("settings.homeCurrency")}
            description={t("settings.homeCurrencyHint")}
            value={me.homeCurrency}
            options={CURRENCIES.map((c) => ({ value: c, label: c }))}
            onValueChange={(homeCurrency) => update.mutate({ homeCurrency })}
            disabled={update.isPending}
          />
          <FloatingSelect
            label={t("settings.timeZone")}
            value={me.timeZone}
            options={zones(me.timeZone).map((z) => ({ value: z, label: z.replaceAll("_", " ") }))}
            onValueChange={(timeZone) => update.mutate({ timeZone })}
            disabled={update.isPending}
          />
          <Setting label={t("settings.theme")}>
            <ThemeSelect size="sm" />
          </Setting>
        </>
      }
      aside={<Methods />}
    >
      <p className="text-sm text-muted-foreground">{t("settings.private")}</p>
    </AccountPage>
  );
}
