"use client";

import { useEffect, useRef } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { Center, Loader, Text, Stack } from "@mantine/core";
import { useAuthStore, type Role } from "@/lib/auth";
import { getMe } from "@/lib/api";

export default function AuthCallbackPage() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const { setAuth } = useAuthStore();
  const handled = useRef(false);

  useEffect(() => {
    // Run once: clearing the URL below changes searchParams and would
    // otherwise re-trigger this effect without a token.
    if (handled.current) return;
    handled.current = true;

    // The backend puts the token in the URL fragment (never sent to servers or
    // logged by proxies). The query parameter is only a fallback for older
    // backends during a rolling upgrade.
    const hashToken = new URLSearchParams(window.location.hash.slice(1)).get("token");
    const token = hashToken || searchParams.get("token");

    // Remove the token from the address bar and browser history right away.
    window.history.replaceState(null, "", window.location.pathname);

    if (!token) {
      router.push("/login");
      return;
    }

    // Temporarily store token so getMe() can use it
    localStorage.setItem("velero_token", token);

    getMe()
      .then((user) => {
        setAuth(token, user.username, user.role as Role);
        router.push("/");
      })
      .catch(() => {
        localStorage.removeItem("velero_token");
        router.push("/login");
      });
  }, [searchParams, setAuth, router]);

  return (
    <Center h="100vh">
      <Stack align="center">
        <Loader size="lg" />
        <Text c="dimmed">Completing authentication...</Text>
      </Stack>
    </Center>
  );
}
