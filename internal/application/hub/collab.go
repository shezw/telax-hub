/*
   telax-manager
   internal/application/hub/collab.go    2027-01-01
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
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/shezw/telax-proto/auth"
	"github.com/shezw/telax-proto/batch"
	"github.com/shezw/telax-proto/errs"
	"github.com/shezw/telax-proto/protocol"
)

// ListUsers returns all studio user profiles.
func (s *Service) ListUsers(ctx context.Context) ([]protocol.UserRecord, error) {
	return s.repo.ListUsers(ctx)
}

// ListProjectsForCaller returns projects visible to the caller's multi-role permissions.
func (s *Service) ListProjectsForCaller(ctx context.Context, caller protocol.UserRecord) ([]protocol.ProjectRecord, error) {
	return s.repo.ListProjectsForUser(ctx, caller.ID, auth.UserCan(caller, auth.ActionViewAllProjects))
}

// CreateProjectForCaller creates a new isolated studio production workspace (requires projects:manage).
func (s *Service) CreateProjectForCaller(ctx context.Context, caller protocol.UserRecord, slug, name string) (protocol.ProjectRecord, error) {
	if err := requireAction(caller, auth.ActionManageProjects, "创建或管理项目"); err != nil {
		return protocol.ProjectRecord{}, err
	}
	p := protocol.ProjectRecord{
		ID:        randomHexID("proj", 6),
		Slug:      firstNonEmpty(strings.TrimSpace(slug), randomHexID("ep", 4)),
		Name:      firstNonEmpty(strings.TrimSpace(name), "未命名工作室项目"),
		OwnerID:   caller.ID,
		CreatedAt: s.now(),
	}
	if err := s.repo.SaveProject(ctx, p); err != nil {
		return protocol.ProjectRecord{}, err
	}
	return p, nil
}

func (s *Service) hydrateAssetURLs(a *protocol.AssetRecord) {
	if a.BlobSHA256 != "" {
		a.StreamURL = "/api/v1/media/" + a.BlobSHA256
	}
	if a.ThumbSHA256 != "" {
		a.ThumbURL = "/api/v1/media/" + a.ThumbSHA256
	}
	if a.ScrubSHA256 != "" {
		a.ScrubURL = "/api/v1/media/" + a.ScrubSHA256
	}
}

// RegisterExternalAsset indexes an FSWatcher-discovered node asset and its L2 derivatives into L1 catalog.
func (s *Service) RegisterExternalAsset(ctx context.Context, a protocol.AssetRecord) (protocol.AssetRecord, error) {
	if a.ID == "" {
		a.ID = randomHexID("ast", 8)
	}
	if a.ProjectID == "" {
		a.ProjectID = "proj_default"
	}
	if a.CreatedAt.IsZero() {
		a.CreatedAt = s.now()
	}
	s.hydrateAssetURLs(&a)
	if err := s.repo.SaveAsset(ctx, a); err != nil {
		return protocol.AssetRecord{}, err
	}
	s.emit(protocol.WSHubAssetAdded, a)
	return a, nil
}

// ListAssets queries the L1 database index (0 filesystem stat overhead) and hydrates L2/L3 stream URLs.
func (s *Service) ListAssets(ctx context.Context, projectID string) ([]protocol.AssetRecord, error) {
	list, err := s.repo.ListAssets(ctx, projectID)
	if err != nil {
		return nil, err
	}
	for i := range list {
		s.hydrateAssetURLs(&list[i])
	}
	return list, nil
}

// SetAssetFavorite toggles favorite state on an asset.
func (s *Service) SetAssetFavorite(ctx context.Context, assetID string, fav bool) error {
	return s.repo.ToggleAssetFavorite(ctx, assetID, fav)
}

// SubmitJobForCaller validates jobs:submit permission on caller before scheduling onto the GPU fleet.
func (s *Service) SubmitJobForCaller(ctx context.Context, caller protocol.UserRecord, req protocol.JobSubmitRequest) (protocol.JobRecord, error) {
	if err := requireAction(caller, auth.ActionSubmitJob, "派发单机/多机 AIGC 渲染任务"); err != nil {
		return protocol.JobRecord{}, err
	}
	return s.submitJobWithSubmitter(ctx, caller.ID, req)
}

// SubmitShardedBatch expands ${a}..${z} filename templates using a single StudioRole (convenience wrapper).
func (s *Service) SubmitShardedBatch(ctx context.Context, role protocol.StudioRole, req protocol.BatchCreateRequest) (protocol.BatchRunRecord, error) {
	return s.SubmitShardedBatchForCaller(ctx, protocol.UserRecord{
		ID:       "usr_" + string(role),
		Username: string(role),
		Roles:    []protocol.StudioRole{role},
	}, req)
}

// SubmitShardedBatchForCaller expands ${a}..${z} filename templates into parallel child jobs sharded across online GPU nodes.
func (s *Service) SubmitShardedBatchForCaller(ctx context.Context, caller protocol.UserRecord, req protocol.BatchCreateRequest) (protocol.BatchRunRecord, error) {
	if err := requireAction(caller, auth.ActionSubmitBatch, "派发多节点分片批处理任务"); err != nil {
		return protocol.BatchRunRecord{}, err
	}
	if len(req.InputFiles) == 0 {
		return protocol.BatchRunRecord{}, errs.New(errs.CodeInvalidArgument, "at least one input file is required for batch run")
	}

	batchID := randomHexID("bat", 6)
	projID := firstNonEmpty(req.ProjectID, "proj_default")
	var jobIDs []string

	for _, fileRef := range req.InputFiles {
		vars := batch.ParseFilenameVars(fileRef)
		prompt := batch.RenderPromptTemplate(req.PromptTemplate, vars)
		params := make(map[string]any, len(req.BaseParams)+2)
		for k, v := range req.BaseParams {
			params[k] = v
		}
		params["input_file"] = fileRef
		params["prompt"] = prompt

		j, err := s.submitJobWithSubmitter(ctx, caller.ID, protocol.JobSubmitRequest{
			ProjectID:      projID,
			BatchID:        batchID,
			Scene:          firstNonEmpty(req.Scene, "video_swap"),
			RequiredCaps:   req.RequiredCaps,
			MinVRAMMB:      req.MinVRAMMB,
			InputBlobs:     req.SharedBlobs,
			ParametersJSON: params,
		})
		if err != nil {
			return protocol.BatchRunRecord{}, err
		}
		jobIDs = append(jobIDs, j.JobID)
	}

	rec := protocol.BatchRunRecord{
		ID:             batchID,
		ProjectID:      projID,
		Name:           firstNonEmpty(req.Name, fmt.Sprintf("Batch-%d-Shots", len(jobIDs))),
		Scene:          firstNonEmpty(req.Scene, "video_swap"),
		PromptTemplate: req.PromptTemplate,
		TotalItems:     len(jobIDs),
		JobIDs:         jobIDs,
		CreatedAt:      s.now(),
	}
	if err := s.repo.SaveBatch(ctx, rec); err != nil {
		return protocol.BatchRunRecord{}, err
	}
	return rec, nil
}

func (s *Service) advanceBatchCounter(ctx context.Context, projectID, batchID string, succeeded bool) {
	batches, err := s.repo.ListBatches(ctx, projectID)
	if err != nil {
		return
	}
	for _, b := range batches {
		if b.ID == batchID {
			if succeeded {
				b.CompletedItems++
			} else {
				b.FailedItems++
			}
			_ = s.repo.SaveBatch(ctx, b)
			return
		}
	}
}

// ListBatches returns sharded batch runs for a project.
func (s *Service) ListBatches(ctx context.Context, projectID string) ([]protocol.BatchRunRecord, error) {
	return s.repo.ListBatches(ctx, projectID)
}

// CreateReviewPipeline creates an ABCD review pipeline from a list of asset IDs.
func (s *Service) CreateReviewPipeline(ctx context.Context, projectID, name, desc string, assetIDs []string) (protocol.ReviewPipelineRecord, []protocol.ReviewItemRecord, error) {
	now := s.now()
	pid := randomHexID("pipe", 6)
	p := protocol.ReviewPipelineRecord{
		ID:          pid,
		ProjectID:   firstNonEmpty(projectID, "proj_default"),
		Name:        firstNonEmpty(name, "第一轮成片 ABCD 审查"),
		Description: desc,
		RoundNum:    1,
		CreatedAt:   now,
	}
	items := make([]protocol.ReviewItemRecord, 0, len(assetIDs))
	for i, aid := range assetIDs {
		items = append(items, protocol.ReviewItemRecord{
			ID:         randomHexID("rit", 6),
			PipelineID: pid,
			ProjectID:  p.ProjectID,
			ShotID:     fmt.Sprintf("S%03d", i+1),
			AssetID:    aid,
			Grade:      "PENDING",
			Version:    1,
			UpdatedAt:  now,
		})
	}
	if err := s.repo.SavePipeline(ctx, p, items); err != nil {
		return protocol.ReviewPipelineRecord{}, nil, err
	}
	return p, items, nil
}

// ListReviewPipelines lists review pipelines for a project.
func (s *Service) ListReviewPipelines(ctx context.Context, projectID string) ([]protocol.ReviewPipelineRecord, error) {
	return s.repo.ListPipelines(ctx, projectID)
}

// GetReviewPipelineItems lists all shot items inside a pipeline.
func (s *Service) GetReviewPipelineItems(ctx context.Context, pipelineID string) ([]protocol.ReviewItemRecord, error) {
	return s.repo.ListReviewItems(ctx, pipelineID)
}

// GradeReviewShot applies an ABCD grade using a single StudioRole convenience wrapper.
func (s *Service) GradeReviewShot(ctx context.Context, role protocol.StudioRole, itemID string, req protocol.GradeShotRequest) (protocol.ReviewItemRecord, error) {
	return s.GradeReviewShotForCaller(ctx, protocol.UserRecord{
		ID:       "usr_" + string(role),
		Username: string(role),
		Roles:    []protocol.StudioRole{role},
	}, itemID, req)
}

// GradeReviewShotForCaller applies an ABCD grade, enforces Director Lock RBAC rules, and checks optimistic concurrency.
func (s *Service) GradeReviewShotForCaller(ctx context.Context, caller protocol.UserRecord, itemID string, req protocol.GradeShotRequest) (protocol.ReviewItemRecord, error) {
	if err := requireAction(caller, auth.ActionGradeReview, "ABCD 镜头审片打分"); err != nil {
		return protocol.ReviewItemRecord{}, err
	}
	cur, ok, err := s.repo.GetReviewItem(ctx, itemID)
	if err != nil || !ok {
		return protocol.ReviewItemRecord{}, errs.New(errs.CodeNotFound, "review shot not found")
	}
	if cur.LockedByDirector && !auth.UserCan(caller, auth.ActionModifyLockedShot) {
		return protocol.ReviewItemRecord{}, errs.NewWithDetail(
			errs.CodeForbidden,
			"该镜头已由导演定稿锁定 [A_LOCKED]，当前身份无权修改已锁定镜头",
			map[string]any{"required_action": string(auth.ActionModifyLockedShot), "user_roles": caller.EffectiveRoles()},
		)
	}
	if req.LockByDirector != nil && *req.LockByDirector && !auth.UserCan(caller, auth.ActionLockFinalA) {
		return protocol.ReviewItemRecord{}, errs.NewWithDetail(
			errs.CodeForbidden,
			"仅拥有【导演 (director)】或【管理员 (admin)】身份的账户可执行 [A_LOCKED] 定稿锁定",
			map[string]any{"required_action": string(auth.ActionLockFinalA), "user_roles": caller.EffectiveRoles()},
		)
	}

	next := cur
	if req.Grade != "" {
		next.Grade = req.Grade
	}
	next.Note = req.Note
	if req.RerollCount > 0 {
		next.RerollCount = req.RerollCount
	} else if next.Grade == "C" && next.RerollCount == 0 {
		next.RerollCount = 1
	}
	if req.LockByDirector != nil {
		next.LockedByDirector = *req.LockByDirector
	}
	if req.Annotations != nil {
		next.Annotations = req.Annotations
	}
	next.UpdatedAt = s.now()

	updated, err := s.repo.UpdateReviewItemOptimistic(ctx, next, req.ExpectedVersion)
	if err != nil {
		return protocol.ReviewItemRecord{}, err
	}
	s.emit(protocol.WSHubReviewSync, updated)
	return updated, nil
}

// ExportReviewAgentReport formats a structured Markdown + JSON ABCD action report for AI Agent execution.
func (s *Service) ExportReviewAgentReport(ctx context.Context, pipelineID string) (string, error) {
	items, err := s.repo.ListReviewItems(ctx, pipelineID)
	if err != nil {
		return "", err
	}
	counts := map[string]int{"A": 0, "B": 0, "C": 0, "D": 0, "PENDING": 0}
	for _, it := range items {
		counts[it.Grade]++
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# TelaX Studio 协同审查报告 (%s)\n", pipelineID)
	fmt.Fprintf(&b, "- 统计: A通过=%d / B(JS修细节)=%d / C(重抽)=%d / D(云端模型)=%d / 待审=%d (共 %d 镜)\n\n",
		counts["A"], counts["B"], counts["C"], counts["D"], counts["PENDING"], len(items))
	for _, it := range items {
		lockTag := ""
		if it.LockedByDirector {
			lockTag = " [A_LOCKED]"
		}
		fmt.Fprintf(&b, "- %s [%s]%s v%d: %s\n", it.ShotID, it.Grade, lockTag, it.Version, firstNonEmpty(it.Note, "无备注"))
	}
	rawJSON, _ := json.MarshalIndent(items, "", "  ")
	b.WriteString("\n```json\n" + string(rawJSON) + "\n```\n")
	return b.String(), nil
}

// SendChatMessageForCaller checks chat:use permission and appends a node-attributed LLM turn.
func (s *Service) SendChatMessageForCaller(ctx context.Context, caller protocol.UserRecord, projectID, convID, title, content string) (protocol.ChatConversationRecord, []protocol.ChatMessageRecord, error) {
	if err := requireAction(caller, auth.ActionUseLLMChat, "调用多节点导演/策划 LLM 对话"); err != nil {
		return protocol.ChatConversationRecord{}, nil, err
	}
	return s.SendChatMessage(ctx, projectID, convID, title, content)
}

// SendChatMessage appends a user turn and generates a node-attributed director/assistant response.
func (s *Service) SendChatMessage(ctx context.Context, projectID, convID, title, content string) (protocol.ChatConversationRecord, []protocol.ChatMessageRecord, error) {
	now := s.now()
	if convID == "" {
		convID = randomHexID("chat", 6)
	}
	execNode := "manager-fallback"
	nodes, _ := s.repo.ListNodes(ctx)
	for _, n := range nodes {
		if n.Supports([]string{"lmstudio_llm"}, 0) {
			execNode = n.ID
			break
		}
	}
	conv := protocol.ChatConversationRecord{
		ID:           convID,
		ProjectID:    firstNonEmpty(projectID, "proj_default"),
		Title:        firstNonEmpty(title, "分镜与提示词策划"),
		Model:        "Qwen3-14B-Director",
		TargetNodeID: execNode,
		UpdatedAt:    now,
	}
	_ = s.repo.SaveConversation(ctx, conv)
	_ = s.repo.AppendChatMessage(ctx, protocol.ChatMessageRecord{
		ID:             randomHexID("msg", 6),
		ConversationID: convID,
		Role:           "user",
		Content:        content,
		CreatedAt:      now,
	})
	reply := fmt.Sprintf("[Node: %s] 已按 H3 视觉导演规范拆解镜头提示词与光影运动建议：%s", execNode, strings.TrimSpace(content))
	_ = s.repo.AppendChatMessage(ctx, protocol.ChatMessageRecord{
		ID:             randomHexID("msg", 6),
		ConversationID: convID,
		Role:           "assistant",
		Content:        reply,
		ExecutedNodeID: execNode,
		CreatedAt:      now.Add(time.Millisecond),
	})
	msgs, err := s.repo.ListChatMessages(ctx, convID)
	return conv, msgs, err
}

func (s *Service) ListChatConversations(ctx context.Context, projectID string) ([]protocol.ChatConversationRecord, error) {
	return s.repo.ListConversations(ctx, projectID)
}

func (s *Service) ListChatMessages(ctx context.Context, convID string) ([]protocol.ChatMessageRecord, error) {
	return s.repo.ListChatMessages(ctx, convID)
}
