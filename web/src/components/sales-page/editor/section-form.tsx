"use client";

import { Select } from "@/components/ui/select";
import {
  FEATURE_ICONS,
  defaultButton,
  youtubeId,
  type FeatureIcon,
  type SalesSection,
  type SectionBg,
} from "@/lib/sales-page";

import type { SPProduct } from "../types";
import {
  BgPicker,
  ButtonEditor,
  Field,
  ImageField,
  ItemList,
  ProductMultiSelect,
  ProductSelect,
  Segmented,
  SwitchField,
  TextAreaField,
  TextField,
} from "./fields";

const ICON_LABEL: Record<FeatureIcon, string> = {
  check: "Centang",
  star: "Bintang",
  heart: "Hati",
  shield: "Perisai",
  truck: "Kirim",
  clock: "Jam",
  gift: "Hadiah",
  leaf: "Daun",
  sparkles: "Kilau",
  badge: "Lencana",
  smile: "Senyum",
  zap: "Kilat",
};

/** Converts a stored ISO time to the value a datetime-local input wants. */
function toLocalInput(iso: string): string {
  const t = Date.parse(iso);
  if (Number.isNaN(t)) return "";
  const d = new Date(t);
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

type Props = {
  section: SalesSection;
  products: SPProduct[];
  onChange: (s: SalesSection) => void;
};

export function SectionForm({ section, products, onChange }: Props) {
  // Each case narrows `section`; `set` merges a patch of that same shape.
  const set = (patch: Partial<SalesSection>) => onChange({ ...section, ...patch } as SalesSection);
  const bg = <BgPicker value={(section.bg ?? "default") as SectionBg} onChange={(v) => set({ bg: v })} />;

  switch (section.type) {
    case "hero": {
      const s = section;
      return (
        <div className="flex flex-col gap-3">
          <TextField label="Label kecil di atas judul" value={s.eyebrow} maxLength={80} onChange={(v) => set({ eyebrow: v })} placeholder="Contoh: Promo Ramadan" />
          <TextAreaField label="Judul utama" value={s.headline} rows={2} maxLength={200} onChange={(v) => set({ headline: v })} />
          <TextAreaField label="Sub judul" value={s.subheadline} rows={3} maxLength={600} onChange={(v) => set({ subheadline: v })} />
          <ImageField label="Gambar" value={s.image_url} onChange={(v) => set({ image_url: v })} />
          <Segmented
            label="Tata letak"
            value={s.layout}
            options={[
              { value: "split", label: "Teks + gambar" },
              { value: "stacked", label: "Bertumpuk" },
            ]}
            onChange={(v) => set({ layout: v })}
          />
          <ButtonEditor label="Tombol utama" value={s.cta} onChange={(v) => set({ cta: v })} />
          {s.secondary_cta ? (
            <ButtonEditor label="Tombol kedua" value={s.secondary_cta} onChange={(v) => set({ secondary_cta: v })} onRemove={() => set({ secondary_cta: null })} />
          ) : (
            <button type="button" onClick={() => set({ secondary_cta: defaultButton("whatsapp", "Tanya dulu") })} className="text-left text-xs font-medium text-brand-700 hover:underline">
              + Tambah tombol kedua
            </button>
          )}
          {bg}
        </div>
      );
    }
    case "text": {
      const s = section;
      return (
        <div className="flex flex-col gap-3">
          <TextField label="Judul (opsional)" value={s.title} maxLength={200} onChange={(v) => set({ title: v })} />
          <TextAreaField
            label="Isi"
            value={s.body}
            rows={8}
            maxLength={10000}
            onChange={(v) => set({ body: v })}
            hint="**tebal**, *miring*, baris diawali - untuk daftar, baris kosong untuk paragraf baru."
          />
          <Segmented label="Rata" value={s.align} options={[{ value: "left", label: "Kiri" }, { value: "center", label: "Tengah" }]} onChange={(v) => set({ align: v })} />
          {bg}
        </div>
      );
    }
    case "image": {
      const s = section;
      return (
        <div className="flex flex-col gap-3">
          <ImageField label="Gambar" value={s.image_url} onChange={(v) => set({ image_url: v })} />
          <TextField label="Keterangan (opsional)" value={s.caption} maxLength={300} onChange={(v) => set({ caption: v })} />
          <TextField label="Link saat diklik (opsional)" value={s.link_url} onChange={(v) => set({ link_url: v })} placeholder="https://…" />
          <Segmented label="Lebar" value={s.width} options={[{ value: "contained", label: "Di dalam kolom" }, { value: "full", label: "Penuh" }]} onChange={(v) => set({ width: v })} />
          {bg}
        </div>
      );
    }
    case "video": {
      const s = section;
      const bad = s.url.trim() !== "" && !youtubeId(s.url);
      return (
        <div className="flex flex-col gap-3">
          <TextField label="Judul (opsional)" value={s.title} maxLength={200} onChange={(v) => set({ title: v })} />
          <TextField
            label="Link YouTube"
            value={s.url}
            onChange={(v) => set({ url: v })}
            placeholder="https://youtu.be/…"
            hint={bad ? "Link belum dikenali — salin dari tombol Bagikan di YouTube." : "Video, Shorts, atau Live."}
          />
          {bg}
        </div>
      );
    }
    case "features": {
      const s = section;
      return (
        <div className="flex flex-col gap-3">
          <TextField label="Judul" value={s.title} maxLength={200} onChange={(v) => set({ title: v })} />
          <TextField label="Sub judul (opsional)" value={s.subtitle} maxLength={400} onChange={(v) => set({ subtitle: v })} />
          <Segmented label="Kolom (layar lebar)" value={s.columns} options={[{ value: 1, label: "1" }, { value: 2, label: "2" }, { value: 3, label: "3" }]} onChange={(v) => set({ columns: v })} />
          <ItemList
            label="Poin"
            items={s.items}
            onChange={(items) => set({ items })}
            makeItem={() => ({ icon: "check" as FeatureIcon, title: "", text: "" })}
            addLabel="Tambah poin"
            renderItem={(it, up) => (
              <>
                <div className="grid grid-cols-[6.5rem_1fr] gap-2">
                  <Select aria-label="Ikon" value={it.icon} onChange={(e) => up({ icon: e.target.value as FeatureIcon })} className="h-9 text-sm">
                    {FEATURE_ICONS.map((ic) => (
                      <option key={ic} value={ic}>
                        {ICON_LABEL[ic]}
                      </option>
                    ))}
                  </Select>
                  <TextField label="" value={it.title} maxLength={120} onChange={(v) => up({ title: v })} placeholder="Judul poin" />
                </div>
                <TextAreaField label="" value={it.text} rows={2} maxLength={400} onChange={(v) => up({ text: v })} placeholder="Penjelasan singkat" />
              </>
            )}
          />
          {bg}
        </div>
      );
    }
    case "steps": {
      const s = section;
      return (
        <div className="flex flex-col gap-3">
          <TextField label="Judul" value={s.title} maxLength={200} onChange={(v) => set({ title: v })} />
          <ItemList
            label="Langkah"
            items={s.items}
            onChange={(items) => set({ items })}
            makeItem={() => ({ title: "", text: "" })}
            addLabel="Tambah langkah"
            renderItem={(it, up) => (
              <>
                <TextField label="" value={it.title} maxLength={120} onChange={(v) => up({ title: v })} placeholder="Judul langkah" />
                <TextAreaField label="" value={it.text} rows={2} maxLength={400} onChange={(v) => up({ text: v })} placeholder="Penjelasan" />
              </>
            )}
          />
          {bg}
        </div>
      );
    }
    case "testimonials": {
      const s = section;
      return (
        <div className="flex flex-col gap-3">
          <TextField label="Judul" value={s.title} maxLength={200} onChange={(v) => set({ title: v })} />
          <p className="rounded-lg bg-warning/10 p-2 text-[11px] leading-snug text-neutral-700">
            Gunakan ulasan asli dari pembeli. Testimoni karangan melanggar kebijakan iklan Meta dan bisa membuat akun iklan dibatasi.
          </p>
          <ItemList
            label="Testimoni"
            items={s.items}
            onChange={(items) => set({ items })}
            makeItem={() => ({ name: "", role: "", text: "", photo_url: "", rating: 5 })}
            addLabel="Tambah testimoni"
            renderItem={(it, up) => (
              <>
                <div className="grid grid-cols-2 gap-2">
                  <TextField label="" value={it.name} maxLength={80} onChange={(v) => up({ name: v })} placeholder="Nama" />
                  <TextField label="" value={it.role} maxLength={80} onChange={(v) => up({ role: v })} placeholder="Kota / pekerjaan" />
                </div>
                <TextAreaField label="" value={it.text} rows={3} maxLength={800} onChange={(v) => up({ text: v })} placeholder="Isi ulasan" />
                <Field label="Rating">
                  <Select aria-label="Rating" value={String(it.rating)} onChange={(e) => up({ rating: Number(e.target.value) })} className="h-9 text-sm">
                    {[5, 4, 3, 2, 1, 0].map((n) => (
                      <option key={n} value={n}>
                        {n === 0 ? "Tanpa bintang" : "★".repeat(n)}
                      </option>
                    ))}
                  </Select>
                </Field>
                <ImageField label="Foto (opsional)" value={it.photo_url} onChange={(v) => up({ photo_url: v })} shape="square" />
              </>
            )}
          />
          {bg}
        </div>
      );
    }
    case "gallery": {
      const s = section;
      return (
        <div className="flex flex-col gap-3">
          <TextField label="Judul (opsional)" value={s.title} maxLength={200} onChange={(v) => set({ title: v })} />
          <Segmented label="Kolom (layar lebar)" value={s.columns} options={[{ value: 2, label: "2" }, { value: 3, label: "3" }]} onChange={(v) => set({ columns: v })} />
          <ItemList
            label="Foto"
            items={s.images}
            onChange={(images) => set({ images })}
            makeItem={() => ({ image_url: "", caption: "" })}
            addLabel="Tambah foto"
            renderItem={(it, up) => (
              <>
                <ImageField label="" value={it.image_url} onChange={(v) => up({ image_url: v })} shape="square" />
                <TextField label="" value={it.caption} maxLength={200} onChange={(v) => up({ caption: v })} placeholder="Keterangan (opsional)" />
              </>
            )}
          />
          {bg}
        </div>
      );
    }
    case "faq": {
      const s = section;
      return (
        <div className="flex flex-col gap-3">
          <TextField label="Judul" value={s.title} maxLength={200} onChange={(v) => set({ title: v })} />
          <ItemList
            label="Pertanyaan"
            items={s.items}
            onChange={(items) => set({ items })}
            makeItem={() => ({ q: "", a: "" })}
            addLabel="Tambah pertanyaan"
            renderItem={(it, up) => (
              <>
                <TextField label="" value={it.q} maxLength={300} onChange={(v) => up({ q: v })} placeholder="Pertanyaan" />
                <TextAreaField label="" value={it.a} rows={3} maxLength={2000} onChange={(v) => up({ a: v })} placeholder="Jawaban" />
              </>
            )}
          />
          {bg}
        </div>
      );
    }
    case "countdown": {
      const s = section;
      return (
        <div className="flex flex-col gap-3">
          <TextField label="Teks di atas hitungan" value={s.title} maxLength={200} onChange={(v) => set({ title: v })} />
          <TextField
            label="Berakhir pada"
            type="datetime-local"
            value={toLocalInput(s.ends_at)}
            onChange={(v) => {
              const t = Date.parse(v);
              set({ ends_at: Number.isNaN(t) ? "" : new Date(t).toISOString() });
            }}
            hint="Waktu sesuai jam di perangkatmu."
          />
          <TextField label="Teks setelah berakhir" value={s.expired_text} maxLength={200} onChange={(v) => set({ expired_text: v })} />
          {bg}
        </div>
      );
    }
    case "product": {
      const s = section;
      return (
        <div className="flex flex-col gap-3">
          <ProductSelect label="Produk" value={s.product_id} products={products} onChange={(v) => set({ product_id: v })} />
          <p className="text-[11px] leading-snug text-neutral-500">
            Semua foto, harga, dan deskripsi diambil langsung dari produk — ubah di menu Produk dan halaman ini ikut
            berubah. Tombol preview PDF muncul otomatis kalau produk digitalnya mengaktifkan preview.
          </p>
          <TextField label="Judul (kosong = nama produk)" value={s.headline} maxLength={200} onChange={(v) => set({ headline: v })} />
          <SwitchField label="Tampilkan deskripsi produk" checked={s.show_description} onChange={(v) => set({ show_description: v })} />
          <ButtonEditor label="Tombol" value={s.cta} onChange={(v) => set({ cta: v })} />
          {bg}
        </div>
      );
    }
    case "offer": {
      const s = section;
      return (
        <div className="flex flex-col gap-3">
          <ProductSelect label="Produk" value={s.product_id} products={products} onChange={(v) => set({ product_id: v })} />
          <p className="text-[11px] leading-snug text-neutral-500">
            Harga dan harga coret diambil langsung dari produk, jadi selalu sama dengan harga saat checkout.
          </p>
          <TextField label="Label pojok (opsional)" value={s.badge} maxLength={40} onChange={(v) => set({ badge: v })} placeholder="Paling laris" />
          <TextField label="Judul kartu (kosong = nama produk)" value={s.headline} maxLength={200} onChange={(v) => set({ headline: v })} />
          <ItemList
            label="Poin keunggulan"
            items={s.bullets}
            onChange={(bullets) => set({ bullets })}
            makeItem={() => ""}
            addLabel="Tambah poin"
            renderItem={(it, _up, i) => (
              <TextField
                label=""
                value={it}
                maxLength={200}
                onChange={(v) => set({ bullets: s.bullets.map((b, k) => (k === i ? v : b)) })}
              />
            )}
          />
          <ButtonEditor label="Tombol" value={s.cta} onChange={(v) => set({ cta: v })} />
          {bg}
        </div>
      );
    }
    case "order_form": {
      const s = section;
      return (
        <div className="flex flex-col gap-3">
          <TextField label="Judul" value={s.title} maxLength={200} onChange={(v) => set({ title: v })} />
          <TextAreaField label="Sub judul" value={s.subtitle} rows={2} maxLength={400} onChange={(v) => set({ subtitle: v })} />
          <ProductMultiSelect value={s.product_ids} products={products} onChange={(ids) => set({ product_ids: ids })} />
          <TextField label="Catatan di bawah form (opsional)" value={s.note} maxLength={400} onChange={(v) => set({ note: v })} placeholder="Pembayaran aman, garansi uang kembali" />
          <p className="text-[11px] leading-snug text-neutral-500">
            Ongkir, metode pembayaran, pajak, dan field tambahan checkout mengikuti pengaturan toko.
          </p>
          {bg}
        </div>
      );
    }
    case "cta": {
      const s = section;
      return (
        <div className="flex flex-col gap-3">
          <TextField label="Judul" value={s.title} maxLength={200} onChange={(v) => set({ title: v })} />
          <TextAreaField label="Teks" value={s.text} rows={2} maxLength={600} onChange={(v) => set({ text: v })} />
          <ButtonEditor label="Tombol" value={s.button} onChange={(v) => set({ button: v })} />
          {bg}
        </div>
      );
    }
    case "spacer": {
      const s = section;
      return (
        <div className="flex flex-col gap-3">
          <Segmented label="Tinggi" value={s.size} options={[{ value: "sm", label: "Kecil" }, { value: "md", label: "Sedang" }, { value: "lg", label: "Besar" }]} onChange={(v) => set({ size: v })} />
          <SwitchField label="Tampilkan garis" checked={s.line} onChange={(v) => set({ line: v })} />
          {bg}
        </div>
      );
    }
  }
}
