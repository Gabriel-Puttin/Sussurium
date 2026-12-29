"use client";

import { useEffect, useState, useSyncExternalStore } from "react";

import { chatReducer, initialState, type ChatAction, type ChatState } from "@/src/chat/state";
import { SussuriumSocket } from "@/src/websocket/client";
import { validateText, type TextValidation } from "@/src/websocket/protocol";

export interface ChatController {
  getState(): ChatState;
  subscribe(listener: () => void): () => void;
  find(): void;
  cancel(): void;
  leave(): void;
  /** Validates and sends; returns the validation result. */
  send(text: string): TextValidation;
  backHome(): void;
  reconnect(): void;
  dismissError(): void;
  dispose(): void;
}

/**
 * Framework-agnostic glue between the socket and the reducer. The React hook
 * below is a thin adapter; integration tests drive this controller directly.
 */
export function createChatController(url: string): ChatController {
  let state = initialState;
  const listeners = new Set<() => void>();

  const dispatch = (action: ChatAction) => {
    const next = chatReducer(state, action);
    if (next === state) return;
    state = next;
    listeners.forEach((l) => l());
  };

  const socket = new SussuriumSocket(url, {
    onFrame: (frame) => dispatch({ type: "socket/frame", frame }),
    onStatus: (status) => dispatch({ type: "socket/status", status }),
  });
  socket.connect();

  return {
    getState: () => state,
    subscribe(listener) {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    find() {
      if (state.screen !== "home" || state.connection !== "open") return;
      if (socket.send("matchmaking.find")) dispatch({ type: "ui/find" });
    },
    cancel() {
      if (state.screen !== "searching") return;
      socket.send("matchmaking.cancel");
      dispatch({ type: "ui/cancel" });
    },
    leave() {
      if (state.screen !== "chat" || !state.roomId) return;
      socket.send("room.leave", { room_id: state.roomId });
    },
    send(text) {
      const result = validateText(text);
      if (result !== "ok" || state.screen !== "chat" || !state.roomId) return result;
      const requestId = socket.send("message.send", { room_id: state.roomId, text });
      if (requestId) dispatch({ type: "ui/send", requestId, text });
      return result;
    },
    backHome: () => dispatch({ type: "ui/back-home" }),
    reconnect() {
      if (state.connection !== "closed") return;
      socket.connect();
    },
    dismissError: () => dispatch({ type: "ui/dismiss-error" }),
    dispose: () => socket.close(),
  };
}

const WS_URL = process.env.NEXT_PUBLIC_WS_URL ?? "ws://localhost:8080/ws";

const noopSubscribe = () => () => {};

export function useChat(): { state: ChatState; chat: ChatController | null } {
  const [chat, setChat] = useState<ChatController | null>(null);

  useEffect(() => {
    const c = createChatController(WS_URL);
    setChat(c);
    return () => c.dispose();
  }, []);

  const state = useSyncExternalStore(
    chat ? chat.subscribe : noopSubscribe,
    () => (chat ? chat.getState() : initialState),
    () => initialState,
  );

  return { state, chat };
}
