import { HaRestClientError } from "../../ha/rest-client.js";
import type { CoreProxyMethod, CoreProxyRequest, CoreProxyResponse } from "../../types/api.js";
import { HttpError } from "../errors.js";

export interface CoreProxyHandlerOptions {
  coreClient: {
    request(input: CoreProxyRequest): Promise<CoreProxyResponse>;
  };
}

// The safety check rates the parsed, normalized request, and then exactly that
// request is forwarded (nova/src/http/gate.ts). A flow start's `steps` stay in
// what is rated, so one approval covers the dialog; Home Assistant never gets
// them (createCoreForwarder).
export function parseCoreRequest(body: unknown): CoreProxyRequest {
  const request = parseCoreRequestBody(body);
  const steps = (body as { steps?: unknown }).steps;
  if (steps !== undefined && !Array.isArray(steps)) {
    throw validationError();
  }
  return { method: request.method, path: normalizeCorePath(request.path), body: request.body, ...(steps !== undefined ? { steps } : {}) };
}

export function createCoreForwarder(options: CoreProxyHandlerOptions): (request: CoreProxyRequest) => Promise<CoreProxyResponse> {
  return async (request) => {
    try {
      return await options.coreClient.request({ method: request.method, path: request.path, body: request.body });
    } catch (error) {
      if (error instanceof HaRestClientError) {
        throw new HttpError(502, error.code, error.message);
      }

      const message = error instanceof Error && error.message ? error.message : "Core upstream request failed";
      throw new HttpError(502, "UPSTREAM_HTTP_ERROR", message);
    }
  };
}

function parseCoreRequestBody(body: unknown): CoreProxyRequest {
  if (!body || typeof body !== "object") {
    throw validationError();
  }

  const methodRawValue = (body as { method?: unknown }).method;
  const pathValue = (body as { path?: unknown }).path;
  const bodyValue = (body as { body?: unknown }).body;
  const methodValue = typeof methodRawValue === "string" ? methodRawValue.toUpperCase() : methodRawValue;

  if (!isCoreMethod(methodValue) || typeof pathValue !== "string" || pathValue.trim().length === 0) {
    throw validationError();
  }

  return {
    method: methodValue,
    path: pathValue,
    body: bodyValue
  };
}

function normalizeCorePath(pathValue: string): string {
  if (pathValue.length > 2048) {
    throw new HttpError(400, "CORE_PATH_INVALID", "Core request path is invalid");
  }

  if (/^\w+:\/\//i.test(pathValue)) {
    throw new HttpError(400, "CORE_PATH_INVALID", "Core request path is invalid");
  }

  const parsed = safeParsePath(pathValue);
  if (parsed.origin !== "http://relay.local") {
    throw new HttpError(400, "CORE_PATH_INVALID", "Core request path is invalid");
  }

  if (!parsed.pathname.startsWith("/api/")) {
    throw new HttpError(400, "CORE_PATH_INVALID", "Core request path is invalid");
  }

  const rawPath = parsed.pathname;
  if (containsEncodedDangerousPathToken(rawPath)) {
    throw new HttpError(400, "CORE_PATH_INVALID", "Core request path is invalid");
  }

  const decodedPath = decodePathIterative(rawPath);
  if (decodedPath.includes("..") || decodedPath.includes("\\") || containsEncodedDangerousPathToken(decodedPath)) {
    throw new HttpError(400, "CORE_PATH_INVALID", "Core request path is invalid");
  }

  if (containsControlChars(decodedPath)) {
    throw new HttpError(400, "CORE_PATH_INVALID", "Core request path is invalid");
  }

  // Home Assistant's Supervisor proxy (/api/hassio, /api/hassio_ingress, …)
  // runs with Core's own Supervisor token; the Supervisor refuses it to Apps,
  // and the relay refuses it for a standalone container too.
  if (decodedPath.replace(/\/+/g, "/").toLowerCase().startsWith("/api/hassio")) {
    throw new HttpError(403, "CORE_PATH_REFUSED", "Home Assistant's Supervisor proxy is not reachable through the relay");
  }

  return `${decodedPath}${parsed.search}`;
}

function safeParsePath(pathValue: string): URL {
  try {
    return new URL(pathValue, "http://relay.local");
  } catch {
    throw new HttpError(400, "CORE_PATH_INVALID", "Core request path is invalid");
  }
}

function safeDecode(pathValue: string): string {
  try {
    return decodeURIComponent(pathValue);
  } catch {
    throw new HttpError(400, "CORE_PATH_INVALID", "Core request path is invalid");
  }
}

function decodePathIterative(pathValue: string): string {
  let current = pathValue;
  let rounds = 0;

  while (rounds < 4) {
    const decoded = safeDecode(current);
    if (decoded === current) {
      return decoded;
    }
    current = decoded;
    rounds += 1;
  }

  return current;
}

function containsEncodedDangerousPathToken(pathValue: string): boolean {
  return /%(?:2e|2f|5c|25(?:2e|2f|5c))/i.test(pathValue);
}

function containsControlChars(value: string): boolean {
  return /[\u0000-\u001F\u007F]/.test(value);
}

function isCoreMethod(value: unknown): value is CoreProxyMethod {
  return value === "GET" || value === "POST" || value === "DELETE";
}

function validationError(): HttpError {
  return new HttpError(
    400,
    "VALIDATION_ERROR",
    "Request body must contain: method ('GET'|'POST'|'DELETE') and path ('/api/...')"
  );
}
