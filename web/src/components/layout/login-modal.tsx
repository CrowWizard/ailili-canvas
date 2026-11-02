"use client";

import { Button, Drawer } from "antd";
import { X } from "lucide-react";
import { useEffect, useState } from "react";

import { LoginPanel } from "@/components/layout/login-panel";
import { useUserStore } from "@/stores/use-user-store";
import styles from "./login-panel.module.css";

export function LoginModal() {
    const open = useUserStore((state) => state.loginOpen);
    const closeLogin = useUserStore((state) => state.closeLogin);
    const [width, setWidth] = useState(390);

    useEffect(() => {
        if (!open) return;

        const composers = document.querySelectorAll<HTMLElement>("[data-login-composer]");
        const updateWidth = () => {
            const viewportWidth = document.documentElement.clientWidth;
            let nextWidth = Math.min(390, viewportWidth);

            for (const composer of composers) {
                const rect = composer.getBoundingClientRect();
                const style = getComputedStyle(composer);
                if (
                    !composer.getClientRects().length ||
                    style.visibility !== "visible" ||
                    style.opacity === "0" ||
                    (composer.checkVisibility && !composer.checkVisibility({ checkOpacity: true, checkVisibilityCSS: true })) ||
                    rect.width <= 0 || rect.height <= 0 ||
                    rect.bottom <= 0 || rect.top >= window.innerHeight ||
                    rect.right <= 0 || rect.left >= viewportWidth
                ) continue;

                const availableWidth = viewportWidth - rect.right;
                if (availableWidth >= 300) nextWidth = availableWidth;
                break;
            }

            setWidth(nextWidth);
        };

        const observer = new ResizeObserver(updateWidth);
        observer.observe(document.documentElement);
        composers.forEach((composer) => observer.observe(composer));
        window.addEventListener("resize", updateWidth);
        window.addEventListener("scroll", updateWidth, { capture: true, passive: true });
        updateWidth();

        return () => {
            observer.disconnect();
            window.removeEventListener("resize", updateWidth);
            window.removeEventListener("scroll", updateWidth, true);
        };
    }, [open]);

    return (
        <Drawer
            open={open}
            onClose={closeLogin}
            aria-label="账号登录"
            aria-modal={false}
            placement="right"
            size={width}
            mask={false}
            destroyOnHidden
            closable={false}
            focusable={{ trap: false }}
            rootClassName={styles.drawer}
            classNames={{ section: styles.drawerSection, body: styles.drawerBody }}
            styles={{
                root: { pointerEvents: "none" },
                wrapper: { top: 0, right: 0, bottom: 0, height: "auto", maxWidth: "100vw", boxShadow: "none" },
                section: { pointerEvents: "auto", overflow: "hidden", borderRadius: 0, color: "var(--workspace-ink)" },
                body: { minHeight: 0, padding: 0, overflowY: "auto", overflowX: "hidden" },
            }}
        >
            <Button
                type="text"
                className={styles.closeButton}
                aria-label="关闭登录"
                icon={<X size={20} aria-hidden="true" />}
                onClick={closeLogin}
            />
            {open ? <LoginPanel embedded /> : null}
        </Drawer>
    );
}
