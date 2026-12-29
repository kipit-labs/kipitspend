import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { SortableList } from "@kipit-labs/kipitidy/sortable-list";

/** A list reordered by dragging a row's handle (or Space and the arrows). */
export function Sorted<T extends { id: string }>({
  items,
  name,
  label,
  onReorder,
  children,
}: {
  items: T[];
  /** What a row is called, read out as it moves. */
  name: (item: T) => string;
  label: string;
  onReorder: (ids: string[]) => void;
  children: (item: T) => ReactNode;
}) {
  const { t } = useTranslation();
  return (
    <SortableList
      items={items}
      getId={(x) => x.id}
      itemLabel={name}
      onReorder={onReorder}
      label={label}
      handleLabel={(name) => t("categories.move", { name })}
      messages={{
        instructions: t("sortable.instructions"),
        picked: (name, position, total) => t("sortable.picked", { name, position, total }),
        moved: (name, position, total) => t("sortable.moved", { name, position, total }),
        dropped: (name, position, total) => t("sortable.dropped", { name, position, total }),
        cancelled: (name) => t("sortable.cancelled", { name }),
      }}
      className="divide-y rounded-xl border bg-card"
      itemClassName="first:rounded-t-xl last:rounded-b-xl"
      renderItem={(x, handle) => (
        <div className="flex items-center gap-3 p-3">
          {handle}
          {children(x)}
        </div>
      )}
    />
  );
}
