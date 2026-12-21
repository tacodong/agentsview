// @vitest-environment jsdom
/** Fleet copy lives in its own catalogues and compiles for every locale. */
import { afterEach, describe, expect, it } from "vite-plus/test";
import en from "../../../messages/fleet/en.json";
import zhCN from "../../../messages/fleet/zh-CN.json";
import zhTW from "../../../messages/fleet/zh-TW.json";
import ko from "../../../messages/fleet/ko.json";
import fr from "../../../messages/fleet/fr.json";
import ja from "../../../messages/fleet/ja.json";
import az from "../../../messages/fleet/az.json";
import es from "../../../messages/fleet/es.json";
import baseEn from "../../../messages/en.json";
import findEn from "../../../messages/find/en.json";
import attentionEn from "../../../messages/attention/en.json";
import { m, setLocale, type SupportedLocale } from "./index.js";

const catalogs = { en, "zh-CN": zhCN, "zh-TW": zhTW, ko, fr, ja, az, es };
afterEach(() => setLocale("en"));

describe("fleet message catalogs", () => {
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

  it.each(Object.entries(catalogs))("compiles the page copy for %s", (locale, catalog) => {
    setLocale(locale as SupportedLocale);
    expect(m.fleet_title()).toBe(catalog.fleet_title);
    expect(m.nav_fleet()).toBe(catalog.nav_fleet);
    expect(m.fleet_remote_session({ machine: "laptop" })).toBe(
      catalog.fleet_remote_session.replace("{machine}", "laptop"),
    );
  });
});
