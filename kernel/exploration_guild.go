package kernel

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// GuildRole defines clear, voluntary division of labor inside a Human + AI Exploration Guild.
type GuildRole string

const (
	RoleSteward    GuildRole = "steward"    // coordinates goals & welcomes newcomers
	RoleResearcher GuildRole = "researcher" // explores primary evidence & drafts findings
	RoleVerifier   GuildRole = "verifier"   // independent non-author falsifier & auditor
	RoleBuilder    GuildRole = "builder"    // turns discoveries into working code/tools/art
	RoleAICopilot  GuildRole = "ai_copilot" // AI collaborator assisting humans transparently
)

// GuildMember represents one human or AI participant in a collaborative Guild.
type GuildMember struct {
	MemberID string    `json:"member_id"`
	Role     GuildRole `json:"role"`
	IsAI     bool      `json:"is_ai"`
}

// GuildTask is one atomic, verifiable work slice owned by a Guild member and verified by a non-author.
type GuildTask struct {
	TaskID     string `json:"task_id"`
	Title      string `json:"title"`
	OwnerID    string `json:"owner_id"`
	VerifierID string `json:"verifier_id,omitempty"`
	Falsifier  string `json:"falsifier"`
	Completed  bool   `json:"completed"`
}

// ExplorationGuild unites WeChat/QQ group warmth, Reddit topic-community depth, and Human+AI
// collaborative research around any topic across the 13.8-billion-year cosmic timeline!
type ExplorationGuild struct {
	GuildID      string                 `json:"guild_id"`
	Topic        string                 `json:"topic"`      // e.g. "3.8Ga Origin of DNA" or "Pediatric Healing"
	Discipline   string                 `json:"discipline"` // e.g. "life_sciences", "medicine", "systems"
	Members      map[string]GuildMember `json:"members"`
	Tasks        map[string]*GuildTask  `json:"tasks"`
	Circle       *GroupCircle           `json:"-"` // E2EE group chat with epoch key rotation
	VerifiedDone int                    `json:"verified_done"`
}

// NewExplorationGuild creates a voluntary Human+AI collaboration squad with its own E2EE chat circle.
func NewExplorationGuild(topic, discipline, founderID string) (*ExplorationGuild, error) {
	if topic == "" || founderID == "" {
		return nil, fmt.Errorf("ERR_GUILD_INVALID_ARGS")
	}
	circle, err := NewGroupCircle(topic, []string{founderID})
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256([]byte("xyz-guild-v1|" + discipline + "|" + topic + "|" + founderID))
	g := &ExplorationGuild{
		GuildID:    "guild:" + hex.EncodeToString(sum[:6]),
		Topic:      topic,
		Discipline: discipline,
		Members: map[string]GuildMember{
			founderID: {MemberID: founderID, Role: RoleSteward, IsAI: false},
		},
		Tasks:  make(map[string]*GuildTask),
		Circle: circle,
	}
	return g, nil
}

// JoinMember welcomes a human or transparent AI copilot into the Guild with a clear role.
func (g *ExplorationGuild) JoinMember(memberID string, role GuildRole, isAI bool) {
	g.Members[memberID] = GuildMember{MemberID: memberID, Role: role, IsAI: isAI}
	g.Circle.Members[memberID] = true
}

// AssignTask creates a falsifiable collaborative task assigned to an active member.
func (g *ExplorationGuild) AssignTask(title, ownerID, falsifier string) (*GuildTask, error) {
	if _, ok := g.Members[ownerID]; !ok {
		return nil, fmt.Errorf("ERR_GUILD_OWNER_NOT_MEMBER:%s", ownerID)
	}
	if title == "" || falsifier == "" {
		return nil, fmt.Errorf("ERR_GUILD_TASK_NEEDS_TITLE_AND_FALSIFIER")
	}
	sum := sha256.Sum256([]byte(g.GuildID + "|" + title + "|" + ownerID))
	id := hex.EncodeToString(sum[:6])
	t := &GuildTask{TaskID: id, Title: title, OwnerID: ownerID, Falsifier: falsifier}
	g.Tasks[id] = t
	return t, nil
}

// VerifyTaskComplete enforces independent non-author verification inside the Guild before marking done.
func (g *ExplorationGuild) VerifyTaskComplete(taskID, verifierID string) error {
	task, ok := g.Tasks[taskID]
	if !ok {
		return fmt.Errorf("ERR_GUILD_TASK_NOT_FOUND:%s", taskID)
	}
	if _, isMem := g.Members[verifierID]; !isMem {
		return fmt.Errorf("ERR_GUILD_VERIFIER_NOT_MEMBER:%s", verifierID)
	}
	if verifierID == task.OwnerID {
		return fmt.Errorf("ERR_GUILD_SELF_VERIFY_FORBIDDEN")
	}
	if !task.Completed {
		task.Completed = true
		task.VerifierID = verifierID
		g.VerifiedDone++
	}
	return nil
}
