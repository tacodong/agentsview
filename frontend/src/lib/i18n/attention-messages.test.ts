// @vitest-environment jsdom
/** Needs Attention copy lives in its own catalogues and compiles for every locale. */
import { afterEach, describe, expect, it } from "vite-plus/test";
import en from "../../../messages/attention/en.json";
import zhCN from "../../../messages/attention/zh-CN.json";
import zhTW from "../../../messages/attention/zh-TW.json";
import ko from "../../../messages/attention/ko.json";
import fr from "../../../messages/attention/fr.json";
import ja from "../../../messages/attention/ja.json";
import az from "../../../messages/attention/az.json";
import es from "../../../messages/attention/es.json";
import baseEn from "../../../messages/en.json";
import findEn from "../../../messages/find/en.json";
import { m, setLocale, type SupportedLocale } from "./index.js";

const catalogs = { en, "zh-CN": zhCN, "zh-TW": zhTW, ko, fr, ja, az, es };
afterEach(() => setLocale("en"));

describe("attention message catalogs", () => {
  it("has identical keys in all locales without overriding other catalogues", () => {
    const keys = Object.keys(en).sort();
    for (const catalog of Object.values(catalogs))
      expect(Object.keys(catalog).sort()).toEqual(keys);
    for (const key of keys) {
      expect(Object.hasOwn(baseEn, key), key).toBe(false);
      expect(Object.hasOwn(findEn, key), key).toBe(false);
    }
  });

  it.each(Object.entries(catalogs))("compiles the page copy for %s", (locale, catalog) => {
    setLocale(locale as SupportedLocale);
    expect(m.attention_title()).toBe(catalog.attention_title);
    expect(m.nav_attention()).toBe(catalog.nav_attention);
    expect(m.attention_mark_reviewed_label({ title: "T" })).toBe(
      catalog.attention_mark_reviewed_label.replace("{title}", "T"),
    );
  });
});
