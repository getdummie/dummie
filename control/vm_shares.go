package main

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"

	"control/internal/db"
)

var errOwnerOnly = echo.NewHTTPError(http.StatusForbidden, "only the owner of this vm can do that")

// accessibleVM is the vm named by :id when the caller owns it or it is shared
// with them. Anything else is the same 404, so ids cannot be probed.
func (h *UserHandler) accessibleVM(c *echo.Context) (db.Vm, error) {
	caller, err := callerID(c)
	if err != nil {
		return db.Vm{}, echo.NewHTTPError(http.StatusUnauthorized, "not signed in")
	}
	pgID, err := parseUUID(c.Param("id"))
	if err != nil {
		return db.Vm{}, echo.NewHTTPError(http.StatusBadRequest, "invalid vm id")
	}
	row, err := h.q.GetVMForUser(c.Request().Context(), db.GetVMForUserParams{ID: pgID, UserID: caller})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return db.Vm{}, echo.NewHTTPError(http.StatusNotFound, "no such vm")
		}
		return db.Vm{}, echo.NewHTTPError(http.StatusInternalServerError, "could not read vm")
	}
	return row, nil
}

// ownedVM is accessibleVM narrowed to the owner. Someone it is shared with
// gets a 403 rather than a 404, since they can already see it exists.
func (h *UserHandler) ownedVM(c *echo.Context) (db.Vm, error) {
	row, err := h.accessibleVM(c)
	if err != nil {
		return row, err
	}
	caller, _ := callerID(c)
	if row.CreatedBy != caller {
		return db.Vm{}, errOwnerOnly
	}
	return row, nil
}

func markShared(c *echo.Context, d *vmDTO) {
	caller, _ := callerID(c)
	d.Shared = d.CreatedBy != uuid.UUID(caller.Bytes).String()
}

type vmShareDTO struct {
	UserID    string `json:"user_id"`
	Username  string `json:"username"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	CreatedAt string `json:"created_at"`
}

type addVMShareReq struct {
	UserID string `json:"user_id"`
}

type shareableUserDTO struct {
	ID        string `json:"id"`
	Username  string `json:"username"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
}

// @Summary     List who a VM is shared with
// @Description Readable by the owner and by everyone it is shared with. The owner is not listed: see created_by on the VM.
// @Tags        vms
// @Produce     json
// @Security    BearerAuth
// @Param       id path string true "vm id" format(uuid)
// @Success     200 {array} vmShareDTO
// @Failure     404 {object} apiError
// @Router      /vms/{id}/shares [get]
func (h *UserHandler) ListVMShares(c *echo.Context) error {
	vm, err := h.accessibleVM(c)
	if err != nil {
		return err
	}
	rows, err := h.q.ListVMShares(c.Request().Context(), vm.ID)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "could not list who this vm is shared with")
	}
	items := make([]vmShareDTO, 0, len(rows))
	for _, r := range rows {
		items = append(items, vmShareDTO{
			UserID:    uuid.UUID(r.UserID.Bytes).String(),
			Username:  r.Username,
			FirstName: r.FirstName,
			LastName:  r.LastName,
			CreatedAt: r.CreatedAt.Time.Format(time.RFC3339),
		})
	}
	return c.JSON(http.StatusOK, items)
}

// @Summary     Share a VM with another user
// @Description Owner only. They can then do everything with it except delete or destroy it, move its disk or host, save it as a recipe, change its integrations or workspace layout, and change who it is shared with. It keeps using the owner's quota, LLM keys and integrations. Sharing twice is not an error.
// @Tags        vms
// @Accept      json
// @Security    BearerAuth
// @Param       id   path string true "vm id" format(uuid)
// @Param       body body addVMShareReq true "who to share with"
// @Success     204
// @Failure     400 {object} apiError "a bad user id, or your own"
// @Failure     403 {object} apiError "you are not the owner"
// @Failure     404 {object} apiError "no such vm or user"
// @Router      /vms/{id}/shares [post]
func (h *UserHandler) AddVMShare(c *echo.Context) error {
	vm, err := h.ownedVM(c)
	if err != nil {
		return err
	}
	var req addVMShareReq
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	userID, err := parseUUID(strings.TrimSpace(req.UserID))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid user id")
	}
	if userID == vm.CreatedBy {
		return echo.NewHTTPError(http.StatusBadRequest, "you already own this vm")
	}
	ctx := c.Request().Context()
	if _, err := h.q.GetUserByID(ctx, userID); err != nil {
		return notFoundOr(err, "no such user", "could not read the user")
	}
	if err := h.q.AddVMShare(ctx, db.AddVMShareParams{VMID: vm.ID, UserID: userID}); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "could not share the vm")
	}
	pushProxyConfig(ctx, h.q, h.hub, h.proxy, vm.ClientID)
	return c.NoContent(http.StatusNoContent)
}

// @Summary     Stop sharing a VM
// @Description The owner can remove anyone; someone it is shared with can remove only themselves.
// @Tags        vms
// @Security    BearerAuth
// @Param       id      path string true "vm id" format(uuid)
// @Param       user_id path string true "user id" format(uuid)
// @Success     204
// @Failure     400 {object} apiError
// @Failure     403 {object} apiError
// @Failure     404 {object} apiError
// @Router      /vms/{id}/shares/{user_id} [delete]
func (h *UserHandler) DeleteVMShare(c *echo.Context) error {
	vm, err := h.accessibleVM(c)
	if err != nil {
		return err
	}
	userID, err := parseUUID(c.Param("user_id"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid user id")
	}
	caller, _ := callerID(c)
	if caller != vm.CreatedBy && caller != userID {
		return errOwnerOnly
	}
	ctx := c.Request().Context()
	n, err := h.q.DeleteVMShare(ctx, db.DeleteVMShareParams{VMID: vm.ID, UserID: userID})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "could not stop sharing the vm")
	}
	if n == 0 {
		return echo.NewHTTPError(http.StatusNotFound, "this vm is not shared with that user")
	}
	pushProxyConfig(ctx, h.q, h.hub, h.proxy, vm.ClientID)
	return c.NoContent(http.StatusNoContent)
}

// @Summary     Find a user to share with
// @Description Matches the start of a username, first or last name, or a whole email address. At most 10, never yourself. Emails are not returned.
// @Tags        vms
// @Produce     json
// @Security    BearerAuth
// @Param       q query string true "at least 2 characters"
// @Success     200 {array} shareableUserDTO
// @Router      /users/search [get]
func (h *UserHandler) SearchUsers(c *echo.Context) error {
	caller, err := callerID(c)
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "not signed in")
	}
	term := strings.TrimSpace(c.QueryParam("q"))
	if len([]rune(term)) < 2 {
		return c.JSON(http.StatusOK, []shareableUserDTO{})
	}
	if len(term) > 254 {
		return echo.NewHTTPError(http.StatusBadRequest, "search term is too long")
	}
	rows, err := h.q.SearchUsersForShare(c.Request().Context(), db.SearchUsersForShareParams{
		Caller: caller,
		Prefix: likeEscaper.Replace(term) + "%",
		Term:   term,
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "could not search users")
	}
	items := make([]shareableUserDTO, 0, len(rows))
	for _, r := range rows {
		items = append(items, shareableUserDTO{
			ID:        uuid.UUID(r.ID.Bytes).String(),
			Username:  r.Username,
			FirstName: r.FirstName,
			LastName:  r.LastName,
		})
	}
	return c.JSON(http.StatusOK, items)
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
