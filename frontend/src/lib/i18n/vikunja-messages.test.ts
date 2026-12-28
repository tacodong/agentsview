// @vitest-environment jsdom
/** Vikunja task link copy lives in its own catalogues and compiles for every locale. */
import { afterEach, describe, expect, it } from "vite-plus/test";
import en from "../../../messages/vikunja/en.json";
import zhCN from "../../../messages/vikunja/zh-CN.json";
import zhTW from "../../../messages/vikunja/zh-TW.json";
import ko from "../../../messages/vikunja/ko.json";
import fr from "../../../messages/vikunja/fr.json";
import ja from "../../../messages/vikunja/ja.json";
import az from "../../../messages/vikunja/az.json";
import es from "../../../messages/vikunja/es.json";
import baseEn from "../../../messages/en.json";
import findEn from "../../../messages/find/en.json";
import attentionEn from "../../../messages/attention/en.json";
import { m, setLocale, type SupportedLocale } from "./index.js";

const catalogs = { en, "zh-CN": zhCN, "zh-TW": zhTW, ko, fr, ja, az, es };
afterEach(() => setLocale("en"));

describe("vikunja message catalogs", () => {
  it("has identical keys in all locales without overriding other catalogues", () => {
    const keys = Object.keys(en).sort();
    for (const catalog of Object.values(catalogs))
      expect(Object.keys(catalog).sort()).toEqual(keys);
    for (const key of keys) {
      expect(Object.hasOwn(baseEn, key), key).toBe(false);
      expect(Object.hasOwn(findEn, key), key).toBe(false);
      expect(Object.hasOwn(attentionEn, key), key).toBe(false);
    }
  });

  it.each(Object.entries(catalogs))("compiles the link copy for %s", (locale, catalog) => {
    setLocale(locale as SupportedLocale);
    expect(m.vikunja_tasks()).toBe(catalog.vikunja_tasks);
    expect(m.vikunja_open_task_titled({ title: "T", id: "7" })).toBe(
      catalog.vikunja_open_task_titled.replace("{title}", "T").replace("{id}", "7"),
    );
    expect(m.vikunja_unlink({ id: "7" })).toBe(catalog.vikunja_unlink.replace("{id}", "7"));
  });
});
