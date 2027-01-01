"use client";

import {
  AppShell,
  Burger,
  Group,
  Title,
  ActionIcon,
  useMantineColorScheme,
  Text,
  Badge,
  Avatar,
  Stack,
  Divider,
  ScrollArea,
} from "@mantine/core";
import { useDisclosure } from "@mantine/hooks";
import { IconSun, IconMoon, IconLogout } from "@tabler/icons-react";
import { NavLinks } from "./nav-links";
import { VeleroLogo } from "./velero-logo";
import { ClusterSelector } from "./cluster-selector";
import { useWebSocket } from "@/hooks/use-ws";
import { useClusterAutoSelect } from "@/hooks/use-cluster-auto-select";
import { useAuthStore } from "@/lib/auth";
import { ApiError, logoutSession } from "@/lib/api";
import { notifications } from "@mantine/notifications";
import { useRouter, usePathname } from "next/navigation";
import { useClusterStore } from "@/lib/cluster";
import { useEffect } from "react";

function getInitials(name: string | null): string {
  if (!name) return "?";
  return name
    .split(/[.\-_@\s]/)
    .filter(Boolean)
    .slice(0, 2)
    .map((s) => s[0].toUpperCase())
    .join("");
}

const PUBLIC_PATHS = ["/login", "/auth/callback"];

export function DashboardShell({ children }: { children: React.ReactNode }) {
  const pathname = usePathname();
  if (PUBLIC_PATHS.includes(pathname)) {
    return <>{children}</>;
  }
  return <DashboardShellInner>{children}</DashboardShellInner>;
}

function DashboardShellInner({ children }: { children: React.ReactNode }) {
  const [opened, { toggle }] = useDisclosure();
  const { colorScheme, toggleColorScheme } = useMantineColorScheme();
  const { username, role, authMode, logout } = useAuthStore();
  const initialize = useClusterStore((state) => state.initialize);
  const router = useRouter();

  // Initialize cluster store from localStorage (run once on mount)
  useEffect(() => {
    initialize();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // Initialize WebSocket for real-time updates
  useWebSocket();

  // Auto-select a cluster if none is selected or if selected was deleted
  useClusterAutoSelect();

  const handleLogout = async () => {
    try {
      await logoutSession();
    } catch (err) {
      const status = err instanceof ApiError ? err.status : 0;
      if (status === 503) {
        // The server cleared the cookie and enforces the sign-out, but could
        // not save it yet (it retries). Sign out here and say so.
        notifications.show({
          color: "yellow",
          title: "Signed out on this device",
          message: "The server could not confirm the sign-out everywhere yet; it will retry.",
        });
      } else if (status !== 401) {
        // No answer from the server: the session may still be active.
        notifications.show({
          color: "red",
          title: "Sign-out not confirmed",
          message: "Could not reach the server, so your session may still be active. Try again.",
        });
        return;
      }
      // 401: the session was already gone.
    }
    logout();
    router.push("/login");
  };

  return (
    <AppShell
      header={{ height: 60 }}
      navbar={{
        width: 260,
        breakpoint: "sm",
        collapsed: { mobile: !opened },
      }}
      padding="lg"
    >
      <AppShell.Header>
        <Group h="100%" px="md" justify="space-between">
          <Group gap="sm">
            <Burger opened={opened} onClick={toggle} hiddenFrom="sm" size="sm" />
            <VeleroLogo size={32} />
            <Title order={3} fw={700}>
              Velero
            </Title>
          </Group>
          <Group gap="md">
            
            <ClusterSelector />
            {authMode && authMode !== "none" && (
              <>
                <Avatar
                  size="sm"
                  radius="xl"
                  color="indigo"
                  variant="filled"
                >
                  {getInitials(username)}
                </Avatar>
                <div>
                  <Text size="sm" fw={500} lh={1.2}>
                    {username}
                  </Text>
                  <Badge size="xs" variant="light" color="indigo">
                    {role}
                  </Badge>
                </div>
                <ActionIcon
                  onClick={handleLogout}
                  title="Logout"
                  color="gray"
                >
                  <IconLogout size={18} />
                </ActionIcon>
              </>
            )}
            <ActionIcon
              onClick={toggleColorScheme}
              size="lg"
              aria-label="Toggle color scheme"
              color="gray"
            >
              {colorScheme === "dark" ? <IconSun size={18} /> : <IconMoon size={18} />}
            </ActionIcon>
          </Group>
        </Group>
      </AppShell.Header>

      <AppShell.Navbar p="sm">
        <AppShell.Section>
          <Text size="xs" fw={700} c="dimmed" tt="uppercase" mb="xs" px="sm">
            Navigation
          </Text>
        </AppShell.Section>
        <AppShell.Section grow component={ScrollArea}>
          <Stack gap={4}>
            <NavLinks />
          </Stack>
        </AppShell.Section>
        {authMode && authMode !== "none" && (
          <AppShell.Section>
            <Divider my="sm" />
            <Group px="sm" pb="xs">
              <Avatar size="sm" radius="xl" color="indigo" variant="light">
                {getInitials(username)}
              </Avatar>
              <div style={{ flex: 1 }}>
                <Text size="xs" fw={500} truncate>
                  {username}
                </Text>
                <Text size="xs" c="dimmed" truncate>
                  {role}
                </Text>
              </div>
            </Group>
          </AppShell.Section>
        )}
      </AppShell.Navbar>

      <AppShell.Main>{children}</AppShell.Main>
    </AppShell>
  );
}
