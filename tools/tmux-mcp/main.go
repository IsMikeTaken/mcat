// mcat-tmux-mcp exposes the live mcat review pane to a local MCP client.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The tmux server and pane that mcat runs in, apart from your own.
const (
	socket = "mcat-review"
	pane   = "=reader:0.0"
)

func tmux(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "tmux", append([]string{"-L", socket, "-f", "/dev/null"}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	data, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("tmux %s: %w (%s)", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return data, nil
}

func message(text string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}
}

// Start is the input of the start tool.
type Start struct {
	Path string `json:"path,omitempty" jsonschema:"File or folder to open. Defaults to the project folder. An existing review session is reused."`
}

// Frame is the input of the frame tool.
type Frame struct {
	After string `json:"after,omitempty" jsonschema:"Previous frame ID. Wait up to 4 seconds for a changed frame when supplied."`
}

// Key is the input of the press tool.
type Key struct {
	Key string `json:"key" jsonschema:"One tmux key name or printable character, such as Down, Enter, Escape, t, or ?."`
}

func paneWidth(ctx context.Context) (int, error) {
	size, err := tmux(ctx, "display-message", "-p", "-t", pane, "#{pane_width}")
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(string(size)))
}

// frame returns the pane as a picture, once it differs from the frame the client has.
func frame(ctx context.Context, _ *mcp.CallToolRequest, in Frame) (*mcp.CallToolResult, any, error) {
	deadline := time.Now().Add(4 * time.Second)
	for {
		raw, err := tmux(ctx, "capture-pane", "-p", "-e", "-N", "-t", pane)
		if err != nil {
			return nil, nil, err
		}
		id := fmt.Sprintf("%x", sha256.Sum256(raw))
		if id != in.After {
			width, err := paneWidth(ctx)
			if err != nil {
				return nil, nil, err
			}
			img, err := render(ctx, raw, width)
			if err != nil {
				return nil, nil, err
			}
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "frame " + id}, &mcp.ImageContent{MIMEType: "image/png", Data: img}}}, nil, nil
		}
		if time.Now().After(deadline) {
			return message("unchanged " + id), nil, nil
		}
		select {
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		case <-time.After(150 * time.Millisecond):
		}
	}
}

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: mcat-tmux-mcp /absolute/path/to/mcat")
	}
	binary, err := filepath.Abs(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	s := mcp.NewServer(&mcp.Implementation{Name: "mcat-tmux", Version: "1.0.0"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "start", Description: "Start mcat at 120×40 on the dedicated review socket, or reuse its running session."}, func(ctx context.Context, _ *mcp.CallToolRequest, in Start) (*mcp.CallToolResult, any, error) {
		if _, err := tmux(ctx, "has-session", "-t", "=reader"); err != nil {
			if in.Path == "" {
				in.Path = "."
			}
			_, err = tmux(ctx, "new-session", "-d", "-s", "reader", "-x", "120", "-y", "40", "-c", filepath.Dir(binary), "--", "env", "-u", "NO_COLOR", "TERM=xterm-256color", "COLORTERM=truecolor", binary, "--", in.Path)
			if err != nil {
				if _, exists := tmux(ctx, "has-session", "-t", "=reader"); exists != nil {
					return nil, nil, err
				}
			}
		}
		return message("Attach live with tmux -L mcat-review attach -t reader. Use frame to inspect the pane."), nil, nil
	})
	mcp.AddTool(s, &mcp.Tool{Name: "frame", Description: "See the current tmux pane in colour. Pass the last frame ID to watch for changes."}, frame)
	mcp.AddTool(s, &mcp.Tool{Name: "press", Description: "Send one key to mcat in the shared review pane."}, func(ctx context.Context, _ *mcp.CallToolRequest, in Key) (*mcp.CallToolResult, any, error) {
		if in.Key == "" || len(in.Key) > 32 || strings.ContainsAny(in.Key, "\r\n\x00") {
			return nil, nil, errors.New("expected one tmux key")
		}
		_, err := tmux(ctx, "send-keys", "-t", pane, "--", in.Key)
		if err != nil {
			return nil, nil, err
		}
		return message("Key sent"), nil, nil
	})
	if err := s.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		log.Fatal(err)
	}
}
