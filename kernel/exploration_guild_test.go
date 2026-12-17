package kernel

import "testing"

func TestBurnAfterReadTTLAndHumanAIExplorationGuild(t *testing.T) {
	// 1. Burn-After-Read & 30-Day TTL ("月后即焚") in 1-on-1 E2EE DM
	dm, err := NewDirectChannel("alice", "bob")
	if err != nil {
		t.Fatalf("NewDirectChannel: %v", err)
	}
	burnMsg, err := dm.SendEphemeral("alice", []byte("one-time secret hug"), true, 0)
	if err != nil {
		t.Fatalf("SendEphemeral burn: %v", err)
	}
	firstRead, err := dm.ReadAt(burnMsg, 1000)
	if err != nil || string(firstRead) != "one-time secret hug" {
		t.Fatalf("first read of burn-after-read failed: %q err=%v", string(firstRead), err)
	}
	// Second read MUST fail-closed because ciphertext was zeroed!
	if _, err := dm.ReadAt(burnMsg, 1001); err == nil {
		t.Fatalf("expected burn-after-read message to be destroyed after first read!")
	}
	// 30-day TTL ("月后即焚") expires cleanly after 2,592,000 seconds
	ttlMsg, err := dm.SendEphemeral("bob", []byte("30-day temporary note"), false, 1000+2592000)
	if err != nil {
		t.Fatalf("SendEphemeral ttl: %v", err)
	}
	if _, err := dm.ReadAt(ttlMsg, 1000+2592001); err == nil {
		t.Fatalf("expected expired 30-day TTL message to auto-burn!")
	}

	// 2. Human + AI Collaborative Exploration Guild on 13.8B-Year Cosmic Topic
	guild, err := NewExplorationGuild("3.8Ga Origin of Genetic Code", "life_sciences", "dr-lin")
	if err != nil {
		t.Fatalf("NewExplorationGuild: %v", err)
	}
	guild.JoinMember("student-maya", RoleResearcher, false)
	guild.JoinMember("verifier-kai", RoleVerifier, false)
	guild.JoinMember("agent-agy", RoleAICopilot, true)

	// Guild members chat privately in their E2EE Group Circle
	chatMsg, err := guild.Circle.SendGroupMessage("agent-agy", []byte("Found 3 primary RNA-world papers to cross-check"))
	if err != nil {
		t.Fatalf("guild chat send: %v", err)
	}
	if got, err := guild.Circle.ReadGroupMessage("dr-lin", chatMsg); err != nil || len(got) == 0 {
		t.Fatalf("guild chat read failed: %v", err)
	}

	// Assign falsifiable task -> self-verify blocked -> independent non-author verifies!
	task, err := guild.AssignTask("Map ribozyme replication rates", "student-maya", "Replication error rate exceeds Eigen threshold")
	if err != nil {
		t.Fatalf("AssignTask: %v", err)
	}
	if err := guild.VerifyTaskComplete(task.TaskID, "student-maya"); err == nil {
		t.Fatalf("expected ERR_GUILD_SELF_VERIFY_FORBIDDEN")
	}
	if err := guild.VerifyTaskComplete(task.TaskID, "verifier-kai"); err != nil {
		t.Fatalf("VerifyTaskComplete: %v", err)
	}
	if guild.VerifiedDone != 1 {
		t.Fatalf("expected VerifiedDone=1, got %d", guild.VerifiedDone)
	}

	t.Logf("EPHEMERAL MESSAGING + HUMAN-AI GUILD: BurnAfterRead=PASS 30DayTTL=PASS | Guild(%s, 4 members incl. AI)=1 verified task", guild.Topic)
}
