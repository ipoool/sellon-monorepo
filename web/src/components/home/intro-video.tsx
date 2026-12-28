"use client";

import { useRef, useState } from "react";
import { flushSync } from "react-dom";
import { Play } from "lucide-react";

import { Container } from "@/components/layout/container";

/**
 * One-minute introduction to every main feature, narrated in Indonesian.
 *
 * Click to play: a visitor who never presses the button downloads only the
 * poster, never the ~4 MB video. Phones get the portrait cut, because the
 * landscape one's on-screen text is unreadable at that width.
 *
 * Sources live in marketing/video/; these are the web-sized copies.
 */
export function IntroVideo() {
  const videoRef = useRef<HTMLVideoElement>(null);
  const [cut, setCut] = useState<"desktop" | "mobile" | null>(null);

  function play() {
    // Same breakpoint as the poster and the frame below (Tailwind `sm`).
    const wide = window.matchMedia("(min-width: 640px)").matches;
    // The <video> has to exist before this click handler returns: Safari only
    // allows sound when play() is called inside the gesture itself.
    flushSync(() => setCut(wide ? "desktop" : "mobile"));
    videoRef.current?.focus();
    // If the browser still refuses, the native controls are there to press.
    videoRef.current?.play().catch(() => {});
  }

  return (
    <section id="video" aria-label="Video perkenalan SellOn" className="scroll-mt-20 pb-4 lg:pb-6">
      <Container>
        <div
          className={`relative mx-auto overflow-hidden rounded-3xl border border-neutral-200 bg-white shadow-elevated ${
            cut === "mobile"
              ? "aspect-[9/16] max-w-[300px]"
              : cut === "desktop"
                ? "aspect-video max-w-[960px]"
                : "aspect-[9/16] max-w-[300px] sm:aspect-video sm:max-w-[960px]"
          }`}
        >
          {cut ? (
            <video
              ref={videoRef}
              src={`/home/intro-${cut}.mp4`}
              poster={`/home/intro-${cut}.webp`}
              controls
              playsInline
              preload="auto"
              className="size-full"
            >
              <track
                kind="captions"
                src="/home/intro.id.vtt"
                srcLang="id"
                label="Bahasa Indonesia"
              />
            </video>
          ) : (
            <button
              type="button"
              onClick={play}
              className="group absolute inset-0 size-full cursor-pointer"
            >
              <picture>
                <source media="(min-width: 640px)" srcSet="/home/intro-desktop.webp" />
                <img
                  src="/home/intro-mobile.webp"
                  alt=""
                  loading="lazy"
                  className="size-full object-cover"
                />
              </picture>
              <span className="absolute inset-x-0 bottom-[5%] flex justify-center">
                <span className="inline-flex items-center gap-2.5 rounded-full bg-brand-600 py-2 pl-2 pr-5 text-sm font-bold text-white shadow-elevated transition-colors group-hover:bg-brand-700">
                  <span className="grid size-8 place-items-center rounded-full bg-white text-brand-600">
                    <Play className="size-4 translate-x-px fill-current" aria-hidden />
                  </span>
                  Tonton video 1 menit
                </span>
              </span>
            </button>
          )}
        </div>
      </Container>
    </section>
  );
}
