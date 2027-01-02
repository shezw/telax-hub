/*
   telax-manager
   internal/interfaces/http/iam_handler.go    2027-01-01
    ______     __  __     ______     ______     __     __
   /\  ___\   /\ \_\ \   /\  ___\   /\___  \   /\ \  _ \ \
   \ \___  \  \ \  __ \  \ \  __\   \/_/  /__  \ \ \/ ".\ \
    \/\_____\  \ \_\ \_\  \ \_____\   /\_____\  \ \__/".~\_\
     \/_____/   \/_/\/_/   \/_____/   \/_____/   \/_/   \/_/.com

   @link    : https://github.com/shezw/telax-manager
   @author  : shezw
   @email   : hello@shezw.com
*/

package http

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/shezw/telax-manager/internal/application/hub"
	"github.com/shezw/telax-proto/auth"
	"github.com/shezw/telax-proto/errs"
	"github.com/shezw/telax-proto/protocol"
)

func (g *Gateway) handlePublicAuthPolicy(w http.ResponseWriter, r *http.Request) {
	pol, err := g.svc.GetAuthPolicy(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	mgrName, _ := g.svc.HubMeta()
	writeOK(w, map[string]any{
		"manager_name":           mgrName,
		"allow_self_register":    pol.AllowSelfRegister,
		"require_invite_for_reg": pol.RequireInviteForReg,
		"default_register_roles": pol.DefaultRegisterRoles,
		"session_ttl_days":       pol.SessionTTLDays,
		"auto_renew_enabled":     pol.AutoRenewEnabled,
	})
}

func (g *Gateway) handleAuthRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, errs.New(errs.CodeInvalidArgument, "POST required"))
		return
	}
	var in hub.RegisterInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, errs.Wrap(errs.CodeInvalidArgument, "invalid json body", err))
		return
	}
	res, err := g.svc.RegisterAccount(r.Context(), in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, res)
}

func (g *Gateway) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, errs.New(errs.CodeInvalidArgument, "POST required"))
		return
	}
	var body struct {
		Username   string `json:"username"`
		Password   string `json:"password"`
		DeviceName string `json:"device_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, errs.Wrap(errs.CodeInvalidArgument, "invalid json body", err))
		return
	}
	res, err := g.svc.LoginAccount(r.Context(), body.Username, body.Password, body.DeviceName)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, res)
}

func (g *Gateway) handleAuthRenew(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, errs.New(errs.CodeInvalidArgument, "POST required"))
		return
	}
	tok := extractRawToken(r)
	if tok == "" {
		var dto struct {
			Token string `json:"token"`
		}
		_ = json.NewDecoder(r.Body).Decode(&dto)
		tok = strings.TrimSpace(dto.Token)
	}
	if tok == "" {
		writeErr(w, errs.New(errs.CodeUnauthorized, "缺少需要续期的会话凭证"))
		return
	}
	res, err := g.svc.RenewSession(r.Context(), tok)
	if err != nil {
		writeErr(w, err)
		return
	}
	w.Header().Set("X-TelaX-Renewed-Token", res.AccessToken)
	w.Header().Set("X-TelaX-Session-Expires", res.ExpiresAt.Format(time.RFC3339))
	writeOK(w, res)
}

func (g *Gateway) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	tok := extractRawToken(r)
	if tok != "" {
		if claims, err := g.svc.Signer().VerifySession(tok, time.Now().UTC()); err == nil {
			_ = g.svc.LogoutSession(r.Context(), claims.SessionID)
		}
	}
	writeOK(w, map[string]any{"logged_out": true})
}

func (g *Gateway) handleAuthMe(w http.ResponseWriter, r *http.Request) {
	caller, claims, err := g.requireCaller(w, r)
	if err != nil {
		writeErr(w, err)
		return
	}
	pol, _ := g.svc.GetAuthPolicy(r.Context())
	mgrName, _ := g.svc.HubMeta()
	tok := extractRawToken(r)
	if renewed := w.Header().Get("X-TelaX-Renewed-Token"); renewed != "" {
		tok = renewed
	}
	exp := time.Now().UTC().Add(time.Duration(pol.SessionTTLDays) * 24 * time.Hour)
	if claims.ExpiresAt > 0 {
		exp = time.Unix(claims.ExpiresAt, 0).UTC()
	}
	writeOK(w, protocol.AuthSessionResponse{
		User:             caller,
		Token:            tok,
		AccessToken:      tok,
		SessionID:        claims.SessionID,
		ExpiresAt:        exp,
		TTLDays:          pol.SessionTTLDays,
		AutoRenewEnabled: pol.AutoRenewEnabled,
		EffectiveActions: auth.EffectiveActions(caller),
		ManagerName:      mgrName,
	})
}

func (g *Gateway) handleUsersList(w http.ResponseWriter, r *http.Request) {
	if _, _, err := g.requireCaller(w, r); err != nil {
		writeErr(w, err)
		return
	}
	users, err := g.svc.ListUsers(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, users)
}

func (g *Gateway) handleAdminUsers(w http.ResponseWriter, r *http.Request) {
	caller, _, err := g.requireCaller(w, r)
	if err != nil {
		writeErr(w, err)
		return
	}
	switch r.Method {
	case http.MethodGet:
		if !auth.UserCan(caller, auth.ActionManageUsers) && !auth.UserCan(caller, auth.ActionManageResources) {
			writeErr(w, errs.NewWithDetail(
				errs.CodeForbidden,
				"权限不足：仅管理员或资产管理员可读取账户权限清单",
				map[string]any{"required_action": string(auth.ActionManageUsers), "user_roles": caller.EffectiveRoles()},
			))
			return
		}
		users, err := g.svc.ListUsers(r.Context())
		if err != nil {
			writeErr(w, err)
			return
		}
		type adminUserView struct {
			protocol.UserRecord
			EffectiveActions []string `json:"effective_actions"`
		}
		out := make([]adminUserView, 0, len(users))
		for _, u := range users {
			out = append(out, adminUserView{
				UserRecord:       u,
				EffectiveActions: auth.EffectiveActions(u),
			})
		}
		writeOK(w, out)

	case http.MethodPost, http.MethodPut:
		var in hub.UpsertUserInput
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeErr(w, errs.Wrap(errs.CodeInvalidArgument, "invalid json body", err))
			return
		}
		saved, err := g.svc.AdminUpsertUser(r.Context(), caller, in)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeOK(w, map[string]any{
			"user":              saved,
			"effective_actions": auth.EffectiveActions(saved),
		})

	case http.MethodDelete:
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		if err := g.svc.AdminDeleteUser(r.Context(), caller, id); err != nil {
			writeErr(w, err)
			return
		}
		writeOK(w, map[string]any{"deleted": id})

	default:
		writeErr(w, errs.New(errs.CodeInvalidArgument, "GET, POST, PUT, or DELETE required"))
	}
}

func (g *Gateway) handleAdminPolicy(w http.ResponseWriter, r *http.Request) {
	caller, _, err := g.requireCaller(w, r)
	if err != nil {
		writeErr(w, err)
		return
	}
	switch r.Method {
	case http.MethodGet:
		if !auth.UserCan(caller, auth.ActionManageUsers) {
			writeErr(w, errs.New(errs.CodeForbidden, "仅管理员可读取安全策略"))
			return
		}
		pol, err := g.svc.GetAuthPolicy(r.Context())
		if err != nil {
			writeErr(w, err)
			return
		}
		writeOK(w, pol)
	case http.MethodPost, http.MethodPut:
		var pol protocol.AuthPolicy
		if err := json.NewDecoder(r.Body).Decode(&pol); err != nil {
			writeErr(w, errs.Wrap(errs.CodeInvalidArgument, "invalid json body", err))
			return
		}
		saved, err := g.svc.AdminUpdateAuthPolicy(r.Context(), caller, pol)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeOK(w, saved)
	default:
		writeErr(w, errs.New(errs.CodeInvalidArgument, "GET or POST required"))
	}
}

func (g *Gateway) handleAdminSessions(w http.ResponseWriter, r *http.Request) {
	caller, _, err := g.requireCaller(w, r)
	if err != nil {
		writeErr(w, err)
		return
	}
	switch r.Method {
	case http.MethodGet:
		list, err := g.svc.AdminListSessions(r.Context(), caller)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeOK(w, list)
	case http.MethodDelete:
		sid := strings.TrimSpace(r.URL.Query().Get("session_id"))
		if err := g.svc.AdminRevokeSession(r.Context(), caller, sid); err != nil {
			writeErr(w, err)
			return
		}
		writeOK(w, map[string]any{"revoked": sid})
	default:
		writeErr(w, errs.New(errs.CodeInvalidArgument, "GET or DELETE required"))
	}
}

func (g *Gateway) handleResources(w http.ResponseWriter, r *http.Request) {
	caller, _, err := g.requireCaller(w, r)
	if err != nil {
		writeErr(w, err)
		return
	}
	adminView := r.URL.Query().Get("admin") == "1"
	list, err := g.svc.ListResourcesForCaller(r.Context(), caller, adminView)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, list)
}

func (g *Gateway) handleAdminResourceACL(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodPut {
		writeErr(w, errs.New(errs.CodeInvalidArgument, "POST or PUT required"))
		return
	}
	caller, _, err := g.requireCaller(w, r)
	if err != nil {
		writeErr(w, err)
		return
	}
	var in hub.ConfigureResourceACLInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, errs.Wrap(errs.CodeInvalidArgument, "invalid json body", err))
		return
	}
	updated, err := g.svc.AdminConfigureResourceACL(r.Context(), caller, in)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, updated)
}

func (g *Gateway) handleResourceDownload(w http.ResponseWriter, r *http.Request) {
	caller, _, err := g.requireCaller(w, r)
	if err != nil {
		writeErr(w, err)
		return
	}
	resID := strings.TrimSpace(r.URL.Query().Get("resource_id"))
	fname := strings.TrimSpace(r.URL.Query().Get("name"))
	if resID == "" || fname == "" {
		writeErr(w, errs.New(errs.CodeInvalidArgument, "resource_id and name query parameters are required"))
		return
	}
	res, node, err := g.svc.AuthorizeResourceOperation(r.Context(), caller, resID, protocol.PermReadDownload, "只读下载文件")
	if err != nil {
		writeErr(w, err)
		return
	}

	target := strings.TrimRight(node.P2PEndpoint, "/") + "/p2p/dirs/" + url.PathEscape(res.DirID) + "/files?name=" + url.QueryEscape(fname)
	upReq, err := http.NewRequestWithContext(r.Context(), http.MethodGet, target, nil)
	if err != nil {
		writeErr(w, errs.Wrap(errs.CodeInternal, "build node download request", err))
		return
	}
	if rng := r.Header.Get("Range"); rng != "" {
		upReq.Header.Set("Range", rng)
	}
	resp, err := g.httpClient.Do(upReq)
	if err != nil {
		writeErr(w, errs.Wrap(errs.CodeNotFound, "无法连接承载该资源的算力节点", err))
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		g.forwardNodeError(w, resp)
		return
	}
	for _, hk := range []string{"Content-Type", "Content-Disposition", "Content-Length", "Content-Range", "Accept-Ranges"} {
		if hv := resp.Header.Get(hk); hv != "" {
			w.Header().Set(hk, hv)
		}
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

func (g *Gateway) handleResourceUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodPut {
		writeErr(w, errs.New(errs.CodeInvalidArgument, "POST or PUT required"))
		return
	}
	caller, _, err := g.requireCaller(w, r)
	if err != nil {
		writeErr(w, err)
		return
	}
	resID := strings.TrimSpace(r.URL.Query().Get("resource_id"))
	fname := strings.TrimSpace(r.URL.Query().Get("name"))
	if resID == "" || fname == "" {
		writeErr(w, errs.New(errs.CodeInvalidArgument, "resource_id and name query parameters are required"))
		return
	}
	res, node, err := g.svc.AuthorizeResourceOperation(r.Context(), caller, resID, protocol.PermReadWrite, "上传文件至公共资源")
	if err != nil {
		writeErr(w, err)
		return
	}

	target := strings.TrimRight(node.P2PEndpoint, "/") + "/p2p/dirs/" + url.PathEscape(res.DirID) + "/files?name=" + url.QueryEscape(fname)
	upReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, target, r.Body)
	if err != nil {
		writeErr(w, errs.Wrap(errs.CodeInternal, "build node upload request", err))
		return
	}
	resp, err := g.httpClient.Do(upReq)
	if err != nil {
		writeErr(w, errs.Wrap(errs.CodeNotFound, "无法连接承载该资源的算力节点", err))
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		g.forwardNodeError(w, resp)
		return
	}
	var env struct {
		Data protocol.ResourceFileEntry `json:"data"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&env)
	g.refreshNodeDirFiles(r.Context(), res.ID, node.P2PEndpoint, res.DirID)
	writeOK(w, env.Data)
}

func (g *Gateway) handleResourceDeleteFile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		writeErr(w, errs.New(errs.CodeInvalidArgument, "DELETE required"))
		return
	}
	caller, _, err := g.requireCaller(w, r)
	if err != nil {
		writeErr(w, err)
		return
	}
	resID := strings.TrimSpace(r.URL.Query().Get("resource_id"))
	fname := strings.TrimSpace(r.URL.Query().Get("name"))
	if resID == "" || fname == "" {
		writeErr(w, errs.New(errs.CodeInvalidArgument, "resource_id and name query parameters are required"))
		return
	}
	res, node, err := g.svc.AuthorizeResourceOperation(r.Context(), caller, resID, protocol.PermFull, "删除公共资源文件")
	if err != nil {
		writeErr(w, err)
		return
	}

	target := strings.TrimRight(node.P2PEndpoint, "/") + "/p2p/dirs/" + url.PathEscape(res.DirID) + "/files?name=" + url.QueryEscape(fname)
	delReq, err := http.NewRequestWithContext(r.Context(), http.MethodDelete, target, nil)
	if err != nil {
		writeErr(w, errs.Wrap(errs.CodeInternal, "build node delete request", err))
		return
	}
	resp, err := g.httpClient.Do(delReq)
	if err != nil {
		writeErr(w, errs.Wrap(errs.CodeNotFound, "无法连接承载该资源的算力节点", err))
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		g.forwardNodeError(w, resp)
		return
	}
	g.refreshNodeDirFiles(r.Context(), res.ID, node.P2PEndpoint, res.DirID)
	writeOK(w, map[string]any{"deleted": fname, "resource_id": resID})
}

func (g *Gateway) refreshNodeDirFiles(ctx context.Context, resID, p2pEndpoint, dirID string) {
	listURL := strings.TrimRight(p2pEndpoint, "/") + "/p2p/dirs/" + url.PathEscape(dirID) + "/files"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, listURL, nil)
	if err != nil {
		return
	}
	resp, err := g.httpClient.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return
	}
	var env struct {
		Data protocol.NodeResourceDir `json:"data"`
	}
	if json.NewDecoder(resp.Body).Decode(&env) == nil {
		_ = g.svc.UpdateResourceFileList(ctx, resID, env.Data)
	}
}

func (g *Gateway) forwardNodeError(w http.ResponseWriter, resp *http.Response) {
	var env errs.Envelope
	if json.NewDecoder(resp.Body).Decode(&env) == nil && env.Code != "" {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(resp.StatusCode)
		env.RequestID = w.Header().Get("X-Request-ID")
		_ = json.NewEncoder(w).Encode(env)
		return
	}
	writeErr(w, errs.New(errs.CodeForbidden, "算力节点拒绝了当前目录文件请求"))
}
