"use client";

import { useCallback, useEffect, useMemo, useReducer, useState } from "react";
import Link from "next/link";
import {
  ArrowLeft,
  BarChart3,
  ExternalLink,
  Monitor,
  Plus,
  Redo2,
  Smartphone,
  Undo2,
} from "lucide-react";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  MAX_SECTIONS,
  SECTION_META,
  SECTION_ORDER,
  SLUG_PATTERN,
  TRACKER_PATTERNS,
  blankSection,
  newSectionId,
  salesPageUrl,
  type SalesPageDraft,
  type SalesPageRecord,
  type SalesPageSettings,
  type SalesPageStoreInfo,
  type SalesSection,
  type SalesSectionType,
} from "@/lib/sales-page";
import { SITE_URL } from "@/lib/seo";
import { showError, showInfo, showSuccess } from "@/lib/toast";
import { cn } from "@/lib/utils";

import { SalesPageView } from "../sales-page-view";
import type { SPPayment, SPProduct, SPStore } from "../types";
import { SettingsPanel, TrackingPanel } from "./page-panels";
import { SortableSections } from "./sortable-sections";

const apiBase = process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080";

// ── Undo history ─────────────────────────────────────────────────────────

type History = { past: SalesPageDraft[]; present: SalesPageDraft; future: SalesPageDraft[]; lastAt: number };
type Action =
  | { type: "set"; draft: SalesPageDraft; coalesce?: boolean }
  | { type: "undo" }
  | { type: "redo" };

const MAX_HISTORY = 60;

function historyReducer(h: History, a: Action): History {
  switch (a.type) {
    case "set": {
      const now = Date.now();
      // Typing produces a change per keystroke; edits within 700 ms fold
      // into one undo step so Ctrl+Z undoes a word, not a letter.
      if (a.coalesce && now - h.lastAt < 700 && h.past.length > 0) {
        return { ...h, present: a.draft, future: [], lastAt: now };
      }
      return {
        past: [...h.past, h.present].slice(-MAX_HISTORY),
        present: a.draft,
        future: [],
        lastAt: now,
      };
    }
    case "undo": {
      if (h.past.length === 0) return h;
      const prev = h.past[h.past.length - 1];
      return { past: h.past.slice(0, -1), present: prev, future: [h.present, ...h.future], lastAt: 0 };
    }
    case "redo": {
      if (h.future.length === 0) return h;
      const [next, ...rest] = h.future;
      return { past: [...h.past, h.present], present: next, future: rest, lastAt: 0 };
    }
  }
}

type Tab = "sections" | "page" | "tracking";

type Props = {
  record: SalesPageRecord;
  initial: SalesPageDraft;
  storeInfo: SalesPageStoreInfo;
  store: SPStore;
  products: SPProduct[];
  payment: SPPayment | null;
};

export function SalesPageEditor({ record, initial, storeInfo, store, products, payment }: Props) {
  const [hist, dispatch] = useReducer(historyReducer, { past: [], present: initial, future: [], lastAt: 0 });
  const draft = hist.present;
  const [saved, setSaved] = useState(() => JSON.stringify(initial));
  const [status, setStatus] = useState(record.status);
  const [busy, setBusy] = useState<"save" | "publish" | null>(null);
  const [tab, setTab] = useState<Tab>("sections");
  const [selected, setSelected] = useState<string | null>(initial.content.sections[0]?.id ?? null);
  const [device, setDevice] = useState<"mobile" | "desktop">("mobile");
  const [mobileView, setMobileView] = useState<"edit" | "preview">("edit");
  const [publishedSlug, setPublishedSlug] = useState(record.slug);

  const serialized = useMemo(() => JSON.stringify(draft), [draft]);
  const dirty = serialized !== saved;

  const update = useCallback(
    (fn: (d: SalesPageDraft) => SalesPageDraft, coalesce = true) => dispatch({ type: "set", draft: fn(hist.present), coalesce }),
    [hist.present],
  );
  const setSections = (sections: SalesSection[], coalesce = true) =>
    update((d) => ({ ...d, content: { ...d.content, sections } }), coalesce);
  const setSettings = (patch: Partial<SalesPageSettings>) =>
    update((d) => ({ ...d, content: { ...d.content, settings: { ...d.content.settings, ...patch } } }));

  // Leaving with unsaved edits: a published page keeps serving the old
  // version, which is easy to miss — so ask.
  useEffect(() => {
    if (!dirty) return;
    const h = (e: BeforeUnloadEvent) => {
      e.preventDefault();
    };
    window.addEventListener("beforeunload", h);
    return () => window.removeEventListener("beforeunload", h);
  }, [dirty]);

  function validate(): string | null {
    if (!draft.title.trim()) return "Judul halaman wajib diisi";
    if (!SLUG_PATTERN.test(draft.slug)) return "Alamat halaman belum valid (tab Halaman)";
    if (draft.tiktok_pixel_id && !TRACKER_PATTERNS.tiktok.test(draft.tiktok_pixel_id)) return "ID TikTok Pixel belum valid";
    if (draft.ga4_measurement_id && !TRACKER_PATTERNS.ga4.test(draft.ga4_measurement_id)) return "ID Google Analytics belum valid";
    if (draft.gtm_container_id && !TRACKER_PATTERNS.gtm.test(draft.gtm_container_id)) return "ID Google Tag Manager belum valid";
    return null;
  }

  // No toast on save: the global toaster sits top-right, exactly over this
  // header's Terbitkan button, for 4.5 s. The status line under the title
  // already says whether everything is saved and whether the live page has it.
  async function save(): Promise<boolean> {
    const problem = validate();
    if (problem) {
      showError(problem);
      return false;
    }
    setBusy("save");
    try {
      const res = await fetch(`${apiBase}/api/v1/sales-pages/${record.id}`, {
        method: "PUT",
        credentials: "include",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          title: draft.title,
          slug: draft.slug,
          content: draft.content,
          seo_title: draft.seo_title,
          seo_description: draft.seo_description,
          og_image_url: draft.og_image_url,
          tiktok_pixel_id: draft.tiktok_pixel_id,
          ga4_measurement_id: draft.ga4_measurement_id,
          gtm_container_id: draft.gtm_container_id,
        }),
      });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(data.error || `HTTP ${res.status}`);
      setSaved(serialized);
      setPublishedSlug(draft.slug);
      return true;
    } catch (err) {
      showError(err);
      return false;
    } finally {
      setBusy(null);
    }
  }

  async function setPublished(publish: boolean) {
    if (publish) {
      const hasOrderPath = draft.content.sections.some(
        (s) =>
          (s.type === "order_form" && s.product_ids.length > 0) ||
          (s.type === "hero" && s.cta.action !== "order") ||
          (s.type === "cta" && s.button.action !== "order"),
      );
      if (!hasOrderPath && !draft.content.settings.floating_whatsapp.enabled) {
        showInfo("Tips: tambahkan section Form Pesan atau tombol WhatsApp supaya pengunjung iklan bisa langsung membeli.");
      }
    }
    if (dirty && !(await save())) return;
    setBusy("publish");
    try {
      const res = await fetch(`${apiBase}/api/v1/sales-pages/${record.id}/${publish ? "publish" : "unpublish"}`, {
        method: "POST",
        credentials: "include",
      });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(data.error || `HTTP ${res.status}`);
      setStatus(publish ? "published" : "draft");
      showSuccess(publish ? "Halaman terbit! Link siap dipakai di iklan." : "Halaman dijadikan draft — link tidak bisa dibuka pembeli.");
    } catch (err) {
      showError(err);
    } finally {
      setBusy(null);
    }
  }

  // Keyboard: Ctrl/Cmd+S saves, Ctrl/Cmd+Z / Shift+Z undo and redo — but
  // only outside text fields for undo, where the browser's own undo wins.
  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      const mod = e.metaKey || e.ctrlKey;
      if (!mod) return;
      const k = e.key.toLowerCase();
      if (k === "s") {
        e.preventDefault();
        if (!busy) void save();
        return;
      }
      const t = e.target as HTMLElement | null;
      const typing = t && (t.tagName === "INPUT" || t.tagName === "TEXTAREA" || t.isContentEditable);
      if (typing) return;
      if (k === "z") {
        e.preventDefault();
        dispatch({ type: e.shiftKey ? "redo" : "undo" });
      } else if (k === "y") {
        e.preventDefault();
        dispatch({ type: "redo" });
      }
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  });

  function addSection(type: SalesSectionType) {
    if (draft.content.sections.length >= MAX_SECTIONS) {
      showError(`Maksimal ${MAX_SECTIONS} section per halaman`);
      return;
    }
    const sec = blankSection(type, products[0]?.id ?? "");
    const list = [...draft.content.sections];
    const at = selected ? list.findIndex((s) => s.id === selected) : -1;
    list.splice(at >= 0 ? at + 1 : list.length, 0, sec);
    setSections(list, false);
    setSelected(sec.id);
    setTab("sections");
  }

  function duplicateSection(id: string) {
    const list = [...draft.content.sections];
    const i = list.findIndex((s) => s.id === id);
    if (i < 0 || list.length >= MAX_SECTIONS) return;
    const copy = { ...structuredClone(list[i]), id: newSectionId() };
    list.splice(i + 1, 0, copy);
    setSections(list, false);
    setSelected(copy.id);
  }

  function removeSection(id: string) {
    setSections(
      draft.content.sections.filter((s) => s.id !== id),
      false,
    );
    if (selected === id) setSelected(null);
    showInfo("Section dihapus — tekan Ctrl+Z untuk mengembalikan");
  }

  const liveUrl = salesPageUrl(storeInfo, publishedSlug, SITE_URL);
  const live = status === "published";

  return (
    <div className="flex h-svh flex-col bg-neutral-100">
      {/* Top bar */}
      <header className="flex h-14 shrink-0 items-center gap-2 border-b border-neutral-200 bg-white px-3">
        <Link
          href="/sales-pages"
          aria-label="Kembali ke daftar Halaman Jualan"
          className="flex size-9 items-center justify-center rounded-lg text-neutral-600 hover:bg-neutral-100"
        >
          <ArrowLeft className="size-4" />
        </Link>
        <div className="min-w-0 flex-1">
          <div className="flex items-center gap-2">
            <p className="truncate text-sm font-semibold text-neutral-900">{draft.title || "Tanpa judul"}</p>
            <Badge variant={live ? "success" : "default"} className="shrink-0">
              {live ? "Terbit" : "Draft"}
            </Badge>
          </div>
          <p className="truncate text-[11px] text-neutral-500">
            {dirty
              ? live
                ? "Ada perubahan — belum tampil di halaman live sampai disimpan"
                : "Ada perubahan belum disimpan"
              : live
                ? "Tersimpan · halaman live sudah versi terbaru"
                : "Semua perubahan tersimpan"}
          </p>
        </div>

        <div className="hidden items-center gap-0.5 sm:flex">
          <button
            type="button"
            aria-label="Urungkan (Ctrl+Z)"
            title="Urungkan (Ctrl+Z)"
            disabled={hist.past.length === 0}
            onClick={() => dispatch({ type: "undo" })}
            className="flex size-9 items-center justify-center rounded-lg text-neutral-600 hover:bg-neutral-100 disabled:opacity-30"
          >
            <Undo2 className="size-4" />
          </button>
          <button
            type="button"
            aria-label="Ulangi (Ctrl+Shift+Z)"
            title="Ulangi (Ctrl+Shift+Z)"
            disabled={hist.future.length === 0}
            onClick={() => dispatch({ type: "redo" })}
            className="flex size-9 items-center justify-center rounded-lg text-neutral-600 hover:bg-neutral-100 disabled:opacity-30"
          >
            <Redo2 className="size-4" />
          </button>
        </div>

        <div className="hidden rounded-lg bg-neutral-100 p-0.5 lg:flex" role="radiogroup" aria-label="Ukuran preview">
          {(
            [
              { v: "mobile", icon: Smartphone, label: "HP" },
              { v: "desktop", icon: Monitor, label: "Desktop" },
            ] as const
          ).map((d) => (
            <button
              key={d.v}
              type="button"
              role="radio"
              aria-checked={device === d.v}
              aria-label={`Preview ${d.label}`}
              onClick={() => setDevice(d.v)}
              className={cn(
                "flex h-8 items-center gap-1.5 rounded-md px-2.5 text-xs font-medium",
                device === d.v ? "bg-white text-neutral-900 shadow-soft" : "text-neutral-600",
              )}
            >
              <d.icon className="size-3.5" aria-hidden />
              {d.label}
            </button>
          ))}
        </div>

        <Link
          href={`/sales-pages/${record.id}/stats`}
          className="hidden h-9 items-center gap-1.5 rounded-lg px-2.5 text-sm text-neutral-700 hover:bg-neutral-100 md:flex"
        >
          <BarChart3 className="size-4" aria-hidden /> Statistik
        </Link>
        {live && (
          <a
            href={liveUrl}
            target="_blank"
            rel="noopener noreferrer"
            className="hidden h-9 items-center gap-1.5 rounded-lg px-2.5 text-sm text-neutral-700 hover:bg-neutral-100 md:flex"
          >
            <ExternalLink className="size-4" aria-hidden /> Lihat
          </a>
        )}
        <Button size="sm" variant="outline" onClick={() => save()} disabled={!!busy || !dirty}>
          {busy === "save" ? "Menyimpan…" : "Simpan"}
        </Button>
        {live ? (
          <Button size="sm" variant="ghost" onClick={() => setPublished(false)} disabled={!!busy} className="hidden sm:inline-flex">
            Jadikan Draft
          </Button>
        ) : (
          <Button size="sm" onClick={() => setPublished(true)} disabled={!!busy}>
            {busy === "publish" ? "Menerbitkan…" : "Terbitkan"}
          </Button>
        )}
      </header>

      {/* Mobile: one pane at a time */}
      <div className="flex shrink-0 border-b border-neutral-200 bg-white p-1.5 lg:hidden" role="tablist">
        {(["edit", "preview"] as const).map((v) => (
          <button
            key={v}
            type="button"
            role="tab"
            aria-selected={mobileView === v}
            onClick={() => setMobileView(v)}
            className={cn(
              "flex-1 rounded-md py-1.5 text-sm font-medium",
              mobileView === v ? "bg-neutral-900 text-white" : "text-neutral-600",
            )}
          >
            {v === "edit" ? "Edit" : "Preview"}
          </button>
        ))}
      </div>

      <div className="flex min-h-0 flex-1">
        {/* Left panel */}
        <aside
          className={cn(
            "flex min-h-0 w-full flex-col border-r border-neutral-200 bg-neutral-50 lg:w-[400px] lg:shrink-0",
            mobileView === "preview" && "hidden lg:flex",
          )}
        >
          <div className="flex shrink-0 gap-1 border-b border-neutral-200 bg-white px-2 pt-2" role="tablist" aria-label="Panel editor">
            {(
              [
                { v: "sections", label: "Section" },
                { v: "page", label: "Halaman" },
                { v: "tracking", label: "Iklan & SEO" },
              ] as const
            ).map((t) => (
              <button
                key={t.v}
                type="button"
                role="tab"
                aria-selected={tab === t.v}
                onClick={() => setTab(t.v)}
                className={cn(
                  "-mb-px border-b-2 px-3 py-2 text-sm font-medium",
                  tab === t.v ? "border-brand-600 text-neutral-900" : "border-transparent text-neutral-500 hover:text-neutral-800",
                )}
              >
                {t.label}
              </button>
            ))}
          </div>

          <div className="min-h-0 flex-1 overflow-y-auto p-3">
            {tab === "sections" && (
              <div className="flex flex-col gap-4">
                {draft.content.sections.length === 0 ? (
                  <p className="rounded-xl border border-dashed border-neutral-300 p-6 text-center text-sm text-neutral-500">
                    Belum ada section. Tambahkan dari daftar di bawah.
                  </p>
                ) : (
                  <SortableSections
                    sections={draft.content.sections}
                    products={products}
                    selectedId={selected}
                    onSelect={setSelected}
                    onChange={(s) => setSections(s)}
                    onDuplicate={duplicateSection}
                    onRemove={removeSection}
                  />
                )}
                <div>
                  <p className="mb-2 flex items-center gap-1.5 text-xs font-semibold uppercase tracking-wider text-neutral-500">
                    <Plus className="size-3.5" aria-hidden /> Tambah section
                    {selected && <span className="font-normal normal-case tracking-normal">(di bawah yang dipilih)</span>}
                  </p>
                  <div className="grid grid-cols-2 gap-1.5">
                    {SECTION_ORDER.map((t) => (
                      <button
                        key={t}
                        type="button"
                        onClick={() => addSection(t)}
                        className="flex flex-col items-start rounded-lg border border-neutral-200 bg-white px-2.5 py-2 text-left hover:border-brand-400 hover:bg-brand-50/50"
                      >
                        <span className="text-xs font-semibold text-neutral-900">{SECTION_META[t].label}</span>
                        <span className="line-clamp-1 text-[11px] text-neutral-500">{SECTION_META[t].hint}</span>
                      </button>
                    ))}
                  </div>
                </div>
              </div>
            )}
            {tab === "page" && (
              <SettingsPanel
                draft={draft}
                storeHue={store.theme_hue}
                onDraft={(patch) => update((d) => ({ ...d, ...patch }))}
                onSettings={setSettings}
              />
            )}
            {tab === "tracking" && (
              <TrackingPanel
                draft={draft}
                store={storeInfo}
                published={live}
                onDraft={(patch) => update((d) => ({ ...d, ...patch }))}
              />
            )}
          </div>
        </aside>

        {/* Preview */}
        <main
          className={cn(
            "min-h-0 flex-1 overflow-hidden",
            mobileView === "edit" && "hidden lg:block",
          )}
          aria-label="Preview halaman"
        >
          <div className={cn("flex h-full justify-center", device === "mobile" ? "p-4 lg:p-6" : "p-0 lg:p-4")}>
            <div
              className={cn(
                "relative h-full w-full overflow-y-auto bg-white",
                device === "mobile" ? "max-w-[400px] rounded-[1.75rem] border-[6px] border-neutral-900 shadow-popout" : "rounded-none lg:rounded-xl lg:shadow-elevated",
              )}
            >
              <SalesPageView
                content={draft.content}
                page={{ id: record.id, slug: draft.slug, title: draft.title }}
                store={store}
                products={products}
                payment={payment}
                mode="preview"
                selectedId={selected}
                onSelect={(id) => {
                  setSelected(id);
                  setTab("sections");
                  setMobileView("edit");
                }}
              />
            </div>
          </div>
        </main>
      </div>
    </div>
  );
}
