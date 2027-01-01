"use client";

import { useEffect, useState } from "react";
import { useRouter, usePathname } from "next/navigation";
import { Center, Loader } from "@mantine/core";
import { useAuthStore, type AuthMode, type Role } from "@/lib/auth";
import { getAuthConfig, getMe } from "@/lib/api";

const PUBLIC_PATHS = ["/login", "/auth/callback"];

export function AuthGuard({ children }: { children: React.ReactNode }) {
  const router = useRouter();
  const pathname = usePathname();
  const { isAuthenticated, authMode, setAuthMode, setAuth, initialize } =
    useAuthStore();
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    initialize();

    getAuthConfig()
      .then(async (config) => {
        const mode = config.mode as AuthMode;
        setAuthMode(mode);
        if (mode === "none") {
          setAuth("anonymous", "admin");
          return;
        }
        // The session is an HttpOnly cookie: ask the backend who we are.
        // On the login and callback pages a missing session is expected.
        if (PUBLIC_PATHS.includes(pathname)) return;
        try {
          const me = await getMe();
          setAuth(me.username, me.role as Role, me.csrfToken);
        } catch {
          // not signed in: the redirect below sends the user to /login
        }
      })
      .catch(() => {
        setAuthMode("none");
        setAuth("anonymous", "admin");
      })
      .finally(() => setLoading(false));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    if (loading) return;
    if (authMode === "none") return;
    if (!isAuthenticated && !PUBLIC_PATHS.includes(pathname)) {
      router.push("/login");
    }
  }, [loading, isAuthenticated, authMode, pathname, router]);

  if (loading) {
    return (
      <Center h="100vh">
        <Loader size="lg" />
      </Center>
    );
  }

  if (
    authMode !== "none" &&
    !isAuthenticated &&
    !PUBLIC_PATHS.includes(pathname)
  ) {
    return (
      <Center h="100vh">
        <Loader size="lg" />
      </Center>
    );
  }

  return <>{children}</>;
}
