import Image from "next/image";

/**
 * Illustrations for the home page, stored in web/public/home/.
 *
 * They carry no text at all — the page supplies every word, so nothing here
 * ever needs translating or correcting — and their backgrounds are
 * transparent so each sits on whichever tint its panel uses.
 *
 * The six feature-panel images are flat vector art from Seedream. Their white
 * backgrounds were first swapped for solid magenta with a Seedream edit and
 * then chroma keyed out: the model's background white and the whites inside
 * the drawing (receipt, padlock, cup) are the same 252–254 value, so neither
 * a global key nor an edge flood fill can separate them. "mobile-app" is
 * still the earlier Gemini image. Full-resolution sources (and the *-key
 * magenta versions) live in marketing/nanobanana/; these are trimmed,
 * 64-colour palette copies.
 */

// Intrinsic size per file. Next/Image reserves the box from these, so a wrong
// ratio here is a visible jump when the image lands — they are read from the
// actual files, not guessed.
const ART: Record<string, { w: number; h: number }> = {
  "toko-online": { w: 760, h: 719 },
  "kasir-pos": { w: 760, h: 450 },
  "pesan-di-meja": { w: 760, h: 540 },
  "program-reseller": { w: 760, h: 635 },
  "kelas-online": { w: 760, h: 600 },
  "stok-bahan-baku": { w: 760, h: 358 },
  "mobile-app": { w: 448, h: 684 },
};

type Props = {
  /** A HOME_FEATURES key, or "mobile-app". */
  name: keyof typeof ART | string;
  className?: string;
  /** The one illustration above the fold should not wait for lazy loading. */
  priority?: boolean;
};

export function FeatureArt({ name, className, priority }: Props) {
  const size = ART[name];
  if (!size) return null;

  return (
    <Image
      src={`/home/${name}.png`}
      // Decorative: each illustration restates the heading beside it, so a
      // screen reader announcing it again is noise, not help.
      alt=""
      aria-hidden
      width={size.w}
      height={size.h}
      priority={priority}
      loading={priority ? undefined : "lazy"}
      className={className}
      sizes="(min-width: 1024px) 380px, 70vw"
    />
  );
}
