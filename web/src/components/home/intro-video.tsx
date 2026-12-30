"use client";

import { Container } from "@/components/layout/container";
import { ClickVideo } from "./click-video";

/**
 * One-minute introduction to every main feature, narrated in Indonesian.
 *
 * Phones get the portrait cut, because the landscape one's on-screen text is
 * unreadable at that width. Sources live in marketing/video/; these are the
 * web-sized copies.
 */
export function IntroVideo() {
  return (
    <section id="video" aria-label="Video perkenalan SellOn" className="scroll-mt-20 pb-4 lg:pb-6">
      <Container>
        <ClickVideo
          label="Tonton video 1 menit"
          pick={() => {
            // Same breakpoint as the poster and idle frame (Tailwind `sm`).
            const wide = window.matchMedia("(min-width: 640px)").matches;
            const cut = wide ? "desktop" : "mobile";
            return {
              src: `/home/intro-${cut}.mp4`,
              poster: `/home/intro-${cut}.webp`,
              frame: wide ? "aspect-video max-w-[960px]" : "aspect-[9/16] max-w-[300px]",
            };
          }}
          idleFrame="aspect-[9/16] max-w-[300px] overflow-hidden rounded-3xl shadow-elevated sm:aspect-video sm:max-w-[960px]"
          idle={
            <picture>
              <source media="(min-width: 640px)" srcSet="/home/intro-desktop.webp" />
              <img
                src="/home/intro-mobile.webp"
                alt=""
                loading="lazy"
                className="absolute -inset-px size-[calc(100%+2px)] max-w-none object-cover"
              />
            </picture>
          }
        />
      </Container>
    </section>
  );
}
