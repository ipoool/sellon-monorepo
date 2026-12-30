"use client";

import { useEffect, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { Loader2, Pause, Play, RotateCcw } from "lucide-react";

type Status = "idle" | "loading" | "playing" | "paused" | "ended";

export type ClickVideoSource = {
  src: string;
  poster: string;
  /** Size and aspect ratio of the frame once this source is showing. */
  frame: string;
};

/**
 * Click-to-play video with a single button of our own.
 *
 * Nothing is downloaded until the visitor presses play; before that, `idle`
 * is on screen. The browser's own controls are off by design: one button
 * covers the whole frame and does play, pause, resume and replay.
 */
export function ClickVideo({
  label,
  about,
  pick,
  idle,
  idleFrame,
  idlePill = "bottom-[5%]",
}: {
  /** Text on the play button. */
  label: string;
  /** Added for screen readers when several players share the same label. */
  about?: string;
  /** Called on the first press, so it may read the viewport. */
  pick: () => ClickVideoSource;
  idle: React.ReactNode;
  idleFrame: string;
  idlePill?: string;
}) {
  const videoRef = useRef<HTMLVideoElement>(null);
  const [source, setSource] = useState<ClickVideoSource | null>(null);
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
    // The <video> has to exist before this click handler returns: Safari only
    // allows sound when play() is called inside the gesture itself.
    flushSync(() => {
      if (!source) setSource(pick());
      setStatus("loading");
    });
    // One narrator at a time.
    document.querySelectorAll<HTMLVideoElement>("video[data-click-video]").forEach((v) => {
      if (v !== videoRef.current) v.pause();
    });
    videoRef.current?.play().catch(() => setStatus("paused"));
  }

  // First and last frames carry their own message in the middle, so there the
  // button is a labelled pill at the bottom instead of a disc on top of it.
  const pill = status === "idle" || status === "ended";
  const PillIcon = status === "ended" ? RotateCcw : Play;
  const action = {
    idle: label,
    loading: "Jeda video",
    playing: "Jeda video",
    paused: "Lanjutkan video",
    ended: "Putar lagi",
  }[status];

  return (
    <div
      className={`relative isolate mx-auto ${
        source ? `overflow-hidden rounded-3xl shadow-elevated ${source.frame}` : idleFrame
      }`}
    >
      {/* Media is 2px larger than the frame so a fractional frame size never
          leaves a hairline of page background along an edge. */}
      {source ? (
        <video
          ref={videoRef}
          data-click-video
          src={source.src}
          poster={source.poster}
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
        idle
      )}

      <button
        type="button"
        onClick={toggle}
        onPointerMove={showHint}
        onPointerLeave={() => setHint(false)}
        aria-label={about ? `${action}: ${about}` : action}
        className={`group absolute inset-0 grid size-full cursor-pointer place-items-center rounded-3xl outline-none transition-colors duration-200 focus-visible:ring-4 focus-visible:ring-inset focus-visible:ring-brand-500 ${
          status === "paused" ? "bg-neutral-950/35" : ""
        }`}
      >
        {pill ? (
          <span
            className={`absolute inline-flex items-center gap-2.5 whitespace-nowrap rounded-full bg-brand-600 py-2 pl-2 pr-5 text-sm font-bold text-white shadow-elevated transition-colors group-hover:bg-brand-700 ${
              status === "idle" ? idlePill : "bottom-[5%]"
            }`}
          >
            <span className="grid size-8 place-items-center rounded-full bg-white text-brand-600">
              <PillIcon className={status === "ended" ? "size-4" : "size-4 translate-x-px fill-current"} aria-hidden />
            </span>
            {action}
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
  );
}
