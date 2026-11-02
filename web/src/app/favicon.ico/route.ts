import { readFile } from "node:fs/promises";
import { join } from "node:path";
import { BRAND } from "@/constant/brand";

export const dynamic = "force-static";

export async function GET() {
    const icon = await readFile(join(process.cwd(), "public", BRAND.faviconIco));
    return new Response(new Uint8Array(icon), { headers: { "Content-Type": "image/x-icon" } });
}
