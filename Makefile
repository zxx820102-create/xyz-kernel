.PHONY: privacy help next finish ci-local land onboard gate install-hooks worktree test fuzz bench build doctor nervous verify-all clean

BINARY := bin/xyz-hyper
BASE ?= main

# Fail-closed pipes: go test piped to tee must fail when go test fails (G1).
# macOS ships GNU Make 3.81 which ignores .SHELLFLAGS, so the recipe also sets pipefail itself.
SHELL := /bin/bash
.SHELLFLAGS := -eo pipefail -c

# Coverage output lives in the (git-ignored, per-worktree) bin/ dir, not a shared /tmp path.
COVFILE := bin/xyz-kernel-cov.out
COVBASELINE := coverage.baseline

help:
	@echo "XYZ-KERNEL — Poka-Yoke 1-Command Guide (Safe Even If You Type Wrong!):"
	@echo "  make cosmos-status     Refresh the public snapshot (HUMAN_REACH=report.json required for existing A/B counts) [PORTAL=local-clone]"
	@echo "  make next              Show exact 4-step recipe for the next verified task"
	@echo "  make worktree TASK=A1  Create/reuse an isolated sandbox folder so you never break main"
	@echo "  make finish            Auto-format Go code + run full verify-all before committing"
	@echo "  make ci-local          Full local self-certifying CI (verify-all + 4-OS cross-compile + fuzz, 0 GitHub quota)"
	@echo "  make land TASK=A1      MAINTAINER ONLY, run in the main folder: verify ../xyz-wt-A1, merge feat/A1 into local main, mark A1 done (never pushes; see docs/MERGE.md)"
	@echo "  make onboard           Live AST-computed repo health & open tasks"
	@echo "  make gate              Fast fail-closed check (0 deps, 0 leaks, 0 warnings, valid JSON)"
	@echo "  make readings          Recompute every search score in docs/LADDER.md (a few seconds)"
	@echo "  make install-hooks     Install local pre-commit safety net"

next: build
	./$(BINARY) next

# 隐私闸：自测（每类必须红）＋整棵树＋本分支相对 origin/main 的新提交。同 CI 的 privacy job。
privacy:
	bash scripts/test_privacy_scan.sh
	bash scripts/privacy_scan.sh --tree
	@if git rev-parse -q --verify origin/main >/dev/null; then bash scripts/privacy_scan.sh --range origin/main..HEAD; fi

finish:
	gofmt -w ./kernel ./cmd ./examples
	$(MAKE) privacy
	$(MAKE) verify-all
	$(MAKE) evidence
	python3 -I -S scripts/test_living_cartridge.py
	@echo "ALL GREEN — SAFE TO COMMIT & OPEN PR!"

.PHONY: evidence
evidence:
	python3 -IB scripts/evidence_gate.py

ci-local:
	bash scripts/ci_local.sh

# land = the single merge path (docs/MERGE.md). Run it in the MAIN folder, by the merger, never by the author.
# BASE (default main) is only overridden by tests that rehearse the flow in a throwaway clone.
# Order: stage the merge WITHOUT committing, mark done and verify the MERGED result in the main folder,
# commit only if everything passed; any failure aborts the merge so BASE is left exactly as it was.
land:
	@test -n "$(TASK)" || (echo "Usage: make land TASK=A1  (run in the main folder; see docs/MERGE.md)" && exit 2)
	@test -d "../xyz-wt-$(TASK)" || (echo "No worktree ../xyz-wt-$(TASK): nothing to land" && exit 2)
	@test "$$(git rev-parse --abbrev-ref HEAD)" = "$(BASE)" || (echo "LAND REFUSED: run in the main folder with branch $(BASE) checked out" && exit 2)
	@test -z "$$(git status --porcelain --untracked-files=no)" || (echo "LAND REFUSED: main folder has uncommitted tracked changes" && exit 2)
	@test -z "$$(git -C ../xyz-wt-$(TASK) status --porcelain --untracked-files=no)" || (echo "LAND REFUSED: ../xyz-wt-$(TASK) has uncommitted changes; author must commit first" && exit 2)
	@git show-ref --verify --quiet "refs/heads/feat/$(TASK)" || (echo "LAND REFUSED: no branch feat/$(TASK)" && exit 2)
	@! git merge-base --is-ancestor "feat/$(TASK)" HEAD || (echo "LAND REFUSED: feat/$(TASK) is already merged into $(BASE)" && exit 2)
	@echo "== stage merge of feat/$(TASK) into local $(BASE) (--no-ff --no-commit, no push) =="
	@git merge --no-ff --no-commit "feat/$(TASK)" || (git merge --abort; echo "LAND REFUSED: merge conflict; $(BASE) restored. Author must merge latest $(BASE) into feat/$(TASK) first" && exit 2)
	@echo "== mark $(TASK) done in the merged tree, then verify the MERGED result =="
	@if go run ./cmd/xyz-hyper mark-done "$(TASK)" TASKS.json && git add TASKS.json && go vet ./... && go test -count=1 ./... && $(MAKE) finish && git diff --quiet; then \
		git commit -m "Merge feat/$(TASK) (Closes $(TASK))" && echo "LANDED LOCALLY: feat/$(TASK) merged into $(BASE) and $(TASK) marked done. 本地已合，push 需要维护者"; \
	else \
		git merge --abort; echo "LAND REFUSED: merged result failed mark-done/vet/test/finish (or gofmt changed files); merge aborted, $(BASE) unchanged"; exit 2; \
	fi

onboard: build
	./$(BINARY) onboard

gate: build
	./$(BINARY) gate

install-hooks:
	@printf '#!/bin/sh\nset -e\ngo vet ./...\ngo run ./cmd/xyz-hyper gate\n' > .git/hooks/pre-commit
	@chmod +x .git/hooks/pre-commit
	@echo "Installed fail-closed pre-commit hook (.git/hooks/pre-commit)"

worktree:
	@test -n "$(TASK)" || (echo "Usage: make worktree TASK=A1" && exit 2)
	@if [ -d "../xyz-wt-$(TASK)" ]; then \
		echo "Isolated sandbox already ready at ../xyz-wt-$(TASK) — just cd ../xyz-wt-$(TASK) and continue!"; \
	elif git show-ref --verify --quiet "refs/heads/feat/$(TASK)"; then \
		git worktree add "../xyz-wt-$(TASK)" "feat/$(TASK)"; \
	else \
		git worktree add "../xyz-wt-$(TASK)" -b "feat/$(TASK)"; \
	fi

clean:
	go clean ./...

readings:
	@go test -count=1 -v -run '^(TestRecallExam.*|TestOtherWordsExam)$$' ./cmd/xyz-memory | grep -E 'found|current answer|what counts now|^(ok|FAIL|---)'

test:
	go vet ./...
	@mkdir -p bin
	set -o pipefail; go test -race -count=1 -cover ./... 2>&1 | tee $(COVFILE)
	@python3 scripts/covcheck.py $(COVFILE) $(COVBASELINE)

fuzz:
	go test -fuzz=FuzzSanitizeCapsulePath -fuzztime=3s ./kernel
	go test -fuzz=FuzzVerifyAndGunzipCapsule -fuzztime=3s ./kernel
	go test -fuzz=FuzzExecuteXYZLang -fuzztime=3s ./kernel
	go test -run='^$$' -fuzz=FuzzParseDirectInput -fuzztime=3s ./cmd/xyz-memory
	go test -run='^$$' -fuzz=FuzzRecoverKey2Of3 -fuzztime=3s ./cmd/xyz-memory
	go test -run='^$$' -fuzz=FuzzHandleMCPRequest -fuzztime=3s ./cmd/xyz-memory
	go test -run='^$$' -fuzz=FuzzEncodeDecode -fuzztime=3s ./kernel/gf256
	go test -run='^$$' -fuzz=FuzzDecodeAndVerifyBytes -fuzztime=3s ./kernel/capsule
	go test -run='^$$' -fuzz=FuzzLoadTable -fuzztime=3s ./kernel/chain
	go test -run='^$$' -fuzz=FuzzEthicsCheck -fuzztime=3s ./kernel/healing

bench:
	go test -run='^$$' -bench=. -benchmem ./kernel ./cmd/xyz-memory

build:
	@mkdir -p bin
	go build -trimpath -ldflags="-s -w" -o $(BINARY) ./cmd/xyz-hyper

doctor: build
	./$(BINARY) doctor

nervous: build
	./$(BINARY) nervous

verify-all: test build
	bash scripts/deadcode_check.sh
	./$(BINARY) onboard
	./$(BINARY) gate
	go run ./examples/quickstart
	./$(BINARY) doctor
	./$(BINARY) nervous
	./$(BINARY) pack . bin/check-v2.xyz
	./$(BINARY) verify bin/check-v2.xyz
	python3 -B verifiers/python/verify_xyz_v2.py bin/check-v2.xyz
	rustc -O verifiers/rust/verify_xyz_v2.rs -o bin/xyz-verify-rust
	./bin/xyz-verify-rust bin/check-v2.xyz
	python3 -B verifiers/tamper_parity.py bin/check-v2.xyz ./$(BINARY) verifiers/python/verify_xyz_v2.py ./bin/xyz-verify-rust
	python3 -B scripts/test_friction_card.py

.PHONY: cosmos-status
cosmos-status: build
	@./$(BINARY) chain status $(if $(HUMAN_REACH),--human-reach "$(HUMAN_REACH)") $(if $(PORTAL),--portal "$(PORTAL)")

.PHONY: chain-parity
REACH_NOW ?= ../../R/dna-1125/tools/reach-now.py
chain-parity: build
	@test -n "$(SRC)" || (echo 'Usage: make chain-parity SRC=<frozen.tsv>' >&2; exit 2)
	@PGHOST=/nonexistent python3 -IB scripts/chain_parity.py ./$(BINARY) "$(REACH_NOW)" "$(SRC)"

.PHONY: human-reach-parity
human-reach-parity: build
	@test -n "$(SRC)" && test -n "$(LINKS)" && test -n "$(REACH_PY)" && test -n "$(CUBE_PY)" || \
		(echo 'Usage: make human-reach-parity SRC=... LINKS=... REACH_PY=reach.py CUBE_PY=cube.py' >&2; exit 2)
	@PGHOST=/nonexistent python3 -IB scripts/human_reach_parity.py ./$(BINARY) "$(REACH_PY)" "$(CUBE_PY)" "$(SRC)" "$(LINKS)"
