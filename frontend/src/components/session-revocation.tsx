"use client";

import { useState } from "react";
import {
  Alert,
  Button,
  Group,
  Modal,
  Paper,
  SegmentedControl,
  Stack,
  Text,
  TextInput,
} from "@mantine/core";
import { notifications } from "@mantine/notifications";
import { IconLogout, IconShieldLock } from "@tabler/icons-react";
import { getMe, revokeSessions, type RevokeSessionsTarget } from "@/lib/api";
import { useAuthStore } from "@/lib/auth";
import { classifyRevocationError, userRevocationTarget, type RevokeBy } from "@/lib/session-admin";

const PROPAGATION =
  "Other replicas apply it within 15 seconds, and open live-update connections close within 5 seconds after that.";

// Admin panel to sign out every session of one user, or of everyone. It only
// makes sense with sign-in enabled (basic or OIDC).
export function SessionRevocation() {
  const authMode = useAuthStore((s) => s.authMode);
  const [by, setBy] = useState<RevokeBy>("username");
  const [value, setValue] = useState("");
  const [busy, setBusy] = useState<"user" | "all" | null>(null);
  const [confirmAll, setConfirmAll] = useState(false);

  if (authMode !== "basic" && authMode !== "oidc") return null;

  const run = async (target: RevokeSessionsTarget, kind: "user" | "all", what: string) => {
    if (busy !== null) return;
    setBusy(kind);
    try {
      await revokeSessions(target);
      notifications.show({ color: "green", title: "Sessions signed out", message: `${what}. ${PROPAGATION}` });
      if (kind === "user") setValue("");
    } catch (err) {
      if (classifyRevocationError(err) === "pending") {
        notifications.show({
          color: "yellow",
          title: "Signed out on this server only, for now",
          message: `${what} on the server that answered. It could not save the change yet and keeps retrying; until then other replicas may still accept those sessions.`,
        });
      } else {
        notifications.show({
          color: "red",
          title: "Sign-out not confirmed",
          message: err instanceof Error ? err.message : "The server did not confirm the sign-out. Try again.",
        });
        return;
      }
    } finally {
      setBusy(null);
      setConfirmAll(false);
    }
    // Older backends may not signal self-revocation in the response.
    if (useAuthStore.getState().isAuthenticated) await getMe().catch(() => {});
  };

  const trimmed = value.trim();
  const submitUser = () => {
    const target = userRevocationTarget(by, value);
    if (!target) return;
    run(target, "user", `Every session of ${by === "subject" ? "subject" : "user"} "${trimmed}" was signed out`);
  };

  return (
    <Paper p="md">
      <Group gap="xs" mb="xs">
        <IconShieldLock size={20} />
        <Text fw={600}>Sessions</Text>
      </Group>
      <Text size="sm" c="dimmed" mb="md">
        Sign out every current session of a user, for example after a lost laptop or a role change. They can sign in
        again unless you also remove their access. {PROPAGATION}
      </Text>

      <Stack gap="xs">
        <SegmentedControl
          w="fit-content"
          disabled={busy !== null}
          size="xs"
          value={by}
          onChange={(v) => setBy(v as RevokeBy)}
          data={[
            { label: "Username", value: "username" },
            { label: "Subject", value: "subject" },
          ]}
        />
        <Group align="flex-end" gap="sm">
          <TextInput
            style={{ flex: 1, maxWidth: 420 }}
            disabled={busy !== null}
            label={by === "subject" ? "Subject" : "Username"}
            description={
              by === "subject"
                ? authMode === "oidc"
                  ? "The identity provider's issuer#subject, exactly (shown in the sign-in log). Targets one identity."
                  : "With basic auth this is the username."
                : authMode === "oidc"
                  ? "The display name. Names can repeat, so this may sign out more than one person."
                  : undefined
            }
            placeholder={by === "subject" && authMode === "oidc" ? "https://idp.example.com#1234" : "jane.doe"}
            value={value}
            onChange={(e) => setValue(e.currentTarget.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter") submitUser();
            }}
          />
          <Button
            leftSection={<IconLogout size={16} />}
            onClick={submitUser}
            disabled={!trimmed || busy !== null}
            loading={busy === "user"}
          >
            Sign out user
          </Button>
        </Group>
      </Stack>

      <Group justify="space-between" mt="lg" pt="md" style={{ borderTop: "1px solid var(--mantine-color-default-border)" }}>
        <div>
          <Text size="sm" fw={500}>
            Sign out everyone
          </Text>
          <Text size="xs" c="dimmed">
            Ends every current session, including yours.
          </Text>
        </div>
        <Button color="red" variant="light" onClick={() => setConfirmAll(true)} disabled={busy !== null}>
          Sign out everyone
        </Button>
      </Group>

      <Modal
        opened={confirmAll}
        onClose={() => { if (busy === null) setConfirmAll(false); }}
        title="Sign out everyone?"
        centered
      >
        <Stack>
          <Text size="sm">
            Every current session ends, including yours, and everyone has to sign in again. Scripts using API tokens
            need new tokens.
          </Text>
          <Alert color="yellow" variant="light">
            {PROPAGATION}
          </Alert>
          <Group justify="flex-end">
            <Button variant="default" onClick={() => setConfirmAll(false)} disabled={busy === "all"}>
              Cancel
            </Button>
            <Button
              color="red"
              loading={busy === "all"}
              onClick={() => run({ all: true }, "all", "Every session was signed out")}
            >
              Sign out everyone
            </Button>
          </Group>
        </Stack>
      </Modal>
    </Paper>
  );
}
