import { afterEach, expect, jest, test } from "bun:test";
import { getEventListeners } from "node:events";

import { waitForTerminalVideoTask } from "../src/services/api/video-polling";

afterEach(() => {
    jest.useRealTimers();
});

test("backs off to a 30-second delay and still finds a video after more than 120 polls", async () => {
    jest.useFakeTimers();
    const startedAt = Date.now();
    const pollTimes: number[] = [];
    const result = waitForTerminalVideoTask(async () => {
        pollTimes.push(Date.now() - startedAt);
        if (pollTimes.length === 125) return { status: "completed", result: "video" };
        return { status: "pending" };
    });

    // Let each poll schedule its timer and let each timer resume the loop.
    for (let attempt = 1; attempt < 125; attempt += 1) {
        await Promise.resolve();
        jest.advanceTimersToNextTimer();
        await Promise.resolve();
    }

    expect(pollTimes).toHaveLength(125);
    expect(pollTimes[0]).toBe(0);
    const delays = pollTimes.slice(1).map((time, index) => time - pollTimes[index]);
    expect(delays.slice(0, 5)).toEqual([2500, 5000, 10_000, 20_000, 30_000]);
    expect(new Set(delays.slice(5))).toEqual(new Set([30_000]));
    await expect(result).resolves.toBe("video");
    expect(jest.getTimerCount()).toBe(0);
});

test("releases each wait's abort listener and clears the timer when canceled", async () => {
    jest.useFakeTimers();
    const controller = new AbortController();
    const listenerCounts: number[] = [];
    const result = waitForTerminalVideoTask(async () => {
        listenerCounts.push(getEventListeners(controller.signal, "abort").length);
        return { status: "pending" };
    }, controller.signal);

    await Promise.resolve();
    expect(getEventListeners(controller.signal, "abort")).toHaveLength(1);
    jest.advanceTimersToNextTimer();
    await Promise.resolve();
    await Promise.resolve();
    expect(listenerCounts).toEqual([0, 0]);
    expect(getEventListeners(controller.signal, "abort")).toHaveLength(1);

    controller.abort();
    await expect(result).rejects.toMatchObject({ name: "AbortError" });
    expect(getEventListeners(controller.signal, "abort")).toHaveLength(0);
    expect(jest.getTimerCount()).toBe(0);
});

test("discards a completed video when the wait was canceled during the poll", async () => {
    const controller = new AbortController();
    const result = waitForTerminalVideoTask(async () => {
        controller.abort();
        return { status: "completed", result: "video" };
    }, controller.signal);

    await expect(result).rejects.toMatchObject({ name: "AbortError" });
});
