"use client";

import { ChatScreen } from "@/components/ChatScreen";
import { ConnectionBanner } from "@/components/ConnectionBanner";
import { HomeScreen } from "@/components/HomeScreen";
import { SearchingScreen } from "@/components/SearchingScreen";
import { useChat } from "@/hooks/useChat";

// The four screens are states of a single page, not routes: the WebSocket
// connection (and its ephemeral session) must survive screen changes.
export default function Page() {
  const { state, chat } = useChat();

  return (
    <>
      <ConnectionBanner
        status={state.connection}
        onReconnect={() => chat?.reconnect()}
      />
      {state.screen === "home" && (
        <HomeScreen connected={state.connection === "open"} onFind={() => chat?.find()} />
      )}
      {state.screen === "searching" && <SearchingScreen onCancel={() => chat?.cancel()} />}
      {(state.screen === "chat" || state.screen === "ended") && (
        <ChatScreen
          state={state}
          onSend={(text) => chat?.send(text) ?? "ok"}
          onLeave={() => chat?.leave()}
          onBackHome={() => chat?.backHome()}
          onDismissError={() => chat?.dismissError()}
        />
      )}
    </>
  );
}
