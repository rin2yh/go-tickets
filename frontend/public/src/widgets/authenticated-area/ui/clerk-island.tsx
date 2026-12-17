import { useEffect, useState } from "react";
import { ClerkProvider } from "@clerk/react";
import { useQuery } from "@tanstack/react-query";
import { clerkKeyQueryOptions } from "../../../shared/lib/auth";
import { QueryProvider } from "../../../shared/lib/query";
import { Alert } from "@go-tickets/ui/components/alert";
import { Card, CardContent } from "@go-tickets/ui/components/card";
import { AuthenticatedContent } from "./authenticated-content";

export function ClerkIsland() {
  return (
    <QueryProvider>
      <ClerkIslandContent />
    </QueryProvider>
  );
}

function ClerkIslandContent() {
  const route = useAuthenticatedRoute();
  const { data: key, error } = useQuery(clerkKeyQueryOptions());

  if (error) return route ? <Alert variant="destructive">{error.message}</Alert> : null;
  if (!key && route)
    return (
      <Card>
        <CardContent>
          <p aria-live="polite">認証を読み込んでいます…</p>
        </CardContent>
      </Card>
    );
  if (!key) return null;

  return (
    <ClerkProvider publishableKey={key}>
      <AuthenticatedContent route={route} />
    </ClerkProvider>
  );
}

export type AuthenticatedRoute = { mode: "tickets" } | { mode: "event"; eventId: number } | null;

function authenticatedRoute(pathname: string): AuthenticatedRoute {
  if (pathname === "/tickets") return { mode: "tickets" };
  const eventId = pathname.match(/^\/events\/(\d+)\/?$/)?.[1];
  return eventId ? { mode: "event", eventId: Number(eventId) } : null;
}

function useAuthenticatedRoute() {
  const [pathname, setPathname] = useState("");

  useEffect(() => {
    const updatePathname = () => setPathname(window.location.pathname);
    updatePathname();
    document.addEventListener("astro:page-load", updatePathname);
    return () => document.removeEventListener("astro:page-load", updatePathname);
  }, []);

  return authenticatedRoute(pathname);
}
