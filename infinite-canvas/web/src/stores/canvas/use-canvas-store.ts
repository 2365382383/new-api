import { create } from "zustand";

import { nanoid } from "nanoid";
import i18n from "@/i18n";
import { localForageStorage } from "@/lib/localforage-storage";
import type { CanvasBackgroundMode } from "@/lib/canvas-theme";
import { serializeCanvasDocument } from "@/lib/canvas/canvas-document";
import type { CanvasAssistantSession, CanvasConnection, CanvasNodeData, ViewportTransform } from "@/types/canvas";

export type CanvasProject = {
    embeddedSummary?: boolean;
    id: string;
    title: string;
    createdAt: string;
    updatedAt: string;
    nodes: CanvasNodeData[];
    connections: CanvasConnection[];
    chatSessions: CanvasAssistantSession[];
    activeChatId: string | null;
    backgroundMode: CanvasBackgroundMode;
    showImageInfo: boolean;
    viewport: ViewportTransform;
};

export type CanvasDeletedProject = {
    id: string;
    deletedAt: string;
};

type CanvasStore = {
    hydrated: boolean;
    nextProjectOffset: number;
    projects: CanvasProject[];
    deletedProjects: CanvasDeletedProject[];
    createProject: (title?: string) => string;
    importProject: (project: Partial<CanvasProject>) => string;
    openProject: (id: string) => CanvasProject | null;
    renameProject: (id: string, title: string) => void;
    deleteProjects: (ids: string[]) => void;
    replaceProjects: (projects: CanvasProject[], deletedProjects?: CanvasDeletedProject[]) => void;
    updateProject: (id: string, patch: Partial<Pick<CanvasProject, "nodes" | "connections" | "chatSessions" | "activeChatId" | "backgroundMode" | "showImageInfo" | "viewport">>) => void;
};

const initialViewport: ViewportTransform = { x: 0, y: 0, k: 1 };
const CANVAS_STORE_KEY = "infinite-canvas:canvas_store";
type PersistedCanvasState = Pick<CanvasStore, "projects" | "deletedProjects">;
let saveTimer: ReturnType<typeof setTimeout> | undefined;
let projectSave: Promise<unknown> = Promise.resolve();
let projectLoad: Promise<void> | undefined;

export function flushCanvasProjectChanges() {
    if (saveTimer === undefined) return projectSave;
    clearTimeout(saveTimer);
    saveTimer = undefined;
    const { projects, deletedProjects } = useCanvasStore.getState();
    const value = serializeCanvasDocument({ state: { projects, deletedProjects }, version: 0 });
    projectSave = Promise.resolve(localForageStorage.setItem(CANVAS_STORE_KEY, value));
    return projectSave;
}

export function loadCanvasProjects() {
    if (useCanvasStore.getState().hydrated) return Promise.resolve();
    projectLoad ??= Promise.resolve(localForageStorage.getItem(CANVAS_STORE_KEY))
        .then((value) => {
            const saved = value ? (JSON.parse(value) as { state: PersistedCanvasState & { nextProjectOffset?: number } }).state : undefined;
            useCanvasStore.setState((state) => {
                const knownIds = new Set([...state.projects, ...state.deletedProjects].map((project) => project.id));
                return {
                    hydrated: true,
                    projects: [...state.projects, ...(saved?.projects ?? []).filter((project) => !knownIds.has(project.id))],
                    deletedProjects: [...state.deletedProjects, ...(saved?.deletedProjects ?? []).filter((project) => !knownIds.has(project.id))],
                    nextProjectOffset: saved?.nextProjectOffset ?? -1,
                };
            });
        })
        .finally(() => { projectLoad = undefined; });
    return projectLoad;
}

export const useCanvasStore = create<CanvasStore>((set, get) => {
    const edit = (update: (state: CanvasStore) => Partial<CanvasStore>) => {
        set(update);
        if (saveTimer) clearTimeout(saveTimer);
        saveTimer = setTimeout(() => void flushCanvasProjectChanges().catch(() => undefined), 400);
    };
    return {
        hydrated: false,
        nextProjectOffset: -1,
        projects: [],
        deletedProjects: [],
        createProject: (title = i18n.t("canvas.project.untitled")) => {
            const now = new Date().toISOString();
            const id = nanoid();
            const project: CanvasProject = {
                id,
                title,
                createdAt: now,
                updatedAt: now,
                nodes: [],
                connections: [],
                chatSessions: [],
                activeChatId: null,
                backgroundMode: "lines",
                showImageInfo: false,
                viewport: initialViewport,
            };
            edit((state) => ({ projects: [project, ...state.projects] }));
            return id;
        },
        importProject: (source) => {
            const now = new Date().toISOString();
            const project: CanvasProject = {
                id: nanoid(),
                title: source.title || i18n.t("canvas.project.imported"),
                createdAt: source.createdAt || now,
                updatedAt: now,
                nodes: source.nodes || [],
                connections: source.connections || [],
                chatSessions: source.chatSessions || [],
                activeChatId: source.activeChatId || null,
                backgroundMode: source.backgroundMode || "lines",
                showImageInfo: source.showImageInfo || false,
                viewport: source.viewport || initialViewport,
            };
            edit((state) => ({ projects: [project, ...state.projects] }));
            return project.id;
        },
        openProject: (id) => {
            return get().projects.find((item) => item.id === id) || null;
        },
        renameProject: (id, title) =>
            edit((state) => ({
                projects: state.projects.map((project) => (project.id === id ? { ...project, title: title.trim() || project.title, updatedAt: new Date().toISOString() } : project)),
            })),
        deleteProjects: (ids) =>
            edit((state) => {
                const now = new Date().toISOString();
                const removing = new Set(ids);
                const projects = state.projects.filter((project) => !removing.has(project.id));
                const deletedProjects = [...state.deletedProjects.filter((item) => !removing.has(item.id)), ...ids.map((id) => ({ id, deletedAt: now }))];
                // Deletion shifts the server offsets. Resume paging from
                // the first page and merge projects by ID.
                return { projects, deletedProjects, nextProjectOffset: state.nextProjectOffset >= 0 ? 0 : -1 };
            }),
        replaceProjects: (projects, deletedProjects = []) => edit(() => ({ projects, deletedProjects })),
        updateProject: (id, patch) => {
            const current = get().projects.find((project) => project.id === id);
            if (!current || (Object.keys(patch) as Array<keyof typeof patch>).every((key) => Object.is(current[key], patch[key]))) return;
            edit((state) => ({
                projects: state.projects.map((project) => (project.id === id ? { ...project, ...patch, updatedAt: new Date().toISOString() } : project)),
            }));
        },
    };
});
