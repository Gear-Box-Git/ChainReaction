package p2p

import (
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"math/big"
)

// keys is everything the two machines derive from the secret in the invite.
// Knowing the secret is what lets a machine into the match, so each side proves
// it with a key that only the invite could have given it.
type keys struct {
	host, guest ed25519.PrivateKey
	punch       []byte // the body of a punch
	tag         []byte
}

func deriveKeys(secret []byte) keys {
	derive := func(purpose string, n int) []byte {
		out, err := hkdf.Key(sha256.New, secret, nil, "chain reaction "+purpose, n)
		if err != nil {
			panic(err) // unreachable: the lengths are fixed and short
		}
		return out
	}
	return keys{
		host:  ed25519.NewKeyFromSeed(derive("host", ed25519.SeedSize)),
		guest: ed25519.NewKeyFromSeed(derive("guest", ed25519.SeedSize)),
		punch: append([]byte{punchByte}, derive("punch", 16)...),
		tag:   derive("reply", tagSize),
	}
}

// tlsConfig is for a machine that holds mine and accepts only the holder of
// theirs.
func tlsConfig(mine, theirs ed25519.PrivateKey) (*tls.Config, error) {
	template := &x509.Certificate{SerialNumber: big.NewInt(1)}
	cert, err := x509.CreateCertificate(rand.Reader, template, template, mine.Public(), mine)
	if err != nil {
		return nil, err
	}
	expected := theirs.Public().(ed25519.PublicKey)
	return &tls.Config{
		Certificates: []tls.Certificate{{Certificate: [][]byte{cert}, PrivateKey: mine}},
		NextProtos:   []string{"chain-reaction"},
		MinVersion:   tls.VersionTLS13,
		ClientAuth:   tls.RequireAnyClientCert,
		// No authority vouches for either side. VerifyConnection compares the
		// key instead, and TLS itself checks that the peer holds it.
		InsecureSkipVerify:     true,
		SessionTicketsDisabled: true,
		VerifyConnection: func(s tls.ConnectionState) error {
			if len(s.PeerCertificates) > 0 {
				if key, ok := s.PeerCertificates[0].PublicKey.(ed25519.PublicKey); ok && key.Equal(expected) {
					return nil
				}
			}
			return errors.New("the peer does not know the invite")
		},
	}, nil
}
