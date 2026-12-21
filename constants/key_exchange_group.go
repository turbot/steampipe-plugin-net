package constants

import "crypto/tls"

// KeyExchangeGroups maps the key exchange group names reported by crypto/tls
// (tls.CurveID.String()) to their IDs. The client can be restricted to one of
// these groups through the key_exchange_group qual.
var KeyExchangeGroups = map[string]tls.CurveID{
	tls.X25519MLKEM768.String():     tls.X25519MLKEM768,
	tls.SecP256r1MLKEM768.String():  tls.SecP256r1MLKEM768,
	tls.SecP384r1MLKEM1024.String(): tls.SecP384r1MLKEM1024,
	tls.X25519.String():             tls.X25519,
	tls.CurveP256.String():          tls.CurveP256,
	tls.CurveP384.String():          tls.CurveP384,
	tls.CurveP521.String():          tls.CurveP521,
}
