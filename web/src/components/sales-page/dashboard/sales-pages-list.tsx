"use client";

import { useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { BarChart3, Copy, ExternalLink, MoreHorizontal, Pencil, Trash2 } from "lucide-react";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { formatRupiah } from "@/lib/format";
import { salesPageUrl, type SalesPageListRow, type SalesPageStoreInfo } from "@/lib/sales-page";
import { SITE_URL } from "@/lib/seo";
import { showError, showSuccess } from "@/lib/toast";

const apiBase = process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080";

type Props = {
  pages: SalesPageListRow[];
  store: SalesPageStoreInfo;
};

export function SalesPagesList({ pages, store }: Props) {
  const { refresh, push } = useRouter();
  const [busy, setBusy] = useState<string | null>(null);
  const [toDelete, setToDelete] = useState<SalesPageListRow | null>(null);
  const [menu, setMenu] = useState<string | null>(null);

  async function call(path: string, method: string) {
    const res = await fetch(`${apiBase}/api/v1/sales-pages${path}`, { method, credentials: "include" });
    const data = res.status === 204 ? {} : await res.json().catch(() => ({}));
    if (!res.ok) throw new Error(data.error || `HTTP ${res.status}`);
    return data;
  }

  async function duplicate(p: SalesPageListRow) {
    setBusy(p.id);
    setMenu(null);
    try {
      const data = await call(`/${p.id}/duplicate`, "POST");
      showSuccess("Halaman diduplikat sebagai draft");
      push(`/sales-pages/${data.page.id}`);
    } catch (err) {
      showError(err);
    } finally {
      setBusy(null);
    }
  }

  async function remove() {
    if (!toDelete) return;
    setBusy(toDelete.id);
    try {
      await call(`/${toDelete.id}`, "DELETE");
      showSuccess("Halaman dihapus");
      setToDelete(null);
      refresh();
    } catch (err) {
      showError(err);
    } finally {
      setBusy(null);
    }
  }

  async function copyLink(p: SalesPageListRow) {
    try {
      await navigator.clipboard.writeText(salesPageUrl(store, p.slug, SITE_URL));
      showSuccess("Link disalin");
    } catch {
      showError("Gagal menyalin link");
    }
  }

  return (
    <>
      <ul className="grid gap-3">
        {pages.map((p) => {
          const url = salesPageUrl(store, p.slug, SITE_URL);
          const live = p.status === "published";
          const conv = p.views_30d > 0 ? ((p.paid_orders / p.views_30d) * 100).toFixed(1) : null;
          return (
            <li
              key={p.id}
              className="flex flex-col gap-4 rounded-xl border border-neutral-200 bg-white p-4 shadow-soft sm:flex-row sm:items-center"
            >
              <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-center gap-2">
                  <Link
                    href={`/sales-pages/${p.id}`}
                    className="truncate font-semibold text-neutral-900 hover:text-brand-700"
                  >
                    {p.title}
                  </Link>
                  <Badge variant={live ? "success" : "default"}>{live ? "Terbit" : "Draft"}</Badge>
                  {p.over_quota && (
                    <Badge variant="warning" title="Paketmu sekarang memuat lebih sedikit halaman; halaman terlama yang dihitung.">
                      Di luar kuota · tidak tampil
                    </Badge>
                  )}
                </div>
                <p className="mt-1 truncate text-xs text-neutral-500">{url.replace(/^https?:\/\//, "")}</p>
              </div>

              <dl className="grid grid-cols-3 gap-4 text-sm sm:w-80">
                <div>
                  <dt className="text-xs text-neutral-500">Kunjungan 30h</dt>
                  <dd className="font-semibold tabular-nums text-neutral-900">{p.views_30d.toLocaleString("id-ID")}</dd>
                </div>
                <div>
                  <dt className="text-xs text-neutral-500">Terjual</dt>
                  <dd className="font-semibold tabular-nums text-neutral-900">
                    {p.paid_orders.toLocaleString("id-ID")}
                    {conv && <span className="ml-1 text-xs font-normal text-neutral-500">({conv}%)</span>}
                  </dd>
                </div>
                <div>
                  <dt className="text-xs text-neutral-500">Omzet</dt>
                  <dd className="truncate font-semibold tabular-nums text-neutral-900">{formatRupiah(p.revenue_cents)}</dd>
                </div>
              </dl>

              <div className="relative flex shrink-0 items-center gap-1.5">
                <Button size="sm" variant="outline" onClick={() => push(`/sales-pages/${p.id}`)}>
                  <Pencil className="size-3.5" aria-hidden />
                  Edit
                </Button>
                <Button
                  size="sm"
                  variant="ghost"
                  aria-label="Menu lainnya"
                  aria-expanded={menu === p.id}
                  onClick={() => setMenu(menu === p.id ? null : p.id)}
                  disabled={busy === p.id}
                >
                  <MoreHorizontal className="size-4" />
                </Button>
                {menu === p.id && (
                  <div
                    role="menu"
                    className="absolute right-0 top-10 z-20 flex w-48 flex-col rounded-xl border border-neutral-200 bg-white p-1 shadow-popout"
                  >
                    <Link
                      role="menuitem"
                      href={`/sales-pages/${p.id}/stats`}
                      className="flex items-center gap-2 rounded-lg px-3 py-2 text-sm text-neutral-700 hover:bg-neutral-50"
                    >
                      <BarChart3 className="size-4" aria-hidden /> Statistik
                    </Link>
                    {live && (
                      <a
                        role="menuitem"
                        href={url}
                        target="_blank"
                        rel="noopener noreferrer"
                        className="flex items-center gap-2 rounded-lg px-3 py-2 text-sm text-neutral-700 hover:bg-neutral-50"
                      >
                        <ExternalLink className="size-4" aria-hidden /> Lihat halaman
                      </a>
                    )}
                    {live && (
                      <button
                        role="menuitem"
                        type="button"
                        onClick={() => {
                          setMenu(null);
                          void copyLink(p);
                        }}
                        className="flex items-center gap-2 rounded-lg px-3 py-2 text-left text-sm text-neutral-700 hover:bg-neutral-50"
                      >
                        <Copy className="size-4" aria-hidden /> Salin link
                      </button>
                    )}
                    <button
                      role="menuitem"
                      type="button"
                      onClick={() => duplicate(p)}
                      className="flex items-center gap-2 rounded-lg px-3 py-2 text-left text-sm text-neutral-700 hover:bg-neutral-50"
                    >
                      <Copy className="size-4" aria-hidden /> Duplikat
                    </button>
                    <button
                      role="menuitem"
                      type="button"
                      onClick={() => {
                        setMenu(null);
                        setToDelete(p);
                      }}
                      className="flex items-center gap-2 rounded-lg px-3 py-2 text-left text-sm text-danger hover:bg-danger/5"
                    >
                      <Trash2 className="size-4" aria-hidden /> Hapus
                    </button>
                  </div>
                )}
              </div>
            </li>
          );
        })}
      </ul>

      <ConfirmDialog
        open={!!toDelete}
        onClose={() => setToDelete(null)}
        onConfirm={remove}
        kind="danger"
        busy={!!toDelete && busy === toDelete.id}
        title={`Hapus "${toDelete?.title ?? ""}"?`}
        description="Link halaman ini langsung mati, termasuk yang sedang dipakai di iklan. Riwayat pesanan dari halaman ini tetap tersimpan."
        confirmLabel="Hapus Halaman"
      />
    </>
  );
}
