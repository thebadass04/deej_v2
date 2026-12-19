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
