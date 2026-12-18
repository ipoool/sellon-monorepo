"use client";

import { useId, type ReactNode } from "react";
import { ArrowDown, ArrowUp, Plus, Trash2 } from "lucide-react";

import { ImageUploadInput } from "@/components/dashboard/image-upload-input";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select } from "@/components/ui/select";
import { Switch } from "@/components/ui/switch";
import { formatRupiah } from "@/lib/format";
import type { ButtonAction, PageButton, SectionBg } from "@/lib/sales-page";
import { cn } from "@/lib/utils";

import type { SPProduct } from "../types";

export function Field({ label, hint, children, htmlFor }: { label: string; hint?: string; children: ReactNode; htmlFor?: string }) {
  return (
    <div className="flex flex-col gap-1.5">
      {label && (
        <Label htmlFor={htmlFor} className="text-xs font-semibold text-neutral-700">
          {label}
        </Label>
      )}
      {children}
      {hint && <p className="text-[11px] leading-snug text-neutral-500">{hint}</p>}
    </div>
  );
}

export function TextField({
  label,
  value,
  onChange,
  placeholder,
  maxLength,
  hint,
  type = "text",
}: {
  label: string;
  value: string;
  onChange: (v: string) => void;
  placeholder?: string;
  maxLength?: number;
  hint?: string;
  type?: string;
}) {
  const id = useId();
  return (
    <Field label={label} hint={hint} htmlFor={id}>
      <Input
        id={id}
        type={type}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        placeholder={placeholder}
        maxLength={maxLength}
        aria-label={label ? undefined : placeholder}
        className="h-9 text-sm"
      />
    </Field>
  );
}

export function TextAreaField({
  label,
  value,
  onChange,
  rows = 3,
  placeholder,
  maxLength,
  hint,
}: {
  label: string;
  value: string;
  onChange: (v: string) => void;
  rows?: number;
  placeholder?: string;
  maxLength?: number;
  hint?: string;
}) {
  const id = useId();
  return (
    <Field label={label} hint={hint} htmlFor={id}>
      <textarea
        id={id}
        rows={rows}
        value={value}
        maxLength={maxLength}
        placeholder={placeholder}
        aria-label={label ? undefined : placeholder}
        onChange={(e) => onChange(e.target.value)}
        className="w-full resize-y rounded-lg border border-neutral-300 bg-white px-3 py-2 text-sm text-neutral-900 placeholder:text-neutral-400 focus:border-brand-500 focus:outline-none focus:ring-2 focus:ring-brand-500/20"
      />
    </Field>
  );
}

export function ImageField({ label, value, onChange, hint, shape = "wide" }: { label: string; value: string; onChange: (v: string) => void; hint?: string; shape?: "square" | "wide" }) {
  return (
    <Field label={label} hint={hint}>
      <ImageUploadInput value={value} onChange={onChange} kind="general" shape={shape} />
    </Field>
  );
}

export function SwitchField({ label, checked, onChange, hint }: { label: string; checked: boolean; onChange: (v: boolean) => void; hint?: string }) {
  const id = useId();
  return (
    <div className="flex items-start justify-between gap-3">
      <div>
        <label htmlFor={id} className="text-sm font-medium text-neutral-800">
          {label}
        </label>
        {hint && <p className="text-[11px] leading-snug text-neutral-500">{hint}</p>}
      </div>
      <Switch id={id} size="sm" checked={checked} onChange={(e) => onChange(e.target.checked)} />
    </div>
  );
}

export function Segmented<T extends string | number>({
  label,
  value,
  options,
  onChange,
}: {
  label: string;
  value: T;
  options: { value: T; label: string }[];
  onChange: (v: T) => void;
}) {
  return (
    <Field label={label}>
      <div role="radiogroup" aria-label={label} className="flex rounded-lg bg-neutral-100 p-0.5">
        {options.map((o) => (
          <button
            key={String(o.value)}
            type="button"
            role="radio"
            aria-checked={value === o.value}
            onClick={() => onChange(o.value)}
            className={cn(
              "flex-1 rounded-md px-2 py-1.5 text-xs font-medium transition-colors",
              value === o.value ? "bg-white text-neutral-900 shadow-soft" : "text-neutral-600 hover:text-neutral-900",
            )}
          >
            {o.label}
          </button>
        ))}
      </div>
    </Field>
  );
}

const BG_OPTIONS: { value: SectionBg; label: string; swatch: string }[] = [
  { value: "default", label: "Halaman", swatch: "bg-white" },
  { value: "soft", label: "Abu", swatch: "bg-neutral-100" },
  { value: "tinted", label: "Brand", swatch: "bg-brand-100" },
  { value: "dark", label: "Gelap", swatch: "bg-neutral-900" },
];

export function BgPicker({ value, onChange }: { value: SectionBg; onChange: (v: SectionBg) => void }) {
  return (
    <Field label="Latar section">
      <div role="radiogroup" aria-label="Latar section" className="flex gap-2">
        {BG_OPTIONS.map((o) => (
          <button
            key={o.value}
            type="button"
            role="radio"
            aria-checked={value === o.value}
            title={o.label}
            onClick={() => onChange(o.value)}
            className={cn(
              "flex flex-1 flex-col items-center gap-1 rounded-lg border p-1.5 text-[10px] text-neutral-600",
              value === o.value ? "border-brand-600 ring-1 ring-brand-600" : "border-neutral-200 hover:border-neutral-300",
            )}
          >
            <span className={cn("h-5 w-full rounded border border-neutral-200", o.swatch)} />
            {o.label}
          </button>
        ))}
      </div>
    </Field>
  );
}

const ACTION_OPTIONS: { value: ButtonAction; label: string }[] = [
  { value: "order", label: "Ke form pesan" },
  { value: "whatsapp", label: "Chat WhatsApp" },
  { value: "url", label: "Buka link" },
];

export function ButtonEditor({
  label,
  value,
  onChange,
  onRemove,
}: {
  label: string;
  value: PageButton;
  onChange: (v: PageButton) => void;
  onRemove?: () => void;
}) {
  const id = useId();
  return (
    <fieldset className="flex flex-col gap-2 rounded-lg border border-neutral-200 p-2.5">
      <legend className="flex w-full items-center justify-between px-1 text-xs font-semibold text-neutral-700">
        {label}
        {onRemove && (
          <button type="button" onClick={onRemove} className="text-[11px] font-medium text-danger hover:underline">
            Hapus tombol
          </button>
        )}
      </legend>
      <div className="grid grid-cols-2 gap-2">
        <Input
          aria-label={`${label}: teks`}
          value={value.label}
          maxLength={60}
          onChange={(e) => onChange({ ...value, label: e.target.value })}
          className="h-9 text-sm"
          placeholder="Teks tombol"
        />
        <Select
          id={id}
          aria-label={`${label}: aksi`}
          value={value.action}
          onChange={(e) => onChange({ ...value, action: e.target.value as ButtonAction })}
          className="h-9 text-sm"
        >
          {ACTION_OPTIONS.map((o) => (
            <option key={o.value} value={o.value}>
              {o.label}
            </option>
          ))}
        </Select>
      </div>
      {value.action === "url" && (
        <Input
          aria-label={`${label}: link`}
          value={value.url ?? ""}
          onChange={(e) => onChange({ ...value, url: e.target.value })}
          placeholder="https://…"
          className="h-9 text-sm"
        />
      )}
      {value.action === "whatsapp" && (
        <Input
          aria-label={`${label}: pesan WhatsApp`}
          value={value.wa_message ?? ""}
          maxLength={500}
          onChange={(e) => onChange({ ...value, wa_message: e.target.value })}
          placeholder="Pesan awal (opsional)"
          className="h-9 text-sm"
        />
      )}
    </fieldset>
  );
}

/** Ordered list editor for a section's items (benefits, FAQ, testimonials…). */
export function ItemList<T>({
  label,
  items,
  onChange,
  makeItem,
  renderItem,
  max = 20,
  addLabel = "Tambah",
}: {
  label: string;
  items: T[];
  onChange: (items: T[]) => void;
  makeItem: () => T;
  renderItem: (item: T, update: (patch: Partial<T>) => void, index: number) => ReactNode;
  max?: number;
  addLabel?: string;
}) {
  function move(i: number, dir: -1 | 1) {
    const j = i + dir;
    if (j < 0 || j >= items.length) return;
    const next = [...items];
    [next[i], next[j]] = [next[j], next[i]];
    onChange(next);
  }
  return (
    <div className="flex flex-col gap-2">
      <p className="text-xs font-semibold text-neutral-700">{label}</p>
      {items.map((it, i) => (
        <div key={i} className="rounded-lg border border-neutral-200 bg-neutral-50/60 p-2.5">
          <div className="mb-2 flex items-center justify-between">
            <span className="text-[11px] font-semibold text-neutral-500">#{i + 1}</span>
            <div className="flex items-center gap-0.5">
              <button type="button" aria-label="Naikkan" onClick={() => move(i, -1)} disabled={i === 0} className="rounded p-1 text-neutral-500 hover:bg-white disabled:opacity-30">
                <ArrowUp className="size-3.5" />
              </button>
              <button type="button" aria-label="Turunkan" onClick={() => move(i, 1)} disabled={i === items.length - 1} className="rounded p-1 text-neutral-500 hover:bg-white disabled:opacity-30">
                <ArrowDown className="size-3.5" />
              </button>
              <button type="button" aria-label="Hapus" onClick={() => onChange(items.filter((_, k) => k !== i))} className="rounded p-1 text-danger hover:bg-white">
                <Trash2 className="size-3.5" />
              </button>
            </div>
          </div>
          <div className="flex flex-col gap-2">
            {renderItem(it, (patch) => onChange(items.map((x, k) => (k === i ? { ...x, ...patch } : x))), i)}
          </div>
        </div>
      ))}
      {items.length < max && (
        <button
          type="button"
          onClick={() => onChange([...items, makeItem()])}
          className="flex items-center justify-center gap-1.5 rounded-lg border border-dashed border-neutral-300 py-2 text-xs font-medium text-neutral-600 hover:border-brand-400 hover:text-brand-700"
        >
          <Plus className="size-3.5" /> {addLabel}
        </button>
      )}
    </div>
  );
}

export function ProductSelect({
  label,
  value,
  products,
  onChange,
}: {
  label: string;
  value: string;
  products: SPProduct[];
  onChange: (id: string) => void;
}) {
  const id = useId();
  const missing = value && !products.some((p) => p.id === value);
  return (
    <Field
      label={label}
      htmlFor={id}
      hint={missing ? "Produk ini sudah tidak aktif — pilih produk lain." : undefined}
    >
      <Select id={id} value={missing ? "" : value} onChange={(e) => onChange(e.target.value)} className="h-9 text-sm">
        <option value="">— Pilih produk —</option>
        {products.map((p) => (
          <option key={p.id} value={p.id}>
            {p.name} · {formatRupiah(p.price_cents)}
          </option>
        ))}
      </Select>
    </Field>
  );
}

/** Ordered multi-select of products (the order form's offers). */
export function ProductMultiSelect({
  value,
  products,
  onChange,
}: {
  value: string[];
  products: SPProduct[];
  onChange: (ids: string[]) => void;
}) {
  const picked = value.filter((id) => products.some((p) => p.id === id));
  const rest = products.filter((p) => !picked.includes(p.id));
  function move(i: number, dir: -1 | 1) {
    const j = i + dir;
    if (j < 0 || j >= picked.length) return;
    const next = [...picked];
    [next[i], next[j]] = [next[j], next[i]];
    onChange(next);
  }
  return (
    <Field label="Produk / paket yang bisa dipilih" hint="Lebih dari satu = pembeli memilih paket. Urutan di sini = urutan tampil.">
      <div className="flex flex-col gap-1.5">
        {picked.map((id, i) => {
          const p = products.find((x) => x.id === id)!;
          return (
            <div key={id} className="flex items-center gap-2 rounded-lg border border-brand-200 bg-brand-50/60 px-2.5 py-1.5 text-sm">
              <span className="min-w-0 flex-1 truncate">{p.name}</span>
              <span className="shrink-0 text-xs text-neutral-500">{formatRupiah(p.price_cents)}</span>
              <button type="button" aria-label="Naikkan" onClick={() => move(i, -1)} disabled={i === 0} className="rounded p-0.5 text-neutral-500 disabled:opacity-30">
                <ArrowUp className="size-3.5" />
              </button>
              <button type="button" aria-label="Turunkan" onClick={() => move(i, 1)} disabled={i === picked.length - 1} className="rounded p-0.5 text-neutral-500 disabled:opacity-30">
                <ArrowDown className="size-3.5" />
              </button>
              <button type="button" aria-label={`Lepas ${p.name}`} onClick={() => onChange(picked.filter((x) => x !== id))} className="rounded p-0.5 text-danger">
                <Trash2 className="size-3.5" />
              </button>
            </div>
          );
        })}
        {rest.length > 0 && (
          <Select
            aria-label="Tambah produk"
            value=""
            onChange={(e) => e.target.value && onChange([...picked, e.target.value])}
            className="h-9 text-sm"
          >
            <option value="">+ Tambah produk…</option>
            {rest.map((p) => (
              <option key={p.id} value={p.id}>
                {p.name} · {formatRupiah(p.price_cents)}
              </option>
            ))}
          </Select>
        )}
        {products.length === 0 && (
          <p className="rounded-lg bg-warning/10 p-2 text-xs text-neutral-700">Belum ada produk aktif di toko.</p>
        )}
      </div>
    </Field>
  );
}
