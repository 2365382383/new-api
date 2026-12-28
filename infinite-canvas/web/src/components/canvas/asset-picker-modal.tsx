import { useEffect, useMemo, useRef, useState } from "react";
import { App, Empty, Input, Modal, Pagination, Tag } from "antd";
import { Search } from "lucide-react";
import { useTranslation } from "react-i18next";

import { cn } from "@/lib/utils";
import { hydrateAssetMedia, useAssetStore, type Asset } from "@/stores/use-asset-store";
import { useVisibleImagePreview } from "@/hooks/use-visible-image-preview";
import { AssetCatalog } from "./asset-catalog";

export type InsertAssetPayload = { kind: "text"; content: string; title: string } | { kind: "image"; dataUrl: string; title: string; storageKey?: string } | { kind: "video"; url: string; title: string; storageKey?: string; width?: number; height?: number; mimeType?: string; bytes?: number; coverUrl?: string };

export async function readAssetForInsertion(asset: Asset): Promise<InsertAssetPayload> {
    const resolved = asset.kind === "video" ? asset : await hydrateAssetMedia(asset);
    if (resolved.kind === "text") return { kind: "text", content: resolved.data.content, title: resolved.title };
    if (resolved.kind === "video") return { kind: "video", url: resolved.data.url, storageKey: resolved.data.storageKey, title: resolved.title, width: resolved.data.width, height: resolved.data.height, mimeType: resolved.data.mimeType, bytes: resolved.data.bytes, coverUrl: resolved.coverUrl };
    return { kind: "image", dataUrl: resolved.data.dataUrl, storageKey: resolved.data.storageKey, title: resolved.title };
}

type Props = {
    open: boolean;
    defaultTab?: string;
    onInsert: (payload: InsertAssetPayload) => void;
    onClose: () => void;
};

export function AssetPickerModal({ open, onInsert, onClose }: Props) {
    const { t } = useTranslation();
    return (
        <Modal title={t("canvas.assetPicker.title")} open={open} onCancel={onClose} footer={null} width={860} destroyOnHidden styles={{ body: { padding: "0 24px 24px", minHeight: 480 } }}>
            {open ? <AssetCatalog><MyAssetsTab onInsert={onInsert} /></AssetCatalog> : null}
        </Modal>
    );
}

const PAGE_SIZE = 8;

const kindOptions = ["all", "text", "image", "video"];

function PickerCard({ asset, onClick, disabled }: { asset: Asset; onClick: () => void; disabled: boolean }) {
    const { t } = useTranslation();
    const { ref, previewUrl } = useVisibleImagePreview<HTMLButtonElement>(asset.kind === "image" && !asset.coverUrl ? asset.data.storageKey : undefined);
    const cover = asset.coverUrl || previewUrl || (asset.kind === "image" ? asset.data.dataUrl : "");
    return (
        <button
            ref={ref}
            type="button"
            className="group relative cursor-pointer overflow-hidden rounded-lg border border-stone-200 bg-white text-left transition hover:border-stone-400 hover:shadow-md dark:border-stone-700 dark:bg-stone-900 dark:hover:border-stone-500"
            onClick={onClick}
            disabled={disabled}
        >
            {cover ? (
                <img src={cover} alt={asset.title} loading="lazy" className="aspect-[4/3] w-full object-cover" />
            ) : (
                <div className="flex aspect-[4/3] items-center justify-center bg-stone-100 p-3 text-center text-xs leading-5 text-stone-500 dark:bg-stone-800 dark:text-stone-400">{asset.title}</div>
            )}
            <div className="p-2.5">
                <div className="flex items-center justify-between gap-2">
                    <span className="line-clamp-1 text-xs font-medium text-stone-800 dark:text-stone-200">{asset.title}</span>
                    <Tag className="m-0 shrink-0 text-[10px]">{t(`assets.kinds.${asset.kind}`)}</Tag>
                </div>
            </div>
            <div className="pointer-events-none absolute inset-0 flex items-center justify-center bg-stone-950/0 text-sm font-medium text-white opacity-0 transition group-hover:bg-stone-950/55 group-hover:opacity-100">{t("canvas.assetPicker.insert")}</div>
        </button>
    );
}

function MyAssetsTab({ onInsert }: { onInsert: (payload: InsertAssetPayload) => void }) {
    const { t } = useTranslation();
    const { message } = App.useApp();
    const assets = useAssetStore((state) => state.assets);
    const [inserting, setInserting] = useState(false);
    const requestRef = useRef(0);
    const [keyword, setKeyword] = useState("");
    const [kindFilter, setKindFilter] = useState("all");
    const [page, setPage] = useState(1);

    const filtered = useMemo(() => {
        const query = keyword.trim().toLowerCase();
        return assets
            .filter((a) => a.kind === "text" || a.kind === "image" || a.kind === "video")
            .filter((a) => kindFilter === "all" || a.kind === kindFilter)
            .filter((a) => !query || [a.title, ...(a.tags || [])].join(" ").toLowerCase().includes(query));
    }, [assets, keyword, kindFilter]);

    const visible = useMemo(() => filtered.slice((page - 1) * PAGE_SIZE, page * PAGE_SIZE), [filtered, page]);

    useEffect(() => {
        const maxPage = Math.max(1, Math.ceil(filtered.length / PAGE_SIZE));
        setPage((v) => Math.min(v, maxPage));
    }, [filtered.length]);
    useEffect(() => () => { requestRef.current += 1; }, []);

    const handleInsert = async (asset: Asset) => {
        const request = ++requestRef.current;
        setInserting(true);
        try {
            const payload = await readAssetForInsertion(asset);
            if (request === requestRef.current) onInsert(payload);
        } catch {
            if (request === requestRef.current) message.error(t("embedded.mediaLoadFailed"));
        } finally {
            if (request === requestRef.current) setInserting(false);
        }
    };

    return (
        <div className="space-y-4">
            <div className="flex flex-wrap items-center gap-3">
                <Input
                    className="w-56"
                    size="small"
                    prefix={<Search className="size-3.5 text-stone-400" />}
                    placeholder={t("canvas.assetPicker.search")}
                    value={keyword}
                    allowClear
                    onChange={(e) => {
                        setPage(1);
                        setKeyword(e.target.value);
                    }}
                />
                <div className="flex gap-1.5">
                    {kindOptions.map((option) => (
                        <Tag.CheckableTag
                            key={option}
                            checked={kindFilter === option}
                            className={cn("prompt-filter-tag", kindFilter === option && "is-active")}
                            onChange={() => {
                                setPage(1);
                                setKindFilter(option);
                            }}
                        >
                            {option === "all" ? t("common.all") : t(`assets.kinds.${option}`)}
                        </Tag.CheckableTag>
                    ))}
                </div>
            </div>

            {visible.length ? (
                <div className="grid grid-cols-4 gap-3">
                    {visible.map((asset) => (
                        <PickerCard key={asset.id} asset={asset} disabled={inserting} onClick={() => void handleInsert(asset)} />
                    ))}
                </div>
            ) : (
                <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={t("canvas.assetPicker.empty")} className="py-12" />
            )}

            {filtered.length > PAGE_SIZE && (
                <div className="flex justify-center">
                    <Pagination size="small" current={page} pageSize={PAGE_SIZE} total={filtered.length} onChange={setPage} showSizeChanger={false} />
                </div>
            )}
        </div>
    );
}
