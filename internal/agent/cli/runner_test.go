package cli_test

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nnutter/mim/internal/agent"
	"github.com/nnutter/mim/internal/agent/cli"
	"github.com/nnutter/mim/internal/config"
)

func TestHelperProcess(t *testing.T) {
	if os.Getenv("MIM_TEST_HELPER") != "1" {
		return
	}

	mode := os.Getenv("MIM_TEST_MODE")
	switch mode {
	case "echo-stdin":
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			os.Exit(2)
		}
		fmt.Printf("# Echo\n\n%s", string(data))
	case "echo-arg":
		arg := os.Args[len(os.Args)-1]
		fmt.Printf("# Arg\n\n%s", arg)
	case "echo-all-args":
		fmt.Println(strings.Join(os.Args, " "))
	case "fail":
		fmt.Fprintln(os.Stderr, "boom on stderr")
		os.Exit(1)
	case "sleep":
		time.Sleep(5 * time.Second)
	default:
		os.Exit(3)
	}
	os.Exit(0)
}

func helperConfig(mode string, promptMode config.PromptMode) config.AgentConfig {
	return config.AgentConfig{
		Label:      "helper",
		Kind:       "cli",
		Command:    os.Args[0],
		Args:       []string{"-test.run=TestHelperProcess", "--"},
		PromptMode: promptMode,
		Env: map[string]string{
			"MIM_TEST_HELPER": "1",
			"MIM_TEST_MODE":   mode,
		},
	}
}

func TestRunnerStreamsStdinWithHistory(t *testing.T) {
	runner := cli.New("test", helperConfig("echo-stdin", config.PromptModeStdin))
	assert.Equal(t, "test", runner.ID())
	assert.Equal(t, "helper", runner.Label())

	var chunks []string
	var doneText string
	err := runner.Run(t.Context(), agent.Request{
		Prompt: "Compare pros and cons",
		History: []agent.Message{
			{Role: agent.RoleUser, Content: "Initial question"},
			{Role: agent.RoleAssistant, Content: "Initial answer"},
		},
	}, func(ev agent.Event) {
		switch e := ev.(type) {
		case agent.ChunkEvent:
			chunks = append(chunks, e.Text)
		case agent.DoneEvent:
			doneText = e.FullText
		case agent.ErrorEvent:
			assert.NoError(t, e.Err)
		}
	})

	require.NoError(t, err)
	combined := strings.Join(chunks, "")
	assert.Equal(t, doneText, combined)
	assert.Contains(t, doneText, "# Echo")
	assert.Contains(t, doneText, "Initial question")
	assert.Contains(t, doneText, "Initial answer")
	assert.Contains(t, doneText, "Compare pros and cons")
}

func TestRunnerArgPromptMode(t *testing.T) {
	runner := cli.New("arg-agent", helperConfig("echo-arg", config.PromptModeArg))

	var doneText string
	err := runner.Run(t.Context(), agent.Request{
		Prompt: "hello via arg",
	}, func(ev agent.Event) {
		if done, ok := ev.(agent.DoneEvent); ok {
			doneText = done.FullText
		}
	})

	require.NoError(t, err)
	assert.Contains(t, doneText, "# Arg")
	assert.Contains(t, doneText, "hello via arg")
}

func TestRunnerPropagatesStderrOnFailure(t *testing.T) {
	runner := cli.New("bad", helperConfig("fail", config.PromptModeStdin))

	var errEvent error
	err := runner.Run(t.Context(), agent.Request{Prompt: "hi"}, func(ev agent.Event) {
		if e, ok := ev.(agent.ErrorEvent); ok {
			errEvent = e.Err
		}
	})

	require.Error(t, err)
	require.ErrorContains(t, err, "boom on stderr")
	require.Equal(t, err, errEvent)
}

func TestRunnerRespectsContextCancellation(t *testing.T) {
	runner := cli.New("slow", helperConfig("sleep", config.PromptModeStdin))
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()

	err := runner.Run(ctx, agent.Request{Prompt: "wait"}, nil)
	require.Error(t, err)
	require.ErrorContains(t, err, "canceled")
}

func TestRunnerExpandsModelAndThinkingArgs(t *testing.T) {
	cfg := helperConfig("echo-all-args", config.PromptModeStdin)
	cfg.Model = "o3"
	cfg.ModelArgs = []string{"--model", "{{model}}"}
	cfg.Thinking = "medium"
	cfg.ThinkingArgs = []string{"-c", "model_reasoning_effort={{thinking}}"}

	runner := cli.New("codex", cfg)
	assert.Equal(t, "o3", runner.Model())
	assert.Equal(t, "medium", runner.Thinking())

	var out string
	err := runner.Run(t.Context(), agent.Request{
		Prompt:   "test",
		Thinking: "high", // per-request override takes precedence
	}, func(ev agent.Event) {
		if done, ok := ev.(agent.DoneEvent); ok {
			out = done.FullText
		}
	})
	require.NoError(t, err)
	assert.Contains(t, out, "--model o3")
	assert.Contains(t, out, "-c model_reasoning_effort=high")
}
