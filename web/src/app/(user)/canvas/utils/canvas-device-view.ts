import localforage from "localforage";
import type { CanvasProject } from "../stores/use-canvas-store";

export type CanvasDeviceView = Pick<CanvasProject, "viewport" | "sidePanel" | "agentPanel" | "backgroundMode" | "showImageInfo">;
const writes = new Map<string, Promise<void>>();

export async function readCanvasDeviceView(userId: string, projectId: string) {
    return localforage.getItem<CanvasDeviceView>(`canvas:device-view:${userId}:${projectId}`);
}

export function saveCanvasDeviceView(userId: string, projectId: string, view: CanvasDeviceView) {
    const key = `canvas:device-view:${userId}:${projectId}`;
    const operation = (writes.get(key) || Promise.resolve()).catch(() => {}).then(async () => { await localforage.setItem(key, view); });
    writes.set(key, operation);
    void operation.then(() => { if (writes.get(key) === operation) writes.delete(key); }, () => { if (writes.get(key) === operation) writes.delete(key); });
    return operation;
}
