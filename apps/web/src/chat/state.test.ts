import { describe, expect, it } from "vitest";

import type { ServerFrame } from "@/src/websocket/protocol";

import { chatReducer, initialState, type ChatAction, type ChatState } from "./state";

const frame = (f: Omit<ServerFrame, "version">): ChatAction =>
  ({ type: "socket/frame", frame: { version: 1, ...f } as ServerFrame });

function run(...actions: ChatAction[]): ChatState {
  return actions.reduce(chatReducer, initialState);
}

const ready = frame({ event: "session.ready", payload: { session_id: "S1" } });
const found = (room = "R1") => frame({ event: "matchmaking.found", payload: { room_id: room } });

describe("chatReducer", () => {
  it("goes home → searching → chat when matched", () => {
    const s = run(ready, { type: "ui/find" }, found());
    expect(s.screen).toBe("chat");
    expect(s.roomId).toBe("R1");
    expect(s.messages[0]?.author).toBe("system");
  });

  it("does not search while disconnected", () => {
    expect(run({ type: "ui/find" }).screen).toBe("home");
  });

  it("enters the room even if found races a cancel", () => {
    const s = run(ready, { type: "ui/find" }, { type: "ui/cancel" }, found());
    expect(s.screen).toBe("chat");
  });

  it("ignores messages and closes for rooms that are not active", () => {
    const inChat = run(ready, { type: "ui/find" }, found("R1"));
    const stale = [
      frame({ event: "message.received", payload: { room_id: "OLD", message_id: "m", text: "x", sent_at: "" } }),
      frame({ event: "room.closed", payload: { room_id: "OLD", reason: "partner_left" } }),
    ].reduce(chatReducer, inChat);
    expect(stale).toBe(inChat);

    const ended = chatReducer(inChat, frame({ event: "room.closed", payload: { room_id: "R1", reason: "partner_left" } }));
    const late = chatReducer(
      ended,
      frame({ event: "message.received", payload: { room_id: "R1", message_id: "m", text: "late", sent_at: "" } }),
    );
    expect(late).toBe(ended);
    expect(ended.endReason).toBe("partner_left");
  });

  it("tracks own messages from sending to sent or failed", () => {
    let s = run(ready, { type: "ui/find" }, found(), { type: "ui/send", requestId: "q1", text: "oi" });
    expect(s.messages.at(-1)).toMatchObject({ id: "q1", status: "sending" });

    s = chatReducer(s, frame({ event: "message.sent", request_id: "q1", payload: { room_id: "R1", message_id: "M1", sent_at: "" } }));
    expect(s.messages.at(-1)).toMatchObject({ id: "M1", status: "sent" });

    s = chatReducer(s, { type: "ui/send", requestId: "q2", text: "again" });
    s = chatReducer(s, frame({ event: "error", payload: { code: "rate_limited", message: "" } }));
    expect(s.messages.at(-1)).toMatchObject({ id: "q2", status: "failed" });
    expect(s.error).toBe("rate_limited");
  });

  it("ends the chat when the connection drops and goes back home on request", () => {
    let s = run(ready, { type: "ui/find" }, found(), { type: "socket/status", status: "closed" });
    expect(s).toMatchObject({ screen: "ended", endReason: "connection_lost", sessionId: null });

    s = chatReducer(s, { type: "ui/back-home" });
    expect(s).toMatchObject({ screen: "home", roomId: null, messages: [], endReason: null });
  });

  it("drops a search back to home when the connection drops", () => {
    const s = run(ready, { type: "ui/find" }, { type: "socket/status", status: "closed" });
    expect(s.screen).toBe("home");
  });
});
