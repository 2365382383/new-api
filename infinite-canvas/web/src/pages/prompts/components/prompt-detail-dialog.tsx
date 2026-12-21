import { Copy, FolderPlus } from "lucide-react";
import { Button, Modal, Space, Tag } from "antd";
import { useTranslation } from "react-i18next";

import { formatPromptDate, type Prompt } from "@/services/api/prompts";

export function PromptDetailDialog({ prompt, onClose, onCopy, onSaveAsset }: { prompt: Prompt | null; onClose: () => void; onCopy: (prompt: string) => void; onSaveAsset?: (prompt: Prompt) => void }) {
    const { i18n, t } = useTranslation();
    const coverUrl = prompt?.coverUrl;
    const referenceImageUrls = prompt?.referenceImageUrls.filter((url) => url !== coverUrl).slice(0, 6) ?? [];

    return (
        <Modal
            title={prompt?.title}
            open={Boolean(prompt)}
            onCancel={onClose}
            width={720}
            centered
            classNames={{ body: "thin-scrollbar", title: "line-clamp-2" }}
            styles={{
                container: { display: "flex", flexDirection: "column", maxHeight: "calc(100dvh - 2rem)" },
                header: { flexShrink: 0, paddingInlineEnd: 32 },
                body: { minHeight: 0, overflowY: "auto", overscrollBehavior: "contain" },
                footer: { flexShrink: 0, textAlign: "start" },
            }}
            footer={
                prompt ? (
                    <div className="border-t border-stone-200 pt-3 dark:border-stone-800">
                        <Space wrap>
                            <Button type="primary" icon={<Copy className="size-4" />} onClick={() => onCopy(prompt.prompt)}>
                                {t("common.copyPrompt")}
                            </Button>
                            {onSaveAsset ? (
                                <Button icon={<FolderPlus className="size-4" />} onClick={() => onSaveAsset(prompt)}>
                                    {t("common.addToAssets")}
                                </Button>
                            ) : null}
                        </Space>
                    </div>
                ) : null
            }
        >
            {prompt ? (
                <div className="min-w-0 space-y-4 [overflow-wrap:anywhere]">
                    {coverUrl ? <img src={coverUrl} alt={prompt.title} className="mx-auto h-auto max-h-[min(50dvh,28rem)] w-auto max-w-full rounded-lg object-contain" /> : null}
                    {referenceImageUrls.length ? (
                        <div className="grid grid-cols-3 gap-2 sm:grid-cols-6">
                            {referenceImageUrls.map((url) => (
                                <img key={url} src={url} alt="" className="aspect-square w-full rounded-md bg-stone-100 object-contain dark:bg-stone-900" loading="lazy" />
                            ))}
                        </div>
                    ) : null}
                    {prompt.tags.length ? (
                        <div className="flex flex-wrap gap-1.5">
                            {prompt.tags.map((tag) => (
                                <Tag key={tag} className="m-0">
                                    {tag}
                                </Tag>
                            ))}
                        </div>
                    ) : null}
                    {prompt.description ? <p className="text-sm leading-6 text-stone-500 dark:text-stone-400">{prompt.description}</p> : null}
                    {prompt.preview ? <pre className="whitespace-pre-wrap rounded-lg bg-stone-100 p-3 text-xs leading-5 text-stone-600 dark:bg-stone-900 dark:text-stone-300">{prompt.preview}</pre> : null}
                    <p className="whitespace-pre-wrap text-sm leading-7 text-stone-800 dark:text-stone-300">{prompt.prompt}</p>
                    {prompt.createdAt || prompt.updatedAt ? (
                        <div className="text-xs text-stone-500 dark:text-stone-400">
                            {prompt.createdAt ? t("common.created", { date: formatPromptDate(prompt.createdAt, i18n.resolvedLanguage) }) : null}
                            {prompt.createdAt && prompt.updatedAt ? " · " : null}
                            {prompt.updatedAt ? t("common.updated", { date: formatPromptDate(prompt.updatedAt, i18n.resolvedLanguage) }) : null}
                        </div>
                    ) : null}
                </div>
            ) : null}
        </Modal>
    );
}
