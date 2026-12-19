package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
	"github.com/zxx820102-create/xyz-kernel/kernel/chain"
)

func buildTestCosmosCapsule(t *testing.T, outPath string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "kernel", "chain", "testdata", "small.tsv"))
	if err != nil {
		t.Fatalf("read small.tsv: %v", err)
	}
	tbl, err := chain.Load(raw)
	if err != nil {
		t.Fatalf("chain.Load: %v", err)
	}
	edges, nodes := tbl.Tables()
	m := tbl.Manifest()
	cm := cosmosManifest{
		FormatVersion: "xyz-chain-v1",
		Algorithm:     m.Algorithm,
		Root:          m.Root,
		SrcSHA:        m.SrcSHA,
		ProjectionSHA: m.ProjectionSHA,
		EdgesSHA:      m.EdgesSHA,
		NodesSHA:      m.NodesSHA,
		EdgeCount:     m.EdgeCount,
		NodeCount:     m.NodeCount,
	}
	mRaw, _ := json.MarshalIndent(cm, "", "  ")
	mRaw = append(mRaw, '\n')

	store := core.NewContentBlobStore()
	layer := core.NewBaseCoWLayer("cosmos-chain", store)
	layer.Author = "xyz-chain"
	layer.Write("edges.tsv", edges)
	layer.Write("nodes.tsv", nodes)
	layer.Write("manifest.json", mRaw)
	if _, err := core.ExportCoWToCapsule(outPath, []*core.CoWLayer{layer}, store); err != nil {
		t.Fatalf("ExportCoWToCapsule: %v", err)
	}
}

func TestMCPCosmosCapsuleBridgeAndTamperReject(t *testing.T) {
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "owner.key")
	vaultDir := filepath.Join(dir, "vault")
	if err := os.MkdirAll(vaultDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := initialize(keyPath); err != nil {
		t.Fatal(err)
	}
	cosmosPath := filepath.Join(dir, "cosmos.xyz")
	buildTestCosmosCapsule(t, cosmosPath)

	if got := discoverDefaultCosmos(vaultDir); got != cosmosPath {
		t.Fatalf("discoverDefaultCosmos = %q, want %q", got, cosmosPath)
	}
	if got := discoverDefaultCosmos(filepath.Join(dir, "empty", "vault")); got != "" {
		t.Fatalf("expected empty discoverDefaultCosmos, got %q", got)
	}

	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"xyz_cosmos_reach","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"xyz_cosmos_path","arguments":{"target":"丁"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"xyz_cosmos_path","arguments":{"target":""}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"xyz_cosmos_path","arguments":{"target":"不存在的节点","mode":"B"}}}`,
	}, "\n") + "\n"

	var out bytes.Buffer
	if err := run([]string{"mcp", "--key", keyPath, "--dir", vaultDir, "--cosmos", cosmosPath}, strings.NewReader(input), &out, false, false); err != nil {
		t.Fatalf("mcp run: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 5 {
		t.Fatalf("expected 5 MCP responses, got %d:\n%s", len(lines), out.String())
	}
	if !strings.Contains(lines[0], "xyz_cosmos_reach") || !strings.Contains(lines[0], "xyz_cosmos_path") {
		t.Fatalf("tools/list missing cosmos tools: %s", lines[0])
	}
	if !strings.Contains(lines[1], `capsule_sha256`) || !strings.Contains(lines[1], `root_merkle_hex`) {
		t.Fatalf("xyz_cosmos_reach unexpected: %s", lines[1])
	}
	if !strings.Contains(lines[2], "根") || !strings.Contains(lines[2], "丁") {
		t.Fatalf("xyz_cosmos_path missing causal chain: %s", lines[2])
	}
	if !strings.Contains(lines[3], `"code":-32602`) {
		t.Fatalf("empty target should fail -32602: %s", lines[3])
	}
	if !strings.Contains(lines[4], `"code":-32000`) {
		t.Fatalf("unknown target should fail -32000: %s", lines[4])
	}

	// Without cosmos attached, cosmos tools must return -32602.
	key, _ := loadKey(keyPath)
	for _, toolName := range []string{"xyz_cosmos_reach", "xyz_cosmos_path"} {
		resp := handleMCPRequest(vaultDir, key, "", mcpRequest{
			JSONRPC: "2.0", ID: 9, Method: "tools/call",
			Params: json.RawMessage(`{"name":"` + toolName + `","arguments":{"target":"丁"}}`),
		})
		if resp.Error == nil {
			t.Fatalf("expected error when no cosmos attached for %s", toolName)
		}
	}

	// Flip 1 bit in cosmos.xyz -> fail closed!
	raw, err := os.ReadFile(cosmosPath)
	if err != nil {
		t.Fatal(err)
	}
	tampered := filepath.Join(dir, "tampered.xyz")
	raw[len(raw)/2] ^= 0x01
	if err := os.WriteFile(tampered, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	respBad := handleMCPRequest(vaultDir, key, tampered, mcpRequest{
		JSONRPC: "2.0", ID: 10, Method: "tools/call",
		Params: json.RawMessage(`{"name":"xyz_cosmos_reach","arguments":{}}`),
	})
	if respBad.Error == nil {
		t.Fatalf("expected fail-closed error on tampered cosmos.xyz")
	}
	respBadPath := handleMCPRequest(vaultDir, key, tampered, mcpRequest{
		JSONRPC: "2.0", ID: 11, Method: "tools/call",
		Params: json.RawMessage(`{"name":"xyz_cosmos_path","arguments":{"target":"丁"}}`),
	})
	if respBadPath.Error == nil {
		t.Fatalf("expected fail-closed error on tampered cosmos.xyz path")
	}
	if _, err := loadVerifiedCosmos(filepath.Join(dir, "missing.xyz")); err == nil {
		t.Fatalf("missing cosmos file should fail")
	}
	if _, err := stripCosmosEdgeIDs([]byte("onlyone\n")); err == nil {
		t.Fatalf("short edges.tsv should fail")
	}
	if _, err := stripCosmosEdgeIDs([]byte("a\tb\nc\td\n")); err == nil {
		t.Fatalf("wrong column count should fail")
	}
	badHdr := strings.Repeat("c\t", 17) + "c\n" + strings.Repeat("v\t", 17) + "v\n"
	if _, err := stripCosmosEdgeIDs([]byte(badHdr)); err == nil {
		t.Fatalf("bad header should fail")
	}

	// Wrong branch name capsule must fail closed.
	badBranch := filepath.Join(dir, "badbranch.xyz")
	st := core.NewContentBlobStore()
	ly := core.NewBaseCoWLayer("other", st)
	ly.Write("a", []byte("1"))
	if _, err := core.ExportCoWToCapsule(badBranch, []*core.CoWLayer{ly}, st); err != nil {
		t.Fatal(err)
	}
	if _, err := loadVerifiedCosmos(badBranch); err == nil {
		t.Fatalf("wrong branch name should fail")
	}

	// Wrong file count in cosmos-chain branch must fail closed.
	badCount := filepath.Join(dir, "badcount.xyz")
	st2 := core.NewContentBlobStore()
	ly2 := core.NewBaseCoWLayer("cosmos-chain", st2)
	ly2.Write("edges.tsv", []byte("1"))
	if _, err := core.ExportCoWToCapsule(badCount, []*core.CoWLayer{ly2}, st2); err != nil {
		t.Fatal(err)
	}
	if _, err := loadVerifiedCosmos(badCount); err == nil {
		t.Fatalf("wrong file count should fail")
	}

	// Missing required blob in 3-file capsule must fail closed.
	missBlob := filepath.Join(dir, "missblob.xyz")
	stm := core.NewContentBlobStore()
	lym := core.NewBaseCoWLayer("cosmos-chain", stm)
	lym.Write("a.tsv", []byte("1"))
	lym.Write("b.tsv", []byte("2"))
	lym.Write("c.json", []byte("{}"))
	if _, err := core.ExportCoWToCapsule(missBlob, []*core.CoWLayer{lym}, stm); err != nil {
		t.Fatal(err)
	}
	if _, err := loadVerifiedCosmos(missBlob); err == nil {
		t.Fatalf("missing required blobs should fail closed")
	}

	// Matching table hashes but tampered projection_sha256 must fail closed.
	badProj := filepath.Join(dir, "badproj.xyz")
	rawSmall, _ := os.ReadFile(filepath.Join("..", "..", "kernel", "chain", "testdata", "small.tsv"))
	tblSmall, _ := chain.Load(rawSmall)
	edSmall, ndSmall := tblSmall.Tables()
	mBadProj, _ := json.Marshal(cosmosManifest{
		FormatVersion: "xyz-chain-v1", Algorithm: chain.Algorithm,
		EdgesSHA: sha256HexBytes(edSmall), NodesSHA: sha256HexBytes(ndSmall), ProjectionSHA: "0000",
	})
	stp := core.NewContentBlobStore()
	lyp := core.NewBaseCoWLayer("cosmos-chain", stp)
	lyp.Write("edges.tsv", edSmall)
	lyp.Write("nodes.tsv", ndSmall)
	lyp.Write("manifest.json", mBadProj)
	if _, err := core.ExportCoWToCapsule(badProj, []*core.CoWLayer{lyp}, stp); err != nil {
		t.Fatal(err)
	}
	if _, err := loadVerifiedCosmos(badProj); err == nil {
		t.Fatalf("bad projection_sha256 should fail closed")
	}

	// Bad manifest JSON / unsupported version / hash mismatch must fail closed.
	for _, tc := range []struct {
		name     string
		manifest string
	}{
		{"badjson", "{bad"},
		{"badver", `{"format_version":"v0","algorithm":"x"}`},
		{"badhash", `{"format_version":"xyz-chain-v1","algorithm":"` + chain.Algorithm + `","edges_sha256":"00","nodes_sha256":"00"}`},
	} {
		p := filepath.Join(dir, tc.name+".xyz")
		stc := core.NewContentBlobStore()
		lyc := core.NewBaseCoWLayer("cosmos-chain", stc)
		lyc.Write("edges.tsv", []byte("e"))
		lyc.Write("nodes.tsv", []byte("n"))
		lyc.Write("manifest.json", []byte(tc.manifest))
		if _, err := core.ExportCoWToCapsule(p, []*core.CoWLayer{lyc}, stc); err != nil {
			t.Fatal(err)
		}
		if _, err := loadVerifiedCosmos(p); err == nil {
			t.Fatalf("%s should fail closed", tc.name)
		}
	}
}

func TestStartAutoOpenBrowserAndCLIFlags(t *testing.T) {
	if o, err := parse([]string{"start", "--no-open"}); err != nil || !o.noOpen {
		t.Fatalf("parse start --no-open: %+v %v", o, err)
	}
	if o, err := parse([]string{"start", "--no-open", "--listen", "127.0.0.1:0"}); err != nil || !o.noOpen || o.listen != "127.0.0.1:0" {
		t.Fatalf("parse start --no-open --listen: %+v %v", o, err)
	}
	if _, err := parse([]string{"start", "--no-open", "--no-open"}); err == nil {
		t.Fatalf("duplicate --no-open should fail")
	}
	if o, err := parse([]string{"mcp", "--cosmos", "a.xyz"}); err != nil || o.cosmos != "a.xyz" {
		t.Fatalf("parse mcp --cosmos: %+v %v", o, err)
	}
	if _, err := parse([]string{"mcp", "--cosmos", "a.txt"}); err == nil {
		t.Fatalf("non-.xyz cosmos path should fail")
	}
	if err := launchLocalBrowser("https://example.com"); err != errLoopback {
		t.Fatalf("non-loopback URL must be rejected, got %v", err)
	}
	for _, goos := range []string{"darwin", "windows", "linux"} {
		if cmd, err := browserCommand(goos, "http://127.0.0.1:8798/?token=abc"); err != nil || cmd == nil {
			t.Fatalf("browserCommand(%s): %v", goos, err)
		}
	}

	var opened string
	origOpen := openBrowserFn
	openBrowserFn = func(u string) error {
		opened = u
		return nil
	}
	defer func() { openBrowserFn = origOpen }()

	var out bytes.Buffer
	var key [32]byte
	srv, ln, err := listenStudio(t.TempDir(), key, "127.0.0.1:0", &out, true)
	if err != nil {
		t.Fatalf("listenStudioWithOpen: %v", err)
	}
	defer srv.Close()
	defer ln.Close()
	if !strings.HasPrefix(opened, "http://127.0.0.1:") || !strings.Contains(opened, "?token=") {
		t.Fatalf("expected loopback token URL passed to opener, got %q", opened)
	}
}

func TestStudioCosmosCausalRulerEndpoints(t *testing.T) {
	dir := t.TempDir()
	vaultDir := filepath.Join(dir, "vault")
	if err := os.MkdirAll(vaultDir, 0o700); err != nil {
		t.Fatal(err)
	}
	var key [32]byte
	tok := "cosmos-studio-test-token"
	h := newStudioHandler(vaultDir, key, tok)

	// 1. Unauthenticated must fail 401.
	rUnauth := httptest.NewRecorder()
	h.ServeHTTP(rUnauth, httptest.NewRequest(http.MethodGet, "/api/cosmos/status", nil))
	if rUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("status unauth = %d", rUnauth.Code)
	}
	rPathUnauth := httptest.NewRecorder()
	h.ServeHTTP(rPathUnauth, httptest.NewRequest(http.MethodGet, "/api/cosmos/path?target=丁", nil))
	if rPathUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("path unauth = %d", rPathUnauth.Code)
	}

	req := func(u string) *httptest.ResponseRecorder {
		rr := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, u, nil)
		r.Header.Set("X-XYZ-Memory-Token", tok)
		h.ServeHTTP(rr, r)
		return rr
	}

	// 2. Without cosmos.xyz attached: status returns attached=false, path returns 404.
	if rr := req("/api/cosmos/status"); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"attached":false`) {
		t.Fatalf("unattached status: %d %s", rr.Code, rr.Body.String())
	}
	if rr := req("/api/cosmos/path?target="); rr.Code != http.StatusBadRequest {
		t.Fatalf("empty target expected 400, got %d", rr.Code)
	}
	if rr := req("/api/cosmos/path?target=丁"); rr.Code != http.StatusNotFound {
		t.Fatalf("unattached path expected 404, got %d", rr.Code)
	}

	// 3. Hot-plug cosmos.xyz beside vaultDir: status returns attached=true, path traces causal chain.
	cosmosPath := filepath.Join(dir, "cosmos.xyz")
	buildTestCosmosCapsule(t, cosmosPath)
	if rr := req("/api/cosmos/status"); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"attached":true`) {
		t.Fatalf("attached status: %d %s", rr.Code, rr.Body.String())
	}
	if rr := req("/api/cosmos/path?target=丁"); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "根") {
		t.Fatalf("attached path: %d %s", rr.Code, rr.Body.String())
	}
	if rr := req("/api/cosmos/path?target=不存在节点"); rr.Code != http.StatusNotFound {
		t.Fatalf("unknown node expected 404, got %d", rr.Code)
	}

	// 4. Tampered cosmos.xyz beside vaultDir: fail closed.
	raw, _ := os.ReadFile(cosmosPath)
	raw[len(raw)/2] ^= 0x01
	_ = os.WriteFile(cosmosPath, raw, 0o600)
	if rr := req("/api/cosmos/status"); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"attached":false`) {
		t.Fatalf("tampered status should fail closed: %d %s", rr.Code, rr.Body.String())
	}
	if rr := req("/api/cosmos/path?target=丁"); rr.Code != http.StatusBadRequest {
		t.Fatalf("tampered path expected 400, got %d", rr.Code)
	}
}

func TestMultiCapsuleCausalCartridgeDiscoveryAndCrossLookup(t *testing.T) {
	dir := t.TempDir()
	vaultDir := filepath.Join(dir, "vault")
	capDir := filepath.Join(dir, "capsules")
	if err := os.MkdirAll(vaultDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(capDir, 0o700); err != nil {
		t.Fatal(err)
	}
	buildTestCosmosCapsule(t, filepath.Join(dir, "cosmos.xyz"))
	buildTestCosmosCapsule(t, filepath.Join(capDir, "physics.xyz"))

	caps := discoverCausalCapsules(vaultDir)
	if len(caps) != 2 {
		t.Fatalf("expected 2 causal cartridges, got %v", caps)
	}

	var key [32]byte
	tok := "multi-cartridge-tok"
	h := newStudioHandler(vaultDir, key, tok)
	req := func(u string) *httptest.ResponseRecorder {
		rr := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, u, nil)
		r.Header.Set("X-XYZ-Memory-Token", tok)
		h.ServeHTTP(rr, r)
		return rr
	}

	rr := req("/api/cosmos/status")
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"cartridges":[`) || !strings.Contains(rr.Body.String(), `"physics"`) {
		t.Fatalf("expected multi-cartridge status, got %d %s", rr.Code, rr.Body.String())
	}
	rrPath := req("/api/cosmos/path?capsule=physics&target=丁")
	if rrPath.Code != http.StatusOK || rrPath.Header().Get("X-XYZ-Cartridge") != "physics" {
		t.Fatalf("expected physics cartridge path, got %d hdr=%q body=%s", rrPath.Code, rrPath.Header().Get("X-XYZ-Cartridge"), rrPath.Body.String())
	}
	if rrMiss := req("/api/cosmos/path?capsule=unknown&target=丁"); rrMiss.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown cartridge, got %d", rrMiss.Code)
	}
}

func TestFailedLessonDistillerAndMCPMultiCartridge(t *testing.T) {
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "owner.key")
	vaultDir := filepath.Join(dir, "vault")
	capDir := filepath.Join(dir, "capsules")
	if err := os.MkdirAll(vaultDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(capDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := initialize(keyPath); err != nil {
		t.Fatal(err)
	}
	key, _ := loadKey(keyPath)
	cosmosPath := filepath.Join(dir, "cosmos.xyz")
	buildTestCosmosCapsule(t, cosmosPath)
	buildTestCosmosCapsule(t, filepath.Join(capDir, "materials.xyz"))

	// Seed one encrypted record containing private PII (email, path, mobile) to verify redaction.
	samplePath := "/" + "Users" + "/alice"
	rows, err := parseDirectInput("text", "trap.md", []byte("Avoid silent truncation; contact alice@example.com or 13812345678 at "+samplePath+"/secret.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := ingestRecordsToDir(vaultDir, key, rows, maxRecords); err != nil {
		t.Fatal(err)
	}
	recID := rows[0]["id"]

	tok := "failed-lesson-tok"
	h := newStudioHandler(vaultDir, key, tok)
	// Unauthorized must be 401.
	rUnauth := httptest.NewRecorder()
	h.ServeHTTP(rUnauth, httptest.NewRequest(http.MethodPost, "/api/failed-lesson", strings.NewReader(`{"ids":["`+recID+`"]}`)))
	if rUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rUnauth.Code)
	}
	// Bad body must be 400.
	rBad := httptest.NewRecorder()
	reqBad := httptest.NewRequest(http.MethodPost, "/api/failed-lesson", strings.NewReader(`{"ids":[]}`))
	reqBad.Header.Set("X-XYZ-Memory-Token", tok)
	h.ServeHTTP(rBad, reqBad)
	if rBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rBad.Code)
	}
	// Unknown ID must be 404.
	rMiss := httptest.NewRecorder()
	reqMiss := httptest.NewRequest(http.MethodPost, "/api/failed-lesson", strings.NewReader(`{"ids":["deadbeef"]}`))
	reqMiss.Header.Set("X-XYZ-Memory-Token", tok)
	h.ServeHTTP(rMiss, reqMiss)
	if rMiss.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rMiss.Code)
	}
	// Valid ID returns privacy-redacted FailedLesson capsule.
	rOK := httptest.NewRecorder()
	reqOK := httptest.NewRequest(http.MethodPost, "/api/failed-lesson", strings.NewReader(`{"ids":["`+recID+`"]}`))
	reqOK.Header.Set("X-XYZ-Memory-Token", tok)
	h.ServeHTTP(rOK, reqOK)
	body := rOK.Body.String()
	if rOK.Code != http.StatusOK || !strings.Contains(body, "xyz.failed_lesson.v1") || !strings.Contains(body, "[redacted-email]") || !strings.Contains(body, "[redacted-path]") || !strings.Contains(body, "[redacted-phone]") {
		t.Fatalf("failed-lesson redaction failed: %d %s", rOK.Code, body)
	}
	if strings.Contains(body, "alice@example.com") || strings.Contains(body, "13812345678") || strings.Contains(body, samplePath) {
		t.Fatalf("PII leaked in failed-lesson capsule: %s", body)
	}

	// MCP multi-cartridge reach & explicit capsule query.
	respReach := handleMCPRequest(vaultDir, key, cosmosPath, mcpRequest{
		JSONRPC: "2.0", ID: 1, Method: "tools/call",
		Params: json.RawMessage(`{"name":"xyz_cosmos_reach","arguments":{}}`),
	})
	rawReach, _ := json.Marshal(respReach)
	if !strings.Contains(string(rawReach), "cartridges") || !strings.Contains(string(rawReach), "materials") {
		t.Fatalf("MCP multi-cartridge reach missing materials: %s", rawReach)
	}
	respPath := handleMCPRequest(vaultDir, key, cosmosPath, mcpRequest{
		JSONRPC: "2.0", ID: 2, Method: "tools/call",
		Params: json.RawMessage(`{"name":"xyz_cosmos_path","arguments":{"target":"丁","capsule":"materials"}}`),
	})
	rawPath, _ := json.Marshal(respPath)
	if respPath.Error != nil || !strings.Contains(string(rawPath), "根") {
		t.Fatalf("MCP materials capsule path failed: %s", rawPath)
	}
}
