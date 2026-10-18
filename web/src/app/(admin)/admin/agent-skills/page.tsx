"use client";

import { getErrorMessage } from "@/lib/error-message";
import { DeleteOutlined, FolderOpenOutlined, ReloadOutlined } from "@ant-design/icons";
import { App, Button, Card, Modal, Space, Table, Tag, Typography, theme } from "antd";
import { type ChangeEvent, type DragEvent, useEffect, useRef, useState } from "react";

import { useUserStore } from "@/stores/use-user-store";
import { deleteAdminAgentSkill, fetchAdminAgentSkills, saveAdminAgentSkill, type AdminAgentSkill, type AdminAgentSkillFile } from "@/services/api/admin";

const textExtensions = new Set(["md", "txt", "json", "yaml", "yml", "xml", "csv", "js", "jsx", "ts", "tsx", "css", "html", "htm", "py", "go", "java", "c", "cc", "cpp", "h", "sh", "sql", "toml", "ini", "env"]);

type WebkitEntry = {
    isDirectory: boolean;
    isFile: boolean;
    name: string;
    createReader?: () => { readEntries: (callback: (entries: WebkitEntry[]) => void) => void };
    file?: (callback: (file: File) => void, error?: () => void) => void;
};
type ImportedSkill = Pick<AdminAgentSkill, "name" | "description" | "content" | "files">;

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
    const readable = incoming.filter(isTextFile);
    const files = await Promise.all(readable.map(async (file): Promise<AdminAgentSkillFile> => ({ path: pathOf(file), kind: "file", content: await file.text(), sort: 0 })));
    const skillFiles = files.filter((file) => file.path.split("/").pop()?.toLowerCase() === "skill.md");
    const roots = skillFiles.map((file) => file.path.split("/").slice(0, -1).join("/"));
    return skillFiles.map((skillFile) => {
        const root = skillFile.path.split("/").slice(0, -1).join("/");
        const rootPrefix = root ? `${root}/` : "";
        const relativeFiles = files
            .filter((file) => file.path.startsWith(rootPrefix) && file.path !== skillFile.path && !roots.some((nestedRoot) => nestedRoot !== root && nestedRoot.startsWith(rootPrefix) && file.path.startsWith(`${nestedRoot}/`)))
            .map((file) => ({ ...file, path: file.path.slice(rootPrefix.length) }));
        const folders = new Set(
            relativeFiles.flatMap((file) =>
                file.path
                    .split("/")
                    .slice(0, -1)
                    .map((_, folderIndex, parts) => parts.slice(0, folderIndex + 1).join("/")),
            ),
        );
        return {
            ...metadata(skillFile.content ?? "", root.split("/").pop() || "Skill"),
            files: [...[...folders].map((path): AdminAgentSkillFile => ({ path, kind: "folder", sort: 0 })), ...relativeFiles].sort((left, right) => left.path.localeCompare(right.path)).map((file, sort) => ({ ...file, sort })),
        };
    });
}

export default function AdminAgentSkillsPage() {
    const token = useUserStore((state) => state.token);
    const { message, modal } = App.useApp();
    const { token: antToken } = theme.useToken();
    const [skills, setSkills] = useState<AdminAgentSkill[]>([]);
    const [loading, setLoading] = useState(false);
    const [dragging, setDragging] = useState(false);
    const [importing, setImporting] = useState(false);
    const [pendingImports, setPendingImports] = useState<ImportedSkill[]>([]);
    const folderInputRef = useRef<HTMLInputElement>(null);

    const load = async () => {
        if (!token) return;
        setLoading(true);
        try {
            setSkills(await fetchAdminAgentSkills(token));
        } catch (error) {
            message.error(getErrorMessage(error, "加载 Skill 失败"));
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
            for (const [index, skill] of pendingImports.entries()) await saveAdminAgentSkill(token, { ...skill, enabled: true, sort: skills.length + index });
            message.success(`已导入 ${pendingImports.length} 个系统 Skill`);
            setPendingImports([]);
            await load();
        } catch (error) {
            message.error(getErrorMessage(error, "导入 Skill 失败"));
        } finally {
            setImporting(false);
        }
    };

    const remove = (skill: AdminAgentSkill) =>
        modal.confirm({
            title: `删除「${skill.name}」？`,
            content: "删除后不可恢复，附属文件也会一并删除。",
            okButtonProps: { danger: true },
            onOk: async () => {
                if (!token) return;
                await deleteAdminAgentSkill(token, skill.id);
                message.success("Skill 已删除");
                await load();
            },
        });

    return (
        <section className="admin-page">
        <Card
            variant="borderless"
            styles={{ header: { flexWrap: "wrap", gap: 8, paddingBlock: 12 } }}
            title={<Space><Typography.Text strong>系统 Skill</Typography.Text><Tag>{skills.length} 个</Tag></Space>}
            extra={
                <Space wrap size={8}>
                    <Button icon={<ReloadOutlined />} onClick={() => void load()}>
                        刷新
                    </Button>
                    <Button type="primary" icon={<FolderOpenOutlined />} onClick={() => folderInputRef.current?.click()}>
                        导入 Skill 文件夹
                    </Button>
                </Space>
            }
        >
            <div
                className="mb-4 rounded-md border border-dashed p-4 text-center"
                style={{ borderColor: dragging ? antToken.colorText : antToken.colorBorder, background: dragging ? antToken.controlItemBgActive : antToken.colorFillQuaternary }}
                onDragOver={(event) => {
                    event.preventDefault();
                    setDragging(true);
                }}
                onDragLeave={() => setDragging(false)}
                onDrop={handleDrop}
            >
                <FolderOpenOutlined className="mb-2 text-2xl" />
                <Typography.Paragraph className="mb-2">
                    拖入一个包含多个 Skill 的根目录，自动识别每个含 <Typography.Text code>SKILL.md</Typography.Text> 的子目录
                </Typography.Paragraph>
                <Button onClick={() => folderInputRef.current?.click()}>选择文件夹</Button>
                <Typography.Text className="mt-2 block" type="secondary">
                    名称和描述从 SKILL.md frontmatter 读取；没有时使用目录名。其他文本文件会作为该 Skill 的附属文件导入。
                </Typography.Text>
            </div>
            <input ref={folderInputRef} type="file" multiple className="hidden" onChange={handleFolderChange} />
            <Table
                rowKey="id"
                size="small"
                scroll={{ x: 760 }}
                loading={loading}
                dataSource={skills}
                columns={[
                    {
                        title: "名称",
                        dataIndex: "name",
                        width: 420,
                        render: (value: string, skill: AdminAgentSkill) => (
                            <Space direction="vertical" size={0}>
                                <Typography.Text strong>{value}</Typography.Text>
                                {skill.description && <Typography.Text type="secondary">{skill.description}</Typography.Text>}
                            </Space>
                        ),
                    },
                    { title: "状态", dataIndex: "enabled", width: 100, render: (value: boolean) => (value ? <Tag color="success">启用</Tag> : <Tag>停用</Tag>) },
                    { title: "排序", dataIndex: "sort", width: 80 },
                    {
                        title: "操作",
                        width: 100,
                        render: (_: unknown, skill: AdminAgentSkill) => (
                            <Button type="text" size="small" danger icon={<DeleteOutlined />} onClick={() => remove(skill)}>
                                删除
                            </Button>
                        ),
                    },
                ]}
            />
            <Modal title="确认导入系统 Skill" open={pendingImports.length > 0} onCancel={() => setPendingImports([])} onOk={() => void importSkills()} confirmLoading={importing} okText="确认导入">
                <Typography.Paragraph type="secondary">将创建 {pendingImports.length} 个系统 Skill，并自动启用、按当前末尾顺序排列。</Typography.Paragraph>
                <Space direction="vertical" style={{ width: "100%" }}>
                    {pendingImports.map((skill, index) => (
                        <div key={`${skill.name}-${index}`} className="rounded-md px-3 py-2" style={{ border: `1px solid ${antToken.colorBorderSecondary}`, overflowWrap: "anywhere" }}>
                            <Typography.Text strong>{skill.name}</Typography.Text>
                            {skill.description && <Typography.Text type="secondary"> · {skill.description}</Typography.Text>}
                            <br />
                            <Typography.Text type="secondary">{skill.files?.filter((file) => file.kind === "file").length ?? 0} 个附属文件</Typography.Text>
                        </div>
                    ))}
                </Space>
            </Modal>
        </Card>
        </section>
    );
}
