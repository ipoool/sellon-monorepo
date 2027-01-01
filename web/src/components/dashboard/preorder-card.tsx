"use client";

import { Card } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { todayWIB } from "@/lib/format";
import { formatDay } from "@/lib/preorder";

export type PreorderDraft = {
  enabled: boolean;
  closeDate: string;
  shipDate: string;
};

/** What is wrong with the draft, "" when it can be saved. */
export function preorderError(d: PreorderDraft): string {
  if (!d.enabled) return "";
  if (!d.closeDate || !d.shipDate)
    return "Isi tanggal tutup PO dan tanggal mulai kirim.";
  if (d.shipDate < d.closeDate)
    return "Tanggal mulai kirim tidak boleh sebelum tanggal tutup PO.";
  return "";
}

/** Pre-order switch and dates on the physical product form. */
export function PreorderCard({
  value,
  onChange,
}: {
  value: PreorderDraft;
  onChange: (next: PreorderDraft) => void;
}) {
  const complete = value.closeDate !== "" && value.shipDate !== "";
  const error = complete ? preorderError(value) : "";
  const closed = value.closeDate !== "" && value.closeDate < todayWIB();
  return (
    <Card>
      <label
        htmlFor="preorder_enabled"
        className="flex cursor-pointer items-start justify-between gap-4"
      >
        <div>
          <h2 className="font-semibold text-neutral-900">Pre-order (PO)</h2>
          <p className="mt-0.5 text-sm text-neutral-500">
            Terima pesanan dulu, kirim di tanggal yang kamu tentukan. Cocok
            untuk hampers, kue kering, atau baju yang dijahit setelah dipesan.
          </p>
        </div>
        <Switch
          id="preorder_enabled"
          checked={value.enabled}
          onChange={(e) => onChange({ ...value, enabled: e.target.checked })}
        />
      </label>

      {value.enabled && (
        <div className="mt-4 flex flex-col gap-3">
          <div className="grid gap-4 sm:grid-cols-2">
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="preorder_close_date">Tutup PO *</Label>
              <Input
                id="preorder_close_date"
                type="date"
                required
                value={value.closeDate}
                onChange={(e) => onChange({ ...value, closeDate: e.target.value })}
              />
              <p className="text-xs text-neutral-500">
                Hari terakhir menerima pesanan. Besoknya PO tutup otomatis.
              </p>
            </div>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="preorder_ship_date">Mulai kirim *</Label>
              <Input
                id="preorder_ship_date"
                type="date"
                required
                min={value.closeDate || undefined}
                value={value.shipDate}
                onChange={(e) => onChange({ ...value, shipDate: e.target.value })}
              />
              <p className="text-xs text-neutral-500">
                Tanggal ini tampil di toko, checkout, dan halaman pesanan.
              </p>
            </div>
          </div>
          {error ? (
            <p role="alert" className="text-xs font-medium text-danger">
              {error}
            </p>
          ) : closed ? (
            <p role="alert" className="text-xs font-medium text-danger">
              Tanggal tutup PO sudah lewat, jadi produk ini tidak bisa dipesan.
              Ganti tanggalnya atau matikan pre-order.
            </p>
          ) : complete ? (
            <p className="rounded-lg bg-brand-50 px-3 py-2 text-sm text-neutral-800">
              Pembeli melihat:{" "}
              <strong>Pre-order, dikirim mulai {formatDay(value.shipDate)}</strong>
            </p>
          ) : null}
          <p className="text-xs text-neutral-500">
            Angka stok dipakai sebagai kuota PO. Isi stok dengan jumlah maksimal
            yang sanggup kamu kerjakan.
          </p>
        </div>
      )}
    </Card>
  );
}
