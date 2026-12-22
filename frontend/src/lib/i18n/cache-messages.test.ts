// @vitest-environment jsdom
/** Cache-use copy lives in its own catalogues and compiles for every locale. */
import { afterEach, describe, expect, it } from "vite-plus/test";
import en from "../../../messages/cache/en.json";
import zhCN from "../../../messages/cache/zh-CN.json";
import zhTW from "../../../messages/cache/zh-TW.json";
import ko from "../../../messages/cache/ko.json";
import fr from "../../../messages/cache/fr.json";
import ja from "../../../messages/cache/ja.json";
import az from "../../../messages/cache/az.json";
import es from "../../../messages/cache/es.json";
import baseEn from "../../../messages/en.json";
import findEn from "../../../messages/find/en.json";
import attentionEn from "../../../messages/attention/en.json";
import { m, setLocale, type SupportedLocale } from "./index.js";

const catalogs = { en, "zh-CN": zhCN, "zh-TW": zhTW, ko, fr, ja, az, es };
afterEach(() => setLocale("en"));

describe("cache message catalogs", () => {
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

  it.each(Object.entries(catalogs))("compiles the copy for %s", (locale, catalog) => {
    setLocale(locale as SupportedLocale);
    expect(m.cache_use_title()).toBe(catalog.cache_use_title);
    expect(m.cache_use_trigger({ rate: "90%" })).toBe(
      catalog.cache_use_trigger.replace("{rate}", "90%"),
    );
    expect(m.cache_use_steps_left_out({ missing: "7", total: "12" })).toBe(
      catalog.cache_use_steps_left_out.replace("{missing}", "7").replace("{total}", "12"),
    );
  });
});
