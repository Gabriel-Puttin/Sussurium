import { NextResponse, type NextRequest } from "next/server";

const DEFAULT_WS_URL = "ws://localhost:8080/ws";

// The realtime gateway is the only place the page may connect to besides
// itself.
function gatewayURL(): URL {
  try {
    return new URL(process.env.NEXT_PUBLIC_WS_URL ?? DEFAULT_WS_URL);
  } catch {
    return new URL(DEFAULT_WS_URL);
  }
}

export function proxy(request: NextRequest) {
  const nonce = Buffer.from(crypto.randomUUID()).toString("base64");
  const isDev = process.env.NODE_ENV === "development";
  const gateway = gatewayURL();

  const directives = [
    "default-src 'self'",
    // React needs eval only in development for debugging information.
    `script-src 'self' 'nonce-${nonce}' 'strict-dynamic'${isDev ? " 'unsafe-eval'" : ""}`,
    `style-src 'self' 'nonce-${nonce}'`,
    "img-src 'self' blob: data:",
    "font-src 'self'",
    `connect-src 'self' ${gateway.origin}`,
    "object-src 'none'",
    "base-uri 'self'",
    "form-action 'self'",
    "frame-ancestors 'none'",
  ];
  // Only when the gateway is already wss: upgrading a plain ws:// gateway
  // (local dev or `next start` on localhost) would break the connection.
  if (gateway.protocol === "wss:") directives.push("upgrade-insecure-requests");

  const csp = directives.join("; ");

  const requestHeaders = new Headers(request.headers);
  requestHeaders.set("x-nonce", nonce);
  requestHeaders.set("Content-Security-Policy", csp);

  const response = NextResponse.next({ request: { headers: requestHeaders } });
  response.headers.set("Content-Security-Policy", csp);
  return response;
}

export const config = {
  matcher: [
    {
      source: "/((?!_next/static|_next/image|favicon.ico).*)",
      missing: [
        { type: "header", key: "next-router-prefetch" },
        { type: "header", key: "purpose", value: "prefetch" },
      ],
    },
  ],
};
