// The website's demo: the app and its server, both in this tab (@kipit-labs/kipitidy/demo-page). Reloading starts it over.
import { accountsNamespace } from "@kipit-labs/accounts";
import { giveFiles, startDemo, takeLanguage } from "@kipit-labs/kipitidy/demo-page";

import i18n, { isLanguage, languages, setLanguage } from "@/i18n";

import { seed } from "./seed";

const lang = takeLanguage();
if (isLanguage(lang)) setLanguage(lang);

await startDemo({
  worker: () => new Worker(new URL("./server.ts", import.meta.url), { type: "module" }),
  base: import.meta.env.BASE_URL,
  texts: {
    starting: i18n.t("demo.starting"),
    unsupported: i18n.t("demo.unsupported"),
    stuck: i18n.t("demo.stuck"),
    failed: (error) => i18n.t("demo.failed", { error }),
  },
  prepare: async (_server, progress) => {
    for (const l of languages) i18n.addResourceBundle(l, accountsNamespace, { passkeys: { unavailable: i18n.getResource(l, "translation", "demo.noPasskey") } }, true, true);
    // Another visit's: its space and entries are gone.
    for (const key of ["space", "kipitspend.kept", "kipitspend.waiting"]) localStorage.removeItem(key);
    giveFiles();
    progress(0.5);
    await seed();
  },
  open: () => import("../main"),
});
