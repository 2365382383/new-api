import { dataUrlToFile } from "../lib/image-utils";
import { getMediaBlob } from "../services/file-storage";
import { imageToDataUrl } from "../services/image-storage";
import type { AiConfig } from "./config";
import type { ReferenceImage } from "../types/image";
import type { ReferenceAudio, ReferenceVideo } from "../types/media";
import i18n from "./messages";
import { canvasData } from "./bridge";
import { allowedVideoValue, videoRatio, videoResolution, type VideoInputRule, type VideoModelCapability } from "./video-model";

type RequestMedia = ReferenceImage | ReferenceVideo | ReferenceAudio;
type MediaKind = "image" | "video" | "audio";
export type CanvasVideoOptions = {
    signal?: AbortSignal;
    videos?: ReferenceVideo[];
    audios?: ReferenceAudio[];
    capability?: VideoModelCapability;
};

async function referenceValue(item: RequestMedia, kind: MediaKind, rule?: VideoInputRule, signal?: AbortSignal): Promise<string | File> {
    const sources = rule?.sources ?? [];
    const inputURL = ("dataUrl" in item ? item.url || item.dataUrl : item.url || "").trim();
    if (!sources.length || sources.includes("url")) {
        if (/^https?:\/\//i.test(inputURL)) return inputURL;
        if (item.storageKey) {
            const published = await canvasData<{ url?: string }>("assets.publish_" + kind, { id: item.storageKey }, signal);
            if (published?.url && /^https:\/\//i.test(published.url)) return published.url;
        }
    } else if ("dataUrl" in item && (sources.includes("data_url") || sources.includes("file"))) {
        const dataUrl = await imageToDataUrl(item, { signal });
        if (dataUrl) return sources.includes("data_url") ? dataUrl : dataUrlToFile({ ...item, dataUrl });
    } else if (sources.includes("file")) {
        const blob = item.storageKey ? await getMediaBlob(item.storageKey, signal) : null;
        if (blob?.size) return new File([blob], item.name, { type: blob.type });
    }
    throw new Error(i18n.t("embedded.videoMediaUnavailable"));
}

export async function canvasVideoBody(config: AiConfig, prompt: string, references: ReferenceImage[], options?: CanvasVideoOptions): Promise<FormData | string> {
    const capability = options?.capability;
    const configured = capability?.source === "model";
    const operation = capability?.configuration?.operations.generate;
    if (capability?.source === "invalid" || (configured && !operation)) throw new Error(i18n.t("embedded.videoUnsupported"));
    const inputs = operation?.inputs ?? {};
    const parameters = operation?.parameters ?? {};
    const payload: Record<string, string | number | boolean> = { model: config.model, prompt };
    const selected = {
        duration: Number(config.videoSeconds),
        resolution: videoResolution(config.vquality || "720"),
        aspect_ratio: videoRatio(config.size),
        generate_audio: config.videoGenerateAudio !== "false",
        watermark: config.videoWatermark === "true",
    };
    for (const field of ["duration", "resolution", "aspect_ratio", "generate_audio", "watermark"] as const) {
        if (configured ? !!parameters[field] : field !== "generate_audio" && field !== "watermark") {
            const value = allowedVideoValue(parameters[field], selected[field]);
            if (field === "duration" && (typeof value !== "number" || !Number.isInteger(value) || value > 3600 || (value < 1 && value !== -1))) {
                throw new Error(i18n.t("apiErrors.videoTaskCreateFailed"));
            }
            payload[field] = value;
        }
    }

    const media: Array<{ key: string; role: string; kind: MediaKind; items: RequestMedia[]; list?: boolean }> = [
        { key: "reference_video_urls", role: "reference_video", kind: "video", items: options?.videos || [], list: true },
        { key: "reference_audio_urls", role: "reference_audio", kind: "audio", items: options?.audios || [], list: true },
    ];
    if (references.length > 0) {
        const frames = configured && !!inputs.first_frame && (config.videoMode !== "reference" || (!inputs.reference_image && !inputs.input_reference));
        if (frames) {
            if (references.length > 2) throw new Error(i18n.t("embedded.videoFramesLimit"));
            media.push(
                { key: "first_frame_image_url", role: "first_frame", kind: "image", items: references.slice(0, 1) },
                { key: "last_frame_image_url", role: "last_frame", kind: "image", items: references.slice(1) },
            );
        } else if (references.length === 1 && (!configured || inputs.input_reference)) {
            media.push({ key: "input_reference", role: "input_reference", kind: "image", items: references });
        } else {
            media.push({ key: "reference_image_urls", role: "reference_image", kind: "image", items: references, list: true });
        }
    }

    const used = media.filter((part) => part.items.length > 0);
    for (const part of used) {
        const rule = inputs[part.role];
        if (configured && (!rule || part.items.length > rule.max_items)) throw new Error(i18n.t("embedded.videoMediaUnsupported"));
    }
    const resolved = await Promise.all(used.map(async (part) => ({
        key: part.key,
        list: part.list,
        values: await Promise.all(part.items.map((item) => referenceValue(item, part.kind, inputs[part.role], options?.signal))),
    })));
    if (resolved.some((part) => part.values.some((value) => value instanceof File))) {
        const form = new FormData();
        for (const [key, value] of Object.entries(payload)) form.set(key, String(value));
        for (const part of resolved) for (const value of part.values) form.append(part.key, value);
        return form;
    }
    return JSON.stringify({
        ...payload,
        ...Object.fromEntries(resolved.map((part) => [part.key, part.list ? part.values : part.values[0]])),
    });
}
