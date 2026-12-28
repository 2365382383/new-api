import { useState } from "react";
import { Music2, Video } from "lucide-react";
import { useTranslation } from "react-i18next";

import { useCanvasOriginal, useCanvasPreview } from "@/hooks/use-canvas-media";
import { hasCanvasMedia } from "@/lib/canvas/canvas-media";
import type { CanvasTheme } from "@/lib/canvas-theme";
import type { CanvasNodeData } from "@/types/canvas";
import { CanvasMediaStatus } from "./canvas-media-status";

export function CanvasPlayback({ node, theme, kind, nodePlayer = false }: { node: CanvasNodeData; theme: CanvasTheme; kind: "video" | "audio"; nodePlayer?: boolean }) {
    const { t } = useTranslation();
    const [playing, setPlaying] = useState(false);
    const [failed, setFailed] = useState(false);
    const original = useCanvasOriginal(node.metadata, playing);
    const video = kind === "video";
    const cover = useCanvasPreview(video ? { storageKey: node.metadata?.coverStorageKey, content: node.metadata?.coverUrl } : undefined);
    const Icon = video ? Video : Music2;
    if (original.url && !failed) {
        if (video)
            return (
                <video
                    src={original.url}
                    poster={cover}
                    autoPlay
                    controls
                    playsInline
                    onError={() => setFailed(true)}
                    className="h-full w-full rounded-[18px] bg-black object-contain"
                    data-canvas-video={nodePlayer ? node.id : undefined}
                    data-canvas-no-zoom
                />
            );
        return (
            <div className="flex h-full w-full flex-col justify-center gap-3 px-4" style={{ background: theme.node.fill, color: theme.node.text }}>
                <div className="flex items-center gap-2 text-sm opacity-70">
                    <Music2 className="size-4 shrink-0" />
                    {t("canvas.node.audio")}
                </div>
                <audio src={original.url} autoPlay controls className="w-full" onError={() => setFailed(true)} data-canvas-no-zoom />
            </div>
        );
    }
    return (
        <div className="relative flex h-full w-full flex-col items-center justify-center gap-2" style={{ background: theme.node.fill, color: theme.node.text }}>
            {cover ? <img src={cover} alt="" className="absolute inset-0 size-full object-cover" /> : <Icon className="size-7 opacity-50" />}
            <div className="relative">
                {hasCanvasMedia(node.metadata) ? (
                    <CanvasMediaStatus
                        status={failed ? "error" : original.status}
                        onRetry={() => {
                            setFailed(false);
                            original.retry();
                        }}
                        onPlay={() => setPlaying(true)}
                    />
                ) : (
                    <span className="text-sm">{t(video ? "canvas.node.emptyVideo" : "canvas.node.emptyAudio")}</span>
                )}
            </div>
        </div>
    );
}
