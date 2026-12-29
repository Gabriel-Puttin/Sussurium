import type { CloseReason, ErrorCode, ServerFrame } from "@/src/websocket/protocol";
import type { SocketStatus } from "@/src/websocket/client";

export type Screen = "home" | "searching" | "chat" | "ended";

export type EndReason = CloseReason | "connection_lost";

export interface ChatMessage {
  /** request_id while sending, then the server message_id. */
  id: string;
  author: "me" | "partner" | "system";
  text: string;
  status: "sending" | "sent" | "failed";
}

export interface ChatState {
  connection: SocketStatus;
  sessionId: string | null;
  screen: Screen;
  roomId: string | null;
  messages: ChatMessage[];
  endReason: EndReason | null;
  /** Last error to show to the user, if any. */
  error: ErrorCode | null;
}

export const initialState: ChatState = {
  connection: "connecting",
  sessionId: null,
  screen: "home",
  roomId: null,
  messages: [],
  endReason: null,
  error: null,
};

export type ChatAction =
  | { type: "socket/status"; status: SocketStatus }
  | { type: "socket/frame"; frame: ServerFrame }
  | { type: "ui/find" }
  | { type: "ui/cancel" }
  | { type: "ui/send"; requestId: string; text: string }
  | { type: "ui/back-home" }
  | { type: "ui/dismiss-error" };

export const JOINED_MESSAGE = "Um anônimo entrou na conversa.";

export function chatReducer(state: ChatState, action: ChatAction): ChatState {
  switch (action.type) {
    case "socket/status":
      return onStatus(state, action.status);
    case "socket/frame":
      return onFrame(state, action.frame);

    case "ui/find":
      if (state.screen !== "home" || state.connection !== "open") return state;
      return { ...state, screen: "searching", error: null };

    case "ui/cancel":
      // Optimistic: if a match races the cancel, matchmaking.found still
      // moves the user into the room (the server already created it).
      if (state.screen !== "searching") return state;
      return { ...state, screen: "home" };

    case "ui/send":
      if (state.screen !== "chat") return state;
      return {
        ...state,
        error: null,
        messages: [
          ...state.messages,
          { id: action.requestId, author: "me", text: action.text, status: "sending" },
        ],
      };

    case "ui/back-home":
      if (state.screen !== "ended") return state;
      return { ...state, screen: "home", roomId: null, messages: [], endReason: null };

    case "ui/dismiss-error":
      return { ...state, error: null };
  }
}

function onStatus(state: ChatState, status: SocketStatus): ChatState {
  if (status !== "closed") return { ...state, connection: status };

  const base = { ...state, connection: status, sessionId: null } satisfies ChatState;
  switch (state.screen) {
    case "chat":
      return { ...base, screen: "ended", endReason: "connection_lost" };
    case "searching":
      return { ...base, screen: "home" };
    default:
      return base;
  }
}

function onFrame(state: ChatState, frame: ServerFrame): ChatState {
  switch (frame.event) {
    case "session.ready":
      return { ...state, connection: "open", sessionId: frame.payload.session_id };

    case "matchmaking.found":
      if (state.screen === "chat") return state;
      return {
        ...state,
        screen: "chat",
        roomId: frame.payload.room_id,
        endReason: null,
        error: null,
        messages: [
          { id: `joined-${frame.payload.room_id}`, author: "system", text: JOINED_MESSAGE, status: "sent" },
        ],
      };

    case "room.closed":
      // Events for rooms that are no longer active are ignored.
      if (state.screen !== "chat" || frame.payload.room_id !== state.roomId) return state;
      return { ...state, screen: "ended", endReason: frame.payload.reason };

    case "message.received":
      if (state.screen !== "chat" || frame.payload.room_id !== state.roomId) return state;
      if (state.messages.some((m) => m.id === frame.payload.message_id)) return state;
      return {
        ...state,
        messages: [
          ...state.messages,
          { id: frame.payload.message_id, author: "partner", text: frame.payload.text, status: "sent" },
        ],
      };

    case "message.sent":
      return updateMine(state, frame.request_id, (m) => ({
        ...m,
        id: frame.payload.message_id,
        status: "sent",
      }));

    case "error": {
      // rate_limited is sent before the envelope is parsed, so it carries no
      // request_id. The gateway handles events in order, so the rejected one
      // is the oldest message still pending.
      const requestId =
        frame.request_id ??
        (frame.payload.code === "rate_limited"
          ? state.messages.find((m) => m.author === "me" && m.status === "sending")?.id
          : undefined);
      const withFailed = updateMine(state, requestId, (m) => ({ ...m, status: "failed" }));
      // A search that the server rejected because we are already queued is
      // harmless; anything else is surfaced.
      if (frame.payload.code === "already_in_queue") return withFailed;
      return { ...withFailed, error: frame.payload.code };
    }

    case "matchmaking.queued":
    case "matchmaking.cancelled":
    case "connection.pong":
      return state;
  }
}

function updateMine(
  state: ChatState,
  requestId: string | undefined,
  fn: (m: ChatMessage) => ChatMessage,
): ChatState {
  if (!requestId) return state;
  const i = state.messages.findIndex((m) => m.author === "me" && m.id === requestId);
  if (i < 0) return state;
  const messages = state.messages.slice();
  messages[i] = fn(messages[i]!);
  return { ...state, messages };
}
