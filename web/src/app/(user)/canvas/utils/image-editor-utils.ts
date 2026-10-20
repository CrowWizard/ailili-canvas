import { downloadRemoteMedia } from "@/services/file-storage";
import { resolveStorageMediaUrl } from "@/services/media-access";
import type { ImageCamera, ImageLight, ImageLighting, ImageOperationKind, ImageOperationModel, NormalizedPoint } from "../image-operation";

export const CAMERA_DEFAULT: ImageCamera = { azimuthDeg: 0, elevationDeg: 0, fovDeg: 50, distance: 1.5, prompt: "" };
export const CAMERA_PRESETS = [
    { label: "正面", azimuthDeg: 0, elevationDeg: 0 },
    { label: "左侧", azimuthDeg: 270, elevationDeg: 0 },
    { label: "右侧", azimuthDeg: 90, elevationDeg: 0 },
    { label: "背面", azimuthDeg: 180, elevationDeg: 0 },
    { label: "俯拍", azimuthDeg: 0, elevationDeg: 40 },
    { label: "仰拍", azimuthDeg: 0, elevationDeg: -30 },
] as const;
export const LIGHTING_DEFAULT: ImageLighting = {
    main: { enabled: true, azimuthDeg: 315, elevationDeg: 35, intensity: 0.75, colorHex: "#fff3df" },
    fill: { enabled: true, azimuthDeg: 45, elevationDeg: 15, intensity: 0.25, colorHex: "#dceaff" },
    smartPrompt: "",
};
export const LIGHTING_PRESETS = [
    { label: "前光", azimuthDeg: 0, elevationDeg: 25 },
    { label: "左前", azimuthDeg: 315, elevationDeg: 35 },
    { label: "右前", azimuthDeg: 45, elevationDeg: 35 },
    { label: "侧光", azimuthDeg: 90, elevationDeg: 15 },
    { label: "逆光", azimuthDeg: 180, elevationDeg: 25 },
    { label: "高位", azimuthDeg: 0, elevationDeg: 75 },
    { label: "低位", azimuthDeg: 0, elevationDeg: -30 },
] as const;
export const NINE_GRID_PRESET = {
    key: "multi-camera-9", version: 1, rows: 3, columns: 3,
    label: "多机位九宫格",
    description: "同一主体与场景，九个不同机位，一张 3×3 构图。",
    views: ["正面全景", "左前 45°", "右前 45°", "左侧面", "正面中景", "右侧面", "高位俯拍", "低位仰拍", "背面机位"],
    prompt: "Generate exactly ONE image containing a clearly separated 3 by 3 grid of nine different camera views of the source scene. Read left to right, top to bottom: front wide shot, left-front 45 degrees, right-front 45 degrees, left profile, front medium shot, right profile, elevated overhead, low angle, rear view. Preserve the same subject identity, clothing, props, spatial layout, lighting and visual style in all nine cells. Compose every cell independently. Do not return nine files. Do not duplicate the source frame nine times.",
} as const;
export const clamp = (value: number, min: number, max: number) => Math.min(max, Math.max(min, value));
export const wrapAzimuth = (value: number) => ((value % 360) + 360) % 360;
export const lightIntensityLabel = (value: number) => value === 0 ? "无" : value <= 0.25 ? "弱" : value <= 0.5 ? "中" : value <= 0.75 ? "强" : "极强";
export function lightGradient(light: ImageLight) {
    const angle = light.azimuthDeg * Math.PI / 180;
    const x = 50 + Math.sin(angle) * 48;
    const y = clamp(50 - light.elevationDeg * 0.6, 2, 98);
    return `radial-gradient(ellipse at ${x}% ${y}%, ${light.colorHex}, transparent 72%)`;
}
export function modelsForOperation(models: ImageOperationModel[], kind: ImageOperationKind, width = 0, height = 0) {
    return models.filter((model) => model.kinds.includes(kind) &&
        (!width || !height || ((!model.maxEdge || Math.max(width, height) <= model.maxEdge) && (!model.maxPixels || width * height <= model.maxPixels))));
}
export function canvasPng(canvas: HTMLCanvasElement): Promise<Blob> {
    const { promise, resolve, reject } = Promise.withResolvers<Blob>();
    canvas.toBlob((blob) => blob ? resolve(blob) : reject(new Error("PNG 编码失败")), "image/png");
    return promise;
}
export async function decodeEditorImage(source: string, storageKey?: string) {
    const blob = await downloadRemoteMedia(await resolveStorageMediaUrl(storageKey, source));
    const bitmap = await createImageBitmap(blob, { imageOrientation: "from-image" });
    try {
        const canvas = document.createElement("canvas");
        canvas.width = bitmap.width;
        canvas.height = bitmap.height;
        const context = canvas.getContext("2d");
        if (!context) throw new Error("无法创建图片编辑画布");
        context.drawImage(bitmap, 0, 0);
        return canvas;
    } finally { bitmap.close(); }
}
export async function normalizeReference(file: File) {
    if (!file.type.startsWith("image/")) throw new Error("请选择可解码的图片文件");
    const bitmap = await createImageBitmap(file, { imageOrientation: "from-image" });
    try {
        const canvas = document.createElement("canvas");
        canvas.width = bitmap.width; canvas.height = bitmap.height;
        const context = canvas.getContext("2d");
        if (!context) throw new Error("参考图解码失败");
        context.drawImage(bitmap, 0, 0);
        return await canvasPng(canvas);
    } finally { bitmap.close(); }
}
export function normalizedCanvasPoint(canvas: HTMLCanvasElement, clientX: number, clientY: number): NormalizedPoint {
    const rect = canvas.getBoundingClientRect();
    return { x: clamp((clientX - rect.left) / rect.width, 0, 1), y: clamp((clientY - rect.top) / rect.height, 0, 1) };
}
export function selectionBounds(canvas: HTMLCanvasElement) {
    const context = canvas.getContext("2d", { willReadFrequently: true });
    if (!context) throw new Error("无法读取选区");
    const { width, height } = canvas;
    const pixels = context.getImageData(0, 0, width, height).data;
    let left = width, top = height, right = -1, bottom = -1;
    for (let y = 0; y < height; y++) for (let x = 0; x < width; x++) {
        if (!pixels[(y * width + x) * 4 + 3]) continue;
        left = Math.min(left, x); top = Math.min(top, y); right = Math.max(right, x); bottom = Math.max(bottom, y);
    }
    return right < 0 ? null : { left, top, right: right + 1, bottom: bottom + 1 };
}
export function buildEditMask(selection: HTMLCanvasElement, moveTarget: NormalizedPoint | null) {
    const bounds = selectionBounds(selection);
    if (!bounds) throw new Error("请先选择需要编辑的区域");
    const canvas = document.createElement("canvas");
    canvas.width = selection.width; canvas.height = selection.height;
    const context = canvas.getContext("2d");
    if (!context) throw new Error("无法导出编辑蒙版");
    context.drawImage(selection, 0, 0);
    if (moveTarget) {
        const dx = moveTarget.x * canvas.width - (bounds.left + bounds.right) / 2;
        const dy = moveTarget.y * canvas.height - (bounds.top + bounds.bottom) / 2;
        // The target is an inpaint instruction, never a CSS/object copy. Cover the
        // original contour, translated contour and background corridor in between.
        const padding = Math.max(2, Math.round(Math.min(canvas.width, canvas.height) * 0.012));
        const left = Math.max(0, Math.floor(Math.min(bounds.left, bounds.left + dx) - padding));
        const top = Math.max(0, Math.floor(Math.min(bounds.top, bounds.top + dy) - padding));
        const right = Math.min(canvas.width, Math.ceil(Math.max(bounds.right, bounds.right + dx) + padding));
        const bottom = Math.min(canvas.height, Math.ceil(Math.max(bounds.bottom, bounds.bottom + dy) + padding));
        context.fillStyle = "#fff";
        context.fillRect(left, top, right - left, bottom - top);
    }
    // Public contract is opaque black-preserve / white-edit. The server adapts
    // this explicitly to provider-native alpha; the source PNG stays untouched.
    context.globalCompositeOperation = "source-in";
    context.fillStyle = "#fff";
    context.fillRect(0, 0, canvas.width, canvas.height);
    context.globalCompositeOperation = "destination-over";
    context.fillStyle = "#000";
    context.fillRect(0, 0, canvas.width, canvas.height);
    context.globalCompositeOperation = "source-over";
    return canvas;
}
