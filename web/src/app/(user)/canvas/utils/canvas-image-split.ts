import type { ImageSplitParameters } from "../image-operation";

export type ImageSplitParams = ImageSplitParameters;
export type ImageSplitBounds = { row: number; column: number; cellIndex: number; x: number; y: number; width: number; height: number };

export const MAX_SPLIT_GRID_SIZE = 12;

export function buildSplitCuts(lines: number[], size: number): number[] {
    if (!Number.isSafeInteger(size) || size <= 0) throw new Error("图片尺寸必须为正整数");
    if (!Array.isArray(lines) || lines.length >= MAX_SPLIT_GRID_SIZE) throw new Error("切分最多支持 12 行或 12 列");
    if (lines.some((line) => !Number.isFinite(line) || line <= 0 || line >= 1)) throw new Error("分隔线必须位于图片内部");

    const sorted = [...lines].sort((a, b) => a - b);
    const cuts = [0];
    for (const line of sorted) {
        const cut = Math.round(line * size);
        if (!Number.isSafeInteger(cut) || cut <= cuts[cuts.length - 1] || cut >= size) throw new Error("分隔线在当前图片上产生了零面积切片，请减少或移动分隔线");
        cuts.push(cut);
    }
    cuts.push(size);
    return cuts;
}

export function getImageSplitBounds(width: number, height: number, params: ImageSplitParams): ImageSplitBounds[] {
    const xCuts = buildSplitCuts(params.verticalLines, width);
    const yCuts = buildSplitCuts(params.horizontalLines, height);
    const columns = xCuts.length - 1;
    const total = columns * (yCuts.length - 1);
    if (!Array.isArray(params.selectedCells)) throw new Error("缺少切片选择");

    const selected = new Set<number>();
    for (const cellIndex of params.selectedCells) {
        if (!Number.isInteger(cellIndex) || cellIndex < 0 || cellIndex >= total || selected.has(cellIndex)) throw new Error("切片索引必须是范围内不重复的整数");
        selected.add(cellIndex);
    }
    return [...selected].sort((a, b) => a - b).map((cellIndex) => {
        const row = Math.floor(cellIndex / columns);
        const column = cellIndex % columns;
        const x = xCuts[column];
        const y = yCuts[row];
        return { row, column, cellIndex, x, y, width: xCuts[column + 1] - x, height: yCuts[row + 1] - y };
    });
}

export function allSplitCells(rows: number, columns: number): number[] {
    return Array.from({ length: rows * columns }, (_, index) => index);
}

export function remapSplitSelection(selectedCells: number[], previousRows: number, previousColumns: number, rows: number, columns: number): number[] {
    const previousTotal = previousRows * previousColumns;
    const selected = new Set(selectedCells.filter((index) => Number.isInteger(index) && index >= 0 && index < previousTotal));
    if (selected.size === previousTotal) return allSplitCells(rows, columns);
    const result: number[] = [];
    for (const index of selected) {
        const row = Math.floor(index / previousColumns);
        const column = index % previousColumns;
        if (row < rows && column < columns) result.push(row * columns + column);
    }
    return result.sort((a, b) => a - b);
}
