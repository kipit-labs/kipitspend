import { InstallCard } from "@/features/pwa/InstallCard";
import { Soon } from "@/features/layout/Soon";

/** Home: the month's figures (phase 2 builds them), under the card offering to install the app. */
export function Overview() {
  return (
    <>
      <InstallCard />
      <Soon title="nav.overview" />
    </>
  );
}
