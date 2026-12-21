import { renderToStaticMarkup } from "react-dom/server";

import { type Language, languages } from "@/i18n";

import { HomePage } from "./HomePage";

export { languages };

export const render = (lang: Language, open: boolean) => renderToStaticMarkup(<HomePage lang={lang} open={open} />);
