package handler

import (
	"errors"

	"github.com/gofiber/fiber/v2"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
)

// apiError turns an error from a cluster operation into a client response
// without leaking internal details (API server URLs, service account names,
// storage errors, stack of wrapped messages). The full error is logged by the
// caller; the client gets a status code and a short message.
//
// Kubernetes API errors keep their meaning: not found -> 404, conflicts ->
// 409, validation failures -> 400 with the API server's validation message
// (needed to fix the request, and it only describes the submitted object).
func apiError(c *fiber.Ctx, err error, msg string) error {
	switch {
	case apierrors.IsNotFound(err):
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": msg + ": not found"})
	case apierrors.IsAlreadyExists(err):
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": msg + ": already exists"})
	case apierrors.IsConflict(err):
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": msg + ": the resource was modified, please retry"})
	case apierrors.IsInvalid(err), apierrors.IsBadRequest(err):
		body := fiber.Map{"error": msg + ": invalid request"}
		var status apierrors.APIStatus
		if errors.As(err, &status) && status.Status().Message != "" {
			body["error"] = msg + ": " + status.Status().Message
		}
		return c.Status(fiber.StatusBadRequest).JSON(body)
	case apierrors.IsForbidden(err), apierrors.IsUnauthorized(err):
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": msg + ": the dashboard is not allowed to do this on the cluster"})
	default:
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": msg})
	}
}
