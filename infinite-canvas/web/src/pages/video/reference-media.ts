import type { ReferenceImage } from "@/types/image";
import type { ReferenceAudio, ReferenceVideo } from "@/types/media";
import { usesVideoFrames, type VideoInputRule, type VideoModelCapability } from "@/embedded/video-model";

export type VideoStudioReference = (ReferenceImage & { kind?: "image"; bytes?: number }) |
    (ReferenceVideo & { kind: "video" }) | (ReferenceAudio & { kind: "audio"; bytes?: number });
export type VideoReferenceKind = "image" | "video" | "audio";

export function referenceRules(capability: VideoModelCapability | undefined, mode: string): Record<VideoReferenceKind, VideoInputRule[]> {
    if (capability?.source === "invalid") return { image: [], video: [], audio: [] };
    if (capability?.source !== "model") return {
        image: [{ max_items: 7 }], video: [{ max_items: 7 }], audio: [{ max_items: 7 }],
    };
    const inputs = capability.configuration?.operations.generate?.inputs ?? {};
    const frames = usesVideoFrames(inputs, mode);
    const single = (rule: VideoInputRule | undefined) => rule && { ...rule, max_items: 1 };
    const usable = (rule: VideoInputRule | undefined, kind: VideoReferenceKind): rule is VideoInputRule => Boolean(rule && (
        !rule.sources?.length || rule.sources.includes("url") || rule.sources.includes("file") || (kind === "image" && rule.sources.includes("data_url"))
    ));
    return {
        image: (frames ? [single(inputs.first_frame), single(inputs.last_frame)] : [inputs.reference_image ?? single(inputs.input_reference)]).filter((rule) => usable(rule, "image")),
        video: [inputs.reference_video].filter((rule) => usable(rule, "video")),
        audio: [inputs.reference_audio].filter((rule) => usable(rule, "audio")),
    };
}

export function fitsReferenceRules(reference: { type: string; bytes?: number }, index: number, rules: VideoInputRule[]) {
    for (const rule of rules) {
        if (rule.max_items !== undefined && index >= rule.max_items) {
            index -= rule.max_items;
            continue;
        }
        return (!rule.media_types?.length || rule.media_types.includes(reference.type)) &&
            (!rule.max_bytes || !reference.bytes || reference.bytes <= rule.max_bytes);
    }
    return false;
}

const formats = {
    image: { jpg: "image/jpeg", jpeg: "image/jpeg", png: "image/png", webp: "image/webp" },
    video: { mp4: "video/mp4", mov: "video/quicktime", webm: "video/webm" },
    audio: { mp3: "audio/mpeg", wav: "audio/wav", m4a: "audio/mp4" },
};

export function videoReferenceAccept(rules: Record<VideoReferenceKind, VideoInputRule[]>) {
    const accepted = (Object.keys(formats) as VideoReferenceKind[]).flatMap((kind) =>
        Object.entries(formats[kind]).flatMap(([extension, type]) =>
            rules[kind].some((rule) => !rule.media_types?.length || rule.media_types.includes(type)) ? ["." + extension, type] : [],
        ),
    );
    return [...new Set(accepted)].join(",");
}

export function identifyVideoReference(file: File) {
    const extension = file.name.split(".").pop()?.toLowerCase();
    const declared = file.type === "audio/x-wav" ? "audio/wav" : file.type;
    for (const [kind, extensions] of Object.entries(formats)) {
        const known = Object.values(extensions).find((type) => type === declared);
        const fallback = !declared || declared === "application/octet-stream"
            ? Object.entries(extensions).find(([key]) => key === extension)?.[1]
            : undefined;
        const type = known ?? fallback;
        if (type) return { kind: kind as VideoReferenceKind, type };
    }
    return undefined;
}
