"use client";

import { useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { ChevronDown } from "lucide-react";

import { cn } from "@/lib/utils";

const BULLET = /^\s*(?:[-*•]|\d+[.)])\s+/;

/**
 * Seller descriptions are plain text typed in a textarea: blank lines split
 * paragraphs, single newlines are meant as line breaks, and lines starting
 * with "-", "*", "•" or "1." are list items. Rendered as real paragraphs and
 * lists (React text, so no HTML injection) instead of one pre-wrapped block.
 */
function renderText(text: string): ReactNode[] {
  const blocks = text.replace(/\r\n/g, "\n").split(/\n\s*\n/);
  const out: ReactNode[] = [];
  blocks.forEach((block, bi) => {
    const lines = block.split("\n").filter((l) => l.trim() !== "");
    let para: string[] = [];
    let list: string[] = [];
    const flushPara = () => {
      if (para.length === 0) return;
      out.push(
        <p key={`p${bi}-${out.length}`}>
          {para.map((l, i) => (
            <span key={i}>
              {i > 0 && <br />}
              {l}
            </span>
          ))}
        </p>,
      );
      para = [];
    };
    const flushList = () => {
      if (list.length === 0) return;
      out.push(
        <ul key={`l${bi}-${out.length}`} className="list-disc space-y-1.5 pl-5 marker:text-brand-600">
          {list.map((l, i) => (
            <li key={i}>{l}</li>
          ))}
        </ul>,
      );
      list = [];
    };
    for (const line of lines) {
      if (BULLET.test(line)) {
        flushPara();
        list.push(line.replace(BULLET, ""));
      } else {
        flushList();
        para.push(line.trim());
      }
    }
    flushPara();
    flushList();
  });
  return out;
}

// Collapsed height in px; descriptions shorter than this show in full.
const COLLAPSED = 320;

export function ProductDescription({ text, className }: { text: string; className?: string }) {
  const bodyRef = useRef<HTMLDivElement>(null);
  const [overflows, setOverflows] = useState(false);
  const [expanded, setExpanded] = useState(false);

  // Measured after layout so the toggle only appears when the text really
  // is longer than the collapsed box at this width.
  useLayoutEffect(() => {
    const el = bodyRef.current;
    if (!el) return;
    const check = () => setOverflows(el.scrollHeight > COLLAPSED + 40);
    check();
    const ro = new ResizeObserver(check);
    ro.observe(el);
    return () => ro.disconnect();
  }, [text]);

  const clamp = overflows && !expanded;

  return (
    <div className={className}>
      <div
        ref={bodyRef}
        className={cn(
          "relative space-y-3 overflow-hidden text-sm leading-relaxed text-neutral-700 sm:text-[15px]",
          clamp && "after:pointer-events-none after:absolute after:inset-x-0 after:bottom-0 after:h-20 after:bg-gradient-to-t after:from-white after:to-transparent",
        )}
        style={clamp ? { maxHeight: COLLAPSED } : undefined}
      >
        {renderText(text)}
      </div>
      {overflows && (
        <button
          type="button"
          onClick={() => setExpanded((v) => !v)}
          aria-expanded={expanded}
          className="mt-3 inline-flex items-center gap-1 text-sm font-semibold text-brand-700 hover:underline"
        >
          {expanded ? "Tampilkan lebih sedikit" : "Baca selengkapnya"}
          <ChevronDown className={cn("size-4 transition-transform", expanded && "rotate-180")} aria-hidden />
        </button>
      )}
    </div>
  );
}
