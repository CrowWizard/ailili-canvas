"use client";

import { create } from "zustand";
import { persist, type PersistStorage, type StorageValue } from "zustand/middleware";

import { nanoid } from "nanoid";
import { createUserScopedLocalForage, isCurrentUserSession } from "@/lib/user-scoped-storage";

import { localForageStorage } from "@/lib/localforage-storage";
import { cleanupUnusedImages, resolveImageSource, uploadImage } from "@/services/image-storage";
import { cleanupUnusedMedia, resolveMediaSource } from "@/services/file-storage";
import { fetchUserAssetData, syncUserAssetData } from "@/services/api/user-config";
import { stableStorageMedia, storageMediaId } from "@/lib/storage-media";
import { useUserStore } from "@/stores/use-user-store";
import { StaleSessionError } from "@/lib/auth-required";
import { isGeneratedAssetSaved } from "@/lib/generated-asset";

export type AssetKind = "text" | "image" | "video" | "audio";
export type TextAsset = AssetBase<"text"> & { data: { content: string } };
export type ImageAsset = AssetBase<"image"> & { data: { dataUrl: string; storageKey?: string; width: number; height: number; bytes: number; mimeType: string } };
export type VideoAsset = AssetBase<"video"> & { data: { url: string; storageKey?: string; width: number; height: number; bytes: number; mimeType: string } };
export type AudioAsset = AssetBase<"audio"> & { data: { url: string; storageKey?: string; bytes?: number; mimeType: string; durationMs?: number; originalDurationMs?: number; subtitleStorageKey?: string; subtitleUrl?: string; downloadStorageKey?: string; downloadUrl?: string; downloadMimeType?: string } };
export type Asset = TextAsset | ImageAsset | VideoAsset | AudioAsset;

type AssetBase<T extends AssetKind> = {
    id: string;
    kind: T;
    title: string;
    coverUrl: string;
    tags: string[];
    source?: string;
    note?: string;
    createdAt: string;
    updatedAt: string;
    metadata?: Record<string, unknown>;
};

type AssetStore = {
    assets: Asset[];
    revision: number | undefined;
    editingCount: number;
    remoteChanged: boolean;
    addAsset: (asset: Omit<Asset, "id" | "createdAt" | "updatedAt">, revision?: number) => Promise<string>;
    updateAsset: (id: string, patch: Partial<Omit<Asset, "id" | "createdAt">>, revision?: number) => Promise<void>;
    removeAsset: (id: string, revision?: number) => Promise<void>;
    hydrateAccountAssets: (token: string, userId: string, syncEnabled?: boolean) => Promise<void>;
    resetAccountState: () => void;
    cleanupImages: (extra?: unknown) => void;
};

const ASSET_STORE_KEY = "infinite-canvas:asset_store";
const imageLogStore = createUserScopedLocalForage("image_generation_logs");
const videoLogStore = createUserScopedLocalForage("video_generation_logs");
let assetWrite: Promise<void> = Promise.resolve();
let skipNextAssetPersist = false;

type AssetSnapshot = { assets: Asset[] };

function commitAssets(build: (assets: Asset[]) => Asset[], revision = useAssetStore.getState().revision) {
    const token = useUserStore.getState().requireLogin();
    const { user, sessionVersion } = useUserStore.getState();
    const operation = assetWrite.then(async () => {
        if (!isCurrentUserSession(token, user!.id) || useUserStore.getState().sessionVersion !== sessionVersion) throw new StaleSessionError();
        const saved = await syncUserAssetData<AssetSnapshot>(token, { assets: stableStorageMedia(build(useAssetStore.getState().assets)) }, revision);
        if (!isCurrentUserSession(token, user!.id) || useUserStore.getState().sessionVersion !== sessionVersion) throw new StaleSessionError();
        useAssetStore.setState({ assets: saved.data.assets, revision: saved.revision, remoteChanged: false });
    });
    assetWrite = operation.catch(() => {});
    return operation;
}

const assetStorage: PersistStorage<AssetStore> = {
    getItem: async (name) => {
        const value = await localForageStorage.getItem(name);
        if (!value) return null;
        const parsed = JSON.parse(value) as StorageValue<AssetStore>;
        parsed.state.assets = await Promise.all(
            parsed.state.assets.map(async (asset) => {
                if (asset.kind !== "text" && storageMediaId(asset.data.storageKey, asset.kind === "image" ? asset.data.dataUrl : asset.data.url)) return stableStorageMedia(asset);
                if (asset.kind === "video" && asset.data.storageKey) return { ...asset, data: { ...asset.data, url: await resolveMediaSource(asset.data.storageKey, asset.data.url) } };
                if (asset.kind === "audio" && asset.data.storageKey) return { ...asset, data: { ...asset.data, url: await resolveMediaSource(asset.data.storageKey, asset.data.url) } };
                if (asset.kind !== "image") return asset;
                if (asset.data.storageKey)
                    return {
                        ...asset,
                        coverUrl: asset.coverUrl.startsWith("blob:") ? await resolveImageSource(asset.data.storageKey, asset.coverUrl) : asset.coverUrl,
                        data: { ...asset.data, dataUrl: await resolveImageSource(asset.data.storageKey, asset.data.dataUrl) },
                    };
                if (!asset.data.dataUrl.startsWith("data:image/")) return asset;
                const image = await uploadImage(asset.data.dataUrl);
                return { ...asset, coverUrl: asset.coverUrl.startsWith("data:image/") ? image.url : asset.coverUrl, data: { ...asset.data, dataUrl: image.url, storageKey: image.storageKey, bytes: image.bytes, mimeType: image.mimeType } };
            }),
        );
        return parsed;
    },
    setItem: (name, value) => {
        if (skipNextAssetPersist) {
            skipNextAssetPersist = false;
            return;
        }
        return localForageStorage.setItem(name, JSON.stringify(value));
    },
    removeItem: (name) => localForageStorage.removeItem(name),
};

export const useAssetStore = create<AssetStore>()(
    persist(
        (set, get) => ({
            assets: [],
            revision: undefined,
            editingCount: 0,
            remoteChanged: false,
            addAsset: async (asset, revision) => {
                const now = new Date().toISOString();
                const id = nanoid();
                await commitAssets((assets) => {
                    if ((asset.kind === "image" || asset.kind === "video") && asset.metadata?.generationResultId) {
                        const data = asset.data as ImageAsset["data"] | VideoAsset["data"];
                        const media = { ...data, id: String(asset.metadata.generationResultId) };
                        if (isGeneratedAssetSaved(assets, asset.kind, media)) throw new Error("已保存到我的素材，请勿重复保存");
                    }
                    return [{ ...asset, id, createdAt: now, updatedAt: now } as Asset, ...assets];
                }, revision);
                return id;
            },
            updateAsset: async (id, patch, revision) => {
                await commitAssets((assets) => {
                    if (!assets.some((asset) => asset.id === id)) throw new Error("素材已删除，请刷新后重试");
                    return assets.map((asset) => asset.id === id ? { ...asset, ...patch, updatedAt: new Date().toISOString() } as Asset : asset);
                }, revision);
            },
            removeAsset: async (id, revision) => {
                const deletedAsset = get().assets.find((asset) => asset.id === id);
                await commitAssets((assets) => assets.filter((asset) => asset.id !== id), revision);
                const assets = get().assets;

                    if (deletedAsset && deletedAsset.kind !== "text" && deletedAsset.data.storageKey) {
                        const key = deletedAsset.data.storageKey;
                        window.setTimeout(async () => {
                            const { useCanvasStore } = await import("@/app/(user)/canvas/stores/use-canvas-store");
                            const usedKeys = new Set<string>();
                            // 收集其余资产的 storageKey
                            assets.forEach((a) => {
                                if (a.kind !== "text" && a.data.storageKey) usedKeys.add(a.data.storageKey);
                            });
                            // 收集画布中引用的 storageKey
                            const projects = useCanvasStore.getState().projects;
                            const { collectImageStorageKeys } = await import("@/services/image-storage");
                            const { collectMediaStorageKeys } = await import("@/services/file-storage");
                            collectImageStorageKeys(projects, usedKeys);
                            collectMediaStorageKeys(projects, usedKeys);

                            // 收集本地/云端生图历史与视频历史中的 storageKey，避免生成结果卡片失效
                            try {
                                await imageLogStore.iterate((log: any) => {
                                    if (log) {
                                        if (Array.isArray(log.images)) {
                                            log.images.forEach((img: any) => {
                                                if (img && img.storageKey) usedKeys.add(img.storageKey);
                                            });
                                        }
                                        if (Array.isArray(log.references)) {
                                            log.references.forEach((ref: any) => {
                                                if (ref && ref.storageKey) usedKeys.add(ref.storageKey);
                                            });
                                        }
                                    }
                                });
                            } catch (e) {
                                console.error("Error iterating image_generation_logs", e);
                            }

                            try {
                                await videoLogStore.iterate((log: any) => {
                                    if (log) {
                                        if (log.video && log.video.storageKey) {
                                            usedKeys.add(log.video.storageKey);
                                        }
                                        if (Array.isArray(log.references)) {
                                            log.references.forEach((ref: any) => {
                                                if (ref && ref.storageKey) usedKeys.add(ref.storageKey);
                                            });
                                        }
                                    }
                                });
                            } catch (e) {
                                console.error("Error iterating video_generation_logs", e);
                            }

                            // 若全站没有其他地方再引用此 storageKey，则执行真正的物理删除
                            if (!usedKeys.has(key)) {
                                if (key.startsWith("image:") || key.startsWith("server:")) {
                                    const { deleteStoredImages } = await import("@/services/image-storage");
                                    await deleteStoredImages([key]);
                                }
                                if (key.startsWith("file:") || key.startsWith("video:") || key.startsWith("server:")) {
                                    const { deleteStoredMedia } = await import("@/services/file-storage");
                                    await deleteStoredMedia([key]);
                                }
                            }
                        }, 0);
                    }
            },
            hydrateAccountAssets: async (token, userId) => {
                if (!isCurrentUserSession(token, userId)) return;
                const remote = await fetchUserAssetData<AssetSnapshot>(token);
                if (!isCurrentUserSession(token, userId)) return;
                if (get().revision !== undefined && remote.revision < get().revision!) return;
                if (get().editingCount > 0) {
                    if (remote.revision !== get().revision) set({ remoteChanged: true });
                    return;
                }
                set({ assets: Array.isArray(remote.data?.assets) ? remote.data.assets : [], revision: remote.revision, remoteChanged: false });
            },
            resetAccountState: () => {
                assetWrite = Promise.resolve();
                skipNextAssetPersist = true;
                set({ assets: [], revision: undefined, editingCount: 0, remoteChanged: false });
            },
            cleanupImages: (extra) => {
                window.setTimeout(async () => {
                    const { useCanvasStore } = await import("@/app/(user)/canvas/stores/use-canvas-store");
                    const logKeys: string[] = [];
                    try {
                        await imageLogStore.iterate((log: any) => {
                            if (log) {
                                if (Array.isArray(log.images)) {
                                    log.images.forEach((img: any) => {
                                        if (img && img.storageKey) logKeys.push(img.storageKey);
                                    });
                                }
                                if (Array.isArray(log.references)) {
                                    log.references.forEach((ref: any) => {
                                        if (ref && ref.storageKey) logKeys.push(ref.storageKey);
                                    });
                                }
                            }
                        });
                        await videoLogStore.iterate((log: any) => {
                            if (log) {
                                if (log.video && log.video.storageKey) {
                                    logKeys.push(log.video.storageKey);
                                }
                                if (Array.isArray(log.references)) {
                                    log.references.forEach((ref: any) => {
                                        if (ref && ref.storageKey) logKeys.push(ref.storageKey);
                                    });
                                }
                            }
                        });
                    } catch (e) {
                        console.error("Error gathering log keys in cleanupImages", e);
                    }

                    await cleanupUnusedImages({ assets: get().assets, projects: useCanvasStore.getState().projects, extra, logKeys });
                    await cleanupUnusedMedia({ assets: get().assets, projects: useCanvasStore.getState().projects, extra, logKeys });
                }, 0);
            },
        }),
        {
            name: ASSET_STORE_KEY,
            storage: assetStorage,
            skipHydration: true,
            partialize: (state) => ({ assets: state.assets }) as StorageValue<AssetStore>["state"],
        },
    ),
);


