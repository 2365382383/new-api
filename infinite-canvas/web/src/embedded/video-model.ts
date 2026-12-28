import { useEffect, useState } from "react";

import { canvasRequest } from "./bridge";
import { resolveModelRequestConfig, type AiConfig } from "./config";
import i18n from "../i18n";
import { inferVideoRatio } from "../lib/media-size";

export type VideoInputRule = { max_items?: number; min_items?: number; sources?: string[]; media_types?: string[]; max_bytes?: number };
type VideoValue = string | number | boolean;
export type VideoParameter = { values?: VideoValue[]; range?: { min: number; max: number; step?: number } };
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
    if (!response.ok) throw new Error(i18n.t("videoWorkbench.capabilityLookupFailed"));
    const result: { capabilities?: { video?: VideoModelCapability } } = await response.json();
    if (!result.capabilities?.video) throw new Error(i18n.t("videoWorkbench.capabilityLookupFailed"));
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

export const videoSettingsParameters = [
    { field: "duration", setting: "videoSeconds", label: "settingsPanels.video.seconds" },
    { field: "resolution", setting: "vquality", label: "settingsPanels.video.resolution" },
    { field: "aspect_ratio", setting: "size", label: "settingsPanels.video.ratio" },
    { field: "generate_audio", setting: "videoGenerateAudio", label: "settingsPanels.video.generateAudio" },
    { field: "watermark", setting: "videoWatermark", label: "settingsPanels.video.watermark" },
] as const;

export function videoParameterValues(config: AiConfig) {
    return {
        duration: Number(config.videoSeconds),
        resolution: videoResolution(config.vquality || "720"),
        aspect_ratio: videoRatio(config.size),
        generate_audio: config.videoGenerateAudio !== "false",
        watermark: config.videoWatermark === "true",
    };
}

export function declaredVideoValue(parameter: VideoParameter, value: VideoValue): VideoValue | undefined {
    if (parameter.range) {
        const { min, max, step = 1 } = parameter.range;
        if (typeof value === "number" && Number.isInteger(value) && value >= min && value <= max && (value - min) % (step || 1) === 0) {
            return value;
        }
        return undefined;
    }
    return parameter.values?.find((option) => option === value ||
        (typeof option === "string" && typeof value === "string" && option.toLowerCase() === value.toLowerCase()));
}

export function invalidVideoSetting(config: AiConfig, capability?: VideoModelCapability) {
    const parameters = capability?.configuration?.operations.generate?.parameters;
    if (capability?.source !== "model" || !parameters) return undefined;
    const values = videoParameterValues(config);
    return videoSettingsParameters.find(({ field }) => {
        const parameter = parameters[field];
        return parameter && declaredVideoValue(parameter, values[field]) === undefined;
    });
}

export function usesVideoFrames(inputs: Record<string, VideoInputRule>, mode: string) {
    return Boolean(inputs.first_frame && (mode !== "reference" || (!inputs.reference_image && !inputs.input_reference)));
}
