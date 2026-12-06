package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/labstack/echo/v5"

	"control/internal/db"
	"control/internal/proto"
)

// integrationKindGitHubToken serves github.com through the same intproxy
// "github" route as the app, with a user's own token instead of a minted one.
const integrationKindGitHubToken = "github-token"

// githubTokenRepoPages bounds the repository picker at 1000 repositories.
const githubTokenRepoPages = 10

var (
	errGitHubTokenRejected = errors.New("github rejected this token")
	errGitHubUnreachable   = errors.New("github could not be reached")
)

func githubTokenAAD(owner pgtype.UUID) []byte {
	return []byte("github-token|" + domainIDString(owner))
}

// otherGitHubKind is the kind a vm may not hold alongside this one: both
// answer at github.int.<tld>, so which credential applies would be ambiguous.
func otherGitHubKind(kind string) string {
	switch kind {
	case integrationKindGitHub:
		return integrationKindGitHubToken
	case integrationKindGitHubToken:
		return integrationKindGitHub
	}
	return ""
}

func githubAPIGet(ctx context.Context, path, token string, out any) (http.Header, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, githubAPIBase+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	resp, err := gitlabHTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errGitHubUnreachable, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return resp.Header, errGitHubTokenRejected
	case resp.StatusCode == http.StatusForbidden:
		return resp.Header, errors.New("github refused this token; it may be rate limited or blocked by an organization policy")
	case resp.StatusCode != http.StatusOK:
		return resp.Header, fmt.Errorf("%w: it answered %d", errGitHubUnreachable, resp.StatusCode)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return resp.Header, fmt.Errorf("%w: %v", errGitHubUnreachable, err)
	}
	return resp.Header, nil
}

// checkGitHubToken returns the token's login. Only classic tokens report their
// scopes; a fine-grained one is limited by its own repository grant instead.
func checkGitHubToken(ctx context.Context, token string) (string, error) {
	var user struct {
		Login string `json:"login"`
	}
	hdr, err := githubAPIGet(ctx, "/user", token, &user)
	if err != nil {
		return "", err
	}
	if scopes := hdr.Values("X-OAuth-Scopes"); scopes != nil {
		ok := false
		for _, s := range strings.Split(strings.Join(scopes, ","), ",") {
			if s = strings.TrimSpace(s); s == "repo" || s == "public_repo" {
				ok = true
			}
		}
		if !ok {
			return "", errors.New("the token needs the repo scope")
		}
	}
	return user.Login, nil
}

// listGitHubTokenRepos splits private from public: a fine-grained token can
// read every public repository, whatever it was granted.
func listGitHubTokenRepos(ctx context.Context, token string) (private, public []string, err error) {
	for page := 1; page <= githubTokenRepoPages; page++ {
		var repos []struct {
			FullName string `json:"full_name"`
			Private  bool   `json:"private"`
		}
		q := url.Values{"per_page": {"100"}, "page": {fmt.Sprint(page)}, "sort": {"full_name"}}
		if _, err := githubAPIGet(ctx, "/user/repos?"+q.Encode(), token, &repos); err != nil {
			return nil, nil, err
		}
		for _, r := range repos {
			if r.Private {
				private = append(private, r.FullName)
			} else {
				public = append(public, r.FullName)
			}
		}
		if len(repos) < 100 {
			break
		}
	}
	return private, public, nil
}

func githubTokenCheckError(err error) error {
	switch {
	case errors.Is(err, errGitHubTokenRejected):
		return echo.NewHTTPError(http.StatusBadRequest, "github rejected this token")
	case errors.Is(err, errGitHubUnreachable):
		log.Printf("could not check a github token: %v", err)
		return echo.NewHTTPError(http.StatusBadGateway, "could not reach github to check this token")
	}
	return echo.NewHTTPError(http.StatusBadRequest, err.Error())
}

func (h *IntegrationHandler) createGitHubToken(c *echo.Context, owner pgtype.UUID, req createGitLabIntegrationReq) error {
	if h.sealer == nil {
		return echo.NewHTTPError(http.StatusServiceUnavailable, "token integrations are not enabled on this server")
	}
	name := strings.ToLower(strings.TrimSpace(req.Name))
	if err := validateIntegrationName(name); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}
	token := strings.TrimSpace(req.Token)
	if token == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "a personal access token is required")
	}

	ctx := c.Request().Context()
	login, err := checkGitHubToken(ctx, token)
	if err != nil {
		return githubTokenCheckError(err)
	}
	sealed, err := h.sealer.seal(token, githubTokenAAD(owner))
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "could not encrypt the token")
	}

	row, err := h.q.CreateGitHubTokenIntegration(ctx, db.CreateGitHubTokenIntegrationParams{
		OwnerID:    owner,
		Name:       name,
		Readonly:   req.Readonly,
		TokenEnc:   sealed,
		TokenLogin: login,
	})
	if err != nil {
		if isUniqueViolation(err) {
			return echo.NewHTTPError(http.StatusConflict, "you already have an integration with that name")
		}
		log.Printf("could not create a github token integration for %s: %v", domainIDString(owner), err)
		return echo.NewHTTPError(http.StatusInternalServerError, "could not create the integration")
	}
	return c.JSON(http.StatusCreated, integrationDTO{
		ID:        domainIDString(row.ID),
		Name:      row.Name,
		Kind:      row.Kind,
		Account:   row.TokenLogin,
		Connected: true,
		AllRepos:  true,
		Readonly:  row.Readonly,
		CreatedAt: row.CreatedAt.Time.Format(time.RFC3339),
	})
}

// @Summary     Replace a github token integration's personal access token
// @Tags        integrations
// @Accept      json
// @Router      /integrations/{id}/github-token/token [put]
func (h *IntegrationHandler) SetGitHubToken(c *echo.Context) error {
	if h.sealer == nil {
		return echo.NewHTTPError(http.StatusServiceUnavailable, "token integrations are not enabled on this server")
	}
	owner, id, err := h.ownedIntegration(c)
	if err != nil {
		return err
	}
	var req setGitLabTokenReq
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	token := strings.TrimSpace(req.Token)
	if token == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "a personal access token is required")
	}

	ctx := c.Request().Context()
	row, err := h.q.GetIntegrationForOwner(ctx, db.GetIntegrationForOwnerParams{ID: id, OwnerID: owner})
	if err != nil {
		return notFoundOr(err, "no such integration", "could not read the integration")
	}
	if row.Kind != integrationKindGitHubToken {
		return echo.NewHTTPError(http.StatusBadRequest, "this is not a github token integration")
	}
	login, err := checkGitHubToken(ctx, token)
	if err != nil {
		return githubTokenCheckError(err)
	}
	sealed, err := h.sealer.seal(token, githubTokenAAD(owner))
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "could not encrypt the token")
	}
	if _, err := h.q.UpdateGitHubTokenIntegrationToken(ctx, db.UpdateGitHubTokenIntegrationTokenParams{
		ID: id, OwnerID: owner, TokenEnc: sealed, TokenLogin: login,
	}); err != nil {
		log.Printf("could not store the token of integration %s: %v", domainIDString(id), err)
		return echo.NewHTTPError(http.StatusInternalServerError, "could not save the token")
	}
	return c.NoContent(http.StatusNoContent)
}

// @Summary     Whether a github app is configured, so the app integration can be offered
// @Tags        integrations
// @Produce     json
// @Router      /integrations/github-app [get]
func (h *IntegrationHandler) GitHubAppStatus(c *echo.Context) error {
	_, err := h.q.GetGitHubApp(c.Request().Context())
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		log.Printf("could not read the github app: %v", err)
		return echo.NewHTTPError(http.StatusInternalServerError, "could not read the github app")
	}
	return c.JSON(http.StatusOK, map[string]bool{"configured": err == nil})
}

func (h *IntegrationHandler) githubTokenRepos(ctx context.Context, row db.GetIntegrationForOwnerRow) ([]string, []string, error) {
	if h.sealer == nil {
		return nil, nil, echo.NewHTTPError(http.StatusServiceUnavailable, "token integrations are not enabled on this server")
	}
	token, err := h.sealer.open(row.TokenEnc, githubTokenAAD(row.OwnerID))
	if err != nil {
		log.Printf("could not open the token of integration %s: %v", domainIDString(row.ID), err)
		return nil, nil, echo.NewHTTPError(http.StatusInternalServerError, "the stored token could not be decrypted; set it again")
	}
	private, public, err := listGitHubTokenRepos(ctx, token)
	if err != nil {
		log.Printf("could not list the repositories of integration %s: %v", domainIDString(row.ID), err)
		if errors.Is(err, errGitHubTokenRejected) {
			return nil, nil, echo.NewHTTPError(http.StatusConflict, "github rejected the stored token; replace it")
		}
		return nil, nil, echo.NewHTTPError(http.StatusBadGateway, "github could not be asked which repositories this token reaches")
	}
	return private, public, nil
}

// githubTokenGrant answers the broker for a vm holding github token
// integrations. A request naming a repository needs it in the attachment's
// scope; one naming none (graphql, rest outside /repos) needs a non-empty
// scope, then reaches whatever the token itself can.
func (h *ClientHandler) githubTokenGrant(c *echo.Context, client db.Client, ip, owner, repo string, write bool, grants []db.ListGitHubTokenGrantsForVMRow) error {
	if h.llmSealer == nil {
		return echo.NewHTTPError(http.StatusServiceUnavailable, "token integrations are not enabled on the control server")
	}
	ctx := c.Request().Context()
	resource := ""
	if repo != "" {
		resource = owner + "/" + repo
	}
	var sawReadonly, sawUnscoped, sawOutOfScope bool
	for _, g := range grants {
		if write && g.Readonly {
			sawReadonly = true
			continue
		}
		n, err := h.q.CountVMIntegrationRepos(ctx, db.CountVMIntegrationReposParams{
			VMID: g.VmPk, IntegrationID: g.IntegrationID,
		})
		if err != nil {
			log.Printf("could not count the repository scope of integration %s on vm %s: %v", g.IntegrationName, g.VMName, err)
			continue
		}
		if n == 0 {
			sawUnscoped = true
			continue
		}
		if repo != "" {
			ok, err := h.q.VMIntegrationAllowsRepo(ctx, db.VMIntegrationAllowsRepoParams{
				VMID: g.VmPk, IntegrationID: g.IntegrationID, RepoOwner: owner, RepoName: repo,
			})
			if err != nil {
				log.Printf("could not check the repository scope of integration %s on vm %s: %v", g.IntegrationName, g.VMName, err)
				continue
			}
			if !ok {
				sawOutOfScope = true
				continue
			}
		}

		token, err := h.llmSealer.open(g.TokenEnc, githubTokenAAD(g.OwnerID))
		if err != nil {
			log.Printf("could not open the token of integration %s: %v", domainIDString(g.IntegrationID), err)
			return echo.NewHTTPError(http.StatusInternalServerError, "the stored token could not be decrypted; set it again")
		}
		log.Printf("integration allowed: host=%s vm=%s integration=%s repo=%s write=%t",
			clientLabel(client), g.VMName, g.IntegrationName, resource, write)
		return c.JSON(http.StatusOK, proto.IntegrationTokenResponse{
			Token:     token,
			ExpiresAt: time.Now().Add(time.Hour),
		})
	}

	reason := "no github token integration attached to this vm covers that repository"
	switch {
	case sawOutOfScope:
		reason = "this vm's integration has not been given access to that repository"
	case sawUnscoped:
		reason = "no repositories are picked for this vm on its github token integration"
	case sawReadonly:
		reason = "this integration is read-only, so it cannot push"
	}
	log.Printf("integration denied: host=%s vm_ip=%s repo=%s write=%t reason=%s",
		clientLabel(client), ip, resource, write, reason)
	return echo.NewHTTPError(http.StatusForbidden, reason)
}
