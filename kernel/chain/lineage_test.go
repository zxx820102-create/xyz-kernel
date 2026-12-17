package chain

import (
	"encoding/json"
	"strings"
	"testing"
)

func lineageRows(to string) string {
	r := func(key, u, v, how string) string {
		return strings.Join([]string{"Z0", key, u, v, "x", how, "1", "", "Page_" + key, "rev" + key, "原句直说", "", "撑", "", "收", "秘密原句不得输出"}, "\t") + "\n"
	}
	return Header + "\n" + r("Z0-1", "根", "中", "原句直说") + r("k2", "中", to, "判词理由里的康复二字不得输出")
}

// A2CHAIN-4: the wish lineage tells the road only, never a quotation or a cure word.
func TestWishLineage(t *testing.T) {
	l, err := load(t, []byte(lineageRows(WishTarget))).WishLineage()
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Steps) != 2 || l.Root != (Key{"Z0", "Z0-1"}) || l.Steps[1].To != WishTarget || l.Steps[1].Page != "Page_k2" || l.Steps[1].Revision != "revk2" || len(l.WeakestSteps) == 0 {
		t.Fatalf("%+v", l)
	}
	raw, _ := json.Marshal(l)
	for _, banned := range append(LineageForbidden(), "秘密原句", "判词理由", "How", "Quote") {
		if strings.Contains(string(raw), banned) {
			t.Fatalf("lineage carries %q: %s", banned, raw)
		}
	}
}

func TestWishLineageFailsClosed(t *testing.T) {
	// unreachable target
	if _, err := load(t, []byte(lineageRows("别处"))).WishLineage(); err == nil {
		t.Fatal("unreachable target gave a lineage")
	}
	// a forbidden word in any output field blocks the whole lineage
	for _, w := range LineageForbidden() {
		dirty := strings.Replace(lineageRows(WishTarget), "\t根\t中\t", "\t根\t中"+w+"\t", 1)
		dirty = strings.Replace(dirty, "\t中\t"+WishTarget, "\t中"+w+"\t"+WishTarget, 1)
		if _, err := load(t, []byte(dirty)).WishLineage(); err == nil {
			t.Errorf("word %q passed", w)
		}
	}
}
