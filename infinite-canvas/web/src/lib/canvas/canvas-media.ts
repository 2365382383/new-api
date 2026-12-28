import i18n from "@/i18n";
import { withLocalProxy } from "@/stores/use-config-store";
import { readCanvasAsset } from "@/services/canvas-asset-reads";

export type CanvasMedia = { storageKey?: string; content?: string };

export function hasCanvasMedia(media?: CanvasMedia) {
    return Boolean(media?.storageKey || media?.content);
}

export async function readCanvasMedia(media: CanvasMedia, signal?: AbortSignal) {
    if (media.storageKey) {
        const blob = await readCanvasAsset(media.storageKey, "content", signal);
        if (blob) return blob;
    }
    if (media.content) {
        const timeout = AbortSignal.timeout(75_000);
        const response = await fetch(withLocalProxy(media.content), { signal: signal ? AbortSignal.any([signal, timeout]) : timeout });
        if (response.ok) return response.blob();
    }
    throw new Error(i18n.t("embedded.mediaLoadFailed"));
}
