import { useEffect, useRef, useSyncExternalStore } from "react";

import { ensureImagePreview, getImagePreviewRevision, previewUrlFor, subscribeImagePreviews } from "@/services/image-storage";

export function useVisibleImagePreview<T extends HTMLElement>(storageKey?: string) {
    const ref = useRef<T>(null);
    useSyncExternalStore(subscribeImagePreviews, getImagePreviewRevision);
    const previewUrl = previewUrlFor(storageKey);

    useEffect(() => {
        const element = ref.current;
        if (!element || !storageKey || previewUrl) return;
        if (!("IntersectionObserver" in window)) {
            void ensureImagePreview(storageKey);
            return;
        }
        const observer = new IntersectionObserver((entries) => {
            if (!entries.some((entry) => entry.isIntersecting)) return;
            observer.disconnect();
            void ensureImagePreview(storageKey);
        }, { rootMargin: "120px" });
        observer.observe(element);
        return () => observer.disconnect();
    }, [previewUrl, storageKey]);

    return { ref, previewUrl };
}
