import { expect, test } from "bun:test";

import { getDeletableVideoLogIds } from "../src/pages/video/log-selection";

test("excludes in-progress video logs from deletion", () => {
    const logs = [
        { id: "pending", status: "pending" as const },
        { id: "success", status: "success" as const },
        { id: "failed", status: "failed" as const },
    ];

    expect(getDeletableVideoLogIds(logs)).toEqual(["success", "failed"]);
});

test("keeps only selected completed video logs eligible for deletion", () => {
    const logs = [
        { id: "pending", status: "pending" as const },
        { id: "success", status: "success" as const },
        { id: "failed", status: "failed" as const },
    ];

    expect(getDeletableVideoLogIds(logs, ["pending", "failed"])).toEqual(["failed"]);
});
