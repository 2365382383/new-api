import { expect, test } from "bun:test";

import { waitForTerminalVideoTask } from "../src/services/api/video-polling";

test("keeps polling an unfinished video beyond the former 120-attempt cap", async () => {
    const controller = new AbortController();
    let requestCount = 0;

    await expect(
        waitForTerminalVideoTask(
            async () => {
                requestCount += 1;
                if (requestCount === 125) controller.abort();
                return { status: "pending" };
            },
            async () => undefined,
            controller.signal,
        ),
    ).rejects.toMatchObject({ name: "AbortError" });
    expect(requestCount).toBe(125);
});
