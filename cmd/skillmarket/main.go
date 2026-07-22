package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"

	"github.com/bon5co/skillmarket-cli/internal/client"
	"github.com/bon5co/skillmarket-cli/internal/install"
)

var version = "dev"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "skillmarket:", err)
		os.Exit(1)
	}
}

func run() error {
	global := flag.NewFlagSet("skillmarket", flag.ContinueOnError)
	apiURL := global.String("api", env("SKILLMARKET_API", "https://skillmarket.bon5.co"), "SkillMarket base URL")
	if err := global.Parse(os.Args[1:]); err != nil {
		return err
	}
	args := global.Args()
	if len(args) == 0 {
		return usage()
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	c := client.New(*apiURL)
	switch args[0] {
	case "version", "--version":
		fmt.Println("skillmarket", version)
		return nil
	case "search":
		if len(args) < 2 {
			return errorsNew("usage: skillmarket search <need>")
		}
		result, err := c.Search(ctx, strings.Join(args[1:], " "))
		if err != nil {
			return err
		}
		for _, item := range result.Items {
			fmt.Printf("%s/%s\t%s\n", item.Author, item.Slug, item.Description)
		}
		return nil
	case "install":
		return installCommand(ctx, c, args[1:])
	case "help", "--help", "-h":
		return usage()
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func installCommand(ctx context.Context, c *client.Client, args []string) error {
	set := flag.NewFlagSet("install", flag.ContinueOnError)
	dir := set.String("dir", "", "parent directory for installed skill")
	agent := set.String("agent", "", "target agent: codex or claude")
	refIndex := -1
	for i, arg := range args {
		if !strings.HasPrefix(arg, "-") && (i == 0 || args[i-1] != "--dir" && args[i-1] != "--agent") {
			refIndex = i
			break
		}
	}
	if refIndex < 0 {
		return errorsNew("usage: skillmarket install <author/slug> [--agent codex|claude] [--dir path]")
	}
	ref := args[refIndex]
	flagArgs := append(append([]string{}, args[:refIndex]...), args[refIndex+1:]...)
	if err := set.Parse(flagArgs); err != nil {
		return err
	}
	if set.NArg() != 0 {
		return errorsNew("usage: skillmarket install <author/slug> [--agent codex|claude] [--dir path]")
	}
	parts := strings.Split(ref, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return errorsNew("skill must be author/slug")
	}
	parent, err := destinationParent(*dir, *agent)
	if err != nil {
		return err
	}
	skill, err := c.Download(ctx, parts[0], parts[1])
	if err != nil {
		return err
	}
	destination := filepath.Join(parent, skill.Slug)
	if err := install.Skill(ctx, skill, destination, c.HTTP); err != nil {
		return err
	}
	fmt.Printf("Installed %s/%s %s to %s\n", skill.Author, skill.Slug, skill.Version, destination)
	return nil
}

func destinationParent(dir, agent string) (string, error) {
	if dir != "" && agent != "" {
		return "", errorsNew("use either --dir or --agent, not both")
	}
	if dir != "" {
		return dir, nil
	}
	if agent == "" {
		return filepath.Join(".agents", "skills"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	switch agent {
	case "codex":
		return filepath.Join(home, ".codex", "skills"), nil
	case "claude":
		return filepath.Join(home, ".claude", "skills"), nil
	default:
		return "", fmt.Errorf("unsupported agent %q", agent)
	}
}

func usage() error {
	fmt.Println("SkillMarket CLI\n\n  skillmarket search <need>\n  skillmarket install <author/slug> [--agent codex|claude] [--dir path]\n  skillmarket version")
	return nil
}
func env(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}
func errorsNew(message string) error { return fmt.Errorf("%s", message) }
