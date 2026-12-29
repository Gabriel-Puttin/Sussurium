import {
  PROTOCOL_VERSION,
  parseServerFrame,
  type ClientEventName,
  type ClientEvents,
  type ServerFrame,
} from "./protocol";

export type SocketStatus = "connecting" | "open" | "closed";

export interface SocketListeners {
  onFrame: (frame: ServerFrame) => void;
  onStatus: (status: SocketStatus) => void;
}

/**
 * Thin wrapper over the browser WebSocket: versioned envelopes, request IDs
 * and status notifications. It never retries on its own; reconnecting is an
 * explicit user action because each connection is a new ephemeral session.
 */
export class SussuriumSocket {
  private ws: WebSocket | null = null;

  constructor(
    private readonly url: string,
    private readonly listeners: SocketListeners,
  ) {}

  connect(): void {
    if (this.ws && this.ws.readyState <= WebSocket.OPEN) return;

    this.listeners.onStatus("connecting");
    const ws = new WebSocket(this.url);
    this.ws = ws;

    // session.ready (not the socket "open" event) marks the session as usable.
    ws.addEventListener("message", (ev) => {
      if (this.ws !== ws) return;
      const frame = parseServerFrame(ev.data);
      if (!frame) return;
      // Deliver the frame first so the session ID is known when "open" fires.
      this.listeners.onFrame(frame);
      if (frame.event === "session.ready") this.listeners.onStatus("open");
    });
    ws.addEventListener("close", () => {
      if (this.ws !== ws) return;
      this.ws = null;
      this.listeners.onStatus("closed");
    });
  }

  /** Sends an event and returns its request_id, or null if not connected. */
  send<E extends ClientEventName>(event: E, payload?: ClientEvents[E]): string | null {
    const ws = this.ws;
    if (!ws || ws.readyState !== WebSocket.OPEN) return null;

    const requestId = crypto.randomUUID();
    ws.send(
      JSON.stringify({
        event,
        version: PROTOCOL_VERSION,
        request_id: requestId,
        ...(payload ? { payload } : {}),
      }),
    );
    return requestId;
  }

  close(): void {
    const ws = this.ws;
    this.ws = null;
    ws?.close(1000);
  }
}
