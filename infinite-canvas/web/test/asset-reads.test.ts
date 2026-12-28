import { expect, test } from "bun:test";

import { CanvasAssetReads } from "../src/services/canvas-asset-reads";

test("shares active reads, limits concurrency and evicts least-recently used blobs", async () => {
    const queue = new CanvasAssetReads({ concurrency: 1, timeoutMs: 1000, maxEntries: 2, maxBytes: 2 });
    const started: string[] = [];
    const gate = Promise.withResolvers<Blob>();
    const one = queue.read("one", async () => {
        started.push("one");
        return gate.promise;
    });
    const duplicate = queue.read("one", async () => {
        throw new Error("Duplicate read");
    });
    const load = (key: string) =>
        queue.read(key, async () => {
            started.push(key);
            return new Blob([key[0]]);
        });
    const two = load("two");
    expect(started).toEqual(["one"]);
    const blob = new Blob(["1"]);
    gate.resolve(blob);
    expect(await one).toBe(blob);
    expect(await duplicate).toBe(blob);
    await two;
    await load("one");
    await load("three");
    await load("two");
    expect(started).toEqual(["one", "two", "three", "two"]);
});

test("cancels queued work when its last consumer leaves and keeps shared work alive", async () => {
    const queue = new CanvasAssetReads({ concurrency: 1, timeoutMs: 1000, maxEntries: 2, maxBytes: 2 });
    const gate = Promise.withResolvers<Blob>();
    const first = new AbortController();
    const offscreen = new AbortController();
    const one = queue.read("one", () => gate.promise, first.signal);
    const shared = queue.read("one", () => gate.promise);
    const pending = queue.read(
        "offscreen",
        async () => {
            throw new Error("Abandoned read started");
        },
        offscreen.signal,
    );
    const failures = [one, pending].map((read) => read.catch((error: unknown) => error));
    first.abort();
    offscreen.abort();
    for (const error of await Promise.all(failures)) expect(error).toMatchObject({ name: "AbortError" });
    const blob = new Blob(["1"]);
    gate.resolve(blob);
    expect(await shared).toBe(blob);
});

test("retries a timeout once and leaves a subsequent read able to retry", async () => {
    const queue = new CanvasAssetReads({ concurrency: 1, timeoutMs: 10, maxEntries: 2, maxBytes: 2 });
    let attempts = 0;
    const failed = queue.read("one", (signal) => {
        attempts += 1;
        return new Promise((_resolve, reject) => signal.addEventListener("abort", () => reject(signal.reason), { once: true }));
    });
    await expect(failed).rejects.toMatchObject({ name: "TimeoutError" });
    expect(attempts).toBe(2);
    const blob = new Blob(["1"]);
    expect(await queue.read("one", async () => blob)).toBe(blob);
});
