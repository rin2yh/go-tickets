import { ClerkProvider } from "@clerk/react";
import { useQuery } from "@tanstack/react-query";
import { createContext, useContext, type ReactNode } from "react";
import { clerkKeyQueryOptions } from "./clerk-key";

export type AuthProviderStatus = "loading" | "error" | "ready";

const AuthProviderStatusContext = createContext<AuthProviderStatus>("loading");

// React Island ごとに Clerk の Context を用意する。Clerk 本体はページ内で共有される。
export function AuthProvider({ children }: { children: ReactNode }) {
  const { data: key, isError } = useQuery(clerkKeyQueryOptions());

  if (!key)
    return (
      <AuthProviderStatusContext.Provider value={isError ? "error" : "loading"}>
        {children}
      </AuthProviderStatusContext.Provider>
    );

  return (
    <ClerkProvider publishableKey={key}>
      <AuthProviderStatusContext.Provider value="ready">
        {children}
      </AuthProviderStatusContext.Provider>
    </ClerkProvider>
  );
}

export function useAuthProviderStatus() {
  return useContext(AuthProviderStatusContext);
}
