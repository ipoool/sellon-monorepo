import Link from "next/link";
import { notFound, redirect } from "next/navigation";
import { ArrowLeft, Pencil } from "lucide-react";

import { DashboardShell } from "@/components/layout/dashboard-shell";
import { Card } from "@/components/ui/card";
import { Stat } from "@/components/ui/stat";
import { SalesPageStatsChart } from "@/components/sales-page/dashboard/stats-chart";
import { formatRupiah } from "@/lib/format";
import type { SalesPageRecord, SalesPageStoreInfo } from "@/lib/sales-page";
import { getMe, hasFeature } from "@/lib/server-auth";
import { serverApi } from "@/lib/server-api";
import { cn } from "@/lib/utils";

export const metadata = { title: "Statistik Halaman Jualan" };

type Day = {
  day: string;
  views: number;
  cta_clicks: number;
  checkout_starts: number;
  orders: number;
  paid_orders: number;
  revenue_cents: number;
};

type StatsResp = {
  days: number;
  series: Day[];
  totals: Omit<Day, "day">;
  sources: { source: string; campaign: string; orders: number; paid_orders: number; revenue_cents: number }[];
};

const RANGES = [7, 30, 90] as const;

function pct(a: number, b: number): string {
  if (b <= 0) return "—";
  return `${((a / b) * 100).toFixed(1)}%`;
}

export default async function SalesPageStatsPage({
  params,
  searchParams,
}: {
  params: Promise<{ id: string }>;
  searchParams: Promise<{ days?: string }>;
}) {
  const me = await getMe();
  if (!me) redirect("/login");
  if (!(await hasFeature("sales_pages"))) redirect("/sales-pages");

  const { id } = await params;
  const { days: daysParam } = await searchParams;
  const days = RANGES.includes(Number(daysParam) as (typeof RANGES)[number]) ? Number(daysParam) : 30;

  const [page, stats] = await Promise.all([
    serverApi<{ page: SalesPageRecord; store: SalesPageStoreInfo }>(`/api/v1/sales-pages/${encodeURIComponent(id)}`),
    serverApi<StatsResp>(`/api/v1/sales-pages/${encodeURIComponent(id)}/stats?days=${days}`),
  ]);
  if (!page || !stats) notFound();

  const t = stats.totals;
  const funnel = [
    { label: "Kunjungan", value: t.views, note: "sekali per sesi" },
    { label: "Klik tombol", value: t.cta_clicks, note: "WhatsApp / link" },
    { label: "Mulai checkout", value: t.checkout_starts, note: "lewat langkah 1" },
    { label: "Pesanan masuk", value: t.orders, note: "semua status" },
    { label: "Terbayar", value: t.paid_orders, note: "dihitung omzet" },
  ];
  const max = Math.max(1, ...funnel.map((f) => f.value));

  return (
    <DashboardShell
      me={me}
      pageTitle={page.page.title}
      pageSubtitle={`Statistik ${days} hari terakhir (WIB)`}
      actions={
        <div className="flex gap-2">
          <Link
            href="/sales-pages"
            className="inline-flex h-9 items-center gap-1.5 rounded-lg border border-neutral-300 px-3 text-sm text-neutral-700 hover:bg-neutral-50"
          >
            <ArrowLeft className="size-4" aria-hidden /> Daftar
          </Link>
          <Link
            href={`/sales-pages/${id}`}
            className="inline-flex h-9 items-center gap-1.5 rounded-lg bg-brand-700 px-3 text-sm font-medium text-white hover:bg-brand-800"
          >
            <Pencil className="size-4" aria-hidden /> Edit
          </Link>
        </div>
      }
    >
      <nav aria-label="Rentang waktu" className="mb-4 flex gap-1 rounded-lg bg-neutral-100 p-0.5 sm:w-fit">
        {RANGES.map((r) => (
          <Link
            key={r}
            href={`/sales-pages/${id}/stats?days=${r}`}
            aria-current={r === days ? "page" : undefined}
            className={cn(
              "flex-1 whitespace-nowrap rounded-md px-3 py-1.5 text-center text-sm font-medium",
              r === days ? "bg-white text-neutral-900 shadow-soft" : "text-neutral-600 hover:text-neutral-900",
            )}
          >
            {r} hari
          </Link>
        ))}
      </nav>

      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <Stat label="Kunjungan" value={t.views.toLocaleString("id-ID")} />
        <Stat label="Pesanan terbayar" value={t.paid_orders.toLocaleString("id-ID")} />
        <Stat label="Konversi" value={pct(t.paid_orders, t.views)} />
        <Stat label="Omzet" value={formatRupiah(t.revenue_cents)} />
      </div>

      <div className="mt-4 grid gap-4 lg:grid-cols-5">
        <Card className="lg:col-span-3">
          <h2 className="mb-3 font-semibold text-neutral-900">Harian</h2>
          <SalesPageStatsChart series={stats.series} />
        </Card>

        <Card className="lg:col-span-2">
          <h2 className="mb-4 font-semibold text-neutral-900">Corong penjualan</h2>
          <ol className="flex flex-col gap-3">
            {funnel.map((f, i) => (
              <li key={f.label}>
                <div className="mb-1 flex items-baseline justify-between gap-2 text-sm">
                  <span className="font-medium text-neutral-800">
                    {f.label} <span className="text-xs font-normal text-neutral-500">· {f.note}</span>
                  </span>
                  <span className="tabular-nums text-neutral-900">
                    {f.value.toLocaleString("id-ID")}
                    {i > 0 && <span className="ml-1.5 text-xs text-neutral-500">{pct(f.value, funnel[0].value)}</span>}
                  </span>
                </div>
                <div className="h-2 overflow-hidden rounded-full bg-neutral-100">
                  <div className="h-full rounded-full bg-brand-500" style={{ width: `${(f.value / max) * 100}%` }} />
                </div>
              </li>
            ))}
          </ol>
        </Card>
      </div>

      <Card className="mt-4">
        <h2 className="font-semibold text-neutral-900">Sumber pesanan</h2>
        <p className="mb-3 text-xs text-neutral-500">
          Dari parameter UTM di link iklan (atau ID klik Meta/TikTok/Google). Buat link berparameter di editor → tab Iklan &amp; SEO.
        </p>
        {stats.sources.length === 0 ? (
          <p className="rounded-lg bg-neutral-50 p-6 text-center text-sm text-neutral-500">Belum ada pesanan dalam rentang ini.</p>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full min-w-[480px] text-sm">
              <thead>
                <tr className="border-b border-neutral-200 text-left text-xs text-neutral-500">
                  <th className="py-2 pr-3 font-medium">Sumber</th>
                  <th className="py-2 pr-3 font-medium">Kampanye</th>
                  <th className="py-2 pr-3 text-right font-medium">Pesanan</th>
                  <th className="py-2 pr-3 text-right font-medium">Terbayar</th>
                  <th className="py-2 text-right font-medium">Omzet</th>
                </tr>
              </thead>
              <tbody>
                {stats.sources.map((s, i) => (
                  <tr key={i} className="border-b border-neutral-100 last:border-0">
                    <td className="py-2 pr-3 font-medium text-neutral-900">{s.source || "Langsung / tanpa UTM"}</td>
                    <td className="py-2 pr-3 text-neutral-700">{s.campaign || "—"}</td>
                    <td className="py-2 pr-3 text-right tabular-nums">{s.orders.toLocaleString("id-ID")}</td>
                    <td className="py-2 pr-3 text-right tabular-nums">{s.paid_orders.toLocaleString("id-ID")}</td>
                    <td className="py-2 text-right tabular-nums">{formatRupiah(s.revenue_cents)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>
    </DashboardShell>
  );
}
