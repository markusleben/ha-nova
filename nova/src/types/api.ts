export type CoreProxyMethod = "GET" | "POST" | "DELETE";

export interface CoreProxyRequest {
  method: CoreProxyMethod;
  path: string;
  body?: unknown;
  // A flow start's declared steps: rated by the safety check with the start,
  // never forwarded (docs/work/2026-11-29-fewer-asks-0.37-spec.md §2).
  steps?: unknown[];
}

export interface CoreProxyResponse {
  status: number;
  body: unknown;
  /**
   * Set to "base64" when the upstream body is binary (e.g. a camera JPEG).
   * Absent for JSON and text bodies, so every existing consumer is unaffected.
   */
  body_encoding?: "base64";
  content_type?: string;
}
