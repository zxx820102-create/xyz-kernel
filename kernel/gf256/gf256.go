// Package gf256 implements zero-dependency GF(2^8) Cauchy Reed-Solomon
// Maximum-Distance-Separable (MDS) erasure coding over primitive polynomial 0x11d.
package gf256

import "fmt"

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

func mul(a, b byte) byte {
	if a == 0 || b == 0 {
		return 0
	}
	return gfExp[int(gfLog[a])+int(gfLog[b])]
}

// Inv returns the multiplicative inverse of a nonzero byte in GF(2^8).
func Inv(a byte) byte {
	if a == 0 {
		panic("gf256: inv(0)")
	}
	return gfExp[255-int(gfLog[a])]
}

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
			row[j] = Inv(xi ^ yj)
		}
		mat[k+i] = row
	}
	return mat
}

func invertMatrix(m [][]byte) ([][]byte, error) {
	k := len(m)
	a := make([][]byte, k)
	out := make([][]byte, k)
	for i := 0; i < k; i++ {
		a[i] = append([]byte(nil), m[i]...)
		out[i] = make([]byte, k)
		out[i][i] = 1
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
			out[col], out[pivot] = out[pivot], out[col]
		}
		scale := Inv(a[col][col])
		for j := 0; j < k; j++ {
			a[col][j] = mul(a[col][j], scale)
			out[col][j] = mul(out[col][j], scale)
		}
		for row := 0; row < k; row++ {
			if row == col || a[row][col] == 0 {
				continue
			}
			f := a[row][col]
			for j := 0; j < k; j++ {
				a[row][j] ^= mul(f, a[col][j])
				out[row][j] ^= mul(f, out[col][j])
			}
		}
	}
	return out, nil
}

// Encode splits data into k systematic data shards + r Cauchy Reed-Solomon parity shards.
func Encode(data []byte, k, r int) ([][]byte, int, error) {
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
				out[b] ^= mul(c, src[b])
			}
		}
		shards[k+p] = out
	}
	return shards, len(data), nil
}

// Decode reconstructs the exact original bytes from any k surviving shards (indices 0..k+r-1).
func Decode(surviving map[int][]byte, k, r, origLen int) ([]byte, error) {
	if k < 1 || r < 1 || k+r > 255 {
		return nil, fmt.Errorf("ERR_BAD_RS_PARAMS")
	}
	if origLen < 0 {
		return nil, fmt.Errorf("ERR_RS_ORIG_LEN")
	}
	if len(surviving) < k {
		return nil, fmt.Errorf("ERR_RS_INSUFFICIENT_SHARDS: have %d need %d", len(surviving), k)
	}
	gen := buildCauchyMatrix(k, r)
	subMat := make([][]byte, 0, k)
	chosen := make([][]byte, 0, k)
	shardLen := -1
	for idx := 0; idx < k+r && len(chosen) < k; idx++ {
		if s, ok := surviving[idx]; ok {
			if shardLen == -1 {
				shardLen = len(s)
			} else if len(s) != shardLen {
				return nil, fmt.Errorf("ERR_RS_SHARD_LEN_MISMATCH")
			}
			subMat = append(subMat, gen[idx])
			chosen = append(chosen, s)
		}
	}
	if len(chosen) < k {
		return nil, fmt.Errorf("ERR_RS_INSUFFICIENT_SHARDS: have %d valid need %d", len(chosen), k)
	}
	invMat, err := invertMatrix(subMat)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 0, k*shardLen)
	for row := 0; row < k; row++ {
		rec := make([]byte, shardLen)
		for col := 0; col < k; col++ {
			c := invMat[row][col]
			if c == 0 {
				continue
			}
			src := chosen[col]
			for b := 0; b < shardLen; b++ {
				rec[b] ^= mul(c, src[b])
			}
		}
		out = append(out, rec...)
	}
	if origLen > len(out) {
		return nil, fmt.Errorf("ERR_RS_ORIG_LEN")
	}
	return out[:origLen], nil
}
