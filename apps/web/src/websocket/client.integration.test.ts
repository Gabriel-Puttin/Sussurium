// End-to-end: the real TypeScript client + reducer (via the chat controller)
// against the real Go gateway, built from backend/ and started on a free port.

import { execFileSync, spawn, type ChildProcess } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";

import { createChatController, type ChatController } from "@/hooks/useChat";
import type { ChatState } from "@/src/chat/state";
import { MAX_TEXT_BYTES } from "@/src/websocket/protocol";

const BACKEND_DIR = resolve(import.meta.dirname, "../../../../backend");

let binDir: string;
let binary: string;

interface Gateway {
  url: string;
  port: number;
  stop(): Promise<void>;
}

function freePort(): Promise<number> {
  return new Promise((ok, fail) => {
    const srv = createServer();
    srv.once("error", fail);
    srv.listen(0, "127.0.0.1", () => {
      const addr = srv.address();
      srv.close(() => (typeof addr === "object" && addr ? ok(addr.port) : fail(new Error("no port"))));
    });
  });
}

async function startGateway(port?: number): Promise<Gateway> {
  const p = port ?? (await freePort());
  const proc: ChildProcess = spawn(binary, [], {
    env: { ...process.env, SUSSURIUM_ADDR: `127.0.0.1:${p}`, SUSSURIUM_LOG_LEVEL: "error" },
    stdio: "ignore",
  });
  const exited = new Promise<void>((ok) => proc.once("exit", () => ok()));

  const deadline = Date.now() + 10_000;
  for (;;) {
    try {
      const res = await fetch(`http://127.0.0.1:${p}/healthz`);
      if (res.ok) break;
    } catch {
      // not up yet
    }
    if (Date.now() > deadline) throw new Error("gateway did not start");
    await new Promise((r) => setTimeout(r, 50));
  }

  return {
    url: `ws://127.0.0.1:${p}/ws`,
    port: p,
    async stop() {
      proc.kill("SIGTERM");
      await exited;
    },
  };
}

const controllers: ChatController[] = [];

function client(gw: Gateway): ChatController {
  const c = createChatController(gw.url);
  controllers.push(c);
  return c;
}

function waitFor(c: ChatController, pred: (s: ChatState) => boolean, label: string): Promise<ChatState> {
  return new Promise((ok, fail) => {
    const check = () => {
      const s = c.getState();
      if (pred(s)) {
        clearTimeout(timer);
        unsubscribe();
        ok(s);
        return true;
      }
      return false;
    };
    const timer = setTimeout(() => {
      unsubscribe();
      fail(new Error(`timed out waiting for: ${label} (state: ${JSON.stringify(c.getState())})`));
    }, 5_000);
    const unsubscribe = c.subscribe(check);
    check();
  });
}

const connected = (c: ChatController) => waitFor(c, (s) => s.connection === "open", "connected");
const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

async function pairUp(gw: Gateway) {
  const a = client(gw);
  const b = client(gw);
  await Promise.all([connected(a), connected(b)]);
  a.find();
  expect(a.getState().screen).toBe("searching");
  await sleep(50); // let a be queued first
  b.find();
  const [sa, sb] = await Promise.all([
    waitFor(a, (s) => s.screen === "chat", "a in chat"),
    waitFor(b, (s) => s.screen === "chat", "b in chat"),
  ]);
  expect(sa.roomId).toBeTruthy();
  expect(sa.roomId).toBe(sb.roomId);
  return { a, b, roomId: sa.roomId! };
}

let gw: Gateway;

beforeAll(async () => {
  binDir = mkdtempSync(join(tmpdir(), "sussurium-gw-"));
  binary = join(binDir, "gateway");
  execFileSync("go", ["build", "-o", binary, "./cmd/gateway"], { cwd: BACKEND_DIR, stdio: "inherit" });
  gw = await startGateway();
});

afterEach(() => {
  controllers.splice(0).forEach((c) => c.dispose());
});

afterAll(async () => {
  await gw?.stop();
  rmSync(binDir, { recursive: true, force: true });
});

describe("chat flow against the real gateway", () => {
  it("pairs two clients and exchanges messages", async () => {
    const { a, b } = await pairUp(gw);
    expect(a.getState().sessionId).not.toBe(b.getState().sessionId);

    expect(a.send("olá 👋")).toBe("ok");
    await waitFor(a, (s) => s.messages.some((m) => m.author === "me" && m.status === "sent"), "a's message acked");
    const sb = await waitFor(b, (s) => s.messages.some((m) => m.author === "partner"), "b received");
    expect(sb.messages.at(-1)?.text).toBe("olá 👋");

    b.send("oi!");
    const sa = await waitFor(a, (s) => s.messages.some((m) => m.author === "partner"), "a received");
    expect(sa.messages.filter((m) => m.author === "partner").map((m) => m.text)).toEqual(["oi!"]);
  });

  it("cancelling a search goes home and the client is not matched afterwards", async () => {
    const a = client(gw);
    await connected(a);
    a.find();
    await sleep(50);
    a.cancel();
    expect(a.getState().screen).toBe("home");

    await sleep(50);
    const b = client(gw);
    await connected(b);
    b.find();
    await sleep(300);
    expect(a.getState().screen).toBe("home");
    expect(b.getState().screen).toBe("searching");
    b.cancel();
  });

  it("partner leaving ends the chat; back home allows a new conversation", async () => {
    const { a, b, roomId } = await pairUp(gw);

    b.leave();
    const sa = await waitFor(a, (s) => s.screen === "ended", "a ended");
    expect(sa.endReason).toBe("partner_left");
    const sb = await waitFor(b, (s) => s.screen === "ended", "b ended");
    expect(sb.endReason).toBe("you_left");
    expect(sa.messages.length).toBeGreaterThan(0); // conversation stays visible

    a.backHome();
    b.backHome();
    expect(a.getState()).toMatchObject({ screen: "home", messages: [], roomId: null });

    a.find();
    await sleep(50);
    b.find();
    const again = await waitFor(a, (s) => s.screen === "chat", "a in new chat");
    expect(again.roomId).not.toBe(roomId);
  });

  it("partner disconnecting ends the chat with partner_disconnected", async () => {
    const { a, b } = await pairUp(gw);
    b.dispose();
    const sa = await waitFor(a, (s) => s.screen === "ended", "a ended");
    expect(sa.endReason).toBe("partner_disconnected");
  });

  it("invalid text is blocked locally and server rejections mark messages as failed", async () => {
    const { a, b } = await pairUp(gw);

    expect(a.send("   \n ")).toBe("empty");
    expect(a.send("é".repeat(MAX_TEXT_BYTES / 2 + 1))).toBe("too_long"); // 2 bytes per char
    expect(a.getState().messages.filter((m) => m.author === "me")).toHaveLength(0);

    // Exceed the per-connection burst (20 events): the gateway answers
    // rate_limited without request_id; the client must not leave them pending.
    for (let i = 0; i < 30; i++) a.send(`flood ${i}`);
    const sa = await waitFor(
      a,
      (s) => s.messages.filter((m) => m.author === "me").every((m) => m.status !== "sending"),
      "all own messages settled",
    );
    expect(sa.error).toBe("rate_limited");
    expect(sa.messages.some((m) => m.status === "failed")).toBe(true);
    expect(sa.messages.some((m) => m.author === "me" && m.status === "sent")).toBe(true);

    await sleep(100);
    const partnerTexts = b.getState().messages.filter((m) => m.author === "partner");
    expect(partnerTexts.length).toBe(sa.messages.filter((m) => m.author === "me" && m.status === "sent").length);
  });

  it("losing the gateway ends the chat; reconnecting creates a new session", async () => {
    const own = await startGateway();
    const { a } = await pairUp(own);
    const firstSession = a.getState().sessionId;

    await own.stop();
    const lost = await waitFor(a, (s) => s.connection === "closed", "a disconnected");
    expect(lost).toMatchObject({ screen: "ended", endReason: "connection_lost" });

    a.backHome();
    a.find(); // disabled while disconnected
    expect(a.getState().screen).toBe("home");

    const restarted = await startGateway(own.port);
    try {
      a.reconnect();
      const s = await connected(a);
      expect(s.sessionId).toBeTruthy();
      expect(s.sessionId).not.toBe(firstSession);
    } finally {
      a.dispose();
      await restarted.stop();
    }
  });
});
