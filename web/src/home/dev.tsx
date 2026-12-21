import { createRoot } from "react-dom/client";

import i18n, { type Language } from "@/i18n";

import { HomePage } from "./HomePage";

createRoot(document.getElementById("home")!).render(<HomePage lang={i18n.language as Language} open />);
