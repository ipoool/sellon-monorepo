"use client";

import { useEffect, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { Check, Plus, X } from "lucide-react";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select } from "@/components/ui/select";
import { TEMPLATES, templateContent, type TemplateKey } from "@/lib/sales-page";
import { showError } from "@/lib/toast";
import { cn } from "@/lib/utils";

const apiBase = process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080";

export type PickableProduct = { id: string; name: string; price_cents: number };

type Props = {
  products: PickableProduct[];
  /** Quota already used up — the button explains instead of opening. */
  quotaReached: boolean;
  limit: number;
  label?: string;
};

export function NewSalesPageDialog({ products, quotaReached, limit, label = "Buat Halaman" }: Props) {
  const ref = useRef<HTMLDialogElement>(null);
  const { push } = useRouter();
  const [open, setOpen] = useState(false);
  const [title, setTitle] = useState("");
  const [template, setTemplate] = useState<TemplateKey>("physical");
  const [productId, setProductId] = useState(products[0]?.id ?? "");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    const d = ref.current;
    if (!d) return;
    if (open && !d.open) d.showModal();
    if (!open && d.open) d.close();
  }, [open]);

  async function create() {
    if (!title.trim()) {
      showError("Isi judul halaman dulu");
      return;
    }
    setBusy(true);
    try {
      const res = await fetch(`${apiBase}/api/v1/sales-pages`, {
        method: "POST",
        credentials: "include",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          title: title.trim(),
          content: templateContent(template, template === "blank" ? "" : productId),
        }),
      });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(data.error || `HTTP ${res.status}`);
      push(`/sales-pages/${data.page.id}`);
    } catch (err) {
      showError(err);
      setBusy(false);
    }
  }

  if (quotaReached) {
    return (
      <Button
        onClick={() =>
          showError(
            limit <= 1
              ? `Paket Gratis memuat ${limit} Halaman Jualan. Upgrade ke Pro untuk 3 halaman.`
              : `Kuota ${limit} Halaman Jualan paketmu sudah terpakai. Upgrade ke Bisnis untuk tanpa batas.`,
          )
        }
        variant="outline"
      >
        <Plus className="size-4" aria-hidden />
        {label}
      </Button>
    );
  }

  return (
    <>
      <Button onClick={() => setOpen(true)}>
        <Plus className="size-4" aria-hidden />
        {label}
      </Button>
      <dialog
        ref={ref}
        onClose={() => setOpen(false)}
        aria-labelledby="new-sp-title"
        className="m-auto w-[calc(100%-2rem)] max-w-2xl rounded-2xl bg-white p-0 text-left shadow-popout backdrop:bg-neutral-900/40 backdrop:backdrop-blur-sm"
      >
        <div className="flex items-center justify-between border-b border-neutral-200 px-5 py-4">
          <h2 id="new-sp-title" className="font-display text-lg font-semibold text-neutral-900">
            Halaman Jualan baru
          </h2>
          <button
            type="button"
            onClick={() => setOpen(false)}
            aria-label="Tutup"
            className="rounded-lg p-1.5 text-neutral-500 hover:bg-neutral-100"
          >
            <X className="size-4" />
          </button>
        </div>
        <div className="flex max-h-[70vh] flex-col gap-5 overflow-y-auto px-5 py-5">
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="sp-new-title">Judul halaman</Label>
            <Input
              id="sp-new-title"
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              placeholder="Contoh: Promo Kue Kering Lebaran"
              maxLength={120}
              autoFocus
            />
            <p className="text-xs text-neutral-500">Dipakai juga untuk alamat halaman. Bisa diganti nanti.</p>
          </div>

          <fieldset className="flex flex-col gap-2">
            <legend className="mb-1.5 text-sm font-medium text-neutral-900">Mulai dari template</legend>
            <div className="grid gap-2 sm:grid-cols-2">
              {TEMPLATES.map((t) => {
                const active = template === t.key;
                return (
                  <label
                    key={t.key}
                    className={cn(
                      "relative flex cursor-pointer flex-col gap-1 rounded-xl border p-3 transition-colors",
                      active ? "border-brand-600 bg-brand-50 ring-1 ring-brand-600" : "border-neutral-200 hover:border-neutral-300",
                    )}
                  >
                    <input
                      type="radio"
                      name="sp-template"
                      value={t.key}
                      checked={active}
                      onChange={() => setTemplate(t.key)}
                      className="sr-only"
                    />
                    <span className="flex items-center justify-between gap-2 text-sm font-semibold text-neutral-900">
                      {t.name}
                      {active && <Check className="size-4 text-brand-700" aria-hidden />}
                    </span>
                    <span className="text-xs text-neutral-600">{t.description}</span>
                  </label>
                );
              })}
            </div>
          </fieldset>

          {template !== "blank" && (
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="sp-new-product">Produk yang dijual</Label>
              {products.length > 0 ? (
                <Select id="sp-new-product" value={productId} onChange={(e) => setProductId(e.target.value)}>
                  {products.map((p) => (
                    <option key={p.id} value={p.id}>
                      {p.name}
                    </option>
                  ))}
                </Select>
              ) : (
                <p className="rounded-lg bg-warning/10 p-3 text-sm text-neutral-700">
                  Belum ada produk aktif. Halaman tetap bisa dibuat; pilih produknya nanti di editor.
                </p>
              )}
              <p className="text-xs text-neutral-500">Dipakai untuk kartu penawaran dan form pesan. Bisa ditambah lagi di editor.</p>
            </div>
          )}
        </div>
        <div className="flex justify-end gap-2 border-t border-neutral-200 px-5 py-4">
          <Button variant="ghost" onClick={() => setOpen(false)} disabled={busy}>
            Batal
          </Button>
          <Button onClick={create} disabled={busy}>
            {busy ? "Membuat…" : "Buat & Edit"}
          </Button>
        </div>
      </dialog>
    </>
  );
}
