import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { FloatingSelect } from "@kipit-labs/kipitidy/floating-select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@kipit-labs/kipitidy/table";

import type { ImportRow } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { SEPARATORS, type Separator } from "@/lib/csv";
import { dateFormatsOf, DATE_FORMATS, type DateFormat } from "@/lib/dates";
import { digits } from "@/lib/money";

import { cut, fitMapping, mappingProblem, readRows, ROLES, type CsvFile, type Mapping, type Role } from "./mapping";

const separatorKey: Record<Separator, string> = { ",": "comma", ";": "semicolon", "\t": "tab" };

/** The first rows with a select per column, the separator and decimal mark as found and changeable, the date format
 * asked when the dates read both day-first and month-first. */
export function Columns({
  file: start,
  mapping: first,
  onBack,
  onNext,
}: {
  file: CsvFile;
  mapping: Mapping;
  onBack: () => void;
  onNext: (file: CsvFile, mapping: Mapping, rows: ImportRow[]) => void;
}) {
  const { t } = useTranslation();
  const home = useMe().homeCurrency;
  const [file, setFile] = useState(start);
  const [m, setM] = useState(first);
  const [problem, setProblem] = useState("");
  const dateAt = m.columns.indexOf("date");
  const formats = dateAt < 0 ? [] : dateFormatsOf(file.data.map((r) => r[dateAt] ?? ""));
  const columns = file.header.map((_, i) => m.columns[i] ?? "ignore");

  const next = () => {
    const missing = mappingProblem(columns);
    if (missing) return setProblem(t(`import.${missing}`));
    const read = readRows(file.data, { ...m, columns }, digits(home));
    if ("rows" in read) return onNext(file, { ...m, columns }, read.rows);
    setProblem(t("import.badCell", { line: read.row + 1, field: t(`import.roles.${read.field}`) }));
  };
  const setRole = (i: number, role: Role) => {
    // One column per role but notes: the column that had it lets go.
    const cs = columns.map((r, j) => (j === i ? role : r === role && role !== "note" ? "ignore" : r));
    setM(fitMapping({ ...m, columns: cs }, file.data));
    setProblem("");
  };

  return (
    <section aria-labelledby="columns" className="space-y-4">
      <h2 id="columns" className="font-heading text-lg font-semibold">
        {t("import.columns")}
      </h2>
      <div className="grid gap-3 sm:grid-cols-3">
        <FloatingSelect
          label={t("import.separator")}
          value={m.separator}
          options={SEPARATORS.map((s) => ({ value: s, label: t(`import.separators.${separatorKey[s]}`) }))}
          onValueChange={(v) => {
            const f = cut(file.text, v as Separator);
            setFile(f);
            setM(fitMapping({ ...m, separator: v as Separator, columns: f.header.map((_, i) => columns[i] ?? "ignore") }, f.data));
          }}
        />
        <FloatingSelect
          label={t("import.decimal")}
          value={m.decimal}
          options={[
            { value: ".", label: t("import.decimals.dot") },
            { value: ",", label: t("import.decimals.comma") },
          ]}
          onValueChange={(v) => setM({ ...m, decimal: v as "." | "," })}
        />
        {formats.length > 1 && (
          <FloatingSelect
            label={t("import.dateFormat")}
            value={m.dateFormat}
            options={DATE_FORMATS.filter((f) => formats.includes(f)).map((f) => ({ value: f, label: t(`import.dateFormats.${f}`) }))}
            onValueChange={(v) => setM({ ...m, dateFormat: v as DateFormat })}
          />
        )}
      </div>
      <div className="overflow-x-auto rounded-xl border bg-card">
        <Table>
          <TableHeader>
            <TableRow>
              {file.header.map((h, i) => (
                <TableHead key={i} className="min-w-40 py-2 align-top">
                  <FloatingSelect
                    label={h || t("import.column", { n: i + 1 })}
                    value={columns[i]}
                    options={ROLES.map((r) => ({ value: r, label: t(`import.roles.${r}`) }))}
                    onValueChange={(v) => setRole(i, v as Role)}
                  />
                </TableHead>
              ))}
            </TableRow>
          </TableHeader>
          <TableBody>
            {file.data.slice(0, 5).map((r, n) => (
              <TableRow key={n}>
                {file.header.map((_, i) => (
                  <TableCell key={i} className="max-w-60 truncate">
                    {r[i]}
                  </TableCell>
                ))}
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
      {problem && (
        <p role="alert" className="text-sm text-destructive">
          {problem}
        </p>
      )}
      <div className="flex justify-end gap-2">
        <Button variant="outline" onClick={onBack}>
          {t("import.back")}
        </Button>
        <Button onClick={next}>{t("import.next")}</Button>
      </div>
    </section>
  );
}
