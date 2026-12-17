package kernel

import (
	"errors"
	"os"
	"testing"
)

// F10：写盘失败必须报错，并且内存里不能留下没存住的心愿 / 提议 / 确认。
func TestCareNodePersistFailureRollsBackMemory(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root 不受目录只读限制")
	}
	dir := t.TempDir()
	n, err := OpenP2PCareNode(dir, "Alice")
	if err != nil {
		t.Fatal(err)
	}
	ok, err := n.PostWish("Alice", "能存下的心愿")
	if err != nil {
		t.Fatal(err)
	}
	// POSIX：chmod 0o555；Windows：把 care_node_state.json 占成同名目录，Rename 必败
	unblock := blockCareWrites(t, dir, "care_node_state.json")

	if _, err := n.PostWish("Alice", "存不下的心愿"); !errors.Is(err, ErrCarePersist) {
		t.Fatalf("PostWish 写盘失败应返回 %s，得 %v", ErrCarePersist, err)
	}
	if _, err := n.OfferHelp(ok.ID, "peer-bob", "Bob", "我来帮"); !errors.Is(err, ErrCarePersist) {
		t.Fatalf("OfferHelp 写盘失败应返回 %s，得 %v", ErrCarePersist, err)
	}
	snap, list := n.Snapshot()
	if len(list) != 1 || list[0].ID != ok.ID || list[0].Status != "open" || list[0].OfferBy != "" {
		t.Fatalf("回滚后应只剩原来那条且仍是 open: %+v", list)
	}
	// 解锁写盘，正常提议，再锁住确认
	unblock()
	if _, err := n.OfferHelp(ok.ID, "peer-bob", "Bob", "我来帮"); err != nil {
		t.Fatal(err)
	}
	unblock = blockCareWrites(t, dir, "care_node_state.json")
	_ = unblock
	love := snap.LoveIndex
	if _, err := n.ConfirmCareReceived(ok.ID, snap.NodeID, "谢谢"); !errors.Is(err, ErrCarePersist) {
		t.Fatalf("Confirm 写盘失败应返回 %s，得 %v", ErrCarePersist, err)
	}
	after, list := n.Snapshot()
	if list[0].Status != "offered" || after.LoveIndex != love || after.TimebankCredits["Bob"] != 0 {
		t.Fatalf("确认失败后应保持 offered 且不发积分: %+v love=%v credits=%v", list[0], after.LoveIndex, after.TimebankCredits)
	}
}
