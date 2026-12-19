import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { AppWindow, Bell, FolderOpen, Layers, Mic, Settings as Gear, SlidersVertical, Volume2, X } from "lucide-react";
import { Service } from "../bindings/deej_v2";
import { iconUrl, useColor } from "./color";
import { translator, type Key, type Translate } from "./i18n";
import { followLevels, useMixer, type View } from "./mixer";
import { SettingsPanel } from "./SettingsPanel";

const SPECIAL = { master: Volume2, mic: Mic, system: Bell, "deej.current": AppWindow, "deej.unmapped": Layers } as const;
const isSpecial = (target: string): target is keyof typeof SPECIAL => target in SPECIAL;
const CHOOSE = "choose"; // stands for "a program I will pick from disk"

export default function App() {
  const state = useMixer();
  const { lang, t } = useMemo(() => translator(state?.settings.language ?? ""), [state?.settings.language]);
  const [picked, setPicked] = useState<string>();
  const [settings, setSettings] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => { document.documentElement.lang = lang; }, [lang]);
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => { if (e.key === "Escape") setPicked(undefined); };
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
    return run(target === CHOOSE ? Service.PickApp(t("chooseTitle"), slider) : Service.Assign(target, slider));
  };
  const nameOf = (target: string) => (isSpecial(target) ? t(target) : state.apps.find((a) => a.id === target)?.name ?? target);

  return (
    <div className="flex h-full flex-col">
      <Notices state={state} t={t} error={error} onError={setError} run={run} openSettings={() => setSettings(true)} />
      <main className="flex min-h-0 flex-1">
        <Desk state={state} t={t} picked={picked} put={put} nameOf={nameOf}
          remove={(target) => run(Service.Unassign(target))} />
        <aside className="flex w-[272px] shrink-0 flex-col border-l border-groove">
          {settings
            ? <SettingsPanel state={state} t={t} run={run} close={() => setSettings(false)} />
            : <Sources state={state} t={t} picked={picked} pick={setPicked} nameOf={nameOf} openSettings={() => { setPicked(undefined); setSettings(true); }} />}
        </aside>
      </main>
    </div>
  );
}

// ---------- the desk ----------

type DeskProps = {
  state: View; t: Translate; picked?: string;
  put: (target: string, slider: number) => void;
  remove: (target: string) => void;
  nameOf: (target: string) => string;
};

function Desk({ state, ...rest }: DeskProps) {
  const desk = useRef<HTMLElement>(null);
  const count = state.sliders.length;
  useEffect(() => followLevels((levels) => {
    desk.current?.querySelectorAll<HTMLElement>(".channel").forEach((channel, i) => {
      if (levels[i] === undefined) return;
      channel.style.setProperty("--p", String(levels[i]));
      channel.querySelector(".level")!.textContent = `${Math.round(levels[i] * 100)}%`;
    });
  }), [count]);

  return (
    <section ref={desk} className={`flex min-w-0 flex-1 overflow-x-auto py-4 ${state.mixer.state === "connected" ? "" : "offline"}`}>
      {state.sliders.map((targets, i) => <Channel key={i} index={i} targets={targets} state={state} {...rest} />)}
    </section>
  );
}

const TICKS = Array.from({ length: 21 }, (_, i) => i * 5);

function Channel({ index, targets, state, t, picked, put, remove, nameOf }: DeskProps & { index: number; targets: string[] }) {
  const [over, setOver] = useState(false);
  const first = targets[0];
  const color = useColor(first, !!state.apps.find((a) => a.id === first)?.icon);
  const title = t("slider", { n: index + 1 });

  return (
    <article className="channel" aria-label={title} data-over={over} style={{ "--source": color } as React.CSSProperties}
      onDragOver={(e) => { e.preventDefault(); setOver(true); }}
      onDragLeave={(e) => { if (!e.currentTarget.contains(e.relatedTarget as Node)) setOver(false); }}
      onDrop={(e) => {
        e.preventDefault();
        setOver(false);
        const target = e.dataTransfer.getData("text/plain");
        if (isSpecial(target) || target === CHOOSE || state.apps.some((a) => a.id === target)) put(target, index);
      }}>
      <header className="flex items-baseline justify-between gap-2 px-1 pb-1">
        <h2 className="truncate text-soft">{title}</h2>
        <span className="level text-[26px] leading-none font-semibold">–</span>
      </header>
      <div className="fader" aria-hidden="true">
        <div className="ticks">
          {TICKS.map((v) => <i key={v} className={v % 25 ? "minor" : ""} style={{ bottom: `${v}%` }} />)}
          {TICKS.filter((v) => v % 25 === 0).map((v) => <b key={v} style={{ bottom: `${v}%` }}>{v}</b>)}
        </div>
        <div className="slot"><div className="fill" /></div>
        <div className="cap" />
      </div>
      <div className={`strip mt-3 ${targets.length ? "" : "strip-empty"}`}>
        {targets.map((target) => {
          const name = nameOf(target);
          return (
            <div key={target} className="entry" title={name} draggable onDragStart={(e) => drag(e, target)}>
              <Glyph target={target} state={state} name={name} />
              <span className="min-w-0 flex-1 truncate">{name}</span>
              <button className="-mr-1 grid size-6 shrink-0 place-items-center rounded hover:bg-black/15"
                aria-label={t("remove", { name, n: index + 1 })} onClick={() => remove(target)}><X size={15} /></button>
            </div>
          );
        })}
        {!targets.length && !picked && <p className="m-auto text-center">{t("empty")}</p>}
        {picked && <button className="put" onClick={() => put(picked, index)}>{t("putHere")}</button>}
      </div>
    </article>
  );
}

function drag(e: React.DragEvent, target: string) {
  e.dataTransfer.setData("text/plain", target);
  e.dataTransfer.effectAllowed = "move";
}

function Glyph({ target, state, name }: { target: string; state: View; name: string }) {
  if (isSpecial(target)) {
    const Icon = SPECIAL[target];
    return <Icon size={22} strokeWidth={1.8} className="shrink-0" aria-hidden="true" />;
  }
  if (state.apps.find((a) => a.id === target)?.icon) {
    return <img src={iconUrl(target)} alt="" className="size-[22px] shrink-0" draggable={false} />;
  }
  return <span className="grid size-[22px] shrink-0 place-items-center rounded bg-black/20 text-[13px] font-semibold" aria-hidden="true">{name[0]}</span>;
}

// ---------- what can go on a slider ----------

function Sources({ state, t, picked, pick, nameOf, openSettings }: {
  state: View; t: Translate; picked?: string; pick: (t?: string) => void; nameOf: (t: string) => string; openSettings: () => void;
}) {
  const sliderOf = (target: string) => state.sliders.findIndex((s) => s.includes(target));
  const row = (target: string, note: string, glyph?: ReactNode) => {
    const at = sliderOf(target);
    return (
      <li key={target}>
        <button className="source" aria-pressed={picked === target} draggable
          onDragStart={(e) => drag(e, target)} onClick={() => pick(picked === target ? undefined : target)}>
          {glyph ?? <Glyph target={target} state={state} name={nameOf(target)} />}
          <span className="min-w-0 flex-1 truncate">{target === CHOOSE ? t("choose") : nameOf(target)}</span>
          <span className="shrink-0 text-[13px] text-soft">{at >= 0 ? t("slider", { n: at + 1 }) : note}</span>
        </button>
      </li>
    );
  };

  return (
    <>
      <div className="min-h-0 flex-1 overflow-y-auto px-3 pt-4 pb-3">
        <h2 className="px-2 text-[17px] font-semibold">{t("apps")}</h2>
        <p className="px-2 pt-0.5 pb-2 text-[13px] text-soft">{picked === CHOOSE ? t("chooseHint") : t("hint")}</p>
        {!state.apps.length && <p className="px-2 pb-1 text-soft">{t("noApps")}</p>}
        <ul>
          {state.apps.map((a) => row(a.id, a.playing ? t("playing") : a.running ? "" : t("closed")))}
          {row(CHOOSE, "", <FolderOpen size={22} strokeWidth={1.8} className="shrink-0" aria-hidden="true" />)}
        </ul>
        <h2 className="px-2 pt-5 pb-1 text-[17px] font-semibold">{t("special")}</h2>
        <ul>{Object.keys(SPECIAL).map((s) => row(s, ""))}</ul>
      </div>
      <footer className="flex items-center gap-2 border-t border-groove px-5 py-2.5">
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
        <div key={key} className="flex min-h-12 items-center gap-3 border-b border-groove bg-raised px-4 py-2">
          <SlidersVertical size={18} className={`shrink-0 ${alert ? "text-alert" : "text-soft"}`} aria-hidden="true" />
          <p className={`min-w-0 flex-1 ${alert ? "font-medium" : "text-soft"}`}>{text}</p>
          {button && <button className={`btn shrink-0 ${alert ? "btn-main" : ""}`} disabled={working} onClick={button[1]}>{t(button[0])}</button>}
        </div>
      ))}
    </div>
  );
}

