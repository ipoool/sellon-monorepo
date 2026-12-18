import Link from "next/link";
import { redirect } from "next/navigation";
import { MousePointerClick, PanelsTopLeft, ShoppingCart, Target } from "lucide-react";

import { DashboardShell } from "@/components/layout/dashboard-shell";
import { Card } from "@/components/ui/card";
import { UpgradePrompt } from "@/components/ui/upgrade-prompt";
import { NewSalesPageDialog, type PickableProduct } from "@/components/sales-page/dashboard/new-page-dialog";
import { SalesPagesList } from "@/components/sales-page/dashboard/sales-pages-list";
import { getMe, hasFeature } from "@/lib/server-auth";
import { publicServerApi, serverApi } from "@/lib/server-api";
import type { SalesPageListRow, SalesPageStoreInfo } from "@/lib/sales-page";

export const metadata = { title: "Halaman Jualan" };

type ListResp = {
  pages: SalesPageListRow[];
  limit: number;
  store: SalesPageStoreInfo;
};

export default async function SalesPagesPage() {
  const me = await getMe();
  if (!me) redirect("/login");

  if (!(await hasFeature("sales_pages"))) {
    return (
      <DashboardShell me={me} pageTitle="Halaman Jualan" pageSubtitle="Landing page untuk iklan">
        <UpgradePrompt
          feature="Halaman Jualan"
          tier="pro"
          description="Bikin landing page satu halaman untuk iklan Meta/TikTok: susun section dengan drag & drop, pembeli checkout langsung di halaman, dan setiap penjualan tercatat lengkap dengan kampanye iklannya."
        />
      </DashboardShell>
    );
  }

  const data = await serverApi<ListResp>("/api/v1/sales-pages");
  const pages = data?.pages ?? [];
  const limit = data?.limit ?? -1;
  const store = data?.store ?? { slug: "", custom_domain: "", meta_pixel_id: "", meta_enabled: false };

  const sf = store.slug
    ? await publicServerApi<{ products: PickableProduct[] }>(`/api/v1/storefront/${store.slug}`)
    : null;
  const products = (sf?.products ?? []).map((p) => ({ id: p.id, name: p.name, price_cents: p.price_cents }));

  const quotaReached = limit >= 0 && pages.length >= limit;
  const subtitle =
    limit >= 0 ? `${pages.length} dari ${limit} halaman terpakai` : `${pages.length} halaman`;

  return (
    <DashboardShell
      me={me}
      pageTitle="Halaman Jualan"
      pageSubtitle={subtitle}
      actions={pages.length > 0 ? <NewSalesPageDialog products={products} quotaReached={quotaReached} limit={limit} /> : undefined}
    >
      {!store.meta_enabled && pages.length > 0 && (
        <p className="mb-4 rounded-xl border border-warning/40 bg-warning/10 px-4 py-3 text-sm text-neutral-800">
          Meta Pixel toko belum aktif, jadi konversi dari halaman ini belum terkirim ke Meta Ads.{" "}
          <Link href="/settings/meta" className="font-semibold text-brand-700 underline">
            Atur Integrasi Meta
          </Link>
        </p>
      )}

      {pages.length === 0 ? (
        <Card className="py-14 text-center">
          <div className="mx-auto flex size-14 items-center justify-center rounded-full bg-brand-50 text-brand-700">
            <PanelsTopLeft className="size-7" aria-hidden />
          </div>
          <h2 className="mt-4 font-display text-xl font-semibold text-neutral-900">Bikin halaman khusus untuk iklanmu</h2>
          <p className="mx-auto mt-2 max-w-lg text-sm text-neutral-600">
            Satu halaman fokus untuk satu produk atau promo. Susun section dengan drag &amp; drop, pembeli langsung
            pesan dan bayar di halaman itu, dan kamu bisa lihat iklan mana yang benar-benar menghasilkan penjualan.
          </p>
          <ul className="mx-auto mt-6 grid max-w-2xl gap-3 text-left sm:grid-cols-3">
            {[
              { icon: MousePointerClick, title: "Drag & drop", text: "14 jenis section, preview HP & desktop." },
              { icon: ShoppingCart, title: "Checkout di tempat", text: "Tanpa pindah halaman, tanpa keranjang." },
              { icon: Target, title: "Tracking iklan", text: "Meta Pixel, TikTok, GA4, dan UTM per pesanan." },
            ].map((f) => (
              <li key={f.title} className="rounded-xl border border-neutral-200 p-3">
                <f.icon className="size-5 text-brand-700" aria-hidden />
                <p className="mt-2 text-sm font-semibold text-neutral-900">{f.title}</p>
                <p className="text-xs text-neutral-600">{f.text}</p>
              </li>
            ))}
          </ul>
          <div className="mt-6 inline-block">
            <NewSalesPageDialog
              products={products}
              quotaReached={quotaReached}
              limit={limit}
              label="Buat Halaman Pertama"
            />
          </div>
        </Card>
      ) : (
        <SalesPagesList pages={pages} store={store} />
      )}
    </DashboardShell>
  );
}
