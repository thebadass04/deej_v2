import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { AppWindow, Bell, FolderOpen, Layers, Mic, Plus, Search, Settings as Gear, SlidersVertical, Volume2, X } from "lucide-react";
import { Service } from "../bindings/deej_v2";
import { iconUrl, useColor } from "./color";
import { translator, type Key, type Translate } from "./i18n";
import { followLevels, followPeaks, useMixer, type AppInfo, type View } from "./mixer";
import { search } from "./search";
import { SettingsPanel } from "./SettingsPanel";

const SPECIAL = { master: Volume2, mic: Mic, system: Bell, "deej.current": AppWindow, "deej.unmapped": Layers } as const;
const isSpecial = (target: string): target is keyof typeof SPECIAL => target in SPECIAL;
const CHOOSE = "choose"; // stands for "a program I will pick from disk"
const DRAG = "application/x-deej-target";

export default function App() {
  const state = useMixer();
  const { lang, t } = useMemo(() => translator(state?.settings.language ?? ""), [state?.settings.language]);
  const [picked, setPicked] = useState<string>(); // waiting for a slider
  const [into, setInto] = useState<number>(); // slider waiting for a program
  const [settings, setSettings] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => { document.documentElement.lang = lang; }, [lang]);
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => { if (e.key === "Escape") { setPicked(undefined); setInto(undefined); } };
    addEventListener("keydown", onKey);
    return () => removeEventListener("keydown", onKey);
  }, []);

  if (!state) return null;

  const run = (work: Promise<unknown>) => {
    setError("");
    return work.catch((e) => setError(t("failed", { error: e instanceof Error ? e.message : String(e) })));
  };
  const put = (target: string, slider: number) => {
    setPicked(undefined);
    setInto(undefined);
    return run(target === CHOOSE ? Service.PickApp(t("chooseTitle"), slider) : Service.Assign(target, slider));
  };
  const nameOf = (target: string) => (isSpecial(target) ? t(target) : state.apps.find((a) => a.id === target)?.name ?? target);

  return (
    <div className="flex h-full flex-col">
      <Notices state={state} t={t} error={error} onError={setError} run={run} openSettings={() => setSettings(true)} />
      <main className="flex min-h-0 flex-1 gap-2.5 p-2.5">
        <Desk state={state} t={t} picked={picked} into={into} put={put} nameOf={nameOf}
          add={(slider) => { setPicked(undefined); setSettings(false); setInto(slider); }}
          remove={(target) => run(Service.Unassign(target))} />
        <aside className="pane flex w-[284px] shrink-0 flex-col overflow-hidden">
          {settings
            ? <SettingsPanel state={state} t={t} run={run} close={() => setSettings(false)} />
            : <Sources state={state} t={t} picked={picked} into={into} nameOf={nameOf}
                pick={(target) => (into === undefined || !target ? setPicked(target) : put(target, into))}
                openSettings={() => { setPicked(undefined); setInto(undefined); setSettings(true); }} />}
        </aside>
      </main>
    </div>
  );
}

// ---------- the desk ----------

type DeskProps = {
  state: View; t: Translate; picked?: string; into?: number;
  add: (slider: number) => void;
  put: (target: string, slider: number) => void;
  remove: (target: string) => void;
  nameOf: (target: string) => string;
};

function Desk({ state, ...rest }: DeskProps) {
  const desk = useRef<HTMLElement>(null);
  const count = state.sliders.length;
  useEffect(() => {
    const channels = [...desk.current!.querySelectorAll<HTMLElement>(".channel")];
    const sounds = channels.map((c) => c.querySelector<HTMLElement>(".sound")!);
    const glows = channels.map((c) => c.querySelector<HTMLElement>(".glow")!);
    const at: number[] = [];
    const rest: number[] = []; // where each slider was when it stopped
    const still: number[] = [];
    const offLevels = followLevels((levels) => channels.forEach((channel, i) => {
      const level = levels[i];
      if (level === undefined) return;
      at[i] = level;
      channel.style.setProperty("--p", String(level));
      channel.querySelector(".level")!.textContent = `${Math.round(level * 100)}%`;
      rest[i] ??= level;
      if (Math.abs(level - rest[i]) < 0.02) return; // trembling, not moving
      channel.dataset.moving = "true"; // shows which one the hand is on
      clearTimeout(still[i]);
      still[i] = setTimeout(() => { delete channel.dataset.moving; rest[i] = level; }, 500);
    }));
    // Straight to the two elements: this runs all the time while there is sound.
    const offPeaks = followPeaks((peaks) => channels.forEach((_, i) => {
      const peak = peaks[i] ?? 0;
      sounds[i].style.transform = `translateY(${100 - 100 * (at[i] ?? 0) * peak}%)`;
      glows[i].style.opacity = String(peak * 0.55);
    }));
    return () => { offLevels(); offPeaks(); still.forEach(clearTimeout); };
  }, [count]);

  return (
    <section ref={desk} className={`flex min-w-0 flex-1 gap-2.5 overflow-x-auto ${state.mixer.state === "connected" ? "" : "offline"}`}>
      {state.sliders.map((targets, i) => <Channel key={i} index={i} targets={targets} state={state} {...rest} />)}
    </section>
  );
}

function Channel({ index, targets, state, t, picked, into, add, put, remove, nameOf }: DeskProps & { index: number; targets: string[] }) {
  const [over, setOver] = useState(false);
  const first = targets[0];
  const color = useColor(first, !!state.apps.find((a) => a.id === first)?.icon);
  const title = t("slider", { n: index + 1 });

  return (
    <article className="channel" aria-label={title} data-over={over || into === index} style={{ "--source": color } as React.CSSProperties}
      onDragOver={(e) => { e.preventDefault(); setOver(true); }}
      onDragLeave={(e) => { if (!e.currentTarget.contains(e.relatedTarget as Node)) setOver(false); }}
      onDrop={(e) => {
        e.preventDefault();
        setOver(false);
        const target = e.dataTransfer.getData(DRAG); // empty for anything from outside
        if (target) put(target, index);
      }}>
      <header className="text-center">
        <h2 className="truncate text-[13px] text-soft">{title}</h2>
        <span className="level">–</span>
      </header>
      <div className="fader" aria-hidden="true">
        <div className="glow" />
        <div className="track"><div className="fill" /><div className="sound" /><div className="edge" /></div>
      </div>
      <div className="strip">
        <div className="min-h-0 flex-1 overflow-y-auto">
        {targets.map((target) => {
          const name = nameOf(target);
          return (
            <div key={target} className="entry" title={name} draggable onDragStart={(e) => drag(e, target)}>
              <Glyph target={target} icon={!!state.apps.find((a) => a.id === target)?.icon} name={name} />
              <span className="min-w-0 flex-1 truncate">{name}</span>
              <button className="take"
                aria-label={t("remove", { name, n: index + 1 })} onClick={() => remove(target)}><X size={15} /></button>
            </div>
          );
        })}
        </div>
        {picked
          ? <button className="put" onClick={() => put(picked, index)}>{t("putHere")}</button>
          : <button className="add" aria-label={t("addTo", { n: index + 1 })} onClick={() => add(index)}><Plus size={17} aria-hidden="true" />{t("add")}</button>}
      </div>
    </article>
  );
}

function drag(e: React.DragEvent, target: string) {
  e.dataTransfer.setData(DRAG, target);
  e.dataTransfer.effectAllowed = "move";
}

function Glyph({ target, icon, name }: { target: string; icon: boolean; name: string }) {
  const [broken, setBroken] = useState(false);
  if (isSpecial(target)) {
    const Icon = SPECIAL[target];
    return <Icon size={22} strokeWidth={1.8} className="shrink-0" aria-hidden="true" />;
  }
  if (icon && !broken) {
    return <img src={iconUrl(target)} alt="" className="size-[22px] shrink-0" draggable={false} onError={() => setBroken(true)} />;
  }
  return <span className="grid size-[22px] shrink-0 place-items-center rounded bg-ink/15 text-[13px] font-semibold" aria-hidden="true">{name[0]}</span>;
}

// ---------- what can go on a slider ----------

function Sources({ state, t, picked, into, pick, nameOf, openSettings }: {
  state: View; t: Translate; picked?: string; into?: number;
  pick: (t?: string) => void; nameOf: (t: string) => string; openSettings: () => void;
}) {
  const [query, setQuery] = useState("");
  const [programs, setPrograms] = useState<AppInfo[]>();
  const input = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (into !== undefined) { setQuery(""); input.current?.focus(); }
  }, [into]);
  const assigned = JSON.stringify(state.sliders);
  useEffect(() => setQuery(""), [assigned]); // it found its place

  const searching = query.trim() !== "";
  // At the start, and again for each search: programs come and go.
  useEffect(() => { Service.ListPrograms().then((p) => setPrograms(p ?? [])); }, [searching]);
  const results = searching
    ? search(query, [...state.apps, ...(programs ?? []).filter((p) => !state.apps.some((a) => a.id === p.id))])
    : state.apps;

  const row = (target: string, name: string, note: string, glyph: ReactNode) => {
    const at = state.sliders.findIndex((s) => s.includes(target));
    return (
      <li key={target}>
        <button className="source" aria-pressed={picked === target} draggable
          onDragStart={(e) => drag(e, target)} onClick={() => pick(picked === target ? undefined : target)}>
          {glyph}
          <span className="min-w-0 flex-1 truncate">{name}</span>
          <span className="shrink-0 text-[13px] text-soft">{at >= 0 ? t("slider", { n: at + 1 }) : note}</span>
        </button>
      </li>
    );
  };
  const hint = into !== undefined ? t("adding", { n: into + 1 }) : picked === CHOOSE ? t("chooseHint") : searching || picked ? t("hint") : t("searchHint");

  return (
    <>
      <div className="px-5 pt-4">
        <h2 className="text-[17px] font-semibold">{t("apps")}</h2>
        <div className="relative pt-2">
          <Search size={17} className="pointer-events-none absolute bottom-2.5 left-2.5 text-soft" aria-hidden="true" />
          <input ref={input} type="search" className="field w-full pl-9" placeholder={t("search")} aria-label={t("search")} spellCheck={false}
            value={query} onChange={(e) => setQuery(e.target.value)}
            onKeyDown={(e) => { if (e.key === "Enter" && searching && results.length) pick(results[0].id); }} />
        </div>
        <p role="status" className={`pt-1.5 pb-1 text-[13px] ${into === undefined ? "text-soft" : "font-medium"}`}>{hint}</p>
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto px-3 pb-3">
        {!results.length && (!searching || programs) && (
          <p className="px-2 py-1 text-soft">{searching ? t("nothing", { query: query.trim() }) : t("noApps")}</p>
        )}
        <ul>
          {results.map((a) => row(a.id, a.name, a.playing ? t("playing") : a.running || searching ? "" : t("closed"),
            <Glyph target={a.id} icon={a.icon} name={a.name} />))}
          {searching && row(CHOOSE, t("choose"), "", <FolderOpen size={22} strokeWidth={1.8} className="shrink-0" aria-hidden="true" />)}
        </ul>
        {!searching && (
          <>
            <h2 className="px-2 pt-5 pb-1 text-[17px] font-semibold">{t("special")}</h2>
            <ul>{Object.keys(SPECIAL).map((s) => row(s, nameOf(s), "", <Glyph target={s} icon={false} name="" />))}</ul>
          </>
        )}
      </div>
      <footer className="flex items-center gap-2 px-5 py-2.5">
        <p role="status" className="min-w-0 flex-1 truncate text-[13px] text-soft">
          {state.mixer.state === "connected" ? t("connected", { port: state.mixer.port }) : ""}
        </p>
        <button className="grid size-8 place-items-center rounded-md hover:bg-raised" aria-label={t("openSettings")} title={t("openSettings")} onClick={openSettings}>
          <Gear size={19} />
        </button>
      </footer>
    </>
  );
}

// ---------- messages above the desk ----------

function Notices({ state, t, error, onError, run, openSettings }: {
  state: View; t: Translate; error: string; onError: (e: string) => void; run: (p: Promise<unknown>) => Promise<unknown>; openSettings: () => void;
}) {
  const [working, setWorking] = useState(false);
  const { state: link, port } = state.mixer;

  const act = async (work: Promise<unknown>) => {
    setWorking(true);
    await run(work);
    setWorking(false);
  };
  const restart = () => act(Service.RestartMixer().then((r) => { if (r === "declined") throw new Error(t("declined")); }));

  const bars: { key: string; text: string; alert?: boolean; button?: [Key, () => void] }[] = [];
  if (link === "busy") {
    bars.push(state.deejOpen
      ? { key: link, text: t("busyDeej", { port }), alert: true, button: ["closeDeej", () => act(Service.CloseDeej())] }
      : { key: link, text: t("busyOther", { port }), alert: true });
  } else if (link === "stuck") {
    bars.push({ key: link, text: t("stuck", { port }), alert: true, button: [working ? "restarting" : "restart", restart] });
  } else if (link === "missing") {
    bars.push(port
      ? { key: link, text: t("missingPort", { port }), alert: true, button: ["openSettings", openSettings] }
      : { key: link, text: t("missing"), alert: true });
  } else if (link === "searching") {
    bars.push({ key: link, text: t("searching") });
  }
  if (error) bars.push({ key: "error", text: error, alert: true, button: ["ok", () => onError("")] });
  if (state.imported) bars.push({ key: "imported", text: t("imported"), button: ["ok", () => run(Service.DismissImported())] });
  if (state.demo) bars.push({ key: "demo", text: t("demo") });

  return (
    <div role="status">
      {bars.map(({ key, text, alert, button }) => (
        <div key={key} className="pane mx-2.5 mt-2.5 flex min-h-12 items-center gap-3 px-4 py-2">
          <SlidersVertical size={18} className={`shrink-0 ${alert ? "text-alert" : "text-soft"}`} aria-hidden="true" />
          <p className={`min-w-0 flex-1 ${alert ? "font-medium" : "text-soft"}`}>{text}</p>
          {button && <button className={`btn shrink-0 ${alert ? "btn-main" : ""}`} disabled={working} onClick={button[1]}>{t(button[0])}</button>}
        </div>
      ))}
    </div>
  );
}

