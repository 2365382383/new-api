export type VideoLogSelectionRecord = {
    id: string;
    status: "pending" | "success" | "failed";
};

export function getDeletableVideoLogIds(logs: readonly VideoLogSelectionRecord[], selectedLogIds?: readonly string[]) {
    const selectedIds = selectedLogIds ? new Set(selectedLogIds) : undefined;
    return logs.filter((log) => log.status !== "pending" && (!selectedIds || selectedIds.has(log.id))).map((log) => log.id);
}
