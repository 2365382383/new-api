import { create } from "zustand";
import { nanoid } from "nanoid";

import { localForageStorage } from "@/lib/localforage-storage";
import { resolveImageUrl, uploadImage } from "@/services/image-storage";
import { resolveMediaUrl } from "@/services/file-storage";

export type AssetKind = "text" | "image" | "video";
export type TextAsset = AssetBase<"text"> & { data: { content: string } };
export type ImageAsset = AssetBase<"image"> & { data: { dataUrl: string; storageKey?: string; width: number; height: number; bytes: number; mimeType: string } };
export type VideoAsset = AssetBase<"video"> & { data: { url: string; storageKey?: string; width: number; height: number; bytes: number; mimeType: string } };
export type Asset = TextAsset | ImageAsset | VideoAsset;

type AssetBase<T extends AssetKind> = {
    id: string;
    kind: T;
    title: string;
    coverUrl: string;
    tags: string[];
    source?: string;
    note?: string;
    createdAt: string;
    updatedAt: string;
    metadata?: Record<string, unknown>;
};

type AssetStore = {
    hydrated: boolean;
    assets: Asset[];
    addAsset: (asset: Omit<Asset, "id" | "createdAt" | "updatedAt">) => Promise<string>;
    updateAsset: (id: string, patch: Partial<Omit<Asset, "id" | "createdAt">>) => Promise<void>;
    removeAsset: (id: string) => Promise<void>;
    replaceAssets: (assets: Asset[]) => Promise<void>;
};

const ASSET_STORE_KEY = "infinite-canvas:asset_store";
let assetLoad: Promise<void> | undefined;
let assetWrites = Promise.resolve();

export function loadAssetCatalog() {
    if (useAssetStore.getState().hydrated) return Promise.resolve();
    assetLoad ??= Promise.resolve(localForageStorage.getItem(ASSET_STORE_KEY))
        .then((value) => {
            const assets = value ? (JSON.parse(value) as { state: { assets: Asset[] } }).state.assets.map(clearStaleAssetUrls) : [];
            useAssetStore.setState({ assets, hydrated: true });
        })
        .finally(() => { assetLoad = undefined; });
    return assetLoad;
}

export async function hydrateAssetMedia(asset: Asset): Promise<Asset> {
    if (asset.kind === "image" && asset.data.storageKey) {
        const dataUrl = await resolveImageUrl(asset.data.storageKey, asset.data.dataUrl);
        if (!dataUrl) throw new Error("Image asset is unavailable");
        return { ...asset, data: { ...asset.data, dataUrl } };
    }
    if (asset.kind === "video" && asset.data.storageKey) {
        const url = await resolveMediaUrl(asset.data.storageKey, asset.data.url);
        if (!url) throw new Error("Video asset is unavailable");
        return { ...asset, data: { ...asset.data, url } };
    }
    return asset;
}

function commitAssets(update: (assets: Asset[]) => Asset[]) {
    // Wait for the existing catalogue before deriving a replacement. Failed
    // reads and writes leave the displayed list available for a later retry.
    const write = assetWrites.then(async () => {
        await loadAssetCatalog();
        const assets = [...update(useAssetStore.getState().assets)];
        // Older inline images can be viewed directly. Convert them only when
        // a catalogue edit needs to save their media references.
        for (const [index, asset] of assets.entries()) {
            if (asset.kind !== "image" || asset.data.storageKey || !asset.data.dataUrl.startsWith("data:image/")) continue;
            const image = await uploadImage(asset.data.dataUrl);
            assets[index] = {
                ...asset,
                coverUrl: asset.coverUrl === asset.data.dataUrl ? image.url : asset.coverUrl,
                data: { dataUrl: image.url, storageKey: image.storageKey, width: image.width, height: image.height, bytes: image.bytes, mimeType: image.mimeType },
            };
        }
        const value = JSON.stringify({ state: { assets: assets.map(clearStaleAssetUrls) }, version: 0 });
        await localForageStorage.setItem(ASSET_STORE_KEY, value);
        useAssetStore.setState({ assets });
    });
    assetWrites = write.catch(() => undefined);
    return write;
}

export const useAssetStore = create<AssetStore>(() => ({
    hydrated: false,
    assets: [],
    addAsset: async (asset) => {
        const now = new Date().toISOString();
        const id = nanoid();
        await commitAssets((assets) => [{ ...asset, id, createdAt: now, updatedAt: now } as Asset, ...assets]);
        return id;
    },
    updateAsset: (id, patch) =>
        commitAssets((assets) => assets.map((asset) => (asset.id === id ? ({ ...asset, ...patch, updatedAt: new Date().toISOString() } as Asset) : asset))),
    removeAsset: (id) => commitAssets((assets) => assets.filter((asset) => asset.id !== id)),
    replaceAssets: (assets) => commitAssets(() => assets),
}));

function clearStaleAssetUrls(asset: Asset): Asset {
    const coverUrl = asset.coverUrl.startsWith("blob:") ? "" : asset.coverUrl;
    if (asset.kind === "image") {
        const { dataUrl } = asset.data;
        return { ...asset, coverUrl, data: { ...asset.data, dataUrl: dataUrl.startsWith("blob:") ? "" : dataUrl } };
    }
    if (asset.kind === "video") {
        const { url } = asset.data;
        return { ...asset, coverUrl, data: { ...asset.data, url: url.startsWith("blob:") ? "" : url } };
    }
    return asset;
}
