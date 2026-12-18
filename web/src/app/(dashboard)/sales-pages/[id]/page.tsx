import { notFound, redirect } from "next/navigation";

import { SalesPageEditor } from "@/components/sales-page/editor/sales-page-editor";
import type { SPPayment, SPProduct, SPStore } from "@/components/sales-page/types";
import { draftFromRecord, type SalesPageRecord, type SalesPageStoreInfo } from "@/lib/sales-page";
import { getMe, hasFeature } from "@/lib/server-auth";
import { publicServerApi, serverApi } from "@/lib/server-api";

export const metadata = { title: "Edit Halaman Jualan" };

type Params = Promise<{ id: string }>;

// Full-screen editor: deliberately outside DashboardShell — the sidebar would
// take the width the side-by-side preview needs.
export default async function SalesPageEditorPage({ params }: { params: Params }) {
  const me = await getMe();
  if (!me) redirect("/login");
  if (!(await hasFeature("sales_pages"))) redirect("/sales-pages");

  const { id } = await params;
  const data = await serverApi<{ page: SalesPageRecord; store: SalesPageStoreInfo }>(
    `/api/v1/sales-pages/${encodeURIComponent(id)}`,
  );
  if (!data) notFound();

  // The editor previews with exactly what a buyer would get: the public
  // storefront payload (active products only, with variants and add-ons).
  const sf = await publicServerApi<{ store: SPStore; payment: SPPayment; products: SPProduct[] }>(
    `/api/v1/storefront/${data.store.slug}`,
  );
  if (!sf) notFound();

  return (
    <SalesPageEditor
      record={data.page}
      initial={draftFromRecord(data.page)}
      storeInfo={data.store}
      store={sf.store}
      products={sf.products}
      payment={sf.payment}
    />
  );
}
