package kernel

import (
	"path/filepath"
	"testing"
)

func TestXYZLangHomoiconicInsideXYZCapsuleAndFuelSafety(t *testing.T) {
	// 1. Write a real XYZ-Lang self-verifying program (X=data, Y=proof hash, Z=assertion)
	src := `
		# Compute 6 * 7 = 42, store on X-axis, hash on Y-axis, self-assert on Z-axis
		PUSH 6
		PUSH 7
		MUL
		X.PUT answer
		X.GET answer
		PUSH 42
		Z.ASSERT_EQ
		X.GET answer
		Y.HASH
		HALT
	`
	prog := CompileXYZLang(src)

	// 2. Embed the program directly inside a universal .xyz file (Code == Data == Proof!)
	store := NewContentBlobStore()
	base := NewBaseCoWLayer("main", store)
	base.Write("lang/verify_42.xyzl", []byte(prog.Source))
	xyzFile := filepath.Join(t.TempDir(), "homoiconic.xyz")
	if _, err := ExportCoWToCapsule(xyzFile, []*CoWLayer{base}, store); err != nil {
		t.Fatalf("export homoiconic .xyz: %v", err)
	}

	// 3. Load the .xyz file on any device, extract code, compile & execute deterministically!
	_, _, layers, err := ImportAndVerifyCapsule(xyzFile)
	if err != nil {
		t.Fatalf("import .xyz: %v", err)
	}
	codeBytes, _, ok := layers["main"].Read("lang/verify_42.xyzl")
	if !ok {
		t.Fatalf("missing embedded xyz-lang code")
	}
	loadedProg := CompileXYZLang(string(codeBytes))
	if loadedProg.CodeSHA != prog.CodeSHA {
		t.Fatalf("code hash mismatch after .xyz round-trip")
	}
	res1, err := ExecuteXYZLang(loadedProg, 100, nil)
	if err != nil {
		t.Fatalf("exec 1 failed: %v", err)
	}
	res2, err := ExecuteXYZLang(loadedProg, 100, nil)
	if err != nil {
		t.Fatalf("exec 2 failed: %v", err)
	}
	if res1.TopValue != res2.TopValue || res1.StateHash != res2.StateHash {
		t.Fatalf("CRITICAL: non-deterministic execution!")
	}

	// 4. Infinite-loop DoS defense: hard fuel cap MUST kill runaway loop fail-closed!
	loopProg := CompileXYZLang("PUSH 1\nJMP 0")
	if _, err := ExecuteXYZLang(loopProg, 50, nil); err == nil {
		t.Fatalf("CRITICAL: infinite loop was NOT halted by fuel budget!")
	}

	t.Logf("XYZ-LANG HOMOICONIC VM: code_sha=%s | deterministic_out=%s | fuel_used=%d | infinite_loop=KILLED_BY_FUEL",
		loadedProg.CodeSHA[:12], res1.TopValue[:16], res1.FuelUsed)
}
