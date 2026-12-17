package kernel

import (
	"fmt"
)

// True GF(2^8) Reed-Solomon Maximum-Distance-Separable (MDS) Erasure Coding (0 external deps!).
//
// Upgrades our earlier striped XOR FEC to true deep-space / Backblaze / CCSDS grade:
//   - Given K data shards and R parity shards (total N = K + R <= 255):
//   - ANY K surviving shards in ANY arbitrary combination (even consecutive burst loss!)
//     mathematically reconstruct 100% of the original data via Gaussian elimination over GF(256)!
//   - Primitive polynomial: x^8 + x^4 + x^3 + x^2 + 1 (0x11d, standard AES/CCSDS/RS field).
var (
	gfExp [512]byte
	gfLog [256]byte
)

func init() {
	x := 1
	for i := 0; i < 255; i++ {
		gfExp[i] = byte(x)
		gfLog[x] = byte(i)
		x <<= 1
		if (x & 0x100) != 0 {
			x ^= 0x11d
		}
	}
	for i := 255; i < 512; i++ {
		gfExp[i] = gfExp[i-255]
	}
}

func gfMul(a, b byte) byte {
	if a == 0 || b == 0 {
		return 0
	}
	return gfExp[int(gfLog[a])+int(gfLog[b])]
}

func gfInv(a byte) byte {
	if a == 0 {
		panic("gfInv(0)")
	}
	return gfExp[255-int(gfLog[a])]
}

// buildCauchyMatrix builds a (k+r) x k systematic Cauchy generator matrix over GF(256):
//   - Top k rows = Identity matrix (so first k shards are unmodified systematic data shards!)
//   - Bottom r rows = Cauchy matrix C[i][j] = 1 / (x_i ^ y_j), mathematically guaranteed
//     that EVERY k x k submatrix is invertible (true MDS property!).
func buildCauchyMatrix(k, r int) [][]byte {
	n := k + r
	mat := make([][]byte, n)
	for i := 0; i < k; i++ {
		row := make([]byte, k)
		row[i] = 1
		mat[i] = row
	}
	for i := 0; i < r; i++ {
		row := make([]byte, k)
		xi := byte(k + i)
		for j := 0; j < k; j++ {
			yj := byte(j)
			row[j] = gfInv(xi ^ yj)
		}
		mat[k+i] = row
	}
	return mat
}

// invertGF256Matrix inverts a k x k matrix over GF(256) using Gauss-Jordan elimination.
func invertGF256Matrix(m [][]byte) ([][]byte, error) {
	k := len(m)
	a := make([][]byte, k)
	inv := make([][]byte, k)
	for i := 0; i < k; i++ {
		a[i] = append([]byte(nil), m[i]...)
		inv[i] = make([]byte, k)
		inv[i][i] = 1
	}
	for col := 0; col < k; col++ {
		pivot := -1
		for row := col; row < k; row++ {
			if a[row][col] != 0 {
				pivot = row
				break
			}
		}
		if pivot == -1 {
			return nil, fmt.Errorf("ERR_SINGULAR_MATRIX")
		}
		if pivot != col {
			a[col], a[pivot] = a[pivot], a[col]
			inv[col], inv[pivot] = inv[pivot], inv[col]
		}
		scale := gfInv(a[col][col])
		for j := 0; j < k; j++ {
			a[col][j] = gfMul(a[col][j], scale)
			inv[col][j] = gfMul(inv[col][j], scale)
		}
		for row := 0; row < k; row++ {
			if row == col || a[row][col] == 0 {
				continue
			}
			f := a[row][col]
			for j := 0; j < k; j++ {
				a[row][j] ^= gfMul(f, a[col][j])
				inv[row][j] ^= gfMul(f, inv[col][j])
			}
		}
	}
	return inv, nil
}

// RSEncodeGF256 encodes data into K systematic data shards + R Cauchy Reed-Solomon parity shards.
func RSEncodeGF256(data []byte, k, r int) ([][]byte, int, error) {
	if k < 1 || r < 1 || k+r > 255 {
		return nil, 0, fmt.Errorf("ERR_BAD_RS_PARAMS")
	}
	shardLen := (len(data) + k - 1) / k
	if shardLen == 0 {
		shardLen = 1
	}
	shards := make([][]byte, k+r)
	for i := 0; i < k; i++ {
		buf := make([]byte, shardLen)
		start := i * shardLen
		if start < len(data) {
			end := start + shardLen
			if end > len(data) {
				end = len(data)
			}
			copy(buf, data[start:end])
		}
		shards[i] = buf
	}
	gen := buildCauchyMatrix(k, r)
	for p := 0; p < r; p++ {
		out := make([]byte, shardLen)
		row := gen[k+p]
		for j := 0; j < k; j++ {
			c := row[j]
			if c == 0 {
				continue
			}
			src := shards[j]
			for b := 0; b < shardLen; b++ {
				out[b] ^= gfMul(c, src[b])
			}
		}
		shards[k+p] = out
	}
	return shards, len(data), nil
}

// RSDecodeGF256 reconstructs the exact original bytes from ANY K surviving shards (indices 0..K+R-1)
// in ANY combination — even consecutive burst loss of R data shards in a row!
func RSDecodeGF256(surviving map[int][]byte, k, r, origLen int) ([]byte, error) {
	if len(surviving) < k {
		return nil, fmt.Errorf("ERR_RS_INSUFFICIENT_SHARDS: have %d need %d", len(surviving), k)
	}
	gen := buildCauchyMatrix(k, r)
	subMat := make([][]byte, 0, k)
	chosen := make([][]byte, 0, k)
	shardLen := 0
	for idx := 0; idx < k+r && len(chosen) < k; idx++ {
		if s, ok := surviving[idx]; ok {
			subMat = append(subMat, gen[idx])
			chosen = append(chosen, s)
			shardLen = len(s)
		}
	}
	inv, err := invertGF256Matrix(subMat)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 0, k*shardLen)
	for row := 0; row < k; row++ {
		rec := make([]byte, shardLen)
		for col := 0; col < k; col++ {
			c := inv[row][col]
			if c == 0 {
				continue
			}
			src := chosen[col]
			for b := 0; b < shardLen; b++ {
				rec[b] ^= gfMul(c, src[b])
			}
		}
		out = append(out, rec...)
	}
	if origLen > len(out) {
		return nil, fmt.Errorf("ERR_RS_ORIG_LEN")
	}
	return out[:origLen], nil
}
