export function serializeCanvasDocument(document: unknown, indent?: number) {
    return JSON.stringify(document, (_key, value: unknown) => (typeof value === "string" && value.startsWith("blob:") ? "" : value), indent);
}
