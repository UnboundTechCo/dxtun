package direct

// An echo and its reply (RFC 792, RFC 4443).
const (
	echoReply    = 0
	echoReplyV6  = 129
	echoHeader   = 8 // type, code, checksum, identifier, sequence
	identifierAt = 4
	sequenceAt   = 6
)
