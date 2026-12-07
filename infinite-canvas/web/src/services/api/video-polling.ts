export type VideoPollingState<T> = { status: "pending" } | { status: "completed"; result: T } | { status: "failed"; error: string };

const INITIAL_VIDEO_POLL_DELAY_MS = 2500;
const MAX_VIDEO_POLL_DELAY_MS = 30_000;

export class VideoTaskFailedError extends Error {
    constructor(message: string) {
        super(message);
        this.name = "VideoTaskFailed";
    }
}

export async function waitForTerminalVideoTask<T>(poll: () => Promise<VideoPollingState<T>>, signal?: AbortSignal): Promise<T> {
    let delayMs = INITIAL_VIDEO_POLL_DELAY_MS;
    for (;;) {
        if (signal?.aborted) throw new DOMException("Aborted", "AbortError");
        const state = await poll();
        if (signal?.aborted) throw new DOMException("Aborted", "AbortError");
        if (state.status === "completed") return state.result;
        if (state.status === "failed") throw new VideoTaskFailedError(state.error);
        await waitForNextVideoPoll(delayMs, signal);
        delayMs = Math.min(delayMs * 2, MAX_VIDEO_POLL_DELAY_MS);
    }
}

function waitForNextVideoPoll(delayMs: number, signal?: AbortSignal): Promise<void> {
    return new Promise((resolve, reject) => {
        const abort = () => {
            clearTimeout(timer);
            reject(new DOMException("Aborted", "AbortError"));
        };
        const timer = setTimeout(() => {
            signal?.removeEventListener("abort", abort);
            resolve();
        }, delayMs);
        signal?.addEventListener("abort", abort, { once: true });
    });
}
