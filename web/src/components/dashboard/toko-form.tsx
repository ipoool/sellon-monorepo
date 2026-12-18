"use client";

import { useRef, useState, type FormEvent } from "react";
import { useRouter } from "next/navigation";
import { Save, ExternalLink } from "lucide-react";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Card } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Select } from "@/components/ui/select";
import { Switch } from "@/components/ui/switch";
import { JamBukaEditor } from "@/components/dashboard/jam-buka-editor";
import { ImageUploadInput } from "@/components/dashboard/image-upload-input";
import { deleteUploaded } from "@/lib/uploads";
import { showError, showSuccess } from "@/lib/toast";
import type { OpenHours, Store } from "@/lib/types";

const apiBase = process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080";

const categories = [
  "Makanan & Minuman",
  "Fashion",
  "Kecantikan",
  "Kerajinan Tangan",
  "Elektronik",
  "Rumah Tangga",
  "Buku & Stationery",
  "Hobi & Mainan",
  "Lainnya",
];

export function TokoForm({ initial }: { initial: Store | null }) {
  const { refresh } = useRouter();
  const [pending, setPending] = useState(false);
  const [logoUrl, setLogoUrl] = useState(initial?.logo_url ?? "");
  const [bannerUrl, setBannerUrl] = useState(initial?.banner_url ?? "");
  // Mirrors the is_open switch so the badge next to it tells the truth.
  const [isOpen, setIsOpen] = useState(initial?.is_open ?? true);
  // Track URL gambar yang sudah benar-benar tersimpan di server agar
  // kalau seller ganti/hapus logo atau banner, file lama di object storage
  // Storage ikut terhapus (no orphan files).
  const savedLogoRef = useRef<string>(initial?.logo_url ?? "");
  const savedBannerRef = useRef<string>(initial?.banner_url ?? "");

  const isCreating = !initial;

  async function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setPending(true);

    const fd = new FormData(e.currentTarget);
    let openHours: OpenHours = {};
    try {
      const raw = String(fd.get("open_hours") ?? "");
      if (raw) openHours = JSON.parse(raw);
    } catch {
      // fall back to empty
    }
    const body = {
      name: String(fd.get("name") ?? ""),
      slug: String(fd.get("slug") ?? ""),
      description: String(fd.get("description") ?? ""),
      logo_url: logoUrl,
      banner_url: bannerUrl,
      tagline: String(fd.get("tagline") ?? ""),
      category: String(fd.get("category") ?? ""),
      city: String(fd.get("city") ?? ""),
      whatsapp_number: String(fd.get("whatsapp_number") ?? ""),
      // notification_whatsapp_number is edited from /settings/whatsapp,
      // not here. We still send the current value so the PUT doesn't
      // accidentally blank it out — initial?.notification_whatsapp_number
      // came from the same /api/v1/store payload that hydrated this form.
      notification_whatsapp_number: initial?.notification_whatsapp_number ?? "",
      instagram: String(fd.get("instagram") ?? ""),
      tiktok: String(fd.get("tiktok") ?? ""),
      threads: String(fd.get("threads") ?? ""),
      x: String(fd.get("x") ?? ""),
      open_hours: openHours,
      is_open: fd.get("is_open") === "on",
    };

    try {
      const res = await fetch(`${apiBase}/api/v1/store`, {
        method: isCreating ? "POST" : "PUT",
        credentials: "include",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(body),
      });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(data.error || `HTTP ${res.status}`);

      // Cleanup file lama setelah PUT sukses. Fire-and-forget; backend
      // punya cross-tenant guard + skip URL dari host lain.
      if (savedLogoRef.current && savedLogoRef.current !== logoUrl) {
        void deleteUploaded(savedLogoRef.current);
      }
      if (savedBannerRef.current && savedBannerRef.current !== bannerUrl) {
        void deleteUploaded(savedBannerRef.current);
      }
      savedLogoRef.current = logoUrl;
      savedBannerRef.current = bannerUrl;

      showSuccess("Profil toko tersimpan");
      refresh();
    } catch (err) {
      showError(err);
    } finally {
      setPending(false);
    }
  }

  return (
    <form onSubmit={onSubmit} className="flex flex-col gap-5">
      {isCreating && (
        <div className="rounded-xl border border-brand-200 bg-brand-50 p-4 text-sm text-neutral-800">
          <p className="font-medium text-brand-700">
            Selamat datang! Mari setup toko-mu dulu.
          </p>
          <p className="mt-1 text-neutral-700">
            Pilih nama toko dan URL singkat (slug) - sisanya bisa diisi kapan saja.
          </p>
        </div>
      )}

      <Card>
        <div className="mb-4">
          <h2 className="font-semibold text-neutral-900">Informasi Dasar</h2>
          <p className="mt-0.5 text-sm text-neutral-500">
            Yang akan dilihat pembeli di halaman katalog kamu.
          </p>
        </div>

        <div className="grid gap-4 sm:grid-cols-2">
          <div className="flex flex-col gap-1.5 sm:col-span-2">
            <Label htmlFor="name">Nama Toko *</Label>
            <Input
              id="name"
              name="name"
              required
              defaultValue={initial?.name ?? ""}
              placeholder="Warung Bu Sari"
            />
          </div>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="slug">URL Toko *</Label>
            <div className="flex items-stretch">
              <span className="inline-flex items-center rounded-l-lg border border-r-0 border-neutral-200 bg-neutral-50 px-3 text-sm text-neutral-500">
                sellon.id/
              </span>
              <Input
                id="slug"
                name="slug"
                required
                disabled={!isCreating}
                defaultValue={initial?.slug ?? ""}
                placeholder="warung-bu-sari"
                className="rounded-l-none"
              />
            </div>
            {!isCreating && (
              <p className="text-xs text-neutral-500">URL toko tidak bisa diubah setelah dibuat.</p>
            )}
          </div>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="category">Kategori Usaha</Label>
            <Select
              id="category"
              name="category"
              defaultValue={initial?.category ?? ""}
            >
              <option value="">- Pilih kategori -</option>
              {categories.map((c) => (
                <option key={c} value={c}>{c}</option>
              ))}
            </Select>
          </div>
          <div className="flex flex-col gap-1.5 sm:col-span-2">
            <Label htmlFor="description">Deskripsi Toko</Label>
            <textarea
              id="description"
              name="description"
              rows={3}
              defaultValue={initial?.description ?? ""}
              placeholder="Ceritakan singkat tentang toko-mu - produk apa, lokasi, kapan buka, kenapa pelanggan harus pilih kamu."
              className="rounded-lg border border-neutral-200 bg-white px-3 py-2 text-sm text-neutral-900 placeholder:text-neutral-400 focus:border-brand-500 focus:outline-none focus:ring-2 focus:ring-brand-500/30"
            />
          </div>
          <div className="flex flex-col gap-1.5 sm:col-span-2">
            <Label>Logo Toko</Label>
            <ImageUploadInput
              value={logoUrl}
              onChange={setLogoUrl}
              kind="logo"
              shape="square"
            />
            <p className="text-xs text-neutral-500">
              PNG/JPG kotak (~512×512) untuk avatar toko.
            </p>
          </div>
          <div className="flex flex-col gap-1.5 sm:col-span-2">
            <Label htmlFor="tagline">Tagline</Label>
            <Input
              id="tagline"
              name="tagline"
              maxLength={120}
              defaultValue={initial?.tagline ?? ""}
              placeholder="Mis: Kopi Sangrai Lokal Terbaik di Jogja"
            />
            <p className="text-xs text-neutral-500">
              Satu kalimat catchy. Muncul di banner halaman toko.
            </p>
          </div>
          <div className="flex flex-col gap-1.5 sm:col-span-2">
            <Label>Banner Toko</Label>
            <ImageUploadInput
              value={bannerUrl}
              onChange={setBannerUrl}
              kind="banner"
              shape="wide"
            />
            <p className="text-xs text-neutral-500">
              Gambar landscape (~1600×500) untuk hero halaman toko. Kosongkan
              jika tidak pakai.
            </p>
          </div>
        </div>
      </Card>

      <Card>
        <div className="mb-4">
          <h2 className="font-semibold text-neutral-900">Kontak & Lokasi</h2>
          <p className="mt-0.5 text-sm text-neutral-500">
            Bantu pembeli mengenal toko-mu.
          </p>
        </div>

        <div className="grid gap-4 sm:grid-cols-2">
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="whatsapp_number">Nomor WhatsApp (publik)</Label>
            <Input
              id="whatsapp_number"
              name="whatsapp_number"
              type="tel"
              defaultValue={initial?.whatsapp_number ?? ""}
              placeholder="62812-3456-7890"
            />
            <p className="text-xs text-neutral-500">
              Dipakai pembeli untuk hubungi toko.
            </p>
          </div>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="city">Kota</Label>
            <Input
              id="city"
              name="city"
              defaultValue={initial?.city ?? ""}
              placeholder="Yogyakarta"
            />
          </div>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="instagram">Instagram</Label>
            <Input
              id="instagram"
              name="instagram"
              defaultValue={initial?.instagram ?? ""}
              placeholder="@warung_bu_sari"
            />
          </div>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="tiktok">TikTok</Label>
            <Input
              id="tiktok"
              name="tiktok"
              defaultValue={initial?.tiktok ?? ""}
              placeholder="@warungbusari"
            />
          </div>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="threads">Threads</Label>
            <Input
              id="threads"
              name="threads"
              defaultValue={initial?.threads ?? ""}
              placeholder="@warung_bu_sari"
            />
          </div>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="x">X (Twitter)</Label>
            <Input
              id="x"
              name="x"
              defaultValue={initial?.x ?? ""}
              placeholder="@warungbusari"
            />
            <p className="text-xs text-neutral-500">Boleh tulis @username atau tempel link profil.</p>
          </div>
        </div>
      </Card>

      {!isCreating && (
        <>
          <Card>
            <div className="mb-4">
              <h2 className="font-semibold text-neutral-900">Jam Buka</h2>
              <p className="mt-0.5 text-sm text-neutral-500">
                Atur jam operasional per hari. Tampil di halaman toko.
              </p>
            </div>
            <JamBukaEditor
              name="open_hours"
              initial={initial?.open_hours ?? {}}
            />
          </Card>

          <Card>
            <div className="flex items-start justify-between gap-4">
              <div>
                <h2 className="font-semibold text-neutral-900">Status Toko</h2>
                <p className="mt-0.5 text-sm text-neutral-500">
                  Saat dimatikan, halaman publik tampil &ldquo;sedang tutup&rdquo; dan tidak
                  bisa terima order baru. Override jam buka di atas.
                </p>
              </div>
              <label
                htmlFor="is_open_toggle"
                className="flex cursor-pointer items-center gap-3"
              >
                <Switch
                  id="is_open_toggle"
                  name="is_open"
                  checked={isOpen}
                  onChange={(e) => setIsOpen(e.target.checked)}
                />
                <Badge variant={isOpen ? "success" : "default"}>
                  {isOpen ? "Toko buka" : "Toko tutup"}
                </Badge>
              </label>
            </div>
          </Card>
        </>
      )}

      <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-end">
        <Button type="submit" size="md" disabled={pending} className="w-full sm:w-auto">
          <Save className="size-4" aria-hidden />
          {pending ? "Menyimpan…" : isCreating ? "Buat Toko" : "Simpan Perubahan"}
        </Button>
        {!isCreating && initial && (
          <a
            href={`https://sellon.id/${initial.slug}`}
            target="_blank"
            rel="noopener noreferrer"
            className="w-full sm:w-auto"
          >
            <Button type="button" variant="outline" size="md" className="w-full">
              <ExternalLink className="size-4" aria-hidden />
              Lihat Halaman Toko
            </Button>
          </a>
        )}
      </div>
    </form>
  );
}
