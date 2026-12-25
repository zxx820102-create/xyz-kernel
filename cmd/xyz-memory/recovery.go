package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

// 下面给用户看的恢复提示都是候选措辞，待项目负责人定。
var (
	errBadShare          = errors.New("两份的编号相同，需要两份编号不同的恢复份额。 / Both shares have the same number; use two different recovery shares.")
	errRecoveredKeyWrong = errors.New("恢复出的钥匙打不开库里任何一卷：两份里至少有一份可能抄错（旧格式份额没有校验码，看不出是哪一份）。请逐字核对；手里有第三份的话，换一对再试。没有写入钥匙文件。 / The recovered key opens no volume in the vault: at least one of the two shares is probably mistyped (old-format shares carry no checksum, so it cannot tell which). No key file was written.")
)

// badShareAt names the share (1 = --s1, 2 = --s2) that cannot be parsed.
func badShareAt(which int) error {
	return fmt.Errorf("第 %d 份（--s%d）不是有效的恢复份额，请逐字核对这一份。 / Share %d (--s%d) is not a valid recovery share; check it character by character.", which, which, which, which)
}

// gfMul multiplies two bytes in GF(2^8) with AES irreducible polynomial x^8+x^4+x^3+x+1 (0x11b).
func gfMul(a, b byte) byte {
	var p byte
	for i := 0; i < 8; i++ {
		if b&1 != 0 {
			p ^= a
		}
		hi := a & 0x80
		a <<= 1
		if hi != 0 {
			a ^= 0x1b
		}
		b >>= 1
	}
	return p
}

// gfInv computes the multiplicative inverse of a nonzero byte in GF(2^8) via a^254.
func gfInv(a byte) byte {
	var res byte = 1
	base := a
	exp := 254
	for exp > 0 {
		if exp&1 != 0 {
			res = gfMul(res, base)
		}
		base = gfMul(base, base)
		exp >>= 1
	}
	return res
}

// splitKey2Of3 splits a 32-byte key into 3 GF(256) Shamir shares where ANY 2 recover the key
// and any single share reveals zero information about the key.
func splitKey2Of3(key [32]byte) ([3]string, error) {
	var slope [32]byte
	if _, err := rand.Read(slope[:]); err != nil {
		return [3]string{}, err
	}
	var out [3]string
	for idx := byte(1); idx <= 3; idx++ {
		var y [32]byte
		for i := 0; i < 32; i++ {
			y[i] = key[i] ^ gfMul(slope[i], idx)
		}
		out[idx-1] = fmt.Sprintf("%d-%s", idx, hex.EncodeToString(y[:]))
	}
	return out, nil
}

// shareLabel is what the page and key-split print in front of a share; people
// copy the whole line.
var shareLabel = regexp.MustCompile(`(?i)^\s*share[\s#-]*[1-3]\s*[:：]\s*`)

func parseShare(s string) (byte, [32]byte, error) {
	var y [32]byte
	// People write 64 characters down in groups; the spaces mean nothing.
	parts := strings.SplitN(strings.Join(strings.Fields(shareLabel.ReplaceAllString(s, "")), ""), "-", 2)
	if len(parts) != 2 {
		return 0, y, errBadShare
	}
	n, err := strconv.Atoi(parts[0])
	if err != nil || n < 1 || n > 3 {
		return 0, y, errBadShare
	}
	raw, err := hex.DecodeString(parts[1])
	if err != nil || len(raw) != 32 {
		return 0, y, errBadShare
	}
	copy(y[:], raw)
	return byte(n), y, nil
}

// recoverKey2Of3 reconstructs the exact 32-byte key from any 2 distinct shares.
func recoverKey2Of3(shareA, shareB string) ([32]byte, error) {
	var key [32]byte
	x1, y1, err := parseShare(shareA)
	if err != nil {
		return key, badShareAt(1)
	}
	x2, y2, err := parseShare(shareB)
	if err != nil {
		return key, badShareAt(2)
	}
	if x1 == x2 {
		return key, errBadShare
	}
	invDiff := gfInv(x1 ^ x2)
	l1 := gfMul(x2, invDiff)
	l2 := gfMul(x1, invDiff)
	for i := 0; i < 32; i++ {
		key[i] = gfMul(y1[i], l1) ^ gfMul(y2[i], l2)
	}
	return key, nil
}

// verifyKeyOpensVault proves a recovered key by opening one vault volume with it.
func verifyKeyOpensVault(vaultDir string, key [32]byte) error {
	vols, err := listVaultVolumes(vaultDir)
	if err != nil || len(vols) == 0 {
		return fmt.Errorf("没法确认恢复出的钥匙对不对：旧格式份额没有指纹，要对着库试解一卷，但 %s 里没有卷。请加 --dir 指向库的 vault 文件夹再试。没有写入钥匙文件。 / Cannot verify the recovered key: old-format shares carry no fingerprint and %s has no volume to try. Add --dir with the vault folder. No key file was written.", vaultDir, vaultDir)
	}
	readable := false
	for _, v := range vols {
		if !privateFile(v, maxCapsule) {
			continue
		}
		readable = true
		if _, err := openMemory(v, key); err == nil {
			return nil
		}
	}
	if !readable {
		return fmt.Errorf("没法确认恢复出的钥匙对不对：%s 里的卷都读不了（权限太宽或文件不对），这不是份额的问题。没有写入钥匙文件。 / Cannot verify the recovered key: no volume in %s is readable as a private file. No key file was written.", vaultDir, vaultDir)
	}
	return errRecoveredKeyWrong
}

// runKeyRecover never overwrites an existing key and writes only a verified key.
func runKeyRecover(o options, out io.Writer) error {
	if _, err := os.Lstat(o.key); !os.IsNotExist(err) {
		return fmt.Errorf("%s 已经存在（或无法确认它不存在），不会覆盖。如果它是刚装好程序时生成的新钥匙，先把它改个名字，再运行一次这条命令。 / %s already exists (or cannot be checked); it will not be overwritten. If it is the new key made when you first opened the program here, rename it and run this again.", o.key, o.key)
	}
	key, err := recoverKey2Of3(o.s1, o.s2)
	if err != nil {
		return err
	}
	vaultDir := o.dir
	if vaultDir == "" {
		vaultDir = filepath.Join(filepath.Dir(o.key), "vault")
	}
	if err := verifyKeyOpensVault(vaultDir, key); err != nil {
		return err
	}
	if err := writeRecoveredKey(o.key, key); err != nil {
		return err
	}
	_, err = io.WriteString(out, keyBackText(o.key))
	return err
}

// keyBackText (候选措辞): a bare start opens the default vault, so it is only
// named when that is the one whose key came back.
func keyBackText(keyPath string) string {
	text := "钥匙找回来了，已经能打开这些记忆。 / The key is back and opens this memory.\n"
	if base, err := defaultMemoryDir(); err == nil && filepath.Clean(keyPath) == filepath.Join(base, "owner.key") {
		text += "现在运行 / Now run: " + cmdRef() + " start\n"
	}
	return text
}

func writeRecoveredKey(path string, key [32]byte) error {
	return publish(path, func(tmp string) error {
		if core.AtomicWriteFile(tmp, key[:], 0o600) != nil {
			return errPublish
		}
		got, err := loadKey(tmp)
		if err != nil || got != key {
			return errPublish
		}
		return nil
	})
}

func defaultMemoryDir() (string, error) {
	cfg, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cfg, "xyz-memory"), nil
}

// prepareStartPaths also reports whether this call created owner.key, so
// remember and start can tell the person once to back it up.
func prepareStartPaths(baseDir string) (keyPath, vaultDir string, created bool, err error) {
	if baseDir == "" {
		baseDir, err = defaultMemoryDir()
		if err != nil {
			return "", "", false, err
		}
	}
	if err := core.MkdirPrivate(baseDir); err != nil {
		return "", "", false, errPublish
	}
	keyPath = filepath.Join(baseDir, "owner.key")
	vaultDir = filepath.Join(baseDir, "vault")
	if err := core.MkdirPrivate(vaultDir); err != nil {
		return "", "", false, errPublish
	}
	if _, statErr := os.Lstat(keyPath); os.IsNotExist(statErr) {
		if err := initialize(keyPath); err != nil {
			return "", "", false, err
		}
		created = true
	}
	return keyPath, vaultDir, created, nil
}

// newKeyNotice is candidate wording (候选措辞). key-split checks for a
// terminal, but an AI that can run commands can still get one, and whatever it
// reads goes to its AI service, so the notice asks the person to do it.
func newKeyNotice(keyPath string) string {
	cmd := cmdRef() + " key-split --key " + shellQuote(keyPath)
	return "\n这台电脑上刚生成了一把新钥匙：" + keyPath + "\n" +
		"钥匙只在这台电脑上，丢了谁也打不开这些记忆。请运行 key-split 抄 3 份：在你自己的终端里运行下面这条命令，把打印出的 3 份恢复码分别抄在 3 个不同的地方（任意 2 份就能找回钥匙）。这一步请你本人做，别让 AI 代劳：恢复码一旦被 AI 读到，就会发给那家 AI 服务。\n" +
		"  " + cmd + "\n" +
		"A new key was just created on this computer. It exists only here: if it is lost, nobody can open these memories. In your own terminal, run the command above and copy the 3 recovery shares it prints to 3 separate places (any 2 recover the key). Do this step yourself, not through an AI: if an AI reads the recovery shares, they are sent to that AI service.\n"
}

// keySheetGuide (候选措辞) is what to do with the three lines, wherever they are shown.
func keySheetGuide() (zh, en string) {
	return "现在就做：\n" +
			"1. 抄在 3 张纸上，一张一行，开头的 1-、2-、3- 也要抄。别拍照，别发给 AI。\n" +
			"2. 分 3 个地方放：一张放家里，一张交给最信任的家人或朋友，一张放在别处。别把两张放在一起：谁凑到两张，又拿到你的记忆文件夹，就能打开你的记忆。\n",
		"Do this now:\n" +
			"1. Copy them onto 3 sheets of paper, one line each, including the 1-, 2-, 3- at the start. No photos, and do not send them to an AI.\n" +
			"2. Keep them in 3 places: one at home, one with the family member or friend you trust most, one somewhere else. Never keep two together: anyone with two of them and your memory folder can open your memories.\n"
}

// keySplitGuide (候选措辞) says what the three lines are, where each one goes and how they
// bring the key back, with the real paths of this vault.
func keySplitGuide(keyPath, vaultDir string) (what, zh, en string) {
	folderZH, folderEN := "它在："+vaultDir, "It is at: "+vaultDir
	if vaultDir == "" {
		vaultDir = "VAULT_FOLDER"
		folderZH = "它是你平时用 --dir 指定的那个文件夹；下面命令里的 VAULT_FOLDER 要换成它"
		folderEN = "It is the folder you normally pass as --dir; put it in place of VAULT_FOLDER below"
	}
	cmd := cmdRef() + " key-recover --key " + shellQuote(keyPath) + " --dir " + shellQuote(vaultDir)
	what = "下面 3 行是这把钥匙的 3 份备份。钥匙丢了，凑齐任意 2 份就能找回；单独 1 份打不开任何东西。\n" +
		"The 3 lines below are 3 backup shares of your key. If the key is lost, any 2 of them bring it back; 1 alone opens nothing.\n\n"
	zh, en = keySheetGuide()
	zh +=
		"3. 记忆文件夹要另外备份一份，光有这 3 张纸找不回记忆。" + folderZH + "\n" +
			"4. 抄完关掉这个窗口，别让旁人看到。\n" +
			"以后怎么恢复：最省事的是在新电脑上打开记忆室，点「设置 → 备份与换电脑」，填任意两张纸上的整行，再选备份文件。想用终端、沿用这把钥匙的：先装好这个程序，但恢复完之前先别打开它，一打开就会生成一把新钥匙，挡住旧的。已经打开过的，先把新生成的 owner.key 和它旁边的 vault 文件夹都改个名字，新旧两个记忆文件夹别混在一起。把备份的记忆文件夹放回原处，在终端里运行下面这一行（文件夹位置变了就改成新的），把「第一张」「第二张」换成任意两张纸上抄的整行（从 1-、2- 或 3- 开始）：\n" +
			cmd + " --s1 第一张 --s2 第二张\n"
	en +=
		"3. Back up the memory folder separately; these 3 sheets alone cannot bring your memories back. " + folderEN + "\n" +
			"4. Close this window when you are done, so nobody else sees it.\n" +
			"To recover later: the easy way is to open the memory room on the new computer, press Settings, Back up and move, fill in the full lines from any two sheets and pick the backup file. To use a terminal and keep this key: install this program but do not open it until you are done; opening it creates a new key that blocks the old one. If you already opened it, first rename the new owner.key and the vault folder beside it; never mix the new and old memory folders. Put the backed-up memory folder back in its place and run the line below in a terminal (change the paths if the folder is somewhere else), with SHEET_A and SHEET_B replaced by the full lines from any two sheets (starting at 1-, 2- or 3-):\n" +
			cmd + " --s1 SHEET_A --s2 SHEET_B\n"
	return what, zh, en
}

// keySplitGuideOut: the guide goes to stderr, so stdout stays exactly the three lines that
// scripts already read. Tests replace it.
var keySplitGuideOut io.Writer = os.Stderr

func runKeySplit(keyPath string, key [32]byte, out io.Writer) error {
	shares, err := splitKey2Of3(key)
	if err != nil {
		return err
	}
	// A key kept somewhere of its own has no vault beside it: do not name a folder that is not there.
	vaultDir := filepath.Join(filepath.Dir(keyPath), "vault")
	if fi, err := os.Stat(vaultDir); err != nil || !fi.IsDir() {
		vaultDir = ""
	}
	what, zh, en := keySplitGuide(keyPath, vaultDir)
	fmt.Fprint(keySplitGuideOut, what)
	for i, sh := range shares {
		if _, err := fmt.Fprintf(out, "share-%d: %s\n", i+1, sh); err != nil {
			return err
		}
	}
	fmt.Fprint(keySplitGuideOut, "\n"+zh+"\n"+en)
	return nil
}
