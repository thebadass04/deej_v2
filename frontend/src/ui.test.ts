import { describe, expect, it } from "vitest";
import { mainColor } from "./color";
import { languages } from "./i18n";
import { loudness } from "./mixer";
import { search } from "./search";

const pixels = (...groups: [number, number[]][]) => groups.flatMap(([n, p]) => Array.from({ length: n }, () => p).flat());

describe("mainColor", () => {
  it("picks the strongest hue instead of the average", () => {
    expect(mainColor(pixels([60, [88, 101, 242, 255]], [40, [255, 255, 255, 255]]))).toBe("rgb(88 101 242)");
    expect(mainColor(pixels([50, [230, 40, 40, 255]], [30, [40, 200, 60, 255]]))).toBe("rgb(230 40 40)");
  });
  it("finds no colour in grey or transparent icons", () => {
    expect(mainColor(pixels([100, [90, 92, 95, 255]]))).toBeNull();
    expect(mainColor(pixels([100, [255, 0, 0, 0]]))).toBeNull();
  });
});

describe("loudness", () => {
  it("goes from silence to full scale in decibels", () => {
    expect([0, 0.001, 1, 2].map(loudness)).toEqual([0, 0, 1, 1]);
    expect(loudness(0.063)).toBeCloseTo(0.5, 2); // -24 dB
  });
});

describe("search", () => {
  const list = [{ id: "mspot.exe", name: "My Spot" }, { id: "spotify.exe", name: "Spotify" }, { id: "wmplayer.exe", name: "Leitor multimédia" }, { id: "x.exe", name: "Hotspot" }];
  const ids = (q: string) => search(q, list).map((p) => p.id);
  it("puts names that start with the query first", () => expect(ids("spot")).toEqual(["spotify.exe", "mspot.exe", "x.exe"]));
  it("ignores accents and looks at the file name", () => {
    expect(ids(" MULTIMEDIA ")).toEqual(["wmplayer.exe"]);
    expect(ids("wmp")).toEqual(["wmplayer.exe"]);
    expect(ids("zzz")).toEqual([]);
  });
});

describe("translations", () => {
  const blanks = (text: string) => [...text.matchAll(/\{\w+\}/g)].map(String).sort();
  it("use the same placeholders in every language", () => {
    for (const texts of Object.values(languages)) {
      for (const [key, text] of Object.entries(texts)) {
        expect(text, key).not.toBe("");
        expect(blanks(text), key).toEqual(blanks(languages.en[key as keyof typeof languages.en]));
      }
    }
  });
});
