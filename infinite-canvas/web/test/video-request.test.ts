import { expect, mock, test } from "bun:test";
import type { VideoModelCapability } from "../src/embedded/video-model";

Object.defineProperty(globalThis, "localStorage", {
    configurable: true,
    value: { getItem: () => null, setItem: () => undefined, removeItem: () => undefined },
});

const publishAsset = mock(async (operation: string) => ({
    url: operation === "assets.publish_image" ? "https://coderapi.vip/image-upload/reference" : "https://coderapi.vip/media-upload/reference",
}));
mock.module("../src/embedded/config", () => ({
    canvasHeaders: () => ({}),
    canvasImageCapabilities: () => undefined,
    withLocalProxy: (url: string) => url,
    resolveModelRequestConfig: (config: Record<string, unknown>, selection: string) => ({
        ...config,
        model: selection.split("::").at(-1),
        canvasGroup: "media",
    }),
}));
mock.module("../src/embedded/bridge", () => ({
    canvasData: publishAsset,
    canvasRequest: async () => { throw new Error("Unexpected canvas request"); },
}));

const { canvasVideoBody } = await import("../src/embedded/video-request");
const { fitsReferenceRules, identifyVideoReference, referenceRules } = await import("../src/pages/video/reference-media");
type VideoConfig = Parameters<typeof canvasVideoBody>[0];
const config = {
    model: "video-model", videoSeconds: "8", size: "16:9", vquality: "720p",
    videoMode: "reference", videoGenerateAudio: "false", videoWatermark: "false",
} as VideoConfig;
const referenceVideo = { id: "video-1", name: "reference.mp4", type: "video/mp4", url: "blob:local/reference", storageKey: "video:reference" };
const referenceAudio = { id: "audio-1", name: "reference.wav", type: "audio/wav", url: "blob:local/reference", storageKey: "audio:reference" };

test("recognizes MP4 uploads with an empty browser MIME type", () => {
    expect(identifyVideoReference(new File(["clip"], "reference.MP4"))).toEqual({ kind: "video", type: "video/mp4" });
});

test("publishes local image, video and audio assets using the unified request", async () => {
    const body = await canvasVideoBody(config, "Continue the scene", [{
        id: "image-1", name: "reference.png", type: "image/png", dataUrl: "blob:local/image", storageKey: "image:reference",
    }], { videos: [referenceVideo], audios: [referenceAudio] });

    expect(JSON.parse(body as string)).toEqual({
        model: "video-model", prompt: "Continue the scene", duration: 8, resolution: "720p", aspect_ratio: "16:9",
        input_reference: "https://coderapi.vip/image-upload/reference",
        reference_video_urls: ["https://coderapi.vip/media-upload/reference"],
        reference_audio_urls: ["https://coderapi.vip/media-upload/reference"],
    });
    expect(publishAsset).toHaveBeenCalledWith("assets.publish_video", { id: "video:reference" }, undefined);
    expect(publishAsset).toHaveBeenCalledWith("assets.publish_audio", { id: "audio:reference" }, undefined);
});

test("checks the configured input role before publishing and uses declared parameter values", async () => {
    const capability: VideoModelCapability = { source: "model", configuration: { operations: { generate: {
        inputs: { reference_video: { max_items: 1, sources: ["url"] } },
        parameters: { resolution: { values: ["1080p"] }, generate_audio: { values: [false] } },
    } } } };
    const options = { capability };
    expect(referenceRules(options.capability, "reference").audio).toEqual([]);
    const body = await canvasVideoBody({ ...config, vquality: "1080p" }, "Continue the scene", [], { ...options, videos: [referenceVideo] });
    expect(JSON.parse(body as string)).toEqual({
        model: "video-model", prompt: "Continue the scene", resolution: "1080p", generate_audio: false,
        reference_video_urls: ["https://coderapi.vip/media-upload/reference"],
    });
    const calls = publishAsset.mock.calls.length;
    await expect(canvasVideoBody({ ...config, vquality: "1080p" }, "Continue the scene", [], { ...options, audios: [referenceAudio] })).rejects.toThrow();
    expect(publishAsset.mock.calls).toHaveLength(calls);
});

test("rejects media without a usable URL or stored asset before a task is started", async () => {
    await expect(canvasVideoBody(config, "Continue the scene", [], {
        videos: [{ ...referenceVideo, storageKey: undefined }],
    })).rejects.toThrow();
});

test("requires a new selection when the saved duration is outside the next model's range", async () => {
    const configWithSavedDuration = { ...config, videoSeconds: "20" };
    const capability: VideoModelCapability = { source: "model", configuration: { operations: { generate: {
        parameters: { duration: { range: { min: 4, max: 15 } } },
    } } } };
    await expect(canvasVideoBody(configWithSavedDuration, "Continue the scene", [], { capability })).rejects.toThrow(/supported value|重新选择/);
    const body = await canvasVideoBody({ ...config, videoSeconds: "15" }, "Continue the scene", [], { capability });
    expect(JSON.parse(body as string).duration).toBe(15);
    const defaultBody = await canvasVideoBody(configWithSavedDuration, "Continue the scene", [], { capability: { source: "default" } });
    expect(JSON.parse(defaultBody as string).duration).toBe(20);
});

test("an omitted reference limit leaves collection size to the plugin and preserves single frame slots", async () => {
    const capability: VideoModelCapability = { source: "model", configuration: { operations: { generate: {
        inputs: { reference_video: { sources: ["url"] }, first_frame: { sources: ["url"] } },
    } } } };
    const rules = referenceRules(capability, "frames");
    expect(fitsReferenceRules(referenceVideo, 7, rules.video)).toBe(true);
    expect(fitsReferenceRules({ type: "image/png" }, 0, rules.image)).toBe(true);
    expect(fitsReferenceRules({ type: "image/png" }, 1, rules.image)).toBe(false);
    const videos = Array.from({ length: 8 }, (_, index) => ({ ...referenceVideo, url: `https://media.example/clip-${index}.mp4` }));
    const body = await canvasVideoBody(config, "Continue the scene", [], { capability, videos });
    expect(JSON.parse(body as string).reference_video_urls).toEqual(videos.map((video) => video.url));
});
