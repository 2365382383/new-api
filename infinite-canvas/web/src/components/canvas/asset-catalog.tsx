import { useEffect, useState, type ReactNode } from "react";
import { Button, Spin } from "antd";
import { useTranslation } from "react-i18next";

import { loadAssetCatalog, useAssetStore } from "@/stores/use-asset-store";
import "../../embedded/messages";

export function AssetCatalog({ children }: { children: ReactNode }) {
    const { t } = useTranslation();
    const ready = useAssetStore((state) => state.hydrated);
    const [attempt, setAttempt] = useState(0);
    const [failed, setFailed] = useState(false);

    useEffect(() => {
        let current = true;
        void loadAssetCatalog().catch(() => {
            if (current) setFailed(true);
        });
        return () => {
            current = false;
        };
    }, [attempt]);

    if (ready) return children;
    if (failed) {
        return (
            <div role="alert" className="flex h-full flex-col items-center justify-center gap-3 py-10">
                <p>{t("embedded.assetsLoadFailed")}</p>
                <Button onClick={() => {
                    setFailed(false);
                    setAttempt((value) => value + 1);
                }}>
                    {t("embedded.retry")}
                </Button>
            </div>
        );
    }
    return <div role="status" className="grid h-full place-items-center py-10"><Spin /></div>;
}
