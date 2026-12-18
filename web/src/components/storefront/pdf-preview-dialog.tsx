"use client";

import { useEffect, useRef, useState, type ReactNode } from "react";
import { FileText, Loader2, X } from "lucide-react";

import { cn } from "@/lib/utils";

const apiBase = process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080";

/**
 * Where the browser should fetch the preview from.
 *
 * In production the API is reached through the same host the page is on —
 * Caddy routes /api/* to it on sellon.id AND on every seller custom domain —
 * so a path keeps the fetch same-origin and clear of CORS (the API only
 * allows WEB_ORIGIN, never a seller's domain). In development the API is a
 * different port, so the absolute URL is used.
 */
function previewSrc(url: string): string {
  try {
    const u = new URL(url);
    if (process.env.NODE_ENV === "production") return u.pathname;
    const api = new URL(apiBase);
    return u.host === api.host ? url : u.pathname;
  } catch {
    return url;
  }
}

type PdfJs = typeof import("pdfjs-dist/legacy/build/pdf.mjs");
let pdfjsPromise: Promise<PdfJs> | null = null;

// pdf.js is ~1 MB with its worker, so it loads only when a preview opens.
// The legacy build carries the polyfills older Android WebViews need.
//
// The worker runs on the main thread: pdf.js picks up a WorkerMessageHandler
// placed on globalThis.pdfjsWorker. A real Web Worker built by the bundler
// loaded but never answered pdf.js's handshake (getDocument hung), and a
// preview is a handful of pages — parsing them inline is not noticeable.
function loadPdfJs(): Promise<PdfJs> {
  if (!pdfjsPromise) {
    pdfjsPromise = (async () => {
      const worker = await import("pdfjs-dist/legacy/build/pdf.worker.min.mjs");
      (globalThis as { pdfjsWorker?: unknown }).pdfjsWorker = worker;
      return import("pdfjs-dist/legacy/build/pdf.mjs");
    })();
    // A failed chunk load should be retried on the next open.
    pdfjsPromise.catch(() => {
      pdfjsPromise = null;
    });
  }
  return pdfjsPromise;
}

type Props = {
  url: string;
  title: string;
  pages: number;
  totalPages: number;
  /** Rendered under the last page, e.g. a "Beli sekarang" button. */
  footer?: ReactNode;
  className?: string;
  /** The trigger's own label; defaults to "Lihat preview". */
  label?: string;
  variant?: "button" | "link";
};

/**
 * A "Lihat preview" trigger plus the reader it opens. The PDF it shows is a
 * separate pages-only object the API cut from the deliverable — never the
 * deliverable itself — so nothing here has to be locked down.
 */
export function PdfPreviewButton({ url, title, pages, totalPages, footer, className, label, variant = "button" }: Props) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const pagesRef = useRef<HTMLDivElement>(null);
  const [open, setOpen] = useState(false);
  const [state, setState] = useState<"idle" | "loading" | "ready" | "error">("idle");
  // Whether a load is running or done. A ref, not state: the load effect must
  // not re-run (and cancel itself) when it flips the visible status.
  const startedRef = useRef(false);

  useEffect(() => {
    const d = dialogRef.current;
    if (!d) return;
    if (open && !d.open) d.showModal();
    if (!open && d.open) d.close();
  }, [open]);

  useEffect(() => {
    if (!open || startedRef.current) return;
    startedRef.current = true;
    let cancelled = false;
    let finished = false;
    setState("loading");
    (async () => {
      try {
        const pdfjs = await loadPdfJs();
        const res = await fetch(previewSrc(url));
        if (!res.ok) throw new Error(`HTTP ${res.status}`);
        const data = new Uint8Array(await res.arrayBuffer());
        const doc = await pdfjs.getDocument({ data }).promise;
        const host = pagesRef.current;
        if (!host || cancelled) return;
        host.replaceChildren();
        const width = Math.min(host.clientWidth || 640, 900);
        const ratio = Math.min(window.devicePixelRatio || 1, 2);
        for (let i = 1; i <= doc.numPages; i++) {
          const page = await doc.getPage(i);
          const base = page.getViewport({ scale: 1 });
          const viewport = page.getViewport({ scale: (width / base.width) * ratio });
          const canvas = document.createElement("canvas");
          canvas.width = Math.floor(viewport.width);
          canvas.height = Math.floor(viewport.height);
          canvas.style.width = "100%";
          canvas.className = "block rounded-md bg-white shadow-card";
          canvas.setAttribute("aria-label", `Halaman ${i}`);
          canvas.oncontextmenu = (e) => e.preventDefault();
          host.appendChild(canvas);
          const ctx = canvas.getContext("2d");
          if (!ctx) continue;
          await page.render({ canvasContext: ctx, viewport }).promise;
          if (cancelled) return;
          if (i === 1) setState("ready");
        }
        finished = true;
        if (!cancelled) setState("ready");
      } catch {
        if (!cancelled) setState("error");
        startedRef.current = false;
      }
    })();
    return () => {
      cancelled = true;
      // Interrupted (StrictMode's dev remount, or closed mid-load): let the
      // next run start over instead of finding the load "already started".
      if (!finished) startedRef.current = false;
    };
  }, [open, url]);

  const remaining = Math.max(0, totalPages - pages);

  return (
    <>
      <button
        type="button"
        onClick={() => setOpen(true)}
        className={cn(
          variant === "button"
            ? "inline-flex min-h-11 items-center justify-center gap-2 rounded-xl border border-neutral-300 bg-white px-4 py-2.5 text-sm font-semibold text-neutral-800 transition-colors hover:bg-neutral-50"
            : "inline-flex items-center gap-1.5 text-sm font-semibold text-brand-700 hover:underline",
          className,
        )}
      >
        <FileText className="size-4 shrink-0" aria-hidden />
        {label ?? `Lihat preview (${pages} halaman)`}
      </button>
      <dialog
        ref={dialogRef}
        onClose={() => {
          setOpen(false);
          // A failed load retries on the next open instead of staying broken.
          if (state === "error") {
            startedRef.current = false;
            setState("idle");
          }
        }}
        aria-label={`Preview ${title}`}
        className="m-auto h-[min(92svh,60rem)] w-[calc(100%-1rem)] max-w-3xl overflow-hidden rounded-2xl bg-neutral-100 p-0 text-left shadow-popout backdrop:bg-neutral-900/60"
      >
        <div className="flex h-full flex-col">
          <div className="flex shrink-0 items-center gap-3 border-b border-neutral-200 bg-white px-4 py-3">
            <div className="min-w-0 flex-1">
              <p className="truncate text-sm font-semibold text-neutral-900">{title}</p>
              <p className="text-xs text-neutral-500">
                Preview {pages} dari {totalPages} halaman
              </p>
            </div>
            <button
              type="button"
              onClick={() => setOpen(false)}
              aria-label="Tutup preview"
              className="flex size-9 items-center justify-center rounded-lg text-neutral-600 hover:bg-neutral-100"
            >
              <X className="size-5" />
            </button>
          </div>
          <div className="min-h-0 flex-1 overflow-y-auto p-3 sm:p-5">
            {state === "loading" && (
              <p className="flex items-center justify-center gap-2 py-16 text-sm text-neutral-500">
                <Loader2 className="size-4 animate-spin" aria-hidden /> Memuat preview…
              </p>
            )}
            {state === "error" && (
              <p className="py-16 text-center text-sm text-neutral-600">Preview gagal dimuat. Coba lagi sebentar.</p>
            )}
            <div ref={pagesRef} className="mx-auto flex max-w-[900px] flex-col gap-3" />
            {state === "ready" && (
              <div className="mx-auto mt-4 max-w-[900px] rounded-xl border border-dashed border-neutral-300 bg-white p-5 text-center">
                <p className="text-sm font-semibold text-neutral-900">
                  {remaining > 0 ? `Masih ada ${remaining} halaman lagi` : "Itu tadi seluruh isinya"}
                </p>
                {remaining > 0 && (
                  <p className="mt-1 text-xs text-neutral-500">File lengkap dikirim otomatis setelah pembayaran lunas.</p>
                )}
                {footer && <div className="mt-3 flex justify-center">{footer}</div>}
              </div>
            )}
          </div>
        </div>
      </dialog>
    </>
  );
}
