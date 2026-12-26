import { test } from "node:test";
import assert from "node:assert/strict";
import { describeDay, imageURL, PhotoQueue } from "../src/photos.ts";

test("camera days stay on their calendar date and unknown dates are explicit", () => {
  assert.equal(describeDay("2024-02-29"), "Feb 29, 2024");
  assert.equal(describeDay(""), "Undated");
  assert.throws(() => imageURL({ Mime: "text/html", Data: "AAAA" }));
});

test("viewer reads take priority and abandoned thumbnails never reach the bridge", async () => {
  const q = new PhotoQueue(),
    calls = [];
  const active = new AbortController(),
    gone = new AbortController();
  let done;
  const first = q.run(
    () => new Promise((resolve) => (done = resolve)),
    active.signal,
  );
  const thumb = q.run(async () => calls.push("thumb"), active.signal);
  const late = q.run(async () => calls.push("stale"), gone.signal);
  const full = q.run(async () => calls.push("viewer"), active.signal, true);
  gone.abort();
  done();
  await Promise.all([
    first,
    thumb,
    full,
    assert.rejects(late, { name: "AbortError" }),
  ]);
  assert.deepEqual(calls, ["viewer", "thumb"]);
});

test("lock discards already in-flight private data", async () => {
  const controller = new AbortController();
  const queue = new PhotoQueue();
  const late = queue.run(async () => {
    controller.abort();
    return "private";
  }, controller.signal);
  await assert.rejects(late, { name: "AbortError" });
});
