"use client";

import { useRef, useState } from "react";
import { ChevronLeft, ChevronRight } from "lucide-react";

import { safeUrl } from "@/lib/sales-page";
import { cn } from "@/lib/utils";

/**
 * Every photo of a product: a swipeable main image (scroll-snap, so a thumb
 * swipe on a phone just works) with a thumbnail strip that jumps to a photo.
 */
export function ProductPhotos({ photos, name }: { photos: string[]; name: string }) {
  const urls = photos.map((p) => safeUrl(p)).filter(Boolean);
  const trackRef = useRef<HTMLDivElement>(null);
  const [index, setIndex] = useState(0);

  if (urls.length === 0) return null;

  function go(i: number) {
    const track = trackRef.current;
    if (!track) return;
    const next = (i + urls.length) % urls.length;
    track.scrollTo({ left: next * track.clientWidth, behavior: "smooth" });
    setIndex(next);
  }

  return (
    <div className="flex flex-col gap-3">
      <div className="relative">
        <div
          ref={trackRef}
          onScroll={(e) => {
            const el = e.currentTarget;
            const i = Math.round(el.scrollLeft / Math.max(1, el.clientWidth));
            if (i !== index) setIndex(i);
          }}
          className="flex snap-x snap-mandatory overflow-x-auto rounded-2xl bg-neutral-100 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden"
        >
          {urls.map((u, i) => (
            // eslint-disable-next-line @next/next/no-img-element
            <img
              key={u + i}
              src={u}
              alt={`${name} — foto ${i + 1}`}
              loading={i === 0 ? "eager" : "lazy"}
              className="aspect-square w-full shrink-0 snap-center object-cover"
            />
          ))}
        </div>
        {urls.length > 1 && (
          <>
            <button
              type="button"
              aria-label="Foto sebelumnya"
              onClick={() => go(index - 1)}
              className="absolute left-2 top-1/2 flex size-9 -translate-y-1/2 items-center justify-center rounded-full bg-white/90 text-neutral-800 shadow-card"
            >
              <ChevronLeft className="size-5" />
            </button>
            <button
              type="button"
              aria-label="Foto berikutnya"
              onClick={() => go(index + 1)}
              className="absolute right-2 top-1/2 flex size-9 -translate-y-1/2 items-center justify-center rounded-full bg-white/90 text-neutral-800 shadow-card"
            >
              <ChevronRight className="size-5" />
            </button>
            <span className="absolute bottom-2 right-2 rounded-full bg-neutral-900/70 px-2 py-0.5 text-xs font-medium text-white tabular-nums">
              {index + 1}/{urls.length}
            </span>
          </>
        )}
      </div>
      {urls.length > 1 && (
        <div className="flex gap-2 overflow-x-auto pb-1">
          {urls.map((u, i) => (
            <button
              key={u + i}
              type="button"
              aria-label={`Lihat foto ${i + 1}`}
              aria-current={i === index}
              onClick={() => go(i)}
              className={cn(
                "size-16 shrink-0 overflow-hidden rounded-lg border-2 transition-opacity",
                i === index ? "border-brand-600" : "border-transparent opacity-70 hover:opacity-100",
              )}
            >
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img src={u} alt="" className="size-full object-cover" />
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
