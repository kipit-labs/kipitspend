import { AccountPage, Setting, useUpdateMe } from "@kipit-labs/accounts";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { FloatingSelect } from "@kipit-labs/kipitidy/floating-select";
import { PageBody } from "@kipit-labs/kipitidy/top-bar";
import { ThemeSelect } from "@kipit-labs/kipitidy/theme-select";

import { accountPage } from "@/features/layout/TopBar";
import type { User } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { currencyOptions } from "@/lib/currencies";
import { errorMessage } from "@/lib/errors";

import { Methods } from "./Methods";

/** The browser's zones; the saved one too when the browser lacks it. */
const zones = (saved: string) => {
  const all = Intl.supportedValuesOf("timeZone");
  return saved && !all.includes(saved) ? [saved, ...all] : all;
};

/** Settings: the account (profile, language, password, passkeys, second factors, sessions, deletion) with
 * kipitspend's own settings in its profile, and the payment methods. */
export function Me() {
  const { t, i18n } = useTranslation();
  const me = useMe();
  const update = useUpdateMe<User>((err) => toast.error(t("errors.generic"), { description: errorMessage(err) }));
  return (
    <PageBody className={accountPage}>
      <AccountPage
        profile={
          <>
            <FloatingSelect
              label={t("settings.homeCurrency")}
              description={t("settings.homeCurrencyHint")}
              value={me.homeCurrency}
              options={currencyOptions(i18n.language)}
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
    </PageBody>
  );
}
