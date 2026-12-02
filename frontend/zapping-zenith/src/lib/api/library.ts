// src/lib/api/library.ts — the group PDF library (backend: internal/library)
import { ApiError, api } from "./client";
import { endpoints } from "./endpoints";

export type MaterialKind = "book" | "article" | "paper" | "other";

export interface LibraryItem {
  id: string;
  groupId: string;
  title: string;
  author: string;
  description: string;
  kind: MaterialKind;
  fileName: string;
  fileSize: number;
  contentType: string;
  url: string; // public link to the PDF
  uploadedBy: string;
  isMine: boolean;
  canDelete: boolean;
  createdAt: string;
  updatedAt: string;
}

export const MAX_FILE_BYTES = 50 * 1024 * 1024;

// Same origin rules as client.ts (PUBLIC_API_URL may or may not end in /api/v1).
const ORIGIN = ((import.meta.env.PUBLIC_API_URL as string | undefined) ?? "http://localhost:8080")
  .replace(/\/+$/, "")
  .replace(/\/api(\/v1)?$/, "");
const BASE_URL = `${ORIGIN}/api/v1`;

export interface UploadInput {
  file: File;
  title: string;
  author: string;
  description: string;
  kind: MaterialKind;
}

export const libraryApi = {
  list(groupId: string, p: { q?: string; kind?: string; sort?: string; limit?: number; offset?: number } = {}) {
    const qs = new URLSearchParams();
    if (p.q) qs.set("q", p.q);
    if (p.kind) qs.set("kind", p.kind);
    if (p.sort) qs.set("sort", p.sort);
    if (p.limit) qs.set("limit", String(p.limit));
    if (p.offset) qs.set("offset", String(p.offset));
    const s = qs.toString();
    return api.get<{ materials: LibraryItem[] }>(endpoints.library.list(groupId) + (s ? `?${s}` : ""));
  },

  get(groupId: string, id: string) {
    return api.get<LibraryItem>(endpoints.library.one(groupId, id));
  },

  update(groupId: string, id: string, body: Partial<Pick<LibraryItem, "title" | "author" | "description" | "kind">>) {
    return api.patch<void>(endpoints.library.one(groupId, id), body);
  },

  remove(groupId: string, id: string) {
    return api.delete<void>(endpoints.library.one(groupId, id));
  },

  /** Upload with progress (fetch cannot report upload progress, XHR can). */
  upload(groupId: string, input: UploadInput, onProgress?: (fraction: number) => void): Promise<LibraryItem> {
    return new Promise((resolve, reject) => {
      const form = new FormData();
      form.append("file", input.file);
      form.append("title", input.title);
      form.append("author", input.author);
      form.append("description", input.description);
      form.append("kind", input.kind);

      const xhr = new XMLHttpRequest();
      xhr.open("POST", BASE_URL + endpoints.library.list(groupId));
      xhr.withCredentials = true;
      xhr.setRequestHeader("Accept", "application/json");
      xhr.upload.onprogress = (e) => { if (e.lengthComputable) onProgress?.(e.loaded / e.total); };
      xhr.onerror = () => reject(new ApiError(0, "network"));
      xhr.onload = () => {
        let data: any = null;
        try { data = JSON.parse(xhr.responseText); } catch { /* not JSON */ }
        if (xhr.status >= 200 && xhr.status < 300) resolve(data as LibraryItem);
        else reject(new ApiError(xhr.status, (data && typeof data.error === "string" && data.error) || xhr.statusText || "Upload failed"));
      };
      xhr.send(form);
    });
  },

  /** Download through the API (needs the session cookie), then hand the file to the browser. */
  async download(groupId: string, id: string, fileName: string) {
    let res: Response;
    try {
      res = await fetch(BASE_URL + endpoints.library.download(groupId, id), { credentials: "include" });
    } catch {
      throw new ApiError(0, "network");
    }
    if (!res.ok) {
      const data = await res.json().catch(() => null);
      throw new ApiError(res.status, (data && typeof data.error === "string" && data.error) || res.statusText || "Download failed");
    }
    const url = URL.createObjectURL(await res.blob());
    const a = document.createElement("a");
    a.href = url;
    a.download = fileName || "document.pdf";
    document.body.append(a);
    a.click();
    a.remove();
    window.setTimeout(() => URL.revokeObjectURL(url), 10_000);
  },
};

/** Uploads and deletes report the server's own words, not the generic 5xx text. */
export function libraryError(err: unknown): string {
  if (err instanceof ApiError) {
    if (err.status === 0) return "Could not reach Rovingr. Check your connection and try again.";
    if (err.status === 401) return "Your session has ended. Please sign in again.";
    if (err.status === 404) return "We couldn't find that. It may have been removed.";
    return err.message;
  }
  return "Something went wrong. Please try again.";
}

export function formatSize(bytes: number): string {
  if (bytes < 1024 * 1024) return `${Math.max(1, Math.round(bytes / 1024))} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}
