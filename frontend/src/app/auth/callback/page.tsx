"use client";

import { useEffect, useRef } from "react";
import { useRouter } from "next/navigation";
import { Center, Loader, Text, Stack } from "@mantine/core";
import { useAuthStore, type Role } from "@/lib/auth";
import { getMe } from "@/lib/api";

export default function AuthCallbackPage() {
  const router = useRouter();
  const { setAuth } = useAuthStore();
  const handled = useRef(false);

  useEffect(() => {
    if (handled.current) return;
    handled.current = true;

    // The backend set the HttpOnly session cookie before redirecting here;
    // nothing sensitive is in the URL. Load the user and CSRF token.
    getMe()
      .then((user) => {
        setAuth(user.username, user.role as Role, user.csrfToken);
        router.replace("/");
      })
      .catch(() => router.replace("/login"));
  }, [setAuth, router]);

  return (
    <Center h="100vh">
      <Stack align="center">
        <Loader size="lg" />
        <Text c="dimmed">Completing authentication...</Text>
      </Stack>
    </Center>
  );
}
