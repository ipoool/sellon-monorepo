"use client";

import { useEffect, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { Loader2, Pause, Play, RotateCcw } from "lucide-react";

import { Container } from "@/components/layout/container";

type Status = "idle" | "loading" | "playing" | "paused" | "ended";

const ACTION_LABEL: Record<Status, string> = {
  idle: "Tonton video 1 menit",
  loading: "Jeda video",
  playing: "Jeda video",
  paused: "Lanjutkan video",
  ended: "Putar lagi",
};

/**
 * One-minute introduction to every main feature, narrated in Indonesian.
 *
 * Click to play: a visitor who never presses the button downloads only the
 * poster, never the ~4 MB video. Phones get the portrait cut, because the
 * landscape one's on-screen text is unreadable at that width.
 *
 * The browser's own controls are off by design. One button covers the whole
 * frame and is the only control: play, pause, resume, replay.
 *
 * Sources live in marketing/video/; these are the web-sized copies.
 */
export function IntroVideo() {
  const videoRef = useRef<HTMLVideoElement>(null);
  const [cut, setCut] = useState<"desktop" | "mobile" | null>(null);
  const [status, setStatus] = useState<Status>("idle");

  // The pause button would sit on top of the picture for as long as a mouse
  // rests on it, so it shows on movement and fades once the mouse is still.
  const [hint, setHint] = useState(false);
  const hintTimer = useRef<ReturnType<typeof setTimeout>>(undefined);
  useEffect(() => () => clearTimeout(hintTimer.current), []);

  function showHint(e: React.PointerEvent) {
    if (e.pointerType !== "mouse") return;
    setHint(true);
    clearTimeout(hintTimer.current);
    hintTimer.current = setTimeout(() => setHint(false), 1200);
  }

  function toggle() {
    if (status === "playing" || status === "loading") {
      videoRef.current?.pause();
      setStatus("paused");
      return;
    }
    // Same breakpoint as the poster and the frame below (Tailwind `sm`).
    const wide = window.matchMedia("(min-width: 640px)").matches;
    // The <video> has to exist before this click handler returns: Safari only
    // allows sound when play() is called inside the gesture itself.
    flushSync(() => {
      setCut((c) => c ?? (wide ? "desktop" : "mobile"));
      setStatus("loading");
    });
    videoRef.current?.play().catch(() => setStatus("paused"));
  }

  // First and last frames carry their own message in the middle, so there the
  // button is a labelled pill at the bottom instead of a disc on top of it.
  const pill = status === "idle" || status === "ended";
  const PillIcon = status === "ended" ? RotateCcw : Play;

  return (
    <section id="video" aria-label="Video perkenalan SellOn" className="scroll-mt-20 pb-4 lg:pb-6">
      <Container>
        <div
          className={`relative isolate mx-auto overflow-hidden rounded-3xl shadow-elevated ${
            cut === "mobile"
              ? "aspect-[9/16] max-w-[300px]"
              : cut === "desktop"
                ? "aspect-video max-w-[960px]"
                : "aspect-[9/16] max-w-[300px] sm:aspect-video sm:max-w-[960px]"
          }`}
        >
          {/* Media is 2px larger than the frame so a fractional frame size
              never leaves a hairline of page background along an edge. */}
          {cut ? (
            <video
              ref={videoRef}
              src={`/home/intro-${cut}.mp4`}
              poster={`/home/intro-${cut}.webp`}
              playsInline
              disablePictureInPicture
              disableRemotePlayback
              preload="auto"
              onWaiting={() => setStatus((s) => (s === "playing" ? "loading" : s))}
              onPlaying={() => setStatus("playing")}
              onPause={(e) => {
                if (!e.currentTarget.ended) setStatus("paused");
              }}
              onEnded={() => setStatus("ended")}
              className="absolute -inset-px size-[calc(100%+2px)] max-w-none object-cover"
            />
          ) : (
            <picture>
              <source media="(min-width: 640px)" srcSet="/home/intro-desktop.webp" />
              <img
                src="/home/intro-mobile.webp"
                alt=""
                loading="lazy"
                className="absolute -inset-px size-[calc(100%+2px)] max-w-none object-cover"
              />
            </picture>
          )}

          <button
            type="button"
            onClick={toggle}
            onPointerMove={showHint}
            onPointerLeave={() => setHint(false)}
            aria-label={ACTION_LABEL[status]}
            className={`group absolute inset-0 grid size-full cursor-pointer place-items-center rounded-3xl outline-none transition-colors duration-200 focus-visible:ring-4 focus-visible:ring-inset focus-visible:ring-brand-500 ${
              status === "paused" ? "bg-neutral-950/35" : ""
            }`}
          >
            {pill ? (
              <span className="absolute bottom-[5%] inline-flex items-center gap-2.5 rounded-full bg-brand-600 py-2 pl-2 pr-5 text-sm font-bold text-white shadow-elevated transition-colors group-hover:bg-brand-700">
                <span className="grid size-8 place-items-center rounded-full bg-white text-brand-600">
                  <PillIcon className={status === "ended" ? "size-4" : "size-4 translate-x-px fill-current"} aria-hidden />
                </span>
                {ACTION_LABEL[status]}
              </span>
            ) : (
              <span
                className={`grid size-16 place-items-center rounded-full bg-brand-600 text-white shadow-popout transition duration-200 group-hover:bg-brand-700 sm:size-20 ${
                  status === "playing" && !hint ? "opacity-0 group-focus-visible:opacity-100" : ""
                }`}
              >
                {status === "loading" && <Loader2 className="size-8 animate-spin" aria-hidden />}
                {status === "playing" && <Pause className="size-8 fill-current" aria-hidden />}
                {status === "paused" && <Play className="size-8 translate-x-0.5 fill-current" aria-hidden />}
              </span>
            )}
          </button>
        </div>
      </Container>
    </section>
  );
}
