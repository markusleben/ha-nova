import { HaSocketAuthError } from "./socket.js";
import { TimeoutError, withTimeout } from "../shared/timeout.js";

export type HaWsClientErrorCode =
  | "UPSTREAM_WS_CONNECT_ERROR"
  | "UPSTREAM_WS_AUTH_REJECTED"
  | "UPSTREAM_WS_TIMEOUT"
  | "UPSTREAM_WS_COMMAND_ERROR"
  | "UPSTREAM_WS_ERROR";

export interface HaWsRequest {
  type: string;
  [key: string]: unknown;
}

export interface HaWsConnection {
  sendMessagePromise(message: HaWsRequest): Promise<unknown>;
  subscribeMessage?(
    callback: (event: unknown) => void,
    message: HaWsRequest,
    options?: { resubscribe?: boolean }
  ): Promise<() => void | Promise<void>>;
  addEventListener?(
    event: "ready" | "disconnected" | "reconnect-error",
    callback: () => void
  ): void;
  close?(): void;
}

export interface HaWsClient {
  sendMessage<T>(message: HaWsRequest): Promise<T>;
  collectMessageEvents<T>(
    message: HaWsRequest,
    options?: HaWsEventCollectionOptions
  ): Promise<HaWsEventCollection<T>>;
  isConnected(): boolean;
  getConnectionStatus(): HaWsConnectionStatus;
}

export interface HaWsConnectionStatus {
  connected: boolean;
  // Why /health reports ha_ws_connected: false — the difference between "fix
  // the token" and "HA is restarting" is the whole diagnosis.
  disconnect_reason: "auth" | "network" | "never_connected" | null;
}

// Window mode budgets the ack separately from the collection window: the WS
// connection is already open, so an ack lands in milliseconds. If it does not
// land within this grace period the outer timeout fires and the call fails
// honestly, instead of reporting an empty window for a subscription that never
// existed.
const SUBSCRIPTION_ACK_GRACE_MS = 2_000;

export interface HaWsEventCollectionOptions {
  finishEventType?: string;
  maxEvents?: number;
  timeoutMs?: number;
  /**
   * What to do when max_events or the timeout is reached before the finish
   * event arrives. "error" (default) preserves the original strict semantics;
   * "return" resolves with the events collected so far and marks the result
   * truncated — that is what turns a bounded collection into a sniff window
   * for streams that never emit a finish event (e.g. mqtt/subscribe).
   */
  onLimit?: "error" | "return";
}

export interface HaWsEventCollection<T> {
  events: T[];
  truncated: boolean;
}

export interface HaWsClientOptions {
  createConnection: () => Promise<HaWsConnection>;
  requestTimeoutMs?: number;
}

const DEFAULT_REQUEST_TIMEOUT_MS = 10_000;
// Commissioning answers once the Matter device is added, often after a minute.
const SLOW_REQUEST_TIMEOUT_MS: Record<string, number> = { "matter/commission": 120_000 };

export class HaWsClientError extends Error {
  public readonly code: HaWsClientErrorCode;

  public constructor(code: HaWsClientErrorCode, message: string, cause?: unknown) {
    super(message, cause === undefined ? undefined : { cause });
    this.code = code;
  }
}

export function createHaWsClient(options: HaWsClientOptions): HaWsClient {
  const requestTimeoutMs = options.requestTimeoutMs ?? DEFAULT_REQUEST_TIMEOUT_MS;
  let connection: HaWsConnection | undefined;
  let connectingPromise: Promise<HaWsConnection> | undefined;
  // Tracked live state, not object existence: the underlying connection
  // auto-reconnects and outlives HA outages, so `connection !== undefined`
  // would report connected while HA is down.
  let connected = false;
  let everConnected = false;
  let lastConnectFailure: "auth" | "network" | null = null;

  return {
    async sendMessage<T>(message: HaWsRequest): Promise<T> {
      const upstream = await getOrCreateConnection();
      const timeoutMs = SLOW_REQUEST_TIMEOUT_MS[message.type] ?? requestTimeoutMs;
      try {
        const result = await withTimeout(upstream.sendMessagePromise(message), timeoutMs);
        return result as T;
      } catch (error) {
        const commandError = describeUpstreamCommandError(error);
        if (commandError !== undefined) {
          // HA answered the command with a structured error. The connection
          // itself is healthy — keep it, and surface HA's code/message
          // instead of a generic transport failure.
          throw new HaWsClientError(
            "UPSTREAM_WS_COMMAND_ERROR",
            `HA rejected '${message.type}': ${commandError}`,
            error
          );
        }

        resetConnection(upstream);
        if (error instanceof TimeoutError) {
          throw new HaWsClientError(
            "UPSTREAM_WS_TIMEOUT",
            `WS request timed out after ${timeoutMs}ms`,
            error
          );
        }

        if (error instanceof HaWsClientError) {
          throw error;
        }

        throw new HaWsClientError("UPSTREAM_WS_ERROR", describeTransportError(error), error);
      }
    },
    async collectMessageEvents<T>(
      message: HaWsRequest,
      collectionOptions: HaWsEventCollectionOptions = {}
    ): Promise<HaWsEventCollection<T>> {
      const upstream = await getOrCreateConnection();
      const subscribeMessage = upstream.subscribeMessage;
      if (!subscribeMessage) {
        throw new HaWsClientError(
          "UPSTREAM_WS_ERROR",
          "WS event collection is not supported by this connection"
        );
      }

      const finishEventType = collectionOptions.finishEventType ?? "finish";
      const maxEvents = collectionOptions.maxEvents ?? 100;
      const timeoutMs = collectionOptions.timeoutMs ?? requestTimeoutMs;
      const returnOnLimit = collectionOptions.onLimit === "return";
      const events: T[] = [];
      let unsubscribe: (() => void | Promise<void>) | undefined;
      let upstreamClosed = false;
      // A strict-mode maxEvents overflow is a local decision, not a transport
      // fault: the connection stays healthy and must not be closed for it.
      let localLimitReached = false;
      let unsubscribeOnAck = false;
      let windowTimer: ReturnType<typeof setTimeout> | undefined;

      try {
        return await withTimeout(
          new Promise<HaWsEventCollection<T>>((resolve, reject) => {
            let settled = false;
            const settleResolve = (value: HaWsEventCollection<T>) => {
              if (!settled) {
                settled = true;
                resolve(value);
              }
            };
            const settleReject = (error: unknown) => {
              if (!settled) {
                settled = true;
                reject(error);
              }
            };

            subscribeMessage(
              (event: unknown) => {
                if (settled) {
                  return;
                }

                events.push(event as T);
                if (isEventType(event, finishEventType)) {
                  settleResolve({ events: [...events], truncated: false });
                  return;
                }

                if (events.length >= maxEvents) {
                  if (returnOnLimit) {
                    settleResolve({ events: [...events], truncated: true });
                    return;
                  }
                  localLimitReached = true;
                  settleReject(
                    new HaWsClientError(
                      "UPSTREAM_WS_ERROR",
                      `WS event collection exceeded ${maxEvents} events`
                    )
                  );
                }
              },
              message,
              { resubscribe: false }
            )
              .then((cancel) => {
                unsubscribe = cancel;
                if (unsubscribeOnAck) {
                  void Promise.resolve(cancel()).catch(() => undefined);
                  return;
                }
                if (returnOnLimit && !settled) {
                  // Window mode: the stream may never emit a finish event, so
                  // the window timeout is a normal end condition. It starts
                  // only AFTER the subscription is acknowledged — otherwise a
                  // subscription that never establishes would resolve as an
                  // empty-but-successful sniff window instead of failing.
                  windowTimer = setTimeout(() => {
                    settleResolve({ events: [...events], truncated: true });
                  }, timeoutMs);
                }
              })
              .catch(settleReject);
          }),
          // In window mode the post-ack timer is the real deadline; withTimeout
          // backstops a subscription that never acks, which then surfaces as an
          // honest UPSTREAM_WS_TIMEOUT instead of a fake empty window.
          returnOnLimit ? timeoutMs + SUBSCRIPTION_ACK_GRACE_MS : timeoutMs
        );
      } catch (error) {
        const commandError = describeUpstreamCommandError(error);
        if (commandError !== undefined) {
          // Structured command rejection (e.g. unknown command on older HA):
          // the connection stays healthy, surface HA's error details.
          throw new HaWsClientError(
            "UPSTREAM_WS_COMMAND_ERROR",
            `HA rejected '${message.type}': ${commandError}`,
            error
          );
        }

        if (!localLimitReached) {
          upstreamClosed = true;
          resetConnection(upstream);
        }
        if (error instanceof TimeoutError) {
          throw new HaWsClientError(
            "UPSTREAM_WS_TIMEOUT",
            `WS event collection timed out after ${timeoutMs}ms`,
            error
          );
        }

        if (error instanceof HaWsClientError) {
          throw error;
        }

        throw new HaWsClientError("UPSTREAM_WS_ERROR", describeTransportError(error), error);
      } finally {
        if (windowTimer) {
          clearTimeout(windowTimer);
        }
        if (unsubscribe) {
          if (upstreamClosed) {
            // The connection is closed: its unsubscribe command can only
            // reject or never answer, and must neither mask the original
            // error nor keep the request hanging.
            void Promise.resolve(unsubscribe()).catch(() => undefined);
          } else {
            await unsubscribe();
          }
        } else {
          unsubscribeOnAck = true;
        }
      }
    },
    isConnected(): boolean {
      return connected;
    },
    getConnectionStatus(): HaWsConnectionStatus {
      if (connected) {
        return { connected: true, disconnect_reason: null };
      }
      if (lastConnectFailure) {
        return { connected: false, disconnect_reason: lastConnectFailure };
      }
      return {
        connected: false,
        disconnect_reason: everConnected ? "network" : "never_connected"
      };
    }
  };

  async function getOrCreateConnection(): Promise<HaWsConnection> {
    if (connection) {
      return connection;
    }

    if (!connectingPromise) {
      connectingPromise = options.createConnection();
    }

    try {
      connection = await connectingPromise;
      connected = true;
      everConnected = true;
      lastConnectFailure = null;
      // The connection reconnects on its own; only the tracked flag flips so
      // /health stays truthful between requests without extra probes.
      // resetConnection() closes the old connection, but its final events can
      // still arrive afterwards — guard on still being current.
      const current = connection;
      current.addEventListener?.("disconnected", () => {
        if (connection === current) {
          connected = false;
        }
      });
      current.addEventListener?.("ready", () => {
        if (connection === current) {
          connected = true;
        }
      });
      // haws gave up reconnecting because HA rejected the token: drop the dead
      // connection so the next request makes one fresh, reportable attempt.
      current.addEventListener?.("reconnect-error", () => {
        if (connection === current) {
          lastConnectFailure = "auth";
          resetConnection(current);
        }
      });
      return current;
    } catch (error) {
      lastConnectFailure = classifyConnectFailure(error);
      if (lastConnectFailure === "auth") {
        // A rejected upstream token must be distinguishable from a network
        // failure downstream: the message carries "upstream access token" so
        // the CLI's diagnostics route to upstream-auth recovery, not the
        // ambiguous connection-repair path.
        throw new HaWsClientError(
          "UPSTREAM_WS_AUTH_REJECTED",
          "Home Assistant rejected the upstream access token",
          error
        );
      }
      throw new HaWsClientError(
        "UPSTREAM_WS_CONNECT_ERROR",
        "Failed to connect to Home Assistant WebSocket",
        error
      );
    } finally {
      connectingPromise = undefined;
    }
  }

  // Drops and closes the connection a failed operation was using. A late
  // failure from an already-replaced connection must not touch its healthy
  // replacement, so the reset is a no-op unless `failed` is still current.
  function resetConnection(failed: HaWsConnection): void {
    if (connection !== failed) {
      return;
    }
    connection = undefined;
    connected = false;
    // Close the abandoned connection, or it keeps auto-reconnecting next to
    // the replacement the next request creates.
    try {
      failed.close?.();
    } catch {
      // Already closed.
    }
  }
}

function isEventType(event: unknown, type: string): boolean {
  return (
    !!event &&
    typeof event === "object" &&
    (event as { type?: unknown }).type === type
  );
}

// home-assistant-js-websocket rejects command failures with HA's raw error
// payload ({code, message}), and in-flight connection loss with a wrapped
// result shape ({type:"result", success:false, error:{code:3, message}}).
// Neither is an Error instance. Unwrap first, then classify by code type:
// string code = HA command error, numeric code = transport-level failure.
function unwrapRejectionPayload(error: unknown): { code?: unknown; message?: unknown } | undefined {
  if (!error || typeof error !== "object" || error instanceof Error) {
    return undefined;
  }
  const inner = (error as { error?: unknown }).error;
  if (inner && typeof inner === "object") {
    return inner as { code?: unknown; message?: unknown };
  }
  return error as { code?: unknown; message?: unknown };
}

function describeUpstreamCommandError(error: unknown): string | undefined {
  const payload = unwrapRejectionPayload(error);
  if (payload === undefined) {
    return undefined;
  }
  if (typeof payload.code === "number") {
    // Numeric codes are the library's transport enum, not an HA command error.
    return undefined;
  }
  const codeText =
    typeof payload.code === "string" && payload.code.trim() !== "" ? payload.code : undefined;
  const messageText =
    typeof payload.message === "string" && payload.message.trim() !== "" ? payload.message : undefined;
  if (codeText === undefined && messageText === undefined) {
    return undefined;
  }
  if (codeText !== undefined && messageText !== undefined) {
    return `${codeText}: ${messageText}`;
  }
  return codeText ?? messageText;
}

// Connection-level rejections arrive as bare numeric codes or wrapped
// numeric error payloads from home-assistant-js-websocket; map them to
// readable transport messages.
// haws transport codes 2 (invalid auth) and 6 (invalid auth callback) are the
// token problems; the runtime socket factory (createHawsSocket) rejects with
// 2 so haws stops reconnecting. A direct HaSocketAuthError (from
// createAuthenticatedHaSocket) is auth too. Walk the cause chain: haws wraps
// rejections.
function classifyConnectFailure(error: unknown): "auth" | "network" {
  let current: unknown = error;
  for (let depth = 0; depth < 5 && current !== undefined && current !== null; depth += 1) {
    if (current instanceof HaSocketAuthError) {
      return "auth";
    }
    const direct = typeof current === "number" ? current : undefined;
    const payload = unwrapRejectionPayload(current);
    const code =
      direct ?? (payload && typeof payload.code === "number" ? payload.code : undefined);
    if (code === 2 || code === 6) {
      return "auth";
    }
    current =
      current && typeof current === "object" && "cause" in current
        ? (current as { cause?: unknown }).cause
        : undefined;
  }
  return "network";
}

const HAWS_TRANSPORT_ERRORS: Record<number, string> = {
  1: "cannot connect to Home Assistant WebSocket",
  2: "invalid Home Assistant authentication",
  3: "Home Assistant WebSocket connection lost",
  4: "Home Assistant host required",
  5: "invalid HTTPS-to-HTTP WebSocket upgrade",
  6: "invalid authentication callback"
};

function describeTransportError(error: unknown): string {
  if (typeof error === "number" && HAWS_TRANSPORT_ERRORS[error] !== undefined) {
    return HAWS_TRANSPORT_ERRORS[error];
  }
  const payload = unwrapRejectionPayload(error);
  if (payload !== undefined && typeof payload.code === "number") {
    const mapped = HAWS_TRANSPORT_ERRORS[payload.code];
    if (mapped !== undefined) {
      return mapped;
    }
    if (typeof payload.message === "string" && payload.message.trim() !== "") {
      return payload.message;
    }
  }
  if (error instanceof Error && error.message) {
    return error.message;
  }
  return "WS request failed";
}
