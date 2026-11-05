import type { CanvasProject } from "./stores/use-canvas-store";

export type CanvasArchiveProject = Omit<CanvasProject, "graphState"> & {
    graphState?: Pick<NonNullable<CanvasProject["graphState"]>, "configJson">;
};

export type CanvasExportFile = {
    app: "infinite-canvas";
    version: 3;
    exportedAt: string;
    projects: CanvasProjectExportItem[];
};

export type CanvasProjectExportItem = {
    project: CanvasArchiveProject;
    files: CanvasExportAsset[];
};

export type CanvasExportAsset = {
    storageKey: string;
    path: string;
    mimeType: string;
    bytes: number;
};
