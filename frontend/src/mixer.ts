import { useEffect, useState } from "react";
import { Events } from "@wailsio/runtime";
import { Service } from "../bindings/deej_v2";
import type { AppInfo, State } from "../bindings/deej_v2";

export type { AppInfo };

/** State without the nulls that Go's types allow but the service never sends. */
export type View = Omit<State, "sliders" | "apps" | "ports"> & {
  sliders: string[][];
  apps: AppInfo[];
  ports: NonNullable<State["ports"]>;
};

const view = (s: State): View => ({
  ...s,
  sliders: (s.sliders ?? []).map((t) => t ?? []),
  apps: s.apps ?? [],
  ports: s.ports ?? [],
});

export function useMixer(): View | undefined {
  const [state, setState] = useState<View>();
  useEffect(() => {
    let newer = false; // an event that arrives first is fresher than the reply
    const off = Events.On("state", (e) => { newer = true; setState(view(e.data)); });
    Service.GetState().then((s) => { if (!newer) setState(view(s)); });
    return off;
  }, []);
  return state;
}

/** Calls back with every slider movement, without going through React. */
export function followLevels(move: (levels: number[]) => void): () => void {
  let newer = false;
  const off = Events.On("levels", (e) => { newer = true; move(e.data ?? []); });
  Service.GetLevels().then((l) => { if (!newer) move(l ?? []); });
  return off;
}

/**
 * Calls back with how loud each slider is, while someone can see it. The page
 * asks, so nothing is read when the window is closed or minimised.
 */
export function followPeaks(show: (peaks: number[]) => void): () => void {
  if (matchMedia("(prefers-reduced-motion: reduce)").matches) return () => {};
  let live = true;
  let shown: number[] = [];
  const tick = async () => {
    if (!live) return;
    if (!document.hidden) {
      const peaks = (await Service.GetPeaks().catch(() => null)) ?? [];
      if (!live) return;
      // Up at once and down slowly, like the needle of a meter.
      const next = peaks.map((p, i) => { const v = Math.max(loudness(p), (shown[i] ?? 0) * 0.82); return v < 0.01 ? 0 : v; });
      if (next.some((v, i) => v !== shown[i])) show(next);
      shown = next;
    }
    setTimeout(tick, document.hidden || shown.every((v) => v === 0) ? 250 : 40);
  };
  tick();
  return () => { live = false; };
}

/** Ears hear in decibels: from -48 dB, barely audible, to 0 dB. */
export const loudness = (peak: number) => (peak <= 0 ? 0 : Math.min(1, Math.max(0, 1 + (20 * Math.log10(peak)) / 48)));
