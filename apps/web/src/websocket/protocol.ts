// Types of the Sussurium WebSocket protocol v1.
// Source of truth: docs/architecture/websocket-protocol.md

export const PROTOCOL_VERSION = 1;

/** Maximum message text size accepted by the gateway, in UTF-8 bytes. */
export const MAX_TEXT_BYTES = 4096;

export type CloseReason = "you_left" | "partner_left" | "partner_disconnected";

export type ErrorCode =
  | "invalid_envelope"
  | "unsupported_version"
  | "unknown_event"
  | "invalid_payload"
  | "rate_limited"
  | "already_in_queue"
  | "already_in_room"
  | "room_not_found"
  | "not_participant"
  | "empty_message"
  | "message_too_long"
  | "internal_error";

/** Client -> server events and their payloads. */
export interface ClientEvents {
  "matchmaking.find": Record<string, never>;
  "matchmaking.cancel": Record<string, never>;
  "room.leave": { room_id: string };
  "message.send": { room_id: string; text: string };
  "connection.ping": Record<string, never>;
}

export type ClientEventName = keyof ClientEvents;

interface Frame<E extends string, P> {
  event: E;
  version: number;
  request_id?: string;
  payload: P;
}

/** Server -> client frames. */
export type ServerFrame =
  | Frame<"session.ready", { session_id: string }>
  | Frame<"matchmaking.queued", Record<string, never>>
  | Frame<"matchmaking.cancelled", { was_queued: boolean }>
  | Frame<"matchmaking.found", { room_id: string }>
  | Frame<"room.closed", { room_id: string; reason: CloseReason }>
  | Frame<"message.sent", { room_id: string; message_id: string; sent_at: string }>
  | Frame<
      "message.received",
      { room_id: string; message_id: string; text: string; sent_at: string }
    >
  | Frame<"connection.pong", { server_time: string }>
  | Frame<"error", { code: ErrorCode; message: string }>;

const SERVER_EVENTS = new Set<string>([
  "session.ready",
  "matchmaking.queued",
  "matchmaking.cancelled",
  "matchmaking.found",
  "room.closed",
  "message.sent",
  "message.received",
  "connection.pong",
  "error",
]);

/**
 * Parses a raw frame. Returns null for anything that is not a well-formed
 * v1 server frame, so callers never act on unexpected input.
 */
export function parseServerFrame(raw: unknown): ServerFrame | null {
  if (typeof raw !== "string") return null;
  let data: unknown;
  try {
    data = JSON.parse(raw);
  } catch {
    return null;
  }
  if (typeof data !== "object" || data === null) return null;
  const f = data as Record<string, unknown>;
  if (typeof f.event !== "string" || !SERVER_EVENTS.has(f.event)) return null;
  if (f.version !== PROTOCOL_VERSION) return null;
  if (typeof f.payload !== "object" || f.payload === null) return null;
  return data as ServerFrame;
}

export type TextValidation = "ok" | "empty" | "too_long";

const encoder = new TextEncoder();

/** Mirrors the gateway's text rules so obvious errors never hit the wire. */
export function validateText(text: string): TextValidation {
  if (text.trim() === "") return "empty";
  if (encoder.encode(text).length > MAX_TEXT_BYTES) return "too_long";
  return "ok";
}

export function textByteLength(text: string): number {
  return encoder.encode(text).length;
}
