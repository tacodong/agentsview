// @vitest-environment jsdom
/** Repository, branch, and worktree copy lives in its own catalogues and compiles for every locale. */
import { afterEach, describe, expect, it } from "vite-plus/test";
import en from "../../../messages/checkout/en.json";
import zhCN from "../../../messages/checkout/zh-CN.json";
import zhTW from "../../../messages/checkout/zh-TW.json";
import ko from "../../../messages/checkout/ko.json";
import fr from "../../../messages/checkout/fr.json";
import ja from "../../../messages/checkout/ja.json";
import az from "../../../messages/checkout/az.json";
import es from "../../../messages/checkout/es.json";
import baseEn from "../../../messages/en.json";
import attentionEn from "../../../messages/attention/en.json";
import findEn from "../../../messages/find/en.json";
import { m, setLocale, type SupportedLocale } from "./index.js";

const catalogs = { en, "zh-CN": zhCN, "zh-TW": zhTW, ko, fr, ja, az, es };
afterEach(() => setLocale("en"));

describe("checkout message catalogs", () => {
  it("has identical keys in all locales without overriding other catalogues", () => {
    const keys = Object.keys(en).sort();
    for (const catalog of Object.values(catalogs))
      expect(Object.keys(catalog).sort()).toEqual(keys);
    for (const key of keys) {
      expect(Object.hasOwn(baseEn, key), key).toBe(false);
      expect(Object.hasOwn(attentionEn, key), key).toBe(false);
      expect(Object.hasOwn(findEn, key), key).toBe(false);
    }
  });

  it.each(Object.entries(catalogs))("compiles the copy for %s", (locale, catalog) => {
    setLocale(locale as SupportedLocale);
    expect(m.checkout_branch()).toBe(catalog.checkout_branch);
    expect(m.checkout_tooltip_worktree({ worktree: "w" })).toBe(
      catalog.checkout_tooltip_worktree.replace("{worktree}", "w"),
    );
  });
});
