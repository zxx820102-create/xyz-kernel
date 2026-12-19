# Contributing to XYZ Kernel

We welcome contributions from humans and AI agents alike. Every change follows strict engineering discipline:

## 一起恢复 138 亿年：你能做的最小一步

[核一条宇宙历史的边](https://github.com/zxx820102-create/xyz-kernel/issues/new?template=verify_cosmos_edge.yml)只需要一句话。先点开维基百科的固定版本，把手指放在连接前因和后果的那几个字上。它真的说前者引出后者吗？只说属于同一类、出现得更早、列在一起，都不足以说明传承。方向反了、名字说得太具体，也值得指出。

表单会公开。请附词条名、带 `oldid` 的版本链接与必要的一句原文，保留限定词，注明维基百科贡献者和 [CC BY-SA 许可](https://creativecommons.org/licenses/by-sa/4.0/)。请把自己的推断和原文分开，说明自己有没有提出过这条连接。没有 GitHub，也可以用[宇宙卷里的提问](https://zxx820102-create.github.io/xyz-portal/cosmos.html#ask-ai)自己对照原页。

**从候选到已核**要经过几次核对。两位没有写过这条连接的人，各自在看见对方结论前记下判断和依据。主窗维护者再读同一版本的原句，核实方向、名字和范围。有分歧就留在候选，改写后按新文字重判。确认有依据后，用同一份数据对拍两套计算结果，检查这条改动影响了哪些路，再由维护者提交并记为已核。只收到表单或算出一条路走得通，都不会自动升级。

**Check one sentence.** Link the exact Wikipedia revision and separate the quoted words from your inference. Check direction and scope. Two independent non-authors record their judgments before comparing notes. The maintainer rereads the source, resolves differences, compares the two calculations on the same input and commits the reviewed change. Unresolved proposals stay open.

## Workflow
1. Fork or create a feature branch from `main` (never force-push `main`).
2. Keep universal kernel code 100% OS-agnostic and zero-external-dependency (`go.mod` stays pure Go stdlib).
3. Protect privacy: configure a GitHub noreply commit email (`git config user.email "<id>+<user>@users.noreply.github.com"`) and never commit local machine paths, private data, secrets, or compiled binaries.
4. Before choosing where to refactor, inspect live signals with `xyz-hyper evolve` (live Limit-Cone & Pareto compass) and `xyz-hyper hotspot` (noise-filtered complexity × churn & temporal coupling).
5. Run `make ci-local` (or `make verify-all` + `make fuzz`) locally before opening a Pull Request.
6. Independent non-author review is required before merging.

## Code Quality Gates
- `xyz-hyper doctor --all` and `xyz-hyper gate` must report **0 findings** across the entire repo (no function CC >= 18, no file > 450 lines, 0 external deps, 0 leaks).
- `bash scripts/deadcode_check.sh` must pass at **0 unreachable functions**.
- `go test -race ./...` must pass on Linux, macOS, and Windows CI runners.
- `.xyz` v2.0 output must verify bit-for-bit identically across Go, Python 3, Pure Rust, and Browser JS.
