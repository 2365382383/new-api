import { expect, test } from "bun:test";

Object.defineProperty(globalThis, "localStorage", {
    configurable: true,
    value: { getItem: () => null, setItem: () => undefined, removeItem: () => undefined },
});

const { createCanvasNode } = await import("../src/lib/canvas/canvas-node-factory");
const { CanvasNodeType } = await import("../src/types/canvas");
const { defaultConfig } = await import("../src/stores/use-config-store");
const { buildNodeGenerationContext } = await import("../src/components/canvas/canvas-node-generation");
const { buildGenerationConfig, generationReferenceUrls, hasResumableVideoTask, readMetadataReferences } = await import("../src/lib/canvas/canvas-generation-helpers");
const { buildCanvasResourceReferences } = await import("../src/lib/canvas/canvas-resource-references");
const { serializeCanvasDocument } = await import("../src/lib/canvas/canvas-document");
const { canvasImageConfig } = await import("../src/embedded/image-api");
const { buildImageGenerationPayload } = await import("../src/embedded/playground/image-payload-builder");

test("new config nodes fit the grouped model picker and settings control", () => {
    const node = createCanvasNode(CanvasNodeType.Config, { x: 0, y: 0 });

    expect(node.width).toBeGreaterThanOrEqual(464);
});

test("image generation uses image settings saved on the canvas node", () => {
    const node = createCanvasNode(
        CanvasNodeType.Config,
        { x: 0, y: 0 },
        {
            generationMode: "image",
            imageAspectRatio: "3:2",
            imageResolution: "1K",
            imageOutputFormat: "jpeg",
            imageModeration: "low",
            imageOutputCompression: "72",
            quality: "low",
            count: 1,
        },
    );

    const config = buildGenerationConfig(defaultConfig, node, "image");

    expect(config).toMatchObject({
        imageAspectRatio: "3:2",
        imageResolution: "1K",
        imageOutputFormat: "jpeg",
        imageModeration: "low",
        imageOutputCompression: "72",
        quality: "low",
        count: "1",
    });
});

test("image compression is preserved in the serialized generation request", () => {
    const selection = "g-image-image::gpt-image-2";
    const capabilities = {
        provider: "openai",
        size_mode: "aspect_ratio_resolution",
        sizes: [],
        aspect_ratios: ["3:2"],
        resolutions: ["1K"],
        qualities: ["low"],
        output_formats: ["jpeg"],
        supports_editing: true,
        supports_moderation: true,
        supports_output_compression: true,
        max_images: 10,
    };
    const config = {
        ...defaultConfig,
        model: selection,
        imageModel: selection,
        models: [selection],
        channels: [
            {
                id: "g-image-image",
                name: "image",
                baseUrl: "",
                apiKey: "",
                apiFormat: "openai",
                models: [{ name: "gpt-image-2", capability: "image" }],
            },
        ],
        imageAspectRatio: "3:2",
        imageResolution: "1K",
        imageOutputFormat: "jpeg",
        imageOutputCompression: "72",
        quality: "low",
    };
    const imageConfig = canvasImageConfig(config, selection, capabilities);
    const request = buildImageGenerationPayload("prompt", imageConfig, capabilities);

    expect(request).toMatchObject({ aspect_ratio: "3:2", resolution: "1K", output_format: "jpeg", output_compression: 72 });
});

test("serializes storage keys for nodes, batch images and chat attachments without transient URLs", () => {
    const project = {
        nodes: [{ metadata: { storageKey: "image:primary", content: "blob:original", images: [{ storageKey: "image:alternative", content: "blob:alternative" }] } }],
        chatSessions: [{ messages: [{ references: [{ storageKey: "image:chat", dataUrl: "blob:chat" }] }] }],
    };
    const saved = serializeCanvasDocument(project);
    expect(saved).not.toContain("blob:");
    expect(saved).toContain('"storageKey":"image:primary"');
    expect(saved).toContain('"storageKey":"image:alternative"');
    expect(saved).toContain('"storageKey":"image:chat"');
});

test("treats a stored video with a task ID as complete without loading its content", () => {
    const video = createCanvasNode(CanvasNodeType.Video, { x: 0, y: 0 }, { videoTaskId: "task-1" });
    expect(hasResumableVideoTask(video)).toBe(true);
    expect(hasResumableVideoTask({ ...video, metadata: { ...video.metadata, storageKey: "video:complete" } })).toBe(false);
});

test("saved edits pass storage-key references to the request without an eager read", () => {
    expect(readMetadataReferences({ generationType: "edit", references: ["image:original"] })).toMatchObject([
        { dataUrl: "", storageKey: "image:original" },
    ]);
});

test("passes connected image and video assets into the next video generation context", () => {
    const config = createCanvasNode(CanvasNodeType.Config, { x: 0, y: 0 }, { generationMode: "video" });
    const image = createCanvasNode(
        CanvasNodeType.Image,
        { x: 0, y: 0 },
        {
            storageKey: "image:reference",
        },
    );
    const video = createCanvasNode(
        CanvasNodeType.Video,
        { x: 0, y: 0 },
        {
            storageKey: "video:reference",
        },
    );
    const nodes = [config, image, video];
    const connections = [
        { id: "image-input", fromNodeId: image.id, toNodeId: config.id },
        { id: "video-input", fromNodeId: video.id, toNodeId: config.id },
    ];

    const context = buildNodeGenerationContext(config.id, nodes, connections, "Animate these references");
    expect(buildCanvasResourceReferences(nodes).map((item) => item.kind)).toEqual(["image", "video"]);

    expect(context.referenceImages.map((reference) => reference.storageKey)).toEqual(["image:reference"]);
    expect(context.referenceVideos.map((reference) => reference.storageKey)).toEqual(["video:reference"]);
    expect(generationReferenceUrls(context)).toEqual(["image:reference", "video:reference"]);
});
