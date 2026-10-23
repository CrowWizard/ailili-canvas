"use client";

import { useEffect, useRef } from "react";
import { SVG as dialSvg } from "./dial-indicator.svg";
import { SVG as deskSvg } from "./desk-computer.svg";
import { mountComputer, mountDial } from "./anatomy-runtime";
import styles from "./anatomy-preview.module.css";

type Example = "dial-indicator" | "desk-computer";

export function AnatomyPreview({ example }: { example: Example }) {
    const rootRef = useRef<HTMLDivElement>(null);
    const dial = example === "dial-indicator";

    useEffect(() => {
        if (!rootRef.current) return;
        return (example === "dial-indicator" ? mountDial : mountComputer)(rootRef.current);
    }, [example]);

    return (
        <div ref={rootRef} className={styles.root}>
            <div className={styles.plate}>
                <div className={styles.caption}>
                    <span>{dial ? "图 1" : "图 2"}</span>
                    <span>{dial ? "百分表" : "桌面电脑"}</span>
                </div>
                <div
                    className={`${styles.stage} iso-stage`}
                    tabIndex={0}
                    role={dial ? "slider" : "group"}
                    aria-label={dial ? "百分表：悬停或使用方向键移动滑台" : "桌面电脑：输入文字，Escape 切换电源"}
                    aria-valuemin={dial ? 0 : undefined}
                    aria-valuemax={dial ? 18 : undefined}
                >
                    {/* Only audited, bundled SVG constants; never user or AI HTML. */}
                    <div className={styles.svg} dangerouslySetInnerHTML={{ __html: dial ? dialSvg : deskSvg }} />
                </div>
                <div className={styles.readout}>
                    <span>{dial ? "悬停移动 · 方向键切换" : "点击键盘输入 · Escape 开关机"}</span>
                    <span data-readout />
                </div>
                <span className={styles.sr} data-status role="status" />
            </div>
        </div>
    );
}
