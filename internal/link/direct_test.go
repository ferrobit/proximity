package link

import (
	"context"
	"errors"
	"net"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/net/dns/dnsmessage"
)

func makeDNSServer(t *testing.T, answers map[string][4]byte) string {
	connection, err := net.ListenPacket("udp4", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = connection.Close()
	})
	go func() {
		buffer := make([]byte, 1500)
		for {
			count, address, err := connection.ReadFrom(buffer)
			if err != nil {
				return
			}
			request := dnsmessage.Message{}
			if request.Unpack(buffer[:count]) != nil || len(request.Questions) != 1 {
				continue
			}
			question := request.Questions[0]
			reply := dnsmessage.Message{Header: dnsmessage.Header{ID: request.ID, Response: true,
				RecursionAvailable: true}, Questions: request.Questions}
			if answer, found := answers[question.Name.String()]; !found {
				reply.RCode = dnsmessage.RCodeNameError
			} else if question.Type == dnsmessage.TypeA {
				reply.Answers = []dnsmessage.Resource{{Header: dnsmessage.ResourceHeader{
					Name: question.Name, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET,
					TTL: 60}, Body: &dnsmessage.AResource{A: answer}}}
			}
			if data, err := reply.Pack(); err == nil {
				_, _ = connection.WriteTo(data, address)
			}
		}
	}()
	return connection.LocalAddr().String()
}

func TestDirectResolve(t *testing.T) {
	server := makeDNSServer(t, map[string][4]byte{"time.test.": {192, 0, 2, 5}})
	ctx := context.Background()
	{
		addresses, err := DirectResolve([]string{server}, 0)(ctx, "time.test")
		require.NoError(t, err)
		require.Equal(t, []string{"192.0.2.5"}, addresses)
		_, err = DirectResolve([]string{server}, 0)(ctx, "missing.test")
		require.ErrorContains(t, err, "failed to resolve 'missing.test' through DNS servers of "+
			"the host: lookup missing.test")
		_, err = DirectResolve([]string{}, 0)(ctx, "time.test")
		require.EqualError(t, err, "failed to resolve 'time.test': the host has no DNS servers")
		_, err = DirectResolve([]string{"127.0.0.1:1"}, 1)(ctx, "time.test")
		require.Error(t, err)
	}
	{
		// NOTE: The router answers with fake-IP while the servers of the host give the real
		// address: the first usable answer wins, the errors of all resolvers are listed.
		router := func(_ context.Context, host string) ([]string, error) {
			return []string{"198.18.0.5"}, nil
		}
		target, err := ResolveTarget(ctx, "time.test:123", router,
			DirectResolve([]string{server}, 0))
		require.NoError(t, err)
		require.Equal(t, "192.0.2.5:123", target)
		_, err = Lookup(ctx, "missing.test", DirectResolve([]string{}, 0),
			func(context.Context, string) ([]string, error) {
				return nil, errors.New("router is stopped")
			})
		require.EqualError(t, err, "failed to resolve 'missing.test': the host has no DNS "+
			"servers; router is stopped")
	}
}
