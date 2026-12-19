import { useQueryClient } from "@tanstack/react-query";
import { CircleCheck, Download } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { Button } from "@kipit-labs/kipitidy/button";
import { EmptyState } from "@kipit-labs/kipitidy/empty-state";
import { FilePicker } from "@kipit-labs/kipitidy/file-picker";
import { PageBody } from "@kipit-labs/kipitidy/top-bar";

import { TopBar } from "@/features/layout/TopBar";
import { refreshEntries } from "@/features/entries/queries";
import { api, type ImportRow } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { detectSeparator } from "@/lib/csv";
import { errorMessage } from "@/lib/errors";
import { digits } from "@/lib/money";

import { Check } from "./Check";
import { Columns } from "./Columns";
import { cut, guessMapping, headerKey, readRows, type CsvFile, type Mapping } from "./mapping";

/** At most this many rows a file, as the API takes. */
const MAX_ROWS = 5000;

type Step =
  | { step: "file"; problem?: string }
  | { step: "columns"; file: CsvFile; mapping: Mapping }
  | { step: "check"; file: CsvFile; mapping: Mapping; rows: ImportRow[] }
  | { step: "done"; imported: number; skipped: number };

/** Export: one button. Import: a file, its columns (skipped when the same header was mapped before), then each row
 * checked before anything is stored. */
export function Import() {
  const { t } = useTranslation();
  const home = useMe().homeCurrency;
  const qc = useQueryClient();
  const [state, setState] = useState<Step>({ step: "file" });

  const open = async (files: File[]) => {
    const f = files[0];
    if (!f) return;
    const text = await f.text();
    let file = cut(text, detectSeparator(text));
    if (file.data.length === 0) return setState({ step: "file", problem: t("import.emptyFile") });
    if (file.data.length > MAX_ROWS) return setState({ step: "file", problem: t("errors.too_many_rows") });
    let saved: Mapping | null = null;
    try {
      saved = await api.importMapping<Mapping>(headerKey(file.header));
    } catch (err) {
      return setState({ step: "file", problem: errorMessage(err) });
    }
    if (saved?.columns.length === file.header.length) {
      if (saved.separator !== detectSeparator(text)) file = cut(text, saved.separator);
      const rows = readRows(file.data, saved, digits(home));
      if ("rows" in rows) return setState({ step: "check", file, mapping: saved, rows: rows.rows });
    }
    setState({ step: "columns", file, mapping: saved ?? guessMapping(file.header, file.data, detectSeparator(text)) });
  };

  return (
    <>
      <TopBar
        crumbs={[{ label: t("nav.import") }]}
        actions={
          <Button variant="outline" asChild>
            <a href={api.exportUrl()} download>
              <Download />
              {t("import.export")}
            </a>
          </Button>
        }
      />
      <PageBody>
        {state.step === "file" && (
          <div className="space-y-2">
            <FilePicker
              title={t("import.drop")}
              hint={t("import.hint", { currency: home })}
              buttonLabel={t("import.choose")}
              accept=".csv,.txt,text/csv"
              onFiles={(fs) => void open(fs)}
            />
            {state.problem && (
              <p role="alert" className="text-sm text-destructive">
                {state.problem}
              </p>
            )}
          </div>
        )}
        {state.step === "columns" && (
          <Columns
            file={state.file}
            mapping={state.mapping}
            onBack={() => setState({ step: "file" })}
            onNext={(file, mapping, rows) => setState({ step: "check", file, mapping, rows })}
          />
        )}
        {state.step === "check" && (
          <Check
            rows={state.rows}
            onBack={() => setState({ step: "columns", file: state.file, mapping: state.mapping })}
            onImport={(rows) =>
              api.importRows(rows, headerKey(state.file.header), state.mapping).then((done) => {
                refreshEntries(qc);
                setState({ step: "done", ...done });
              })
            }
          />
        )}
        {state.step === "done" && (
          <div role="status">
            <EmptyState
            icon={CircleCheck}
            title={t("import.done", { count: state.imported })}
            description={t("import.skipped", { count: state.skipped })}
            action={
              <div className="flex flex-wrap justify-center gap-2">
                <Button asChild>
                  <Link to="/activity">{t("import.seeActivity")}</Link>
                </Button>
                <Button variant="outline" onClick={() => setState({ step: "file" })}>
                  {t("import.another")}
                </Button>
              </div>
            }
            />
          </div>
        )}
      </PageBody>
    </>
  );
}
