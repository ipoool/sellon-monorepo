"use client";

import Link from "next/link";
import { useState, type FormEvent } from "react";
import { useRouter } from "next/navigation";
import { CalendarDays, Plus, Save, Trash2 } from "lucide-react";

import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { showError, showSuccess } from "@/lib/toast";
import { cn } from "@/lib/utils";
import type { DeliverySchedule } from "@/lib/types";

const apiBase = process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080";

// Value is the API's weekday number (0 = Sunday); shown Monday first.
const WEEKDAYS: [number, string][] = [
  [1, "Senin"],
  [2, "Selasa"],
  [3, "Rabu"],
  [4, "Kamis"],
  [5, "Jumat"],
  [6, "Sabtu"],
  [0, "Minggu"],
];

/** Seller's shipping calendar: prep time, weekly days off, holidays. */
export function DeliveryScheduleForm({
  initial,
}: {
  initial?: Partial<DeliverySchedule>;
}) {
  const { refresh } = useRouter();
  const [enabled, setEnabled] = useState(initial?.enabled ?? false);
  const [prepDays, setPrepDays] = useState(String(initial?.prep_days ?? 1));
  const [weekdays, setWeekdays] = useState<number[]>(initial?.closed_weekdays ?? []);
  const [closed, setClosed] = useState(initial?.closed ?? []);
  const [pending, setPending] = useState(false);

  const setRange = (i: number, patch: Partial<{ from: string; to: string }>) =>
    setClosed((list) => list.map((r, n) => (n === i ? { ...r, ...patch } : r)));

  async function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setPending(true);
    try {
      const res = await fetch(`${apiBase}/api/v1/store/delivery-schedule`, {
        method: "PUT",
        credentials: "include",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          enabled,
          prep_days: parseInt(prepDays, 10) || 0,
          closed_weekdays: weekdays,
          closed,
        }),
      });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(data.error || `HTTP ${res.status}`);
      setClosed((data.delivery_schedule as DeliverySchedule).closed);
      showSuccess("Jadwal kirim disimpan");
      refresh();
    } catch (err) {
      showError(err);
    } finally {
      setPending(false);
    }
  }

  return (
    <Card>
      <form onSubmit={onSubmit} className="flex flex-col gap-5">
        <label
          htmlFor="delivery_enabled"
          className="flex cursor-pointer items-start justify-between gap-4"
        >
          <div>
            <h2 className="font-semibold text-neutral-900">
              Pembeli pilih tanggal kirim
            </h2>
            <p className="mt-0.5 max-w-xl text-sm text-neutral-500">
              Pembeli memilih tanggal saat checkout, dan hanya bisa memilih hari
              kamu mengirim. Cocok untuk kue, katering, dan hampers.
            </p>
          </div>
          <Switch
            id="delivery_enabled"
            checked={enabled}
            onChange={(e) => setEnabled(e.target.checked)}
          />
        </label>

        {enabled && (
          <>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="delivery_prep">Lama persiapan (hari)</Label>
              <Input
                id="delivery_prep"
                type="number"
                inputMode="numeric"
                min={0}
                max={60}
                required
                value={prepDays}
                onChange={(e) => setPrepDays(e.target.value)}
                className="w-28"
              />
              <p className="text-xs text-neutral-500">
                Isi 2 kalau pesanan hari ini paling cepat dikirim lusa. Isi 0
                kalau bisa dikirim hari itu juga.
              </p>
            </div>

            <fieldset>
              <legend className="text-sm font-medium text-neutral-800">
                Libur tiap minggu
              </legend>
              <div className="mt-2 flex flex-wrap gap-2">
                {WEEKDAYS.map(([day, label]) => {
                  const off = weekdays.includes(day);
                  return (
                    <button
                      key={day}
                      type="button"
                      aria-pressed={off}
                      onClick={() =>
                        setWeekdays((w) =>
                          off ? w.filter((d) => d !== day) : [...w, day],
                        )
                      }
                      className={cn(
                        "min-h-10 rounded-lg border px-3 text-sm",
                        off
                          ? "border-brand-600 bg-brand-50 font-semibold text-brand-700"
                          : "border-neutral-200 text-neutral-700 hover:bg-neutral-50",
                      )}
                    >
                      {label}
                    </button>
                  );
                })}
              </div>
            </fieldset>

            <div className="flex flex-col gap-2">
              <p className="text-sm font-medium text-neutral-800">
                Libur tanggal tertentu
              </p>
              <p className="text-xs text-neutral-500">
                Untuk Lebaran, isi mulai sehari setelah pengiriman terakhirmu
                sampai hari terakhir libur. Selama itu pembeli tidak bisa
                memilih tanggal kirim.
              </p>
              {closed.map((r, i) => (
                <div key={i} className="flex flex-wrap items-end gap-2">
                  <div className="flex flex-col gap-1">
                    <Label htmlFor={`closed_from_${i}`}>Mulai</Label>
                    <Input
                      id={`closed_from_${i}`}
                      type="date"
                      required
                      value={r.from}
                      onChange={(e) => setRange(i, { from: e.target.value })}
                    />
                  </div>
                  <div className="flex flex-col gap-1">
                    <Label htmlFor={`closed_to_${i}`}>Sampai</Label>
                    <Input
                      id={`closed_to_${i}`}
                      type="date"
                      required
                      min={r.from || undefined}
                      value={r.to}
                      onChange={(e) => setRange(i, { to: e.target.value })}
                    />
                  </div>
                  <Button
                    type="button"
                    size="md"
                    variant="ghost"
                    aria-label="Hapus tanggal libur"
                    onClick={() => setClosed((list) => list.filter((_, n) => n !== i))}
                  >
                    <Trash2 className="size-4" aria-hidden />
                  </Button>
                </div>
              ))}
              <div>
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  onClick={() => setClosed((list) => [...list, { from: "", to: "" }])}
                >
                  <Plus className="size-4" aria-hidden />
                  Tambah tanggal libur
                </Button>
              </div>
            </div>
          </>
        )}

        <div>
          <Button type="submit" size="sm" disabled={pending}>
            <Save className="size-4" aria-hidden />
            {pending ? "Menyimpan…" : "Simpan jadwal kirim"}
          </Button>
        </div>
      </form>
    </Card>
  );
}

/** Shown instead of the form on Free. */
export function DeliveryScheduleUpsell() {
  return (
    <Card>
      <div className="flex flex-col items-start gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div className="flex gap-3">
          <div className="flex size-10 shrink-0 items-center justify-center rounded-full bg-brand-50 text-brand-600">
            <CalendarDays className="size-5" aria-hidden />
          </div>
          <div>
            <h2 className="font-semibold text-neutral-900">
              Mau pembeli pilih tanggal kirim?
            </h2>
            <p className="mt-1 max-w-xl text-sm text-neutral-600">
              Atur lama persiapan, hari libur, dan batas kirim sebelum Lebaran.
              Pembeli memilih tanggalnya sendiri saat checkout. Tersedia mulai
              paket Pro.
            </p>
          </div>
        </div>
        <Button asChild size="sm" className="shrink-0">
          <Link href="/settings/subscription">Lihat paket</Link>
        </Button>
      </div>
    </Card>
  );
}
