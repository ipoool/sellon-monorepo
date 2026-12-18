"use client";

import { useEffect, useId, useRef } from "react";
import {
  DndContext,
  KeyboardSensor,
  PointerSensor,
  TouchSensor,
  closestCenter,
  useSensor,
  useSensors,
  type DragEndEvent,
} from "@dnd-kit/core";
import {
  SortableContext,
  arrayMove,
  sortableKeyboardCoordinates,
  useSortable,
  verticalListSortingStrategy,
} from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { ChevronDown, Copy, GripVertical, Trash2 } from "lucide-react";

import { SECTION_META, type SalesSection } from "@/lib/sales-page";
import { cn } from "@/lib/utils";

import type { SPProduct } from "../types";
import { SectionForm } from "./section-form";

/** One-line summary so a collapsed section is recognisable in the list. */
function summary(s: SalesSection): string {
  switch (s.type) {
    case "hero":
      return s.headline;
    case "text":
    case "features":
    case "steps":
    case "testimonials":
    case "gallery":
    case "faq":
    case "countdown":
    case "order_form":
    case "cta":
    case "video":
      return s.title;
    case "image":
      return s.caption;
    case "offer":
      return s.headline || s.badge;
    case "product":
      return s.headline;
    case "spacer":
      return s.line ? "Dengan garis" : "";
  }
}

type Props = {
  sections: SalesSection[];
  products: SPProduct[];
  selectedId: string | null;
  onSelect: (id: string | null) => void;
  onChange: (sections: SalesSection[]) => void;
  onDuplicate: (id: string) => void;
  onRemove: (id: string) => void;
};

export function SortableSections({ sections, products, selectedId, onSelect, onChange, onDuplicate, onRemove }: Props) {
  // Pointer for mouse; Touch with a short press-and-hold so a seller can
  // still scroll the list with a finger on their phone; Keyboard so the
  // order can be changed without a pointer at all (space, arrows, space).
  // dnd-kit numbers its screen-reader ids with a module counter, which
  // differs between the server render and hydration; a React id does not.
  const dndId = useId();
  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 6 } }),
    useSensor(TouchSensor, { activationConstraint: { delay: 180, tolerance: 6 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  );

  function onDragEnd(e: DragEndEvent) {
    const { active, over } = e;
    if (!over || active.id === over.id) return;
    const from = sections.findIndex((s) => s.id === active.id);
    const to = sections.findIndex((s) => s.id === over.id);
    if (from < 0 || to < 0) return;
    onChange(arrayMove(sections, from, to));
  }

  return (
    <DndContext
      id={dndId}
      sensors={sensors}
      collisionDetection={closestCenter}
      onDragEnd={onDragEnd}
      accessibility={{
        screenReaderInstructions: {
          draggable: "Tekan spasi untuk mengangkat section, panah atas/bawah untuk memindahkan, spasi lagi untuk meletakkan.",
        },
      }}
    >
      <SortableContext items={sections.map((s) => s.id)} strategy={verticalListSortingStrategy}>
        <ul className="flex flex-col gap-2">
          {sections.map((s) => (
            <SortableItem
              key={s.id}
              section={s}
              products={products}
              open={selectedId === s.id}
              onToggle={() => onSelect(selectedId === s.id ? null : s.id)}
              onChange={(next) => onChange(sections.map((x) => (x.id === s.id ? next : x)))}
              onDuplicate={() => onDuplicate(s.id)}
              onRemove={() => onRemove(s.id)}
            />
          ))}
        </ul>
      </SortableContext>
    </DndContext>
  );
}

function SortableItem({
  section,
  products,
  open,
  onToggle,
  onChange,
  onDuplicate,
  onRemove,
}: {
  section: SalesSection;
  products: SPProduct[];
  open: boolean;
  onToggle: () => void;
  onChange: (s: SalesSection) => void;
  onDuplicate: () => void;
  onRemove: () => void;
}) {
  const { attributes, listeners, setNodeRef, setActivatorNodeRef, transform, transition, isDragging } = useSortable({
    id: section.id,
  });
  const meta = SECTION_META[section.type];
  const text = summary(section);

  // Selecting a section from the preview opens it here; bring it into view.
  const rowRef = useRef<HTMLLIElement | null>(null);
  useEffect(() => {
    if (open) rowRef.current?.scrollIntoView({ block: "nearest", behavior: "smooth" });
  }, [open]);

  return (
    <li
      ref={(el) => {
        setNodeRef(el);
        rowRef.current = el;
      }}
      style={{ transform: CSS.Transform.toString(transform), transition }}
      className={cn(
        "rounded-xl border bg-white",
        open ? "border-brand-500 shadow-card" : "border-neutral-200",
        isDragging && "relative z-10 opacity-90 shadow-popout",
      )}
    >
      <div className="flex items-center gap-1 p-1.5">
        <button
          ref={setActivatorNodeRef}
          type="button"
          aria-label={`Pindahkan ${meta.label}`}
          className="flex size-8 shrink-0 cursor-grab touch-none items-center justify-center rounded-lg text-neutral-400 hover:bg-neutral-100 hover:text-neutral-700 active:cursor-grabbing"
          {...attributes}
          {...listeners}
        >
          <GripVertical className="size-4" />
        </button>
        <button
          type="button"
          onClick={onToggle}
          aria-expanded={open}
          className="flex min-w-0 flex-1 items-center gap-2 rounded-lg px-1.5 py-1 text-left hover:bg-neutral-50"
        >
          <span className="min-w-0 flex-1">
            <span className="block text-sm font-semibold text-neutral-900">{meta.label}</span>
            {text && <span className="block truncate text-xs text-neutral-500">{text}</span>}
          </span>
          <ChevronDown className={cn("size-4 shrink-0 text-neutral-400 transition-transform", open && "rotate-180")} aria-hidden />
        </button>
        <button type="button" onClick={onDuplicate} aria-label={`Duplikat ${meta.label}`} className="flex size-8 items-center justify-center rounded-lg text-neutral-400 hover:bg-neutral-100 hover:text-neutral-700">
          <Copy className="size-3.5" />
        </button>
        <button type="button" onClick={onRemove} aria-label={`Hapus ${meta.label}`} className="flex size-8 items-center justify-center rounded-lg text-neutral-400 hover:bg-danger/10 hover:text-danger">
          <Trash2 className="size-3.5" />
        </button>
      </div>
      {open && (
        <div className="border-t border-neutral-100 p-3">
          <SectionForm section={section} products={products} onChange={onChange} />
        </div>
      )}
    </li>
  );
}
