export type VideoPollingState<T> = { status: "pending" } | { status: "completed"; result: T } | { status: "failed"; error: string };

export class VideoTaskFailedError extends Error {
    constructor(message: string) {
        super(message);
        this.name = "VideoTaskFailed";
    }
}

export async function waitForTerminalVideoTask<T>(poll: () => Promise<VideoPollingState<T>>, wait: () => Promise<void>, signal?: AbortSignal): Promise<T> {
    for (;;) {
        if (signal?.aborted) throw new DOMException("Aborted", "AbortError");
        const state = await poll();
        if (state.status === "completed") return state.result;
        if (state.status === "failed") throw new VideoTaskFailedError(state.error);
        await wait();
    }
}
