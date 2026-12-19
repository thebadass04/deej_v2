import { useEffect, useState } from "react";

/**
 * The colour people would name an icon by: the strongest hue, not the average,
 * which is muddy for icons such as Chrome's. Returns null for grey icons.
 */
export function mainColor(pixels: Uint8ClampedArray | number[]): string | null {
  const bins = Array.from({ length: 24 }, () => ({ weight: 0, r: 0, g: 0, b: 0 }));
  for (let i = 0; i < pixels.length; i += 4) {
    const [r, g, b, a] = [pixels[i], pixels[i + 1], pixels[i + 2], pixels[i + 3]];
    const max = Math.max(r, g, b), chroma = max - Math.min(r, g, b);
    if (a < 128 || chroma < 40) continue;
    const hue = max === r ? ((g - b) / chroma + 6) % 6 : max === g ? (b - r) / chroma + 2 : (r - g) / chroma + 4;
    const bin = bins[Math.floor(hue * 4) % 24];
    bin.weight += chroma;
    bin.r += r * chroma;
    bin.g += g * chroma;
    bin.b += b * chroma;
  }
  const best = bins.reduce((a, b) => (b.weight > a.weight ? b : a));
  if (best.weight < (pixels.length / 4) * 4) return null;
  const c = (v: number) => Math.round(v / best.weight);
  return `rgb(${c(best.r)} ${c(best.g)} ${c(best.b)})`;
}

const cache = new Map<string, Promise<string | null>>();

function read(app: string): Promise<string | null> {
  return new Promise((resolve) => {
    const img = new Image();
    img.onload = () => {
      const canvas = document.createElement("canvas");
      canvas.width = canvas.height = 32;
      const ctx = canvas.getContext("2d", { willReadFrequently: true });
      if (!ctx) return resolve(null);
      ctx.drawImage(img, 0, 0, 32, 32);
      resolve(mainColor(ctx.getImageData(0, 0, 32, 32).data));
    };
    img.onerror = () => resolve(null);
    img.src = iconUrl(app);
  });
}

export const iconUrl = (app: string) => `/icon/${encodeURIComponent(app)}`;

const special: Record<string, string> = {
  master: "#d9dde1",
  mic: "#ef6a5b",
  system: "#5aa9f0",
  "deej.current": "#3cc7b2",
  "deej.unmapped": "#a9b1b9",
};

/** Colour of the first target of a slider, or undefined while unknown. */
export function useColor(target: string | undefined, hasIcon: boolean): string | undefined {
  const [found, setFound] = useState<{ target: string; color: string | null }>();
  useEffect(() => {
    if (!target || !hasIcon) return;
    let live = true;
    if (!cache.has(target)) cache.set(target, read(target));
    cache.get(target)!.then((color) => live && setFound({ target, color }));
    return () => { live = false; };
  }, [target, hasIcon]);
  if (!target) return undefined;
  return special[target] ?? (found?.target === target ? found.color ?? undefined : undefined);
}
