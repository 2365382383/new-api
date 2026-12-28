import { useEffect, useRef, useState } from "react";

import { useCanvasPreview } from "./use-canvas-media";

export function useAssetVisibility<T extends HTMLElement>(enabled = true) {
    const ref = useRef<T>(null);
    const [visible, setVisible] = useState(false);

    useEffect(() => {
        const element = ref.current;
        if (!element || !enabled) return;
        if (!("IntersectionObserver" in window)) {
            setVisible(true);
            return;
        }
        const observer = new IntersectionObserver(([entry]) => {
            setVisible(entry.isIntersecting);
        }, { rootMargin: "120px" });
        observer.observe(element);
        return () => observer.disconnect();
    }, [enabled]);

    return { ref, visible };
}

export function useVisibleImagePreview<T extends HTMLElement>(storageKey?: string, backfill = true) {
    const { ref, visible } = useAssetVisibility<T>(Boolean(storageKey));
    const previewUrl = useCanvasPreview({ storageKey }, visible, backfill);
    return { ref, previewUrl };
}
