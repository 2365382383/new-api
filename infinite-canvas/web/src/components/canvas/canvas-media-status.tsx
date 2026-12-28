import { Button, Spin } from "antd";
import { Play, RefreshCw } from "lucide-react";
import { useTranslation } from "react-i18next";

export function CanvasMediaStatus({ status, onRetry, onPlay }: { status: string; onRetry: () => void; onPlay?: () => void }) {
    const { t } = useTranslation();
    const failed = status === "error";
    if (status === "loading")
        return (
            <div role="status" className="flex items-center gap-2 text-xs">
                <Spin size="small" />
                {t("canvas.media.loading")}
            </div>
        );
    if (failed || onPlay) {
        return (
            <Button
                size="small"
                title={failed ? t("embedded.mediaLoadFailed") : undefined}
                icon={failed ? <RefreshCw className="size-3.5" /> : <Play className="size-3.5" />}
                onPointerDown={(event) => event.stopPropagation()}
                onMouseDown={(event) => event.stopPropagation()}
                onDoubleClick={(event) => event.stopPropagation()}
                onClick={(event) => {
                    event.stopPropagation();
                    if (failed) onRetry();
                    else onPlay?.();
                }}
            >
                {t(failed ? "canvas.media.retry" : "canvas.media.play")}
            </Button>
        );
    }
    return null;
}
