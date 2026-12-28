import { canvasRequest } from "../embedded/bridge";

type ReadAsset = (signal: AbortSignal) => Promise<Blob | null>;
type AssetRead = {
    controller: AbortController;
    promise: Promise<Blob | null>;
    consumers: number;
};

class AssetResponseError extends Error {
    constructor(readonly status: number) {
        super("Unable to read canvas media");
    }
}

// Read requests share one transfer per key. Releasing the last consumer
// cancels the transfer (or removes it from the queue before it starts).
export class CanvasAssetReads {
    private cache = new Map<string, Blob>();
    private pending = new Map<string, AssetRead>();
    private queue: Array<() => void> = [];
    private bytes = 0;
    private active = 0;

    constructor(private limits: { concurrency: number; timeoutMs: number; maxEntries: number; maxBytes: number }) {}

    remember(key: string, blob: Blob) {
        this.evict(key);
        if (blob.size > this.limits.maxBytes) return;
        this.cache.set(key, blob);
        this.bytes += blob.size;
        while (this.bytes > this.limits.maxBytes || this.cache.size > this.limits.maxEntries) {
            this.evict(this.cache.keys().next().value!);
        }
    }

    forget(key: string) {
        this.evict(key);
        this.pending.get(key)?.controller.abort();
        this.pending.delete(key);
    }

    cached(key: string) {
        const blob = this.cache.get(key);
        if (blob) this.remember(key, blob);
        return blob;
    }

    private evict(key: string) {
        this.bytes -= this.cache.get(key)?.size ?? 0;
        this.cache.delete(key);
    }

    async read(key: string, load: ReadAsset, signal?: AbortSignal) {
        signal?.throwIfAborted();
        const blob = this.cached(key);
        if (blob) return blob;
        let read = this.pending.get(key);
        if (!read) {
            const controller = new AbortController();
            const promise = this.schedule(() => this.retry(load, controller.signal), controller.signal)
                .then((result) => {
                    controller.signal.throwIfAborted();
                    if (result) this.remember(key, result);
                    return result;
                })
                .finally(() => {
                    if (this.pending.get(key)?.controller === controller) this.pending.delete(key);
                });
            read = { controller, promise, consumers: 0 };
            this.pending.set(key, read);
        }
        read.consumers += 1;
        const shared = read;
        return new Promise<Blob | null>((resolve, reject) => {
            const abort = () => {
                release();
                if (shared.consumers === 0 && this.pending.get(key) === shared) this.forget(key);
                reject(signal?.reason);
            };
            const release = () => {
                signal?.removeEventListener("abort", abort);
                shared.consumers -= 1;
            };
            signal?.addEventListener("abort", abort, { once: true });
            void shared.promise.then(
                (result) => {
                    if (!signal?.aborted) release();
                    resolve(result);
                },
                (error: unknown) => {
                    if (!signal?.aborted) release();
                    reject(error);
                },
            );
        });
    }

    private schedule(load: () => Promise<Blob | null>, signal: AbortSignal) {
        return new Promise<Blob | null>((resolve, reject) => {
            const start = () => {
                signal.removeEventListener("abort", abort);
                this.active += 1;
                void load()
                    .then(resolve, reject)
                    .finally(() => {
                        this.active -= 1;
                        this.queue.shift()?.();
                    });
            };
            const abort = () => {
                const index = this.queue.indexOf(start);
                if (index !== -1) this.queue.splice(index, 1);
                reject(signal.reason);
            };
            if (this.active < this.limits.concurrency) start();
            else {
                this.queue.push(start);
                signal.addEventListener("abort", abort, { once: true });
            }
        });
    }

    private async retry(load: ReadAsset, signal: AbortSignal) {
        for (let attempt = 0; ; attempt += 1) {
            const deadline = AbortSignal.timeout(this.limits.timeoutMs);
            try {
                return await load(AbortSignal.any([signal, deadline]));
            } catch (error) {
                signal.throwIfAborted();
                if (attempt > 0 || (error instanceof AssetResponseError && error.status < 500)) {
                    if (deadline.aborted) throw deadline.reason;
                    throw error;
                }
            }
        }
    }
}

export const originalAssetReads = new CanvasAssetReads({ concurrency: 2, timeoutMs: 75_000, maxEntries: 24, maxBytes: 96 << 20 });
export const previewAssetReads = new CanvasAssetReads({ concurrency: 3, timeoutMs: 15_000, maxEntries: 96, maxBytes: 16 << 20 });

export function readCanvasAsset(key: string, variant: "content" | "preview", signal?: AbortSignal) {
    const reads = variant === "content" ? originalAssetReads : previewAssetReads;
    return reads.read(
        key,
        async (transferSignal) => {
            const response = await canvasRequest(`assets.${variant}`, { id: key }, transferSignal);
            if (response.status === 204) return null;
            if (!response.ok) {
                await response.body?.cancel();
                if (response.status === 404 && variant === "content") return null;
                throw new AssetResponseError(response.status);
            }
            return response.blob();
        },
        signal,
    );
}
