import type { ReactNode } from "react";

import { useVisibleImagePreview } from "@/hooks/use-visible-image-preview";

export function StoredImageThumbnail({ storageKey, src, alt, className, fallback, backfill = true }: { storageKey?: string; src?: string; alt: string; className?: string; fallback?: ReactNode; backfill?: boolean }) {
    const { ref, previewUrl } = useVisibleImagePreview<HTMLSpanElement>(storageKey, backfill);
    const source = previewUrl || src;
    return (
        <span ref={ref} className="grid size-full place-items-center">
            {source ? <img src={source} alt={alt} className={className} /> : fallback}
        </span>
    );
}
