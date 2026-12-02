package tailscalelocal

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/ppdev28/CoreOps/backend/internal/adapters/helperpath"
)

var funnelHelper = helperpath.Path("coreops-funnel")
var funnelHostname = regexp.MustCompile(`^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.){2,}ts\.net$`)
var errFunnelHelper = errors.New("Enable the optional Funnel capability on the CoreOps server")

type funnelReply struct {
	Protocol int    `json:"protocol"`
	Ready    bool   `json:"ready"`
	URL      string `json:"url"`
	Reason   string `json:"reason"`
}

type FunnelSession struct {
	URL  string
	Done <-chan struct{}
	stop io.Closer
}

func (s *FunnelSession) Close() { _ = s.stop.Close() }

func funnelCommand(ctx context.Context, action string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "/usr/bin/sudo", "-n", "--", funnelHelper, action)
	cmd.Env = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "LANG=C", "LC_ALL=C"}
	return cmd
}

func parseFunnelReply(out []byte) (funnelReply, error) {
	var reply funnelReply
	if len(out) > 1024 || json.Unmarshal(out, &reply) != nil || reply.Protocol != 1 {
		return reply, errFunnelHelper
	}
	if reply.Reason != "" {
		return reply, errors.New(reply.Reason)
	}
	return reply, nil
}

func CheckFunnel(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	var out outputBuffer
	cmd := funnelCommand(ctx, "check")
	cmd.Stdout = &out
	runErr := cmd.Run()
	reply, err := parseFunnelReply(out.Bytes())
	if err != nil {
		return err
	}
	if runErr != nil || !reply.Ready {
		return errFunnelHelper
	}
	return nil
}

func StartFunnel(ctx context.Context) (*FunnelSession, error) {
	cmd := funnelCommand(context.Background(), "serve")
	input, err := cmd.StdinPipe()
	if err != nil {
		return nil, errFunnelHelper
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		input.Close()
		return nil, errFunnelHelper
	}
	if err = cmd.Start(); err != nil {
		input.Close()
		output.Close()
		return nil, errFunnelHelper
	}
	done := make(chan struct{})
	type result struct {
		reply funnelReply
		err   error
	}
	ready := make(chan result, 1)
	go func() {
		defer close(done)
		defer input.Close()
		line, readErr := bufio.NewReaderSize(output, 1024).ReadSlice('\n')
		reply, err := parseFunnelReply(line)
		if readErr != nil {
			err = errFunnelHelper
		}
		ready <- result{reply, err}
		_ = cmd.Wait()
	}()
	ctx, cancel := context.WithTimeout(ctx, 9*time.Second)
	defer cancel()
	select {
	case result := <-ready:
		u, err := url.Parse(result.reply.URL)
		if result.err != nil {
			_ = input.Close()
			return nil, result.err
		}
		if err != nil || u.Scheme != "https" || u.User != nil || !funnelHostname.MatchString(u.Hostname()) ||
			u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" ||
			(u.Port() != "" && u.Port() != "8443" && u.Port() != "10000") || strings.HasSuffix(u.Host, ":") {
			_ = input.Close()
			return nil, errFunnelHelper
		}
		return &FunnelSession{URL: u.String(), Done: done, stop: input}, nil
	case <-ctx.Done():
		_ = input.Close()
		return nil, errors.New("Tailscale did not confirm the foreground Funnel in time")
	}
}
