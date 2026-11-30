package requestid

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
)

const Header = "X-Request-ID"
const proofHeader = "X-HireNoon-Request-ID-Proof"

func Forward(out, in *http.Request, secret string) {
	out.Header.Del(Header)
	out.Header.Del(proofHeader)
	id := FromContext(in.Context())
	if id == "" || secret == "" {
		return
	}
	out.Header.Set(Header, id)
	out.Header.Set(proofHeader, hex.EncodeToString(proxyProof(id, secret)))
}

func FromProxy(r *http.Request, secret string) string {
	ids, proofs := r.Header.Values(Header), r.Header.Values(proofHeader)
	if secret == "" || len(ids) != 1 || len(proofs) != 1 || len(ids[0]) != 32 || len(proofs[0]) != sha256.Size*2 {
		return ""
	}
	id := ids[0]
	if _, err := hex.DecodeString(id); err != nil {
		return ""
	}
	proof, err := hex.DecodeString(proofs[0])
	if err != nil || !hmac.Equal(proof, proxyProof(id, secret)) {
		return ""
	}
	return id
}

func proxyProof(id, secret string) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("hirenoon/onlineconf/request-id/v1:"))
	mac.Write([]byte(id))
	return mac.Sum(nil)
}
