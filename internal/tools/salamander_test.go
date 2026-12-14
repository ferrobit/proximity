package tools

import (
	"net"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSalamander_RoundTrip(t *testing.T) {
	packet := []byte("a QUIC datagram longer than the 32 bytes of one mask: 0123456789")
	encoded := SalamanderEncode(packet, "mask")
	require.Len(t, encoded, len(packet)+salamanderSalt)
	require.NotContains(t, string(encoded), "QUIC datagram")
	require.NotEqual(t, encoded, SalamanderEncode(packet, "mask"), "every datagram has its salt")
	decoded, ok := SalamanderDecode(encoded, "mask")
	require.True(t, ok)
	require.Equal(t, packet, decoded)
	wrong, ok := SalamanderDecode(encoded, "other")
	require.True(t, ok)
	require.NotEqual(t, packet, wrong)
	_, ok = SalamanderDecode(encoded[:salamanderSalt], "mask")
	require.False(t, ok)
}

func TestSalamander_Conn(t *testing.T) {
	left, right := net.Pipe()
	defer left.Close()
	defer right.Close()
	client := Salamander(left, "mask")
	go func() {
		buffer := make([]byte, 64)
		count, _ := right.Read(buffer)
		_, _ = right.Write([]byte("short"))
		decoded, _ := SalamanderDecode(buffer[:count], "mask")
		_, _ = right.Write(SalamanderEncode(append(decoded, '!'), "mask"))
	}()
	count, err := client.Write([]byte("ping"))
	require.NoError(t, err)
	require.Equal(t, 4, count)
	buffer := make([]byte, 64)
	count, err = client.Read(buffer)
	require.NoError(t, err)
	require.Equal(t, "ping!", string(buffer[:count]), "a datagram too short for a salt is dropped")
}
