package save

import (
	"context"
	"slices"

	"github.com/wahhheee/aint/internal/pkg/jsonx"
)

// Versions 是某回合在兄弟节点（同一父节点的多个版本）中的位置，用于"‹ 2/3 ›"切换。
type Versions struct {
	Index int      `json:"index"` // 1 起
	Count int      `json:"count"`
	IDs   []string `json:"ids,omitzero"` // 各版本的节点 ID（按创建先后）；只有一个版本时省略
}

// TimelineNode 是时间线中的一个节点（只含展示所需字段）。
// 回合节点带显示项与版本信息；编辑节点带注记（玩家修改了状态或记忆）；整理节点只标出位置。
type TimelineNode struct {
	ID         string        `json:"id"`
	ParentID   string        `json:"parent_id"`
	Kind       NodeKind      `json:"kind"`
	Status     NodeStatus    `json:"status"`
	TurnNo     int           `json:"turn_no"`
	CreatedAt  int64         `json:"created_at"`
	Display    []DisplayItem `json:"display"`
	Notes      []string      `json:"notes,omitzero"`
	Stop       string        `json:"stop,omitzero"`
	Error      string        `json:"error,omitzero"`
	EditedFrom string        `json:"edited_from,omitzero"` // 修改正文得到的版本：原回合的节点 ID
	Versions   Versions      `json:"versions"`
	// 整理节点：写成交接摘要的回合区间与保留原文的起点
	SummaryFrom   int    `json:"summary_from,omitzero"`
	CompactReason string `json:"compact_reason,omitzero"`
	SummaryTo     int    `json:"summary_to,omitzero"`
	KeepFromTurn  int    `json:"keep_from_turn,omitzero"`
}

// Timeline 是当前分支的时间线（分页，向前加载）。
type Timeline struct {
	SaveID   string         `json:"save_id"`
	HeadID   string         `json:"head_id"`
	Nodes    []TimelineNode `json:"nodes"`
	HasMore  bool           `json:"has_more"`  // 更早的回合还有
	HasLater bool           `json:"has_later"` // head 之后还有内容（回到了更早的回合）：继续游玩会开启新分支
}

// Timeline 返回进度线上的节点（回合、编辑、整理），before 为空时取最新的 limit 个，否则取 before 之前的 limit 个。
// 补选项节点绑定原回合，即使附在分页边界之后，也属于该回合的展示内容。
func (s *Service) Timeline(ctx context.Context, saveID, before string, limit int) (*Timeline, error) {
	sv, line, err := s.ProgressLine(ctx, saveID)
	if err != nil {
		return nil, err
	}
	turns := slices.DeleteFunc(slices.Clone(line), func(n *Node) bool { return n.Kind == KindRoot || n.Kind == KindChoices })
	if before != "" {
		if i := slices.IndexFunc(turns, func(n *Node) bool { return n.ID == before }); i >= 0 {
			turns = turns[:i]
		}
	}
	tl := &Timeline{SaveID: saveID, HeadID: sv.HeadNodeID, Nodes: []TimelineNode{}}
	if tl.HasLater, err = hasChildren(ctx, s.db.Read(), saveID, sv.HeadNodeID); err != nil {
		return nil, err
	}
	if limit > 0 && len(turns) > limit {
		tl.HasMore = true
		turns = turns[len(turns)-limit:]
	}
	var parents []string
	for _, n := range turns {
		if n.Kind == KindTurn {
			parents = append(parents, versionParent(n))
		}
	}
	groups, err := s.siblingGroups(ctx, saveID, parents)
	if err != nil {
		return nil, err
	}
	choices := make(map[string][]*Node)
	for _, n := range line {
		if n.Kind == KindChoices && n.Meta.Operation != nil {
			id := n.Meta.Operation.NodeID
			choices[id] = append(choices[id], n)
		}
	}
	for _, n := range turns {
		tn := TimelineNode{
			ID: n.ID, ParentID: n.ParentID, Kind: n.Kind, Status: n.Status, TurnNo: n.TurnNo, CreatedAt: n.CreatedAt,
			Display: []DisplayItem{}, Notes: n.Notes, Stop: n.Meta.Stop, Error: n.Meta.Error, EditedFrom: n.Meta.EditedFrom,
			SummaryFrom: n.Meta.SummaryFrom, SummaryTo: n.Meta.SummaryTo, KeepFromTurn: n.Meta.KeepFromTurn, CompactReason: n.Meta.CompactReason,
		}
		if n.Kind == KindTurn {
			if tn.Display, err = s.TurnDisplay(ctx, choices[n.ID], n); err != nil {
				return nil, err
			}
			tn.Versions = turnVersions(n.ID, groups[versionParent(n)])
		}
		tl.Nodes = append(tl.Nodes, tn)
	}
	return tl, nil
}

// Siblings 返回与回合 n 同一父节点的全部回合版本（按创建先后），含 n 自身。
func (s *Service) Siblings(ctx context.Context, n *Node) ([]string, error) {
	parent := versionParent(n)
	groups, err := s.siblingGroups(ctx, n.SaveID, []string{parent})
	return groups[parent], err
}

// 重写期间的整理可能改变节点的物理父级。版本切换按回合的逻辑父级分组。
func versionParent(n *Node) string {
	if n.Meta.VersionParent != "" {
		return n.Meta.VersionParent
	}
	return n.ParentID
}

func (s *Service) siblingGroups(ctx context.Context, saveID string, parents []string) (map[string][]string, error) {
	if len(parents) == 0 {
		return nil, nil
	}
	keys, err := jsonx.Marshal(parents)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Read().QueryContext(ctx, `
		SELECT id, COALESCE(NULLIF(json_extract(meta, '$.version_parent'), ''), parent_id) AS version_group
		FROM nodes WHERE save_id = ? AND kind = 'turn' AND version_group IN (SELECT value FROM json_each(?))
		ORDER BY created_at, id`, saveID, string(keys))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string][]string)
	for rows.Next() {
		var id, parent string
		if err := rows.Scan(&id, &parent); err != nil {
			return nil, err
		}
		out[parent] = append(out[parent], id)
	}
	return out, rows.Err()
}

func turnVersions(id string, sibs []string) Versions {
	v := Versions{Index: 1, Count: len(sibs)}
	if i := slices.Index(sibs, id); i >= 0 {
		v.Index = i + 1
	}
	if len(sibs) > 1 {
		v.IDs = sibs
	}
	return v
}

// TurnDisplay 返回回合正文和当前进度线上附着于它的选项，不改变原回合的存储内容。
func (s *Service) TurnDisplay(ctx context.Context, line []*Node, turn *Node) ([]DisplayItem, error) {
	items, err := s.LoadDisplay(ctx, turn.DisplayHash)
	if err != nil {
		return nil, err
	}
	for _, n := range line {
		if n.Kind != KindChoices || n.Meta.Operation == nil || n.Meta.Operation.NodeID != turn.ID {
			continue
		}
		extra, err := s.LoadDisplay(ctx, n.DisplayHash)
		if err != nil {
			return nil, err
		}
		items = append(items, extra...)
	}
	return items, nil
}
