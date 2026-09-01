"use client";

import { DeleteOutlined, FolderOpenOutlined, ReloadOutlined } from "@ant-design/icons";
import { Button, Card, List, Modal, Space, Table, Tabs, Tag, Typography, message } from "antd";
import { type ChangeEvent, type DragEvent, useEffect, useRef, useState } from "react";

import { deleteUserAgentSkill, fetchSystemAgentSkills, fetchUserAgentSkills, saveUserAgentSkill, type AgentSkill, type AgentSkillFile } from "@/services/api/agent-skills";
import { useUserStore } from "@/stores/use-user-store";

const textExtensions = new Set(["md", "txt", "json", "yaml", "yml", "xml", "csv", "js", "jsx", "ts", "tsx", "css", "html", "htm", "py", "go", "java", "c", "cc", "cpp", "h", "sh", "sql", "toml", "ini", "env"]);
type WebkitEntry = { isDirectory: boolean; isFile: boolean; name: string; createReader?: () => { readEntries: (callback: (entries: WebkitEntry[]) => void) => void }; file?: (callback: (file: File) => void, error?: () => void) => void };
type ImportedSkill = Pick<AgentSkill, "name" | "description" | "content" | "files">;

const pathOf = (file: File) => file.webkitRelativePath || file.name;
const isTextFile = (file: File) => textExtensions.has(file.name.split(".").pop()?.toLowerCase() || "");
const readDirectory = (entry: WebkitEntry, prefix = ""): Promise<File[]> =>
    new Promise((resolve) => {
        const currentPath = `${prefix}${entry.name}`;
        if (entry.isFile)
            return entry.file?.(
                (file) => resolve([new File([file], currentPath, { type: file.type, lastModified: file.lastModified })]),
                () => resolve([]),
            );
        const reader = entry.createReader?.();
        if (!reader) return resolve([]);
        const entries: WebkitEntry[] = [];
        const next = () =>
            reader.readEntries!((batch) => {
                if (!batch.length) return void Promise.all(entries.map((item) => readDirectory(item, `${currentPath}/`))).then((items) => resolve(items.flat()));
                entries.push(...batch);
                next();
            });
        next();
    });

function metadata(content: string, fallbackName: string) {
    const matched = content.match(/^---\s*\n([\s\S]*?)\n---\s*\n?/);
    const value = (key: string) => matched?.[1].match(new RegExp(`^${key}:\\s*["']?(.+?)["']?\\s*$`, "m"))?.[1]?.trim() ?? "";
    return { name: value("name") || fallbackName, description: value("description"), content: content.slice(matched?.[0].length ?? 0).trim() };
}

async function discoverSkills(incoming: File[]): Promise<ImportedSkill[]> {
    const files = await Promise.all(incoming.filter(isTextFile).map(async (file): Promise<AgentSkillFile> => ({ path: pathOf(file), kind: "file", content: await file.text(), sort: 0 })));
    const skillFiles = files.filter((file) => file.path.split("/").pop()?.toLowerCase() === "skill.md");
    const roots = skillFiles.map((file) => file.path.split("/").slice(0, -1).join("/"));
    return skillFiles.map((skillFile) => {
        const root = skillFile.path.split("/").slice(0, -1).join("/");
        const prefix = root ? `${root}/` : "";
        const relativeFiles = files
            .filter((file) => file.path.startsWith(prefix) && file.path !== skillFile.path && !roots.some((nestedRoot) => nestedRoot !== root && nestedRoot.startsWith(prefix) && file.path.startsWith(`${nestedRoot}/`)))
            .map((file) => ({ ...file, path: file.path.slice(prefix.length) }));
        const folders = new Set(
            relativeFiles.flatMap((file) =>
                file.path
                    .split("/")
                    .slice(0, -1)
                    .map((_, index, parts) => parts.slice(0, index + 1).join("/")),
            ),
        );
        return {
            ...metadata(skillFile.content ?? "", root.split("/").pop() || "Skill"),
            files: [...[...folders].map((path): AgentSkillFile => ({ path, kind: "folder", sort: 0 })), ...relativeFiles].sort((left, right) => left.path.localeCompare(right.path)).map((file, sort) => ({ ...file, sort })),
        };
    });
}

export default function UserSkillsPage() {
    const token = useUserStore((state) => state.token);
    const [skills, setSkills] = useState<AgentSkill[]>([]);
    const [systemSkills, setSystemSkills] = useState<AgentSkill[]>([]);
    const [loading, setLoading] = useState(false);
    const [dragging, setDragging] = useState(false);
    const [importing, setImporting] = useState(false);
    const [pendingImports, setPendingImports] = useState<ImportedSkill[]>([]);
    const folderInputRef = useRef<HTMLInputElement>(null);

    const load = async () => {
        if (!token) return;
        setLoading(true);
        try {
            const [userSkills, availableSystemSkills] = await Promise.all([fetchUserAgentSkills(token), fetchSystemAgentSkills()]);
            setSkills(userSkills);
            setSystemSkills(availableSystemSkills);
        } catch (error) {
            message.error(error instanceof Error ? error.message : "加载 Skill 失败");
        } finally {
            setLoading(false);
        }
    };
    useEffect(() => {
        void load();
    }, [token]);
    useEffect(() => {
        folderInputRef.current?.setAttribute("webkitdirectory", "");
        folderInputRef.current?.setAttribute("directory", "");
    }, []);

    const selectFolder = async (files: File[]) => {
        const imported = await discoverSkills(files);
        if (!imported.length) return message.warning("未发现包含 SKILL.md 的目录");
        setPendingImports(imported);
    };
    const handleFolderChange = (event: ChangeEvent<HTMLInputElement>) => {
        void selectFolder(Array.from(event.target.files ?? []));
        event.target.value = "";
    };
    const handleDrop = (event: DragEvent<HTMLDivElement>) => {
        event.preventDefault();
        setDragging(false);
        const entries = Array.from(event.dataTransfer.items)
            .map((item) => (item as DataTransferItem & { webkitGetAsEntry?: () => WebkitEntry | null }).webkitGetAsEntry?.())
            .filter((entry): entry is WebkitEntry => Boolean(entry));
        if (entries.length) void Promise.all(entries.map((entry) => readDirectory(entry))).then((items) => void selectFolder(items.flat()));
        else void selectFolder(Array.from(event.dataTransfer.files));
    };
    const importSkills = async () => {
        if (!token || !pendingImports.length) return;
        setImporting(true);
        try {
            for (const [index, skill] of pendingImports.entries()) await saveUserAgentSkill(token, { ...skill, enabled: true, sort: skills.length + index });
            message.success(`已导入 ${pendingImports.length} 个个人 Skill`);
            setPendingImports([]);
            await load();
        } catch (error) {
            message.error(error instanceof Error ? error.message : "导入 Skill 失败");
        } finally {
            setImporting(false);
        }
    };
    const remove = (skill: AgentSkill) =>
        Modal.confirm({
            title: `删除「${skill.name}」？`,
            content: "删除后不可恢复，附属文件也会一并删除。",
            okButtonProps: { danger: true },
            onOk: async () => {
                if (!token) return;
                await deleteUserAgentSkill(token, skill.id);
                message.success("Skill 已删除");
                await load();
            },
        });

    return (
        <main className="h-full overflow-auto p-6">
            <Card
                title="我的 Agent Skill"
                extra={
                    <Space>
                        <Button icon={<ReloadOutlined />} onClick={() => void load()}>
                            刷新
                        </Button>
                        <Button type="primary" icon={<FolderOpenOutlined />} onClick={() => folderInputRef.current?.click()}>
                            导入 Skill 文件夹
                        </Button>
                    </Space>
                }
            >
                <Tabs
                    items={[
                        {
                            key: "personal",
                            label: `个人 (${skills.length})`,
                            children: (
                                <>
                                    <Typography.Paragraph type="secondary">
                                        个人 Skill 仅归你本人使用。拖入一个根目录后，会自动识别每个包含 <Typography.Text code>SKILL.md</Typography.Text> 的子目录。
                                    </Typography.Paragraph>
                                    <div
                                        className={`mb-5 rounded-lg border-2 border-dashed p-8 text-center transition-colors ${dragging ? "border-primary bg-primary/5" : "border-border"}`}
                                        onDragOver={(event) => {
                                            event.preventDefault();
                                            setDragging(true);
                                        }}
                                        onDragLeave={() => setDragging(false)}
                                        onDrop={handleDrop}
                                    >
                                        <FolderOpenOutlined className="mb-2 text-2xl" />
                                        <Typography.Paragraph className="mb-2">拖入个人 Skill 文件夹，或从本机选择一个文件夹</Typography.Paragraph>
                                        <Button onClick={() => folderInputRef.current?.click()}>选择文件夹</Button>
                                        <Typography.Text className="mt-2 block" type="secondary">
                                            名称与描述来自 SKILL.md frontmatter；没有名称时使用目录名。其他文本文件会保存为附属文件。
                                        </Typography.Text>
                                    </div>
                                    <input ref={folderInputRef} type="file" multiple className="hidden" onChange={handleFolderChange} />
                                    <Table
                                        rowKey="id"
                                        loading={loading}
                                        dataSource={skills}
                                        columns={[
                                            {
                                                title: "名称",
                                                dataIndex: "name",
                                                render: (value: string, skill: AgentSkill) => (
                                                    <Space direction="vertical" size={0}>
                                                        <Typography.Text strong>{value}</Typography.Text>
                                                        {skill.description && <Typography.Text type="secondary">{skill.description}</Typography.Text>}
                                                    </Space>
                                                ),
                                            },
                                            { title: "状态", dataIndex: "enabled", render: (value: boolean) => (value ? <Tag color="green">启用</Tag> : <Tag>停用</Tag>) },
                                            { title: "排序", dataIndex: "sort" },
                                            {
                                                title: "操作",
                                                render: (_: unknown, skill: AgentSkill) => (
                                                    <Button type="link" danger icon={<DeleteOutlined />} onClick={() => remove(skill)}>
                                                        删除
                                                    </Button>
                                                ),
                                            },
                                        ]}
                                    />
                                </>
                            ),
                        },
                        {
                            key: "system",
                            label: `通用 (${systemSkills.length})`,
                            children: (
                                <List
                                    loading={loading}
                                    className="max-h-[min(60vh,520px)] overflow-y-auto pr-2"
                                    dataSource={systemSkills}
                                    locale={{ emptyText: "暂无可用的通用 Skill" }}
                                    renderItem={(skill) => (
                                        <List.Item>
                                            <List.Item.Meta
                                                title={
                                                    <span>
                                                        {skill.name}
                                                        {skill.enabled ? (
                                                            <Tag color="green" className="ml-2">
                                                                启用
                                                            </Tag>
                                                        ) : (
                                                            <Tag className="ml-2">停用</Tag>
                                                        )}
                                                    </span>
                                                }
                                                description={skill.description || "暂无描述"}
                                            />
                                            <Typography.Text type="secondary">{skill.files?.filter((file) => file.kind === "file").length ?? 0} 个附属文件</Typography.Text>
                                        </List.Item>
                                    )}
                                />
                            ),
                        },
                    ]}
                />
                <Modal title="确认导入个人 Skill" open={pendingImports.length > 0} onCancel={() => setPendingImports([])} onOk={() => void importSkills()} confirmLoading={importing} okText="确认导入">
                    <Typography.Paragraph type="secondary">将创建 {pendingImports.length} 个仅你本人可见的 Skill，并自动启用、按当前末尾顺序排列。</Typography.Paragraph>
                    <Space direction="vertical" style={{ width: "100%" }}>
                        {pendingImports.map((skill, index) => (
                            <div key={`${skill.name}-${index}`} className="rounded border px-3 py-2">
                                <Typography.Text strong>{skill.name}</Typography.Text>
                                {skill.description && <Typography.Text type="secondary"> · {skill.description}</Typography.Text>}
                                <br />
                                <Typography.Text type="secondary">{skill.files?.filter((file) => file.kind === "file").length ?? 0} 个附属文件</Typography.Text>
                            </div>
                        ))}
                    </Space>
                </Modal>
            </Card>
        </main>
    );
}
