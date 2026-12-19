import type { ComponentProps } from "react";
import { useTranslation } from "react-i18next";
import { TopBar as KitTopBar } from "@kipit-labs/kipitidy/top-bar";

/** The kit's top bar with the app's sidebar button: from md only, phones have the tab bar. */
export function TopBar(props: ComponentProps<typeof KitTopBar>) {
  const { t } = useTranslation();
  return <KitTopBar trigger="md" triggerLabel={t("nav.sidebar")} {...props} />;
}

/** The accounts package's pages have their own title, no top bar: the body clears the notch itself. */
export const accountPage = "pt-[max(1.5rem,env(safe-area-inset-top))]";
