"use client";

import { useState } from "react";
import { ChevronLeft, ChevronRight } from "lucide-react";

import { formatDay } from "@/lib/preorder";
import { cn } from "@/lib/utils";

const WEEKDAYS = ["Sen", "Sel", "Rab", "Kam", "Jum", "Sab", "Min"];

/** Every day of a "YYYY-MM" month, plus the blanks before it (Monday first). */
function monthGrid(month: string): { blanks: number; days: string[] } {
  const [y, m] = month.split("-").map(Number);
  const first = new Date(Date.UTC(y, m - 1, 1));
  const count = new Date(Date.UTC(y, m, 0)).getUTCDate();
  return {
    blanks: (first.getUTCDay() + 6) % 7,
    days: Array.from(
      { length: count },
      (_, i) => `${month}-${String(i + 1).padStart(2, "0")}`,
    ),
  };
}

/**
 * Month calendar where only the days the store ships are selectable. A
 * native date input cannot grey out closed days, so the buyer would only
 * learn about them from an error.
 */
export function DeliveryDatePicker({
  dates,
  value,
  onChange,
}: {
  /** Selectable days, YYYY-MM-DD, ascending, never empty. */
  dates: readonly string[];
  value: string;
  onChange: (day: string) => void;
}) {
  const months = [...new Set(dates.map((d) => d.slice(0, 7)))];
  const [shown, setShown] = useState((value || dates[0]).slice(0, 7));
  const index = Math.max(0, months.indexOf(shown));
  const month = months[index];
  const { blanks, days } = monthGrid(month);
  const open = new Set(dates);
  const title = new Date(`${month}-01T00:00:00Z`).toLocaleDateString("id-ID", {
    month: "long",
    year: "numeric",
    timeZone: "UTC",
  });
  const navClass =
    "flex size-10 items-center justify-center rounded-lg text-neutral-700 hover:bg-neutral-100 disabled:opacity-30 disabled:hover:bg-transparent";

  return (
    <div className="max-w-sm rounded-lg border border-neutral-200 bg-white p-3">
      <div className="flex items-center justify-between">
        <button
          type="button"
          className={navClass}
          aria-label="Bulan sebelumnya"
          disabled={index === 0}
          onClick={() => setShown(months[index - 1])}
        >
          <ChevronLeft className="size-4" aria-hidden />
        </button>
        <p className="text-sm font-semibold text-neutral-900" aria-live="polite">
          {title}
        </p>
        <button
          type="button"
          className={navClass}
          aria-label="Bulan berikutnya"
          disabled={index === months.length - 1}
          onClick={() => setShown(months[index + 1])}
        >
          <ChevronRight className="size-4" aria-hidden />
        </button>
      </div>
      <div className="mt-2 grid grid-cols-7 gap-1 text-center">
        {WEEKDAYS.map((w) => (
          <span key={w} aria-hidden className="py-1 text-xs text-neutral-500">
            {w}
          </span>
        ))}
        {Array.from({ length: blanks }, (_, i) => (
          <span key={`b${i}`} />
        ))}
        {days.map((d) => (
          <button
            key={d}
            type="button"
            disabled={!open.has(d)}
            aria-pressed={d === value}
            aria-label={formatDay(d)}
            onClick={() => onChange(d)}
            className={cn(
              "flex h-10 items-center justify-center rounded-lg text-sm",
              d === value
                ? "bg-brand-600 font-semibold text-white"
                : open.has(d)
                  ? "bg-brand-50 font-medium text-brand-800 hover:bg-brand-100"
                  : "text-neutral-300",
            )}
          >
            {Number(d.slice(8))}
          </button>
        ))}
      </div>
    </div>
  );
}
