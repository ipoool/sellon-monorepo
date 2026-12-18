"use client";

import { useState } from "react";
import { Copy, ExternalLink } from "lucide-react";

import { Select } from "@/components/ui/select";
import {
  SLUG_PATTERN,
  TRACKER_PATTERNS,
  salesPageUrl,
  type SalesPageDraft,
  type SalesPageSettings,
  type SalesPageStoreInfo,
} from "@/lib/sales-page";
import { SITE_URL } from "@/lib/seo";
import { showError, showSuccess } from "@/lib/toast";
import { cn } from "@/lib/utils";

import { ButtonEditor, Field, ImageField, Segmented, SwitchField, TextAreaField, TextField } from "./fields";

const HUES = [
  { hue: 145, label: "Hijau" },
  { hue: 200, label: "Biru" },
  { hue: 265, label: "Ungu" },
  { hue: 340, label: "Pink" },
  { hue: 25, label: "Merah" },
  { hue: 55, label: "Oranye" },
  { hue: 95, label: "Kuning" },
];

export function SettingsPanel({
  draft,
  storeHue,
  onDraft,
  onSettings,
}: {
  draft: SalesPageDraft;
  storeHue: number;
  onDraft: (patch: Partial<SalesPageDraft>) => void;
  onSettings: (patch: Partial<SalesPageSettings>) => void;
}) {
  const st = draft.content.settings;
  const slugBad = draft.slug !== "" && !SLUG_PATTERN.test(draft.slug);
  return (
    <div className="flex flex-col gap-4">
      <TextField label="Judul halaman" value={draft.title} maxLength={120} onChange={(v) => onDraft({ title: v })} hint="Muncul di tab browser dan saat link dibagikan." />
      <TextField
        label="Alamat halaman"
        value={draft.slug}
        maxLength={60}
        onChange={(v) => onDraft({ slug: v.toLowerCase().replace(/[^a-z0-9-]/g, "-") })}
        hint={slugBad ? "Hanya huruf kecil, angka, dan tanda hubung; tidak boleh diawali/diakhiri tanda hubung." : "Mengganti alamat halaman yang sudah terbit mematikan link lama di iklan."}
      />

      <Field label="Warna latar halaman">
        <div className="grid grid-cols-4 gap-2">
          {(
            [
              { v: "white", label: "Putih", cls: "bg-white" },
              { v: "soft", label: "Abu", cls: "bg-neutral-100" },
              { v: "tinted", label: "Brand", cls: "bg-brand-100" },
              { v: "dark", label: "Gelap", cls: "bg-neutral-900" },
            ] as const
          ).map((o) => (
            <button
              key={o.v}
              type="button"
              aria-pressed={st.background === o.v}
              onClick={() => onSettings({ background: o.v })}
              className={cn(
                "flex flex-col items-center gap-1 rounded-lg border p-1.5 text-[11px] text-neutral-600",
                st.background === o.v ? "border-brand-600 ring-1 ring-brand-600" : "border-neutral-200",
              )}
            >
              <span className={cn("h-6 w-full rounded border border-neutral-200", o.cls)} />
              {o.label}
            </button>
          ))}
        </div>
      </Field>

      <Field label="Warna utama" hint="Tombol, ikon, dan aksen. Bawaan mengikuti warna toko.">
        <div className="flex flex-wrap gap-2">
          <button
            type="button"
            aria-pressed={st.hue === null}
            onClick={() => onSettings({ hue: null })}
            className={cn(
              "flex h-8 items-center gap-1.5 rounded-full border px-2.5 text-xs",
              st.hue === null ? "border-brand-600 ring-1 ring-brand-600" : "border-neutral-200",
            )}
          >
            <span className="size-4 rounded-full" style={{ background: `oklch(0.61 0.17 ${storeHue})` }} />
            Warna toko
          </button>
          {HUES.map((h) => (
            <button
              key={h.hue}
              type="button"
              title={h.label}
              aria-label={h.label}
              aria-pressed={st.hue === h.hue}
              onClick={() => onSettings({ hue: h.hue })}
              className={cn(
                "size-8 rounded-full border-2",
                st.hue === h.hue ? "border-neutral-900" : "border-transparent",
              )}
              style={{ background: `oklch(0.61 0.17 ${h.hue})` }}
            />
          ))}
        </div>
      </Field>

      <Segmented
        label="Lebar konten"
        value={st.width}
        options={[
          { value: "narrow", label: "Ramping (sales letter)" },
          { value: "wide", label: "Lebar" },
        ]}
        onChange={(v) => onSettings({ width: v })}
      />

      <SwitchField label="Tampilkan nama & logo toko di atas" checked={st.show_store_header} onChange={(v) => onSettings({ show_store_header: v })} />

      <div className="flex flex-col gap-2 rounded-xl border border-neutral-200 p-3">
        <SwitchField
          label="Tombol melayang di bawah layar"
          hint="Selalu terlihat saat pembeli scroll; sembunyi otomatis ketika form pesan terlihat."
          checked={st.sticky_cta.enabled}
          onChange={(v) => onSettings({ sticky_cta: { ...st.sticky_cta, enabled: v } })}
        />
        {st.sticky_cta.enabled && (
          <ButtonEditor label="Tombol" value={st.sticky_cta.button} onChange={(b) => onSettings({ sticky_cta: { ...st.sticky_cta, button: b } })} />
        )}
      </div>

      <div className="flex flex-col gap-2 rounded-xl border border-neutral-200 p-3">
        <SwitchField
          label="Tombol WhatsApp bulat di pojok"
          checked={st.floating_whatsapp.enabled}
          onChange={(v) => onSettings({ floating_whatsapp: { ...st.floating_whatsapp, enabled: v } })}
        />
        {st.floating_whatsapp.enabled && (
          <TextField
            label="Pesan awal (opsional)"
            value={st.floating_whatsapp.message}
            maxLength={500}
            onChange={(v) => onSettings({ floating_whatsapp: { ...st.floating_whatsapp, message: v } })}
          />
        )}
      </div>

      <TextAreaField label="Teks footer (opsional)" value={st.footer_text} rows={2} maxLength={300} onChange={(v) => onSettings({ footer_text: v })} placeholder="Alamat toko, jam operasional, disclaimer…" />
    </div>
  );
}

const UTM_SOURCES = [
  { v: "facebook", label: "Facebook" },
  { v: "instagram", label: "Instagram" },
  { v: "tiktok", label: "TikTok" },
  { v: "google", label: "Google" },
  { v: "whatsapp", label: "WhatsApp" },
];

function trackerHint(value: string, re: RegExp, example: string): string | undefined {
  if (!value) return undefined;
  return re.test(value.toUpperCase()) ? undefined : `Format belum sesuai, contoh: ${example}`;
}

export function TrackingPanel({
  draft,
  store,
  published,
  onDraft,
}: {
  draft: SalesPageDraft;
  store: SalesPageStoreInfo;
  published: boolean;
  onDraft: (patch: Partial<SalesPageDraft>) => void;
}) {
  const [source, setSource] = useState("facebook");
  const [campaign, setCampaign] = useState("");
  const base = salesPageUrl(store, draft.slug, SITE_URL);
  const params = new URLSearchParams({ utm_source: source, utm_medium: source === "google" ? "cpc" : "paid_social" });
  if (campaign.trim()) params.set("utm_campaign", campaign.trim().toLowerCase().replace(/\s+/g, "-"));
  const adUrl = `${base}?${params.toString()}`;

  return (
    <div className="flex flex-col gap-5">
      <section className="flex flex-col gap-3">
        <h3 className="text-sm font-semibold text-neutral-900">Link untuk iklan</h3>
        <div className="grid grid-cols-2 gap-2">
          <Field label="Platform">
            <Select aria-label="Platform iklan" value={source} onChange={(e) => setSource(e.target.value)} className="h-9 text-sm">
              {UTM_SOURCES.map((s) => (
                <option key={s.v} value={s.v}>
                  {s.label}
                </option>
              ))}
            </Select>
          </Field>
          <TextField label="Nama kampanye" value={campaign} maxLength={80} onChange={setCampaign} placeholder="promo-lebaran" />
        </div>
        <div className="flex items-center gap-2 rounded-lg bg-neutral-100 p-2">
          <code className="min-w-0 flex-1 truncate text-xs text-neutral-700">{adUrl}</code>
          <button
            type="button"
            onClick={async () => {
              try {
                await navigator.clipboard.writeText(adUrl);
                showSuccess("Link iklan disalin");
              } catch {
                showError("Gagal menyalin");
              }
            }}
            className="flex shrink-0 items-center gap-1 rounded-md bg-white px-2 py-1 text-xs font-medium text-neutral-700 shadow-soft"
          >
            <Copy className="size-3.5" /> Salin
          </button>
        </div>
        <p className="text-[11px] leading-snug text-neutral-500">
          Pakai link ini di iklan. Setiap pesanan menyimpan sumber & kampanyenya, jadi di Statistik kamu bisa lihat iklan mana yang menghasilkan penjualan.
          {!published && " Halaman harus diterbitkan dulu sebelum link bisa dibuka pembeli."}
        </p>
      </section>

      <section className="flex flex-col gap-3">
        <h3 className="text-sm font-semibold text-neutral-900">Pixel & analytics</h3>
        <div className="rounded-lg border border-neutral-200 p-3 text-xs text-neutral-700">
          <p className="font-semibold">Meta Pixel (Facebook & Instagram)</p>
          {store.meta_enabled && store.meta_pixel_id ? (
            <p className="mt-1">
              Aktif dari pengaturan toko · ID {store.meta_pixel_id}. Event PageView, ViewContent, AddToCart, InitiateCheckout, Lead (klik WhatsApp) dan Purchase terkirim otomatis, Purchase juga lewat Conversions API.
            </p>
          ) : (
            <p className="mt-1">
              Belum aktif.{" "}
              <a href="/settings/meta" target="_blank" className="inline-flex items-center gap-0.5 font-semibold text-brand-700 underline">
                Atur di Integrasi Meta <ExternalLink className="size-3" />
              </a>
            </p>
          )}
        </div>
        <TextField
          label="TikTok Pixel ID"
          value={draft.tiktok_pixel_id}
          maxLength={30}
          onChange={(v) => onDraft({ tiktok_pixel_id: v.toUpperCase().trim() })}
          placeholder="C4ABCDEFGHIJ1234567"
          hint={trackerHint(draft.tiktok_pixel_id, TRACKER_PATTERNS.tiktok, "C4ABCDEFGHIJ1234567") ?? "Event ViewContent, AddToCart, InitiateCheckout, Contact, CompletePayment."}
        />
        <TextField
          label="Google Analytics 4 (Measurement ID)"
          value={draft.ga4_measurement_id}
          maxLength={20}
          onChange={(v) => onDraft({ ga4_measurement_id: v.toUpperCase().trim() })}
          placeholder="G-ABC123XYZ"
          hint={trackerHint(draft.ga4_measurement_id, TRACKER_PATTERNS.ga4, "G-ABC123XYZ")}
        />
        <TextField
          label="Google Tag Manager (Container ID)"
          value={draft.gtm_container_id}
          maxLength={20}
          onChange={(v) => onDraft({ gtm_container_id: v.toUpperCase().trim() })}
          placeholder="GTM-ABC1234"
          hint={
            trackerHint(draft.gtm_container_id, TRACKER_PATTERNS.gtm, "GTM-ABC1234") ??
            (store.custom_domain
              ? `Aktif hanya saat halaman dibuka lewat ${store.custom_domain}.`
              : "GTM bisa menjalankan script apa saja, jadi hanya aktif di custom domain toko (paket Bisnis). Di alamat sellon.id, GTM tidak dimuat.")
          }
        />
        <p className="text-[11px] leading-snug text-neutral-500">
          Semua tracker baru aktif setelah pembeli menyetujui cookie di halaman.
        </p>
      </section>

      <section className="flex flex-col gap-3">
        <h3 className="text-sm font-semibold text-neutral-900">Tampilan saat dibagikan</h3>
        <TextField label="Judul SEO / share (kosong = judul halaman)" value={draft.seo_title} maxLength={120} onChange={(v) => onDraft({ seo_title: v })} />
        <TextAreaField label="Deskripsi" value={draft.seo_description} rows={3} maxLength={300} onChange={(v) => onDraft({ seo_description: v })} />
        <ImageField label="Gambar share (kosong = gambar hero)" value={draft.og_image_url} onChange={(v) => onDraft({ og_image_url: v })} hint="Ukuran ideal 1200×630." />
        <div className="overflow-hidden rounded-xl border border-neutral-200">
          {draft.og_image_url && (
            // eslint-disable-next-line @next/next/no-img-element
            <img src={draft.og_image_url} alt="" className="aspect-[1200/630] w-full object-cover" />
          )}
          <div className="bg-neutral-50 p-3">
            <p className="truncate text-[11px] uppercase text-neutral-500">{base.replace(/^https?:\/\//, "").split("/")[0]}</p>
            <p className="truncate text-sm font-semibold text-neutral-900">{draft.seo_title || draft.title}</p>
            {draft.seo_description && <p className="line-clamp-2 text-xs text-neutral-600">{draft.seo_description}</p>}
          </div>
        </div>
      </section>
    </div>
  );
}
