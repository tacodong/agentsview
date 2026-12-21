import { describe, expect, it } from "vite-plus/test";
import { parseTaskInput } from "./vikunja.js";

describe("parseTaskInput", () => {
  it.each([
    ["42", 42],
    [" #42 ", 42],
    ["https://tasks.example.test/tasks/42", 42],
    ["https://tasks.example.test/tasks/42/", 42],
    ["https://tasks.example.test/tasks/42#comment-9", 42],
    ["https://tasks.example.test/projects/3/tasks/42?view=1", 42],
    ["0", null],
    ["#", null],
    ["", null],
    ["42a", null],
    ["https://tasks.example.test/projects/42", null],
    ["99999999999999999999", null],
  ])("reads %j as %j", (input, want) => {
    expect(parseTaskInput(input)).toBe(want);
  });
});
