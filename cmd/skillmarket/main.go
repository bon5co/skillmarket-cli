package main

import (
	"context"
	"encoding/base64"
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
	case "install-set":
		return installSetCommand(ctx, c, args[1:])
	case "publish":
		return publishCommand(ctx, c, args[1:])
	case "help", "--help", "-h":
		return usage()
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func installSetCommand(ctx context.Context, c *client.Client, args []string) error {
	set := flag.NewFlagSet("install-set", flag.ContinueOnError)
	dir := set.String("dir", "", "parent directory")
	agent := set.String("agent", "", "target agent: codex or claude")
	ref, flags, err := operand(args)
	if err != nil {
		return errorsNew("usage: skillmarket install-set <author/skillset> [--agent codex|claude] [--dir path]")
	}
	if err := set.Parse(flags); err != nil {
		return err
	}
	parts := strings.Split(ref, "/")
	if len(parts) != 2 {
		return errorsNew("skillset must be author/slug")
	}
	parent, err := destinationParent(*dir, *agent)
	if err != nil {
		return err
	}
	collection, err := c.Skillset(ctx, parts[0], parts[1])
	if err != nil {
		return err
	}
	if err := install.Skillset(ctx, collection, parent); err != nil {
		return err
	}
	for _, member := range collection.Skills {
		fmt.Printf("Installed %s/%s %s to %s\n", member.Author, member.Slug, member.Version, filepath.Join(parent, member.Slug))
	}
	return nil
}

func publishCommand(ctx context.Context, c *client.Client, args []string) error {
	set := flag.NewFlagSet("publish", flag.ContinueOnError)
	name := set.String("name", "", "skill name")
	slug := set.String("slug", "", "skill slug")
	description := set.String("description", "", "skill description")
	version := set.String("version", "1.0.0", "skill version")
	tags := set.String("tags", "", "comma-separated tags")
	token := set.String("token", env("SKILLMARKET_TOKEN", ""), "personal API token")
	username := set.String("username", "", "local test username")
	password := set.String("password", "", "local test password")
	directory, flagArgs, err := operand(args)
	if err != nil {
		return errorsNew("usage: skillmarket publish <directory> --name NAME --slug SLUG --description TEXT [--version 1.0.0] [--token TOKEN]")
	}
	if err := set.Parse(flagArgs); err != nil {
		return err
	}
	if set.NArg() != 0 {
		return errorsNew("unexpected publish arguments")
	}
	if *name == "" || *slug == "" || *description == "" {
		return errorsNew("--name, --slug, and --description are required")
	}
	if *token == "" {
		if *username == "" || *password == "" {
			return errorsNew("set SKILLMARKET_TOKEN/--token, or use --username and --password for local tests")
		}
		*token, err = c.LocalToken(ctx, *username, *password)
		if err != nil {
			return err
		}
	}
	files, err := publishFiles(directory)
	if err != nil {
		return err
	}
	published, err := c.Publish(ctx, *token, client.PublishRequest{Slug: *slug, Name: *name, Description: *description, Version: *version, Files: files, Tags: splitCSV(*tags)})
	if err != nil {
		return err
	}
	fmt.Printf("Published %s\n", published.CanonicalURL)
	return nil
}

func operand(args []string) (string, []string, error) {
	valueIndex := -1
	expectsValue := false
	for i, arg := range args {
		if expectsValue {
			expectsValue = false
			continue
		}
		if strings.HasPrefix(arg, "--") {
			if !strings.Contains(arg, "=") {
				expectsValue = true
			}
			continue
		}
		valueIndex = i
		break
	}
	if valueIndex < 0 {
		return "", nil, errorsNew("missing skill directory")
	}
	flags := append(append([]string{}, args[:valueIndex]...), args[valueIndex+1:]...)
	return args[valueIndex], flags, nil
}

func publishFiles(root string) ([]client.PublishFile, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errorsNew("publish target must be a directory")
	}
	var files []client.PublishFile
	var total int64
	err = filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if rel == ".git" || strings.HasPrefix(rel, ".git"+string(filepath.Separator)) {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("skill contains symlink %q", rel)
		}
		if entry.IsDir() {
			return nil
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("skill contains special file %q", rel)
		}
		if info.Size() > 10<<20 {
			return fmt.Errorf("file %q exceeds size limit", rel)
		}
		total += info.Size()
		if total > 25<<20 {
			return errorsNew("skill exceeds 25 MiB total limit")
		}
		if len(files) >= 200 {
			return errorsNew("skill exceeds 200 file limit")
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files = append(files, client.PublishFile{Path: filepath.ToSlash(rel), ContentBase64: base64.StdEncoding.EncodeToString(body)})
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, errorsNew("skill directory is empty")
	}
	return files, nil
}
func splitCSV(value string) []string {
	var out []string
	for _, part := range strings.Split(value, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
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
	fmt.Println("SkillMarket CLI\n\n  skillmarket search <need>\n  skillmarket install <author/slug> [--agent codex|claude] [--dir path]\n  skillmarket install-set <author/skillset> [--agent codex|claude] [--dir path]\n  skillmarket publish <directory> --name NAME --slug SLUG --description TEXT\n  skillmarket version")
	return nil
}
func env(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}
func errorsNew(message string) error { return fmt.Errorf("%s", message) }
