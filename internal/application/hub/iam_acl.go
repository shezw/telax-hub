/*
   telax-manager
   internal/application/hub/iam_acl.go    2027-01-01
    ______     __  __     ______     ______     __     __
   /\  ___\   /\ \_\ \   /\  ___\   /\___  \   /\ \  _ \ \
   \ \___  \  \ \  __ \  \ \  __\   \/_/  /__  \ \ \/ ".\ \
    \/\_____\  \ \_\ \_\  \ \_____\   /\_____\  \ \__/".~\_\
     \/_____/   \/_/\/_/   \/_____/   \/_____/   \/_/   \/_/.com

   @link    : https://github.com/shezw/telax-manager
   @author  : shezw
   @email   : hello@shezw.com
*/

package hub

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/shezw/telax-manager/internal/domain/studio"
	"github.com/shezw/telax-proto/auth"
	"github.com/shezw/telax-proto/errs"
	"github.com/shezw/telax-proto/pairing"
	"github.com/shezw/telax-proto/platform"
	"github.com/shezw/telax-proto/protocol"
)

var validUsernameRe = regexp.MustCompile(`^[a-zA-Z0-9_.-]{2,32}$`)

// RegisterInput carries self-service client account registration fields.
type RegisterInput struct {
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Password    string `json:"password"`
	InvitePIN   string `json:"invite_pin,omitempty"`
	DeviceName  string `json:"device_name,omitempty"`
}

// UpsertUserInput carries multi-identity account creation or modification fields configured by a Manager Admin.
type UpsertUserInput struct {
	ID            string                `json:"id,omitempty"`
	Username      string                `json:"username"`
	DisplayName   string                `json:"display_name"`
	Password      string                `json:"password,omitempty"`
	Roles         []protocol.StudioRole `json:"roles"`
	CustomActions []string              `json:"custom_actions"`
	DeniedActions []string              `json:"denied_actions"`
	Disabled      bool                  `json:"disabled"`
}

// ConfigureResourceACLInput updates a public resource's metadata, default user permission, and manual per-user permissions.
type ConfigureResourceACLInput struct {
	ResourceID      string                           `json:"resource_id"`
	Name            string                           `json:"name,omitempty"`
	Description     string                           `json:"description,omitempty"`
	Category        string                           `json:"category,omitempty"`
	DefaultUserPerm *protocol.ResourcePerm           `json:"default_user_perm,omitempty"`
	UserID          string                           `json:"user_id,omitempty"`
	UserPerm        *protocol.ResourcePerm           `json:"user_perm,omitempty"`
	UserPermissions map[string]protocol.ResourcePerm `json:"user_permissions,omitempty"`
}

// GetAuthPolicy returns the active registration and 30-day session keep-alive policy.
func (s *Service) GetAuthPolicy(ctx context.Context) (protocol.AuthPolicy, error) {
	p, err := s.repo.GetAuthPolicy(ctx)
	if err != nil {
		return protocol.AuthPolicy{}, err
	}
	if p.SessionTTLDays <= 0 {
		p.SessionTTLDays = 30
	}
	if len(p.DefaultRegisterRoles) == 0 {
		p.DefaultRegisterRoles = []protocol.StudioRole{protocol.StudioRoleArtist}
	}
	p.DefaultResourcePerm = protocol.NormalizeResourcePerm(p.DefaultResourcePerm, protocol.PermReadDownload)
	return p, nil
}

// RegisterAccount creates a new studio user account according to Manager's AuthPolicy and issues a 30-day session.
func (s *Service) RegisterAccount(ctx context.Context, in RegisterInput) (protocol.AuthSessionResponse, error) {
	pol, err := s.GetAuthPolicy(ctx)
	if err != nil {
		return protocol.AuthSessionResponse{}, err
	}
	if !pol.AllowSelfRegister {
		return protocol.AuthSessionResponse{}, errs.New(errs.CodeForbidden, "管理员已关闭客户端自助注册，请联系 TelaX Manager 管理员开通账号")
	}
	usr := strings.ToLower(strings.TrimSpace(in.Username))
	if !validUsernameRe.MatchString(usr) {
		return protocol.AuthSessionResponse{}, errs.New(errs.CodeInvalidArgument, "用户名需为 2~32 位字母、数字、下划线或连字符")
	}
	if len(strings.TrimSpace(in.Password)) < 6 {
		return protocol.AuthSessionResponse{}, errs.New(errs.CodeInvalidArgument, "登录密码长度不能少于 6 位")
	}
	if _, exists, _ := s.repo.GetUserByUsername(ctx, usr); exists {
		return protocol.AuthSessionResponse{}, errs.New(errs.CodeConflict, "用户名已被占用: "+usr)
	}

	if pol.RequireInviteForReg {
		pin, err := pairing.NormalizePIN(in.InvitePIN)
		if err != nil {
			return protocol.AuthSessionResponse{}, errs.New(errs.CodeUnauthorized, "当前策略要求提供有效的 6 位成员邀请口令才可注册")
		}
		now := s.now()
		invites, _ := s.repo.ListActiveInvites(ctx, now)
		matched := false
		for _, inv := range invites {
			if inv.Role == platform.RoleClient && inv.PIN == pin {
				if inv.VerifyAndConsume(pin, now) == nil {
					_ = s.repo.UpdateInvite(ctx, inv)
					matched = true
					break
				}
			}
		}
		if !matched {
			return protocol.AuthSessionResponse{}, errs.New(errs.CodeUnauthorized, "6位成员注册邀请口令无效或已过期")
		}
	}

	pwHash, err := auth.HashPassword(in.Password)
	if err != nil {
		return protocol.AuthSessionResponse{}, err
	}
	roles := protocol.NormalizeRoles(pol.DefaultRegisterRoles, protocol.StudioRoleArtist)
	now := s.now()
	u := protocol.UserRecord{
		ID:           randomHexID("usr", 6),
		Username:     usr,
		DisplayName:  firstNonEmpty(strings.TrimSpace(in.DisplayName), usr),
		Roles:        roles,
		GlobalRole:   roles[0],
		PasscodeHash: pwHash,
		LastLoginAt:  &now,
		CreatedAt:    now,
	}
	if err := s.repo.SaveUser(ctx, u); err != nil {
		return protocol.AuthSessionResponse{}, err
	}
	return s.issueSessionResponse(ctx, u, in.DeviceName, pol)
}

// LoginAccount authenticates a username + password and mints a 30-day keep-alive session token.
func (s *Service) LoginAccount(ctx context.Context, username, password, deviceName string) (protocol.AuthSessionResponse, error) {
	u, ok, err := s.repo.GetUserByUsername(ctx, strings.TrimSpace(username))
	if err != nil {
		return protocol.AuthSessionResponse{}, err
	}
	if !ok {
		return protocol.AuthSessionResponse{}, errs.New(errs.CodeUnauthorized, "账号不存在或密码错误")
	}
	if u.Disabled {
		return protocol.AuthSessionResponse{}, errs.New(errs.CodeAccountDisabled, "该账户已被管理员停用，请联系 TelaX Manager 管理员")
	}
	if u.PasscodeHash != "" {
		if !auth.VerifyPassword(password, u.PasscodeHash) {
			return protocol.AuthSessionResponse{}, errs.New(errs.CodeUnauthorized, "账号不存在或密码错误")
		}
	}

	now := s.now()
	u.LastLoginAt = &now
	_ = s.repo.SaveUser(ctx, u)

	pol, _ := s.GetAuthPolicy(ctx)
	return s.issueSessionResponse(ctx, u, deviceName, pol)
}

func (s *Service) issueSessionResponse(
	ctx context.Context,
	u protocol.UserRecord,
	deviceName string,
	pol protocol.AuthPolicy,
) (protocol.AuthSessionResponse, error) {
	ttlDays := pol.SessionTTLDays
	if ttlDays <= 0 {
		ttlDays = 30
	}
	now := s.now()
	exp := now.Add(time.Duration(ttlDays) * 24 * time.Hour)
	roles := u.EffectiveRoles()
	u.Roles = roles
	u.GlobalRole = roles[0]

	sess := protocol.UserSessionRecord{
		SessionID:     randomHexID("sess", 10),
		UserID:        u.ID,
		Username:      u.Username,
		DeviceName:    firstNonEmpty(strings.TrimSpace(deviceName), "TelaX-Client"),
		RolesSnapshot: roles,
		IssuedAt:      now,
		LastRenewedAt: now,
		ExpiresAt:     exp,
	}
	if err := s.repo.SaveSession(ctx, sess); err != nil {
		return protocol.AuthSessionResponse{}, err
	}

	tok, err := s.signer.SignSession(auth.SessionClaims{
		SessionID: sess.SessionID,
		Subject:   u.ID,
		Username:  u.Username,
		Role:      roles[0],
		Roles:     roles,
		ExpiresAt: exp.Unix(),
	})
	if err != nil {
		return protocol.AuthSessionResponse{}, err
	}
	return protocol.AuthSessionResponse{
		User:             u,
		Token:            tok,
		AccessToken:      tok,
		SessionID:        sess.SessionID,
		IssuedAt:         now,
		ExpiresAt:        exp,
		TTLDays:          ttlDays,
		AutoRenewEnabled: pol.AutoRenewEnabled,
		EffectiveActions: auth.EffectiveActions(u),
		ManagerName:      s.cfg.HubName,
	}, nil
}

// RenewSession extends an active non-revoked session back to a full 30-day window and refreshes latest user roles/permissions.
func (s *Service) RenewSession(ctx context.Context, rawToken string) (protocol.AuthSessionResponse, error) {
	now := s.now()
	claims, err := s.signer.VerifySession(rawToken, now)
	if err != nil {
		return protocol.AuthSessionResponse{}, err
	}
	u, err := s.ResolveCaller(ctx, claims)
	if err != nil {
		return protocol.AuthSessionResponse{}, err
	}
	pol, _ := s.GetAuthPolicy(ctx)
	ttlDays := pol.SessionTTLDays
	if ttlDays <= 0 {
		ttlDays = 30
	}
	exp := now.Add(time.Duration(ttlDays) * 24 * time.Hour)
	roles := u.EffectiveRoles()

	sessID := claims.SessionID
	issuedAt := now
	devName := "TelaX-Client"
	if sessID != "" {
		if existing, ok, _ := s.repo.GetSession(ctx, sessID); ok {
			if existing.Revoked {
				return protocol.AuthSessionResponse{}, errs.New(errs.CodeUnauthorized, "当前登录会话已被撤销，请重新登录")
			}
			issuedAt = existing.IssuedAt
			devName = existing.DeviceName
		}
	} else {
		sessID = randomHexID("sess", 10)
	}

	sess := protocol.UserSessionRecord{
		SessionID:     sessID,
		UserID:        u.ID,
		Username:      u.Username,
		DeviceName:    devName,
		RolesSnapshot: roles,
		IssuedAt:      issuedAt,
		LastRenewedAt: now,
		ExpiresAt:     exp,
	}
	if err := s.repo.SaveSession(ctx, sess); err != nil {
		return protocol.AuthSessionResponse{}, err
	}

	newTok, err := s.signer.SignSession(auth.SessionClaims{
		SessionID: sessID,
		Subject:   u.ID,
		Username:  u.Username,
		Role:      roles[0],
		Roles:     roles,
		ExpiresAt: exp.Unix(),
	})
	if err != nil {
		return protocol.AuthSessionResponse{}, err
	}
	return protocol.AuthSessionResponse{
		User:             u,
		Token:            newTok,
		AccessToken:      newTok,
		SessionID:        sessID,
		IssuedAt:         issuedAt,
		ExpiresAt:        exp,
		TTLDays:          ttlDays,
		AutoRenewEnabled: pol.AutoRenewEnabled,
		EffectiveActions: auth.EffectiveActions(u),
		ManagerName:      s.cfg.HubName,
	}, nil
}

// MaybeSlidingRenew returns a silently renewed 30-day token whenever AutoRenewEnabled is true and >5m elapsed or <29d remain.
func (s *Service) MaybeSlidingRenew(ctx context.Context, rawToken string, claims auth.SessionClaims) (string, time.Time, bool) {
	if claims.SessionID == "" {
		return "", time.Time{}, false
	}
	pol, err := s.GetAuthPolicy(ctx)
	if err != nil || !pol.AutoRenewEnabled {
		return "", time.Time{}, false
	}
	now := s.now()
	ttl := time.Duration(pol.SessionTTLDays) * 24 * time.Hour
	remaining := time.Unix(claims.ExpiresAt, 0).Sub(now)
	if remaining > ttl-5*time.Minute {
		return "", time.Time{}, false
	}
	res, err := s.RenewSession(ctx, rawToken)
	if err != nil {
		return "", time.Time{}, false
	}
	return res.AccessToken, res.ExpiresAt, true
}

// LogoutSession marks a user session revoked so its 30-day token can no longer be used or renewed.
func (s *Service) LogoutSession(ctx context.Context, sessionID string) error {
	if sessionID == "" {
		return nil
	}
	sess, ok, err := s.repo.GetSession(ctx, sessionID)
	if err != nil || !ok {
		return nil
	}
	sess.Revoked = true
	return s.repo.SaveSession(ctx, sess)
}

// ResolveCaller loads the live UserRecord for an authenticated token, enforcing session revocation and account status.
func (s *Service) ResolveCaller(ctx context.Context, claims auth.SessionClaims) (protocol.UserRecord, error) {
	if claims.Subject == "" {
		return protocol.UserRecord{}, errs.New(errs.CodeUnauthorized, "请先登录 TelaX 账户")
	}
	if claims.SessionID != "" {
		sess, ok, err := s.repo.GetSession(ctx, claims.SessionID)
		if err == nil && ok {
			if sess.Revoked {
				return protocol.UserRecord{}, errs.New(errs.CodeUnauthorized, "登录会话已退出或被管理员注销，请重新登录")
			}
			if s.now().After(sess.ExpiresAt) {
				return protocol.UserRecord{}, errs.New(errs.CodeUnauthorized, "30天保活会话已到期，请重新登录")
			}
		}
	}
	u, ok, err := s.repo.GetUserByID(ctx, claims.Subject)
	if err != nil {
		return protocol.UserRecord{}, err
	}
	if !ok && claims.Username != "" {
		u, ok, _ = s.repo.GetUserByUsername(ctx, claims.Username)
	}
	if !ok {
		return protocol.UserRecord{}, errs.New(errs.CodeUnauthorized, "账户不存在或已被移除，请重新登录")
	}
	if u.Disabled {
		return protocol.UserRecord{}, errs.New(errs.CodeAccountDisabled, "您的账户已被管理员停用")
	}
	u.Roles = u.EffectiveRoles()
	u.GlobalRole = u.Roles[0]
	return u, nil
}

// LocalConsoleAdmin returns the built-in admin identity used when accessing TelaX Manager's control plane on 127.0.0.1.
func (s *Service) LocalConsoleAdmin(ctx context.Context) protocol.UserRecord {
	if u, ok, err := s.repo.GetUserByUsername(ctx, "admin"); err == nil && ok {
		return u
	}
	return protocol.UserRecord{
		ID:          "usr_admin",
		Username:    "admin",
		DisplayName: "Local Manager Admin",
		Roles:       []protocol.StudioRole{protocol.StudioRoleAdmin},
		GlobalRole:  protocol.StudioRoleAdmin,
	}
}

func requireAction(caller protocol.UserRecord, act auth.Action, desc string) error {
	if auth.UserCan(caller, act) {
		return nil
	}
	return errs.NewWithDetail(
		errs.CodeForbidden,
		fmt.Sprintf("权限不足：当前账户【%s】(身份: %v) 未被授予【%s (%s)】权限", caller.Username, caller.EffectiveRoles(), desc, act),
		map[string]any{
			"required_action": string(act),
			"action_desc":     desc,
			"username":        caller.Username,
			"user_roles":      caller.EffectiveRoles(),
		},
	)
}

// AdminUpsertUser creates or updates a studio user account with one or multiple roles plus custom action permissions.
func (s *Service) AdminUpsertUser(ctx context.Context, caller protocol.UserRecord, in UpsertUserInput) (protocol.UserRecord, error) {
	if err := requireAction(caller, auth.ActionManageUsers, "管理账户与身份权限"); err != nil {
		return protocol.UserRecord{}, err
	}
	usr := strings.ToLower(strings.TrimSpace(in.Username))
	if !validUsernameRe.MatchString(usr) {
		return protocol.UserRecord{}, errs.New(errs.CodeInvalidArgument, "用户名需为 2~32 位字母、数字、下划线或连字符")
	}
	roles := protocol.NormalizeRoles(in.Roles, protocol.StudioRoleArtist)
	now := s.now()

	var target protocol.UserRecord
	if in.ID != "" {
		existing, ok, err := s.repo.GetUserByID(ctx, in.ID)
		if err != nil {
			return protocol.UserRecord{}, err
		}
		if ok {
			target = existing
		}
	}
	if target.ID == "" {
		if strings.TrimSpace(in.Password) == "" {
			in.Password = "telax123"
		}
		target.ID = randomHexID("usr", 6)
		target.CreatedAt = now
	}
	if strings.TrimSpace(in.Password) != "" {
		if len(strings.TrimSpace(in.Password)) < 6 {
			return protocol.UserRecord{}, errs.New(errs.CodeInvalidArgument, "密码长度不能少于 6 位")
		}
		h, err := auth.HashPassword(in.Password)
		if err != nil {
			return protocol.UserRecord{}, err
		}
		target.PasscodeHash = h
	}

	// Prevent disabling or stripping admin role from the sole active admin
	if target.ID == caller.ID && (in.Disabled || !auth.CanAny(roles, auth.ActionManageUsers)) {
		return protocol.UserRecord{}, errs.New(errs.CodeInvalidArgument, "不能停用当前正在操作的管理员账户或移除自身的管理员身份")
	}

	target.Username = usr
	target.DisplayName = firstNonEmpty(strings.TrimSpace(in.DisplayName), usr)
	target.Roles = roles
	target.GlobalRole = roles[0]
	target.CustomActions = cleanStringList(in.CustomActions)
	target.DeniedActions = cleanStringList(in.DeniedActions)
	target.Disabled = in.Disabled

	if err := s.repo.SaveUser(ctx, target); err != nil {
		return protocol.UserRecord{}, err
	}
	return target, nil
}

// AdminDeleteUser deletes a non-self user account and revokes all of their sessions.
func (s *Service) AdminDeleteUser(ctx context.Context, caller protocol.UserRecord, targetUserID string) error {
	if err := requireAction(caller, auth.ActionManageUsers, "删除账户"); err != nil {
		return err
	}
	if targetUserID == caller.ID || targetUserID == "usr_admin" {
		return errs.New(errs.CodeInvalidArgument, "不能删除主管理员或当前登录账户")
	}
	return s.repo.DeleteUser(ctx, targetUserID)
}

// AdminUpdateAuthPolicy updates self-registration and 30-day session auto-renewal policy.
func (s *Service) AdminUpdateAuthPolicy(ctx context.Context, caller protocol.UserRecord, p protocol.AuthPolicy) (protocol.AuthPolicy, error) {
	if err := requireAction(caller, auth.ActionManageUsers, "修改安全与保活策略"); err != nil {
		return protocol.AuthPolicy{}, err
	}
	if p.SessionTTLDays <= 0 {
		p.SessionTTLDays = 30
	}
	if p.SessionTTLDays > 365 {
		p.SessionTTLDays = 365
	}
	p.DefaultRegisterRoles = protocol.NormalizeRoles(p.DefaultRegisterRoles, protocol.StudioRoleArtist)
	p.DefaultResourcePerm = protocol.NormalizeResourcePerm(p.DefaultResourcePerm, protocol.PermReadDownload)
	if err := s.repo.SaveAuthPolicy(ctx, p); err != nil {
		return protocol.AuthPolicy{}, err
	}
	return p, nil
}

// AdminListSessions lists all 30-day user sessions for auditing and revocation.
func (s *Service) AdminListSessions(ctx context.Context, caller protocol.UserRecord) ([]protocol.UserSessionRecord, error) {
	if err := requireAction(caller, auth.ActionManageUsers, "查看会话列表"); err != nil {
		return nil, err
	}
	return s.repo.ListSessions(ctx)
}

// AdminRevokeSession immediately revokes a client session token.
func (s *Service) AdminRevokeSession(ctx context.Context, caller protocol.UserRecord, sessionID string) error {
	if err := requireAction(caller, auth.ActionManageUsers, "吊销客户端会话"); err != nil {
		return err
	}
	return s.LogoutSession(ctx, sessionID)
}

// ListResourcesForCaller returns public resources filtered and annotated with effective permissions capped by NodeMaxPerm.
func (s *Service) ListResourcesForCaller(ctx context.Context, caller protocol.UserRecord, adminMatrixView bool) ([]protocol.PublicResourceRecord, error) {
	all, err := s.repo.ListPublicResources(ctx)
	if err != nil {
		return nil, err
	}
	canManageRes := auth.UserCan(caller, auth.ActionManageResources) || auth.UserCan(caller, auth.ActionManageUsers)
	out := make([]protocol.PublicResourceRecord, 0, len(all))
	for _, r := range all {
		eff, granted, capped := studio.ResolveResourcePermission(r, caller.ID, canManageRes)
		r.MyPermission = eff
		r.MyGrantedPerm = granted
		r.CappedByNode = capped

		if adminMatrixView && canManageRes {
			out = append(out, r)
			continue
		}
		if eff == protocol.PermNone {
			continue
		}
		// Do not leak other users' ACL table to regular client accounts
		r.UserPermissions = nil
		if !eff.Allows(protocol.PermBrowse) {
			r.Files = nil
		}
		out = append(out, r)
	}
	return out, nil
}

// AdminConfigureResourceACL updates a public resource's metadata, default permission, or manual per-user permissions.
func (s *Service) AdminConfigureResourceACL(ctx context.Context, caller protocol.UserRecord, in ConfigureResourceACLInput) (protocol.PublicResourceRecord, error) {
	if !auth.UserCan(caller, auth.ActionManageResources) && !auth.UserCan(caller, auth.ActionManageUsers) {
		return protocol.PublicResourceRecord{}, requireAction(caller, auth.ActionManageResources, "配置公共资源用户权限")
	}
	res, ok, err := s.repo.GetPublicResource(ctx, strings.TrimSpace(in.ResourceID))
	if err != nil {
		return protocol.PublicResourceRecord{}, err
	}
	if !ok {
		return protocol.PublicResourceRecord{}, errs.New(errs.CodeNotFound, "公共资源不存在: "+in.ResourceID)
	}
	if strings.TrimSpace(in.Name) != "" {
		res.Name = strings.TrimSpace(in.Name)
	}
	if in.Description != "" {
		res.Description = strings.TrimSpace(in.Description)
	}
	if strings.TrimSpace(in.Category) != "" {
		res.Category = strings.TrimSpace(in.Category)
	}
	if in.DefaultUserPerm != nil {
		res.DefaultUserPerm = protocol.NormalizeResourcePerm(*in.DefaultUserPerm, protocol.PermBrowse)
	}
	if res.UserPermissions == nil {
		res.UserPermissions = make(map[string]protocol.ResourcePerm)
	}
	if in.UserPermissions != nil {
		for uid, perm := range in.UserPermissions {
			if strings.TrimSpace(uid) == "" {
				continue
			}
			if string(perm) == "inherit" || string(perm) == "" {
				delete(res.UserPermissions, uid)
			} else {
				res.UserPermissions[uid] = protocol.NormalizeResourcePerm(perm, protocol.PermNone)
			}
		}
	}
	if strings.TrimSpace(in.UserID) != "" && in.UserPerm != nil {
		if string(*in.UserPerm) == "inherit" || string(*in.UserPerm) == "" {
			delete(res.UserPermissions, strings.TrimSpace(in.UserID))
		} else {
			res.UserPermissions[strings.TrimSpace(in.UserID)] = protocol.NormalizeResourcePerm(*in.UserPerm, protocol.PermNone)
		}
	}
	res.UpdatedAt = s.now()
	if err := s.repo.UpsertPublicResource(ctx, res); err != nil {
		return protocol.PublicResourceRecord{}, err
	}
	canManageRes := auth.UserCan(caller, auth.ActionManageResources) || auth.UserCan(caller, auth.ActionManageUsers)
	eff, granted, capped := studio.ResolveResourcePermission(res, caller.ID, canManageRes)
	res.MyPermission = eff
	res.MyGrantedPerm = granted
	res.CappedByNode = capped
	return res, nil
}

// AuthorizeResourceOperation verifies both the user's Manager ACL grant AND the Node's physical MaxPermission ceiling.
func (s *Service) AuthorizeResourceOperation(
	ctx context.Context,
	caller protocol.UserRecord,
	resourceID string,
	need protocol.ResourcePerm,
	opLabel string,
) (protocol.PublicResourceRecord, studio.ComputeNode, error) {
	res, ok, err := s.repo.GetPublicResource(ctx, strings.TrimSpace(resourceID))
	if err != nil {
		return protocol.PublicResourceRecord{}, studio.ComputeNode{}, err
	}
	if !ok {
		return protocol.PublicResourceRecord{}, studio.ComputeNode{}, errs.New(errs.CodeNotFound, "公共资源不存在: "+resourceID)
	}
	canManageRes := auth.UserCan(caller, auth.ActionManageResources) || auth.UserCan(caller, auth.ActionManageUsers)
	eff, granted, _ := studio.ResolveResourcePermission(res, caller.ID, canManageRes)

	// 1. Check user's Manager grant BEFORE node ceiling if user doesn't even have Manager grant
	if !granted.Allows(need) {
		return protocol.PublicResourceRecord{}, studio.ComputeNode{}, errs.NewWithDetail(
			errs.CodeForbidden,
			fmt.Sprintf("权限不足：账户【%s】在公共资源【%s】的授权级别为【%s】，无法执行【%s】(需【%s】权限)",
				caller.Username, res.Name, granted.LabelCN(), opLabel, need.LabelCN()),
			map[string]any{
				"resource_id":   res.ID,
				"resource_name": res.Name,
				"granted_perm":  granted,
				"effective":     eff,
				"required_perm": need,
				"username":      caller.Username,
			},
		)
	}

	// 2. Check Node physical MaxPermission ceiling (blocks EVEN Manager Admins on read-only node directories!)
	if !res.NodeMaxPerm.Allows(need) {
		return protocol.PublicResourceRecord{}, studio.ComputeNode{}, errs.NewWithDetail(
			errs.CodeNodeCeilingBlocked,
			fmt.Sprintf("节点物理权限上限拦截：算力节点【%s】将资源目录【%s】锁定为最高【%s (%s)】，拒绝【%s】（管理端亦不可越权删改节点只读目录）",
				res.NodeName, res.Name, res.NodeMaxPerm.LabelCN(), res.NodeMaxPerm, opLabel),
			map[string]any{
				"resource_id":   res.ID,
				"resource_name": res.Name,
				"node_id":       res.NodeID,
				"node_name":     res.NodeName,
				"node_max_perm": res.NodeMaxPerm,
				"granted_perm":  granted,
				"required_perm": need,
			},
		)
	}

	node, ok, err := s.repo.GetNode(ctx, res.NodeID)
	if err != nil || !ok || !node.Online || strings.TrimSpace(node.P2PEndpoint) == "" {
		return protocol.PublicResourceRecord{}, studio.ComputeNode{}, errs.New(errs.CodeNotFound, "承载该公共资源的算力节点当前离线: "+res.NodeName)
	}
	return res, node, nil
}

// UpdateResourceFileList refreshes cached file entries on a public resource record after upload or delete.
func (s *Service) UpdateResourceFileList(ctx context.Context, resourceID string, dir protocol.NodeResourceDir) error {
	res, ok, err := s.repo.GetPublicResource(ctx, resourceID)
	if err != nil || !ok {
		return err
	}
	res.Files = dir.Files
	res.FileCount = dir.FileCount
	res.TotalBytes = dir.TotalBytes
	res.UpdatedAt = s.now()
	return s.repo.UpsertPublicResource(ctx, res)
}

func cleanStringList(in []string) []string {
	seen := make(map[string]bool, len(in))
	var out []string
	for _, s := range in {
		t := strings.TrimSpace(s)
		if t != "" && !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out
}
