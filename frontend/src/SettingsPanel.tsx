import { useId, type ReactNode } from "react";
import { ArrowLeft } from "lucide-react";
import { Service } from "../bindings/deej_v2";
import type { Translate } from "./i18n";
import type { View } from "./mixer";

type Options = View["settings"];

export function SettingsPanel({ state, t, run, close }: {
  state: View; t: Translate; run: (p: Promise<unknown>) => Promise<unknown>; close: () => void;
}) {
  const { settings, ports } = state;
  const save = (change: Partial<Options>) => run(Service.SaveSettings({ ...settings, ...change }));
  const known = settings.port && !ports.some((p) => p.name === settings.port) ? [settings.port] : [];

  return (
    <div className="min-h-0 flex-1 overflow-y-auto px-5 pt-3 pb-5">
      <button className="-ml-2 flex items-center gap-1.5 rounded-md px-2 py-1.5 text-soft hover:bg-raised" onClick={close} autoFocus>
        <ArrowLeft size={17} aria-hidden="true" />{t("back")}
      </button>
      <h2 className="pt-2 text-[17px] font-semibold">{t("settings")}</h2>

      <Check label={t("autostart")} hint={t("autostartHint")} on={state.autostart} change={(on) => run(Service.SetAutostart(on))} />
      <Check label={t("invert")} hint={t("invertHint")} on={settings.invert} change={(invert) => save({ invert })} />

      <Choice label={t("noise")} hint={t("noiseHint")} value={settings.noise} change={(v) => save({ noise: v as Options["noise"] })}>
        <option value="low">{t("low")}</option>
        <option value="default">{t("default")}</option>
        <option value="high">{t("high")}</option>
      </Choice>
      <Choice label={t("port")} hint={t("portHint")} value={settings.port} change={(port) => save({ port })}>
        <option value="">{t("portAuto")}</option>
        {[...ports.map((p) => p.name), ...known].map((p) => <option key={p}>{p}</option>)}
      </Choice>
      <Choice label={t("language")} value={settings.language} change={(language) => save({ language })}>
        <option value="">{t("languageAuto")}</option>
        <option value="en">English</option>
        <option value="pt">Português</option>
      </Choice>

      <button className="btn mt-5 w-full" onClick={() => run(Service.ImportDeej(t("importTitle")))}>{t("importDeej")}</button>
      <p className="pt-5 text-[13px] text-soft">{t("closing")}</p>
      <p className="pt-3 text-[13px] text-soft">{t("credits")}</p>
    </div>
  );
}

function Check({ label, hint, on, change }: { label: string; hint: string; on: boolean; change: (on: boolean) => void }) {
  return (
    <label className="flex cursor-pointer gap-3 pt-4">
      <input type="checkbox" className="mt-0.5 size-[18px] shrink-0 accent-ink" checked={on} onChange={(e) => change(e.target.checked)} />
      <span><span className="block font-medium">{label}</span><span className="block text-[13px] text-soft">{hint}</span></span>
    </label>
  );
}

function Choice({ label, hint, value, change, children }: { label: string; hint?: string; value: string; change: (v: string) => void; children: ReactNode }) {
  const id = useId();
  return (
    <div className="pt-4">
      <label htmlFor={id} className="font-medium">{label}</label>
      <select id={id} className="field mt-1 w-full" value={value} onChange={(e) => change(e.target.value)}>{children}</select>
      {hint && <p className="pt-1 text-[13px] text-soft">{hint}</p>}
    </div>
  );
}
