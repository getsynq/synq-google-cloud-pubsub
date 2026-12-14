package main

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	qualityoauth "github.com/getsynq/quality-oauth-go"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/types/known/emptypb"
)

func TestUserAgentIsToolSlashVersion(t *testing.T) {
	saved := version
	t.Cleanup(func() { version = saved })

	version = "1.2.3"
	require.Equal(t, "synq-google-cloud-pubsub/1.2.3", userAgent())
	version = "v1.2.3"
	require.Equal(t, "synq-google-cloud-pubsub/1.2.3", userAgent(), "a leading v is dropped, as the other tools do")
	version = "dev"
	require.Equal(t, "synq-google-cloud-pubsub/dev", userAgent())
}

// The API counts the builds in use from the user agent, so every call names
// this build first.
func TestCallsSendTheBuildAsUserAgent(t *testing.T) {
	agents := make(chan []string, 1)
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	server := grpc.NewServer(grpc.UnknownServiceHandler(func(_ any, stream grpc.ServerStream) error {
		md, _ := metadata.FromIncomingContext(stream.Context())
		agents <- md.Get("user-agent")
		if err := stream.RecvMsg(&emptypb.Empty{}); err != nil {
			return err
		}
		return stream.SendMsg(&emptypb.Empty{})
	}))
	go func() { _ = server.Serve(lis) }()
	t.Cleanup(server.Stop)

	target := qualityoauth.Target{Endpoint: lis.Addr().String(), Host: "localhost"}
	conn, err := dial(target, grpc.EmptyDialOption{}, grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	require.NoError(t, conn.Invoke(ctx, "/test.v1.Fake/Call", &emptypb.Empty{}, &emptypb.Empty{}))

	got := <-agents
	require.Len(t, got, 1)
	require.True(t, strings.HasPrefix(got[0], userAgent()+" "), "user agent %q", got[0])
}
