"use client";

import { useEffect, useRef, useState } from "react";
import { Button, Modal, Slider } from "antd";

import { canvasThemes } from "@/lib/canvas-theme";
import { useThemeStore } from "@/stores/use-theme-store";

const MIN_TRIM_SECONDS = 0.5;

export function CanvasAudioTrimModal({
    open,
    src,
    title,
    durationMs,
    submitting,
    onCancel,
    onConfirm,
}: {
    open: boolean;
    src: string;
    title: string;
    durationMs?: number;
    submitting: boolean;
    onCancel: () => void;
    onConfirm: (startSeconds: number, endSeconds: number) => void;
}) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const audioRef = useRef<HTMLAudioElement>(null);
    const [duration, setDuration] = useState(Math.max(MIN_TRIM_SECONDS, (durationMs || 0) / 1000));
    const [range, setRange] = useState<[number, number]>([0, Math.max(MIN_TRIM_SECONDS, (durationMs || 0) / 1000)]);
    const [playing, setPlaying] = useState(false);

    useEffect(() => {
        if (!open) return;
        const nextDuration = Math.max(MIN_TRIM_SECONDS, (durationMs || 0) / 1000);
        setDuration(nextDuration);
        setRange([0, nextDuration]);
        setPlaying(false);
    }, [durationMs, open, src]);

    useEffect(() => {
        const audio = audioRef.current;
        if (!audio || !playing) return;
        audio.currentTime = range[0];
        void audio.play();
    }, [playing, range[0]]);

    const selected = Math.max(0, range[1] - range[0]);
    const format = (value: number) => value.toFixed(2) + "s";

    return (
        <Modal
            title={`截取「${title || "音频"}」`}
            open={open}
            centered
            maskClosable={!submitting}
            closable={!submitting}
            keyboard={!submitting}
            onCancel={() => {
                if (!submitting) onCancel();
            }}
            footer={
                <div className="flex justify-end gap-2">
                    <Button disabled={submitting} onClick={onCancel}>
                        取消
                    </Button>
                    <Button type="primary" loading={submitting} disabled={selected < MIN_TRIM_SECONDS} onClick={() => onConfirm(range[0], range[1])}>
                        确认截取
                    </Button>
                </div>
            }
        >
            <div className="space-y-4 pt-1" style={{ color: theme.node.text }}>
                <audio
                    ref={audioRef}
                    src={src}
                    className="hidden"
                    onLoadedMetadata={(event) => {
                        const next = Number.isFinite(event.currentTarget.duration) ? event.currentTarget.duration : duration;
                        setDuration(Math.max(MIN_TRIM_SECONDS, next));
                        setRange((current) => [current[0], current[1] > 0 ? Math.min(current[1], next) : next]);
                    }}
                    onTimeUpdate={(event) => {
                        if (event.currentTarget.currentTime >= range[1] - 0.02) {
                            event.currentTarget.pause();
                            setPlaying(false);
                        }
                    }}
                    onEnded={() => setPlaying(false)}
                    onPause={() => setPlaying(false)}
                    onPlay={() => setPlaying(true)}
                />
                <Slider
                    range
                    min={0}
                    max={duration}
                    step={0.01}
                    value={range}
                    disabled={submitting}
                    onChange={(value) => {
                        const next = value as [number, number];
                        if (next[1] - next[0] < MIN_TRIM_SECONDS) return;
                        setRange(next);
                    }}
                />
                <div className="flex flex-wrap items-center justify-between gap-2 text-sm opacity-70">
                    <span>开始 {format(range[0])}</span>
                    <span>结束 {format(range[1])}</span>
                    <span>选中 {format(selected)}</span>
                </div>
                <Button
                    disabled={submitting}
                    onClick={() => {
                        const audio = audioRef.current;
                        if (!audio) return;
                        if (playing) {
                            audio.pause();
                            setPlaying(false);
                            return;
                        }
                        audio.currentTime = range[0];
                        void audio.play();
                        setPlaying(true);
                    }}
                >
                    {playing ? "暂停试听" : "从起点试听"}
                </Button>
            </div>
        </Modal>
    );
}
