package kernel

import "github.com/zxx820102-create/xyz-kernel/kernel/gf256"

// RSEncodeGF256 encodes data into K systematic data shards + R Cauchy Reed-Solomon parity shards.
func RSEncodeGF256(data []byte, k, r int) ([][]byte, int, error) {
	return gf256.Encode(data, k, r)
}

// RSDecodeGF256 reconstructs the exact original bytes from ANY K surviving shards (indices 0..K+R-1)
// in ANY combination — even consecutive burst loss of R data shards in a row!
func RSDecodeGF256(surviving map[int][]byte, k, r, origLen int) ([]byte, error) {
	return gf256.Decode(surviving, k, r, origLen)
}
