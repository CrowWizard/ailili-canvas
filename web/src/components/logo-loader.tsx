"use client";

import type { CSSProperties } from "react";
import { useThemeStore } from "@/stores/use-theme-store";
import { cn } from "@/lib/utils";
import { BRAND } from "@/constant/brand";
import styles from "./logo-loader.module.css";

type LogoLoaderProps = {
    size?: number | string;
    label?: string;
    className?: string;
    style?: CSSProperties;
};

export function LogoLoader({ size = 20, label, className, style }: LogoLoaderProps) {
    const dark = useThemeStore((state) => state.theme === "dark");
    const loaderStyle = { ...style, "--logo-loader-size": typeof size === "number" ? `${size}px` : size } as CSSProperties;

    return (
        <span className={cn(styles.loader, className)} style={loaderStyle} role={label ? "status" : undefined} aria-label={label}>
            <span className={styles.markBox} aria-hidden="true">
                <img src={BRAND.mark} alt="" draggable={false} className={styles.mark} style={{ filter: dark === BRAND.invertOnDark ? "invert(1)" : undefined }} />
                <img src={BRAND.mark} alt="" draggable={false} className={cn(styles.mark, styles.ink)} style={{ filter: dark === BRAND.invertOnDark ? "invert(1)" : undefined }} />
            </span>
            {label ? <span>{label}</span> : null}
        </span>
    );
}
