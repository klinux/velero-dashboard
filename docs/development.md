# Development

## Prerequisites

- **Go** 1.26+
- **Node.js** 22+
- **kubectl** configured with access to a cluster running Velero
- **air** (optional, for backend hot-reload): `go install github.com/air-verse/air@latest`

## Running locally

```bash
cd velero-dashboard

# Start everything (backend + frontend with hot-reload)
./dev.sh all

# Or start individually
./dev.sh backend    # Go API on :8080
./dev.sh frontend   # Next.js on :3001

# Check status
./dev.sh status

# Stop everything
./dev.sh stop
```

The backend reads your local `~/.kube/config` and connects to the current context. Make sure Velero is installed in the target cluster.

## Testing

### Run All Tests

```bash
./dev.sh test
```

### Backend Tests (Go)

```bash
cd backend
go test ./... -v
```

**43 tests** covering:
- CRUD operations for Backups, Restores, Schedules
- Dashboard stats aggregation
- Backup deletion via DeleteBackupRequest CRD
- Schedule pause/resume toggle
- BackupStorageLocation listing
- CRD parsers (unstructured → typed DTOs)
- Auth: JWT generation/validation, role hierarchy, user parsing, OIDC group extraction
- SQLite cluster store: CRUD, encryption, defaults, key generation
- Token-to-kubeconfig conversion (basic, CA cert, insecure TLS)
- Cluster types: ToSummary conversion

Tests use `k8s.io/client-go/dynamic/fake` — no real cluster needed.

### Frontend Tests (Vitest)

```bash
cd frontend
npm run test:run       # Single run
npm run test           # Watch mode
npm run test:coverage  # With coverage report
```

**58 tests** covering:
- API client (fetch wrapper, error handling)
- Utility functions (date formatting, duration, time ago)
- Phase color mapping (11 Velero phases → badge colors)
- Table search hook (filtering, pagination, case-insensitive search)
- Cluster store (Zustand state management, localStorage persistence)
- Cluster API (CRUD operations, token auth, error handling)

### Writing Tests

**Backend:** Add tests in `*_test.go` files next to the code. Use `newTestClient()` from `velero_test.go` for a pre-configured fake K8s client:

```go
func TestMyFeature(t *testing.T) {
    client := newTestClient(t,
        makeBackup("b1", "Completed", 0, 0),
    )
    // test with client...
}
```

**Frontend:** Add tests in `src/__tests__/`. Use `vitest` + `@testing-library/react`:

```typescript
import { describe, it, expect } from "vitest";
import { myFunction } from "@/lib/utils";

describe("myFunction", () => {
  it("does something", () => {
    expect(myFunction("input")).toBe("expected");
  });
});
```
