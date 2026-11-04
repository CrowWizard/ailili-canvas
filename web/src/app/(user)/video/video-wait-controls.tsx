import { Button } from "antd";

export function VideoWaitControls({ canStop, stopping, onStop }: { canStop: boolean; stopping: boolean; onStop: () => void }) {
    return (
        <div className="flex min-w-0 flex-wrap items-center gap-2">
            <span className="text-sm text-[var(--workspace-muted)]">停止仅结束等待；已提交任务继续生成，费用按实际生成扣除，结果保留在历史中。</span>
            {canStop ? <Button size="small" loading={stopping} onClick={onStop}>停止本轮等待</Button> : null}
        </div>
    );
}
