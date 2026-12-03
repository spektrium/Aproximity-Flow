package distribution

import (
	"encoding/pem"
)

func decodePEM(raw []byte) ([]byte, error) {
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, ErrInvalid
	}
	return block.Bytes, nil
}
