package tools

import (
	"crypto/rand"
	"net"

	"golang.org/x/crypto/blake2b"
)

type salamanderConn struct {
	net.Conn
	key    []byte
	buffer []byte
}

const salamanderSalt = 8
const salamanderBuffer = 65536

// NOTE: Salamander, the obfuscation of Hysteria2: every datagram is an 8-byte random salt and
// the packet XORed with BLAKE2b-256(password + salt), repeated.
func Salamander(connection net.Conn, password string) net.Conn {
	return &salamanderConn{Conn: connection, key: []byte(password),
		buffer: make([]byte, salamanderBuffer)}
}

func SalamanderEncode(packet []byte, password string) []byte {
	result := make([]byte, salamanderSalt+len(packet))
	_, _ = rand.Read(result[:salamanderSalt])
	mask := salamanderMask([]byte(password), result[:salamanderSalt])
	for index, value := range packet {
		result[salamanderSalt+index] = value ^ mask[index%len(mask)]
	}
	return result
}

func SalamanderDecode(datagram []byte, password string) ([]byte, bool) {
	if len(datagram) <= salamanderSalt {
		return nil, false
	}
	mask := salamanderMask([]byte(password), datagram[:salamanderSalt])
	result := make([]byte, len(datagram)-salamanderSalt)
	for index := range result {
		result[index] = datagram[salamanderSalt+index] ^ mask[index%len(mask)]
	}
	return result, true
}

func salamanderMask(password []byte, salt []byte) [blake2b.Size256]byte {
	return blake2b.Sum256(append(append([]byte{}, password...), salt...))
}

func (connection *salamanderConn) Write(packet []byte) (int, error) {
	if _, err := connection.Conn.Write(SalamanderEncode(packet, string(connection.key))); err != nil {
		return 0, err
	}
	return len(packet), nil
}

func (connection *salamanderConn) Read(packet []byte) (int, error) {
	for {
		count, err := connection.Conn.Read(connection.buffer)
		if err != nil {
			return 0, err
		} else if decoded, ok := SalamanderDecode(connection.buffer[:count],
			string(connection.key)); ok {
			return copy(packet, decoded), nil
		}
	}
}
