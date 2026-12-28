import { useEffect, useState } from "react";

import { pickImageSource } from "@/lib/image-thumbnail";
import { readCanvasMedia, type CanvasMedia } from "@/lib/canvas/canvas-media";
import { getImagePreviewBlob, getImageWithPreviewBackfill } from "@/services/image-storage";

type ReadBlob = (key: string, signal: AbortSignal) => Promise<Blob | null>;
type MediaStatus = "idle" | "loading" | "ready" | "missing" | "error";

function useAssetUrl(key: string | undefined, read: ReadBlob, enabled: boolean) {
    const [attempt, setAttempt] = useState(0);
    const [result, setResult] = useState<{ key: string; attempt: number; read: ReadBlob; url?: string; status: MediaStatus }>();
    useEffect(() => {
        setResult(undefined);
        if (!key || !enabled) return;
        const controller = new AbortController();
        let url: string | undefined;
        void read(key, controller.signal)
            .then((blob) => {
                if (controller.signal.aborted) return;
                url = blob ? URL.createObjectURL(blob) : undefined;
                setResult({ key, attempt, read, url, status: url ? "ready" : "missing" });
            })
            .catch(() => {
                if (!controller.signal.aborted) setResult({ key, attempt, read, status: "error" });
            });
        return () => {
            controller.abort();
            if (url) URL.revokeObjectURL(url);
        };
    }, [attempt, enabled, key, read]);
    const current = enabled && result && result.key === key && result.attempt === attempt && result.read === read ? result : undefined;
    const status: MediaStatus = current?.status ?? (key && enabled ? "loading" : "idle");
    return {
        url: current?.url,
        status,
        retry: () => setAttempt((value) => value + 1),
    };
}

function readOriginal(key: string, signal: AbortSignal) {
    return readCanvasMedia({ storageKey: key }, signal);
}

export function useCanvasOriginal(media?: CanvasMedia, enabled = true) {
    const original = useAssetUrl(media?.storageKey, readOriginal, enabled);
    const url = enabled ? original.url || media?.content : undefined;
    return { ...original, url, status: url ? ("ready" as const) : original.status };
}

export function useCanvasPreview(media?: CanvasMedia, enabled = true, backfill = false) {
    const preview = useAssetUrl(media?.storageKey, getImagePreviewBlob, enabled);
    const missing = preview.status === "missing" || preview.status === "error";
    const original = useAssetUrl(media?.storageKey, getImageWithPreviewBackfill, backfill && missing);
    return preview.url || media?.content || original.url;
}

type ImageDisplay = {
    naturalWidth?: number;
    naturalHeight?: number;
    renderedWidth: number;
    renderedHeight: number;
    scale: number;
};

export function useCanvasImage(media: CanvasMedia | undefined, display: ImageDisplay, visible: boolean) {
    const preview = useAssetUrl(media?.storageKey, getImagePreviewBlob, visible);
    const missing = preview.status === "missing" || preview.status === "error";
    const preferredPreview = preview.url && pickImageSource({ ...display, previewUrl: preview.url, originalUrl: "" });
    const preferOriginal = missing || Boolean(preview.url && !preferredPreview);
    const original = useAssetUrl(media?.storageKey, missing ? getImageWithPreviewBackfill : readOriginal, visible && preferOriginal);
    const url = preferredPreview || original.url || preview.url || media?.content;
    const status = preferOriginal ? original.status : preview.status;
    return {
        url,
        status: status === "missing" ? ("error" as const) : status,
        retry: () => {
            if (preview.status === "ready") original.retry();
            else preview.retry();
        },
    };
}
