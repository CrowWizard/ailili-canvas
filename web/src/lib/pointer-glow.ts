import type { PointerEvent } from "react";

// Delegated from a card rail: writes the pointer position into the hovered card so its CSS glow follows the cursor.
export function trackPointerGlow(event: PointerEvent<HTMLElement>) {
    const card = (event.target as HTMLElement).closest<HTMLElement>("a");
    if (!card || !event.currentTarget.contains(card)) return;
    const rect = card.getBoundingClientRect();
    card.style.setProperty("--glow-x", `${event.clientX - rect.left}px`);
    card.style.setProperty("--glow-y", `${event.clientY - rect.top}px`);
}
