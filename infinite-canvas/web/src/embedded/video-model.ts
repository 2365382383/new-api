import { useEffect, useState } from "react";

import { canvasRequest } from "./bridge";
import { resolveModelRequestConfig, type AiConfig } from "./config";
import { inferVideoRatio } from "../lib/media-size";

export type VideoInputRule = { max_items: number; min_items?: number; sources?: string[]; media_types?: string[]; max_bytes?: number };
export type VideoParameter = { values?: (string | number | boolean)[]; range?: { min: number; max: number; step?: number } };
export type VideoOperation = {
    inputs?: Record<string, VideoInputRule>;
    parameters?: Record<string, VideoParameter>;
};
export type VideoModelCapability = {
    source: "model" | "default" | "invalid";
    configuration?: { operations: { generate?: VideoOperation } };
};

export async function getVideoCapability(model: string, group: string, signal?: AbortSignal): Promise<VideoModelCapability> {
    const response = await canvasRequest("models.video-capability", { model, group }, signal);
    if (!response.ok) throw new Error("Could not load video model capabilities");
    const result: { capabilities?: { video?: VideoModelCapability } } = await response.json();
    if (!result.capabilities?.video) throw new Error("Could not load video model capabilities");
    return result.capabilities.video;
}

export function useVideoCapability(config: AiConfig, selection: string) {
    let model = "";
    let group = "";
    if (selection && config.channels.length) {
        try {
            const resolved = resolveModelRequestConfig(config, selection);
            model = resolved.model;
            group = resolved.canvasGroup ?? "";
        } catch {
            // The selector can briefly retain a stale model after catalog refresh.
        }
    }
    const key = model && group ? JSON.stringify([group, model]) : "";
    const [result, setResult] = useState<{ key: string; capability?: VideoModelCapability; failed?: boolean }>();
    useEffect(() => {
        if (!key) return;
        const controller = new AbortController();
        void getVideoCapability(model, group, controller.signal).then(
            (capability) => { if (!controller.signal.aborted) setResult({ key, capability }); },
            () => { if (!controller.signal.aborted) setResult({ key, failed: true }); },
        );
        return () => controller.abort();
    }, [key, model, group]);
    return {
        capability: result?.key === key ? result.capability : undefined,
        loading: Boolean(key && result?.key !== key),
        failed: Boolean(result?.key === key && result.failed),
    };
}

export function videoResolution(value: string) {
    const resolution = value.trim().toLowerCase();
    if (resolution === "4k" || resolution === "2160p" || resolution === "2160") return "4k";
    return /^\d+$/.test(resolution) ? resolution + "p" : resolution;
}

export function videoRatio(value: string) {
    if (value === "adaptive" || /^\d+(?:\.\d+)?:\d+(?:\.\d+)?$/.test(value)) return value;
    const ratio = inferVideoRatio(value);
    return ratio === "auto" ? "16:9" : ratio;
}

export function allowedVideoValue(parameter: VideoParameter | undefined, value: string | number | boolean) {
    if (parameter?.values?.length) {
        return parameter.values.find((option) => String(option).toLowerCase() === String(value).toLowerCase()) ?? parameter.values[0];
    }
    if (parameter?.range) {
        const { min, max, step = 1 } = parameter.range;
        const n = Number(value);
        if (!Number.isInteger(n) || n < min || n > max || (n - min) % (step || 1) !== 0) return min;
        return n;
    }
    return value;
}
