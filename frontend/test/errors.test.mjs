import test from "node:test";
import assert from "node:assert/strict";
import { visibleError } from "../src/errors.ts";

test("dismissed dialogs are silent, storage errors remain visible", () => {
  for (const reason of [
    "cancelled",
    "Error: cancelled",
    new Error("cancelled"),
  ]) {
    assert.equal(visibleError(reason), "");
  }
  assert.equal(visibleError(new Error("vault is locked")), "vault is locked");
});
