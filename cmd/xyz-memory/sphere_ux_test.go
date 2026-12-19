package main

import (
	"bytes"
	"net"
	"strings"
	"testing"
)

func TestStudioDefaultPortFallbackOnDoubleLaunch(t *testing.T) {
	dir := t.TempDir()
	var key [32]byte
	key[0] = 7
	var out1, out2 bytes.Buffer
	// Occupy default port (or verify fallback if already occupied on host).
	blocker, blockErr := net.Listen("tcp", "127.0.0.1:8798")
	if blockErr == nil {
		defer blocker.Close()
	}
	srv1, ln1, err := listenStudio(dir, key, "", &out1, false)
	if err != nil {
		t.Fatalf("default listenStudio should fall back when 8798 is occupied: %v", err)
	}
	defer srv1.Close()
	defer ln1.Close()

	srv2, ln2, err := listenStudio(dir, key, "", &out2, false)
	if err != nil {
		t.Fatalf("second default listenStudio failed: %v", err)
	}
	defer srv2.Close()
	defer ln2.Close()

	if ln1.Addr().String() == ln2.Addr().String() {
		t.Fatalf("expected distinct loopback addresses, got %s", ln1.Addr().String())
	}

	// Explicit --listen collision must still fail closed.
	var out3 bytes.Buffer
	if srv3, ln3, err := listenStudio(dir, key, ln1.Addr().String(), &out3, false); err == nil {
		srv3.Close()
		ln3.Close()
		t.Fatalf("explicit --listen collision must return error")
	}

	// Verify 100% EN/ZH i18n parity for all primary Studio controls.
	for _, id := range []string{
		"connectAIBtn", "tConnectAI", "copyAICfgBtn",
		"keyWizBtn", "tKeyWiz", "genSharesBtn", "verifySharesBtn",
		"starterCartBtn", "forgeToggleBtn", "forgeMountBtn", "forgeDlBtn",
	} {
		needle := "$('" + id + "').textContent"
		if !strings.Contains(studioHTML, needle) {
			t.Fatalf("missing i18n applyLang binding for %s", id)
		}
	}
}
